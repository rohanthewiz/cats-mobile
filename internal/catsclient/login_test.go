package catsclient

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

// The native redemption against a stand-in for catway's /login handler: the
// same form field, the same two reply shapes, the same 401.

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
