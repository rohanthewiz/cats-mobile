package catsclient

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/rohanthewiz/cats/wire"
)

// The native redemption against a stand-in for catway's /login handler: the
// same form field, the same two reply shapes, the same 401.
//
// loginServer is a catway that predates device grants: it ignores the device
// field and always answers with a session. grantServer below is a current one.

func loginServer(t *testing.T, accept string) (*httptest.Server, Endpoint) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/login" {
			http.NotFound(w, r)
			return
		}
		body := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(body)
		form, _ := url.ParseQuery(string(body))
		if form.Get("password") != accept {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"invalid password or pairing token"}`))
			return
		}
		if strings.Contains(r.Header.Get("Accept"), "application/json") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"session":"1700000000.abcd","expires_at":1700000000}`))
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "hsess", Value: "1700000000.abcd", Path: "/"})
		http.Redirect(w, r, "/", http.StatusSeeOther)
	}))
	t.Cleanup(server.Close)
	u, _ := url.Parse(server.URL)
	host, port, _ := strings.Cut(u.Host, ":")
	var p int
	for _, c := range port {
		p = p*10 + int(c-'0')
	}
	return server, Endpoint{ID: "t", Host: host, Port: p}
}

func TestLoginRedeemsAGrantForASession(t *testing.T) {
	_, endpoint := loginServer(t, "grant-1")
	session, err := Login(context.Background(), endpoint, "grant-1", LoginOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if session != "1700000000.abcd" {
		t.Errorf("session = %q", session)
	}
}

func TestLoginReportsARefusedCredential(t *testing.T) {
	_, endpoint := loginServer(t, "grant-1")
	_, err := Login(context.Background(), endpoint, "stale", LoginOptions{})
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("want ErrUnauthorized, got %v", err)
	}
}

func TestLoginReportsAnUnreachableServer(t *testing.T) {
	// A closed port: the dial fails rather than the credential.
	_, err := Login(context.Background(), Endpoint{ID: "t", Host: "127.0.0.1", Port: 1}, "x", LoginOptions{})
	if err == nil || errors.Is(err, ErrUnauthorized) {
		t.Fatalf("want a transport error, got %v", err)
	}
}

// endpointOf turns an httptest server's URL into the Endpoint the app would
// have parsed from a pairing link to it.
func endpointOf(t *testing.T, server *httptest.Server, tls bool) Endpoint {
	t.Helper()
	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}
	return Endpoint{ID: "t", Host: u.Hostname(), Port: port, TLS: tls}
}

// noLoginHandler is an --auth none catway as far as pairing can tell: it
// registers no /login, so every redemption is a 404.
var noLoginHandler = http.HandlerFunc(http.NotFound)

func TestLoginTreatsAMissingLoginRouteAsADeskWithoutAuth(t *testing.T) {
	server := httptest.NewServer(noLoginHandler)
	t.Cleanup(server.Close)

	session, err := Login(context.Background(), endpointOf(t, server, false), "", LoginOptions{})
	if err != nil {
		t.Fatalf("a plain-HTTP desk without /login should pair, got %v", err)
	}
	if session != NoAuthSession {
		t.Errorf("session = %q, want the NoAuthSession marker", session)
	}
}

func TestLoginRefusesAMissingLoginRouteOverTLS(t *testing.T) {
	// The same 404 behind a certificate is not an open desk: it is a pinned
	// endpoint answering as something other than catway.
	server := httptest.NewTLSServer(noLoginHandler)
	t.Cleanup(server.Close)

	session, err := Login(context.Background(), endpointOf(t, server, true), "grant", LoginOptions{})
	if err == nil {
		t.Fatalf("a TLS 404 paired, with session %q", session)
	}
	// The handshake must have succeeded (first use, no stored pin) and the
	// refusal come from the 404 itself, or this test proves nothing.
	if errors.Is(err, ErrUnauthorized) || !strings.Contains(err.Error(), "404") {
		t.Errorf("want the 404 reported as a failure, got %v", err)
	}
}

func TestLoginStillReportsOtherFailuresOnPlainHTTP(t *testing.T) {
	// Only a 404 means "no auth"; a server error is still an error.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)

	if _, err := Login(context.Background(), endpointOf(t, server, false), "x", LoginOptions{}); err == nil {
		t.Fatal("a 500 paired")
	}
}

