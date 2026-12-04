package catsclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/rohanthewiz/cats/wire"
)

// Login is the pairing redemption: POST /login with the grant from the QR
// (or the shared password typed by hand) and receive the credential the
// device keeps from then on.
//
// # A device grant, not a session (cats N-082)
//
// A native Login sends this device's name in the device field
// (wire.LoginFieldDevice), which asks catway for a device grant: a credential
// that survives catway restarts and ends only when it is revoked, from the
// desk (`catctl revoke-device-grant`) or by this app (Unpair, on "Forget").
// Before that, pairing bought a session, which every catway restart and every
// day killed, and the phone had to be paired again each time.
//
// The reply (wire.LoginReply) says which credential came back, and Login
// returns whichever it was (Bearer()): a catway that predates device grants
// ignores the field and answers with a session as it always did, so a new app
// still pairs with an old desk, just not durably. The stored value is opaque
// to the rest of the app either way; it is the bearer of every dial.
//
// # Two platforms, one endpoint
//
// catway's handler answers in two shapes, chosen by the Accept header. A
// caller asking for JSON gets the session value in the body, which is what a
// native client wants: it has no cookie jar, and the value goes straight into
// the Authorization header of every later dial (see dial.go). A caller that
// does NOT ask for JSON gets a Set-Cookie and a redirect into the app, which
// is what a browser wants: it cannot set upgrade headers on a WebSocket, so
// the cookie the browser attaches by itself is the only way the credential
// can reach the socket (see dial_js.go).
//
// The two files login_native.go and login_js.go choose the shape; this file
// is the request and the error handling they share.
//
// # Errors
//
// A 401 is ErrUnauthorized: the grant expired, was already redeemed, or the
// password is wrong. The server's own message is kept for the screen, since
// it distinguishes nothing further and the app's wording ("scan a fresh QR")
// is the useful part. Anything else is a transport or server failure and is
// returned as is.
//
// # A desk without auth
//
// catway started with --auth none (which is how Cats.app runs its own, on
// loopback) registers no /login route at all, so the redemption answers 404.
// On a plain-HTTP endpoint Login reads that 404 as "this desk takes no
// credential" and returns NoAuthSession with a nil error: the pairing
// succeeds, and the socket is later dialled with no bearer, which such a
// catway accepts.
//
// Only on plain HTTP. Over TLS a 404 is refused like any other non-2xx: a
// pinned, certificate-checked endpoint that has no login is a misconfigured
// or substituted server, and quietly pairing with it would trade the pin's
// guarantee for convenience. Plain HTTP carries no such guarantee to lose:
// anyone on the path could already answer the login however they liked.
//
// The cost of the rule is that some other plain-HTTP server that 404s
// /login also "pairs". It then fails at the WebSocket dial (no /ws, or no
// welcome), which the app shows as a connection that never comes up, and
// pairing again fixes it. That is the same outcome a mistyped address
// already has.
var ErrUnauthorized = errors.New("catsclient: the server refused the credential")

// NoAuthSession is the session Login returns for a desk that has no auth
// (see "A desk without auth" above). It is a marker, not a credential: it is
// stored like a session so that the store's "has a token" check still means
// "paired", and the dial side (BearerFor) turns it back into no header at
// all. Sending it as a bearer would be harmless to an auth-none catway, but
// to one that has since turned auth on it would be a garbage credential in
// the logs instead of the honest absence of one.
const NoAuthSession = "auth-none"

// BearerFor maps a stored session to the bearer a dial should present: the
// session itself, or "" for the NoAuthSession marker.
func BearerFor(stored string) string {
	if stored == NoAuthSession {
		return ""
	}
	return stored
}

// LoginOptions is what a redemption needs beyond the endpoint and the
// credential.
type LoginOptions struct {
	// StoredPin and OnCertDecision are the same hooks Dial takes: the login
	// is the FIRST contact with a freshly paired server, so this is where a
	// pairing pin is checked against the certificate actually served, and
	// where a hand-typed endpoint gets its trust-on-first-use pin. Native
	// only; a browser does its own TLS.
	StoredPin      string
	OnCertDecision func(CertDecision)
	// Timeout bounds the whole round trip. 15 s when zero: a LAN answers in
	// milliseconds and a relay in under a second, so anything longer is a
	// server that is not there, and the pair screen should say so rather
	// than spin.
	Timeout time.Duration
	// DeviceName is what this device calls itself in the desk's
	// `catctl device-grants` listing. Sending it is what asks for a device
	// grant, so it is sent even when empty; native only (see asksForGrant).
	DeviceName string
}

// Login redeems credential at endpoint and returns the session value.
//
// On WASM the returned session is empty and the credential lives in the
// browser's cookie jar; the app records that it is paired and dials without
// a token. On native the returned value is the bearer token.
func Login(ctx context.Context, endpoint Endpoint, credential string, opts LoginOptions) (string, error) {
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = 15 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	form := url.Values{wire.LoginFieldPassword: {credential}}
	if asksForGrant {
		form.Set(wire.LoginFieldDevice, opts.DeviceName)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimSuffix(endpoint.HTTPURL(), "/")+wire.PathLogin, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := loginClient(endpoint, opts, req)

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))

	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return "", ErrUnauthorized
	case resp.StatusCode == http.StatusNotFound && !endpoint.TLS:
		// No /login route: an --auth none catway. See "A desk without auth".
		return NoAuthSession, nil
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		return "", fmt.Errorf("catsclient: login answered %s", resp.Status)
	}
	return sessionFromLogin(resp, body)
}

// jsonSession reads the native reply (wire.LoginReply) and returns the bearer
// it carries: the device grant when catway issued one, else the session.
func jsonSession(body []byte) (string, error) {
	var reply wire.LoginReply
	if err := json.Unmarshal(body, &reply); err != nil {
		return "", fmt.Errorf("catsclient: login reply is not JSON: %w", err)
	}
	if reply.Bearer() == "" {
		return "", errors.New("catsclient: login reply carried no credential")
	}
	return reply.Bearer(), nil
}

// Unpair asks the desk to revoke the device grant bearer is (POST
// wire.PathDeviceUnpair), so that forgetting a desk here also removes this
// phone from the desk's `catctl device-grants`. It returns nil when the grant
// is gone, and an error for anything else: an unreachable desk, a session or
// a desk without device grants (nothing to revoke), a grant already revoked.
//
// The caller treats every error the same way, as "nothing more to do here":
// the app forgets the desk regardless, because a phone must be able to drop a
// desk it can no longer reach, and the operator can still revoke a stray grant
// at the desk. opts supplies the pin and the timeout, as for Login.
func Unpair(ctx context.Context, endpoint Endpoint, bearer string, opts LoginOptions) error {
	if bearer == "" {
		return errors.New("catsclient: no credential to unpair")
	}
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = 15 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimSuffix(endpoint.HTTPURL(), "/")+wire.PathDeviceUnpair, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+bearer)
	resp, err := loginClient(endpoint, opts, req).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("catsclient: unpair answered %s", resp.Status)
	}
	return nil
}