func TestBearerForDropsOnlyTheNoAuthMarker(t *testing.T) {
	if got := BearerFor(NoAuthSession); got != "" {
		t.Errorf("BearerFor(NoAuthSession) = %q, want no bearer", got)
	}
	if got := BearerFor("1700000000.abcd"); got != "1700000000.abcd" {
		t.Errorf("BearerFor(session) = %q", got)
	}
	if got := BearerFor(""); got != "" {
		t.Errorf("BearerFor(\"\") = %q", got)
	}
}

// grantServer is a current catway's /login and /device/v1/unpair: a JSON login
// that carries the device field gets a device grant, one without gets a
// session, and unpair revokes the grant it is presented with. seen records
// the device name each login sent ("<none>" when the field was absent).
type grantServer struct {
	server  *httptest.Server
	seen    []string
	revoked []string
}

func newGrantServer(t *testing.T, accept string) (*grantServer, Endpoint) {
	t.Helper()
	g := &grantServer{}
	g.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == wire.PathLogin:
			_ = r.ParseForm()
			if r.PostForm.Get(wire.LoginFieldPassword) != accept {
				w.WriteHeader(http.StatusUnauthorized)
				_ = json.NewEncoder(w).Encode(wire.LoginReply{Error: "invalid password or pairing token"})
				return
			}
			if !r.PostForm.Has(wire.LoginFieldDevice) {
				g.seen = append(g.seen, "<none>")
				_ = json.NewEncoder(w).Encode(wire.LoginReply{Session: "1700000000.abcd", ExpiresAt: 1700000000})
				return
			}
			g.seen = append(g.seen, r.PostForm.Get(wire.LoginFieldDevice))
			_ = json.NewEncoder(w).Encode(wire.LoginReply{Credential: "catsdev_grant", GrantID: "8c5813c2"})
		case r.Method == http.MethodPost && r.URL.Path == wire.PathDeviceUnpair:
			if r.Header.Get("Authorization") != "Bearer catsdev_grant" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			g.revoked = append(g.revoked, "8c5813c2")
			_ = json.NewEncoder(w).Encode(wire.DeviceUnpairReply{GrantID: "8c5813c2"})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(g.server.Close)
	return g, endpointOf(t, g.server, false)
}

// A native login names the device, which asks for a grant, and returns the
// grant as the bearer to keep. The name is sent even when empty, because the
// field's presence is the request.
func TestLoginAsksForADeviceGrant(t *testing.T) {
	g, endpoint := newGrantServer(t, "code-1")
	bearer, err := Login(context.Background(), endpoint, "code-1", LoginOptions{DeviceName: "cats app on Android"})
	if err != nil {
		t.Fatal(err)
	}
	if bearer != "catsdev_grant" {
		t.Errorf("bearer = %q, want the device grant", bearer)
	}
	if _, err := Login(context.Background(), endpoint, "code-1", LoginOptions{}); err != nil {
		t.Fatal(err)
	}
	if len(g.seen) != 2 || g.seen[0] != "cats app on Android" || g.seen[1] != "" {
		t.Errorf("device names sent = %q, want the name and then an empty (but present) field", g.seen)
	}
}

// Against a catway that predates device grants the same login still pairs,
// on a session: the old reply shape is read as it always was.
func TestLoginToAnOldDeskKeepsTheSession(t *testing.T) {
	_, endpoint := loginServer(t, "grant-1")
	bearer, err := Login(context.Background(), endpoint, "grant-1", LoginOptions{DeviceName: "phone"})
	if err != nil || bearer != "1700000000.abcd" {
		t.Fatalf("Login = %q, %v; want the session", bearer, err)
	}
}

// Unpair presents the grant and succeeds only when the desk revoked it.
// Anything else is an error, which the app's Forget ignores.
func TestUnpair(t *testing.T) {
	g, endpoint := newGrantServer(t, "code-1")
	if err := Unpair(context.Background(), endpoint, "catsdev_grant", LoginOptions{}); err != nil {
		t.Fatalf("Unpair: %v", err)
	}
	if len(g.revoked) != 1 {
		t.Fatalf("revoked = %v", g.revoked)
	}
	if err := Unpair(context.Background(), endpoint, "1700000000.abcd", LoginOptions{}); err == nil {
		t.Error("unpairing a session (a 400) reported success")
	}
	if err := Unpair(context.Background(), endpoint, "", LoginOptions{}); err == nil {
		t.Error("unpairing with no credential reported success")
	}
	// An old desk has no unpair route.
	_, old := loginServer(t, "x")
	if err := Unpair(context.Background(), old, "catsdev_grant", LoginOptions{}); err == nil {
		t.Error("unpair against a desk without the route reported success")
	}
}
