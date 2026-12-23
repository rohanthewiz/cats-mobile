package catsclient

import (
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
)

// How a client reaches one catway, and how it decides to trust it.
//
// A phone learns its first endpoint from a `catctl pair` QR: a cats://pair URI
// carrying the URL, a single-use grant, and the served certificate's SHA-256
// over the DER. That last field is the whole reason this file has a trust model
// at all: the device pins out of band, at the moment it first learns the
// address, instead of trusting whatever certificate a later connection happens
// to present.

// EndpointKind is where an endpoint sits, which decides how its certificate is
// validated and in what order it is raced.
type EndpointKind int

const (
	// KindDirect is a LAN address or a Tailscale name: catway's own self-signed
	// certificate, trusted by pin.
	KindDirect EndpointKind = iota
	// KindRelay is reached through the relay. Still catway's own certificate
	// (the relay is an SNI byte pipe that terminates nothing and holds no key),
	// so also pinned. A separate kind because it is raced second and its
	// latency budget is different.
	KindRelay
)

func (k EndpointKind) String() string {
	if k == KindRelay {
		return "relay"
	}
	return "direct"
}

// Endpoint is one reachable address for one catway.
type Endpoint struct {
	// ID is the stable key for the token and pin stores. Not a display name.
	ID   string
	Host string
	Port int
	TLS  bool
	Kind EndpointKind
	// PinnedSHA256 is the certificate's SHA-256 over its DER, lowercase hex, or
	// "" when nothing is pinned (plain HTTP, or an address typed in by hand).
	//
	// DER, not the SPKI. catway mints a fresh ECDSA key on every certificate
	// regeneration (internal/gwtls), so SPKI pinning would survive nothing DER
	// pinning does not, and the DER hash is the value openssl and every
	// browser's certificate viewer show, which makes it checkable by hand.
	PinnedSHA256 string
}

// PairGrant is what a scanned pairing QR yields: where to connect, with what
// certificate, and the single-use grant to redeem for a session.
type PairGrant struct {
	Endpoint Endpoint
	// Token is worth minutes and exactly one use. Redeem it at POST /login with
	// password=<token>; what comes back is an ordinary session, which is the
	// credential the device actually keeps.
	//
	// There is no expiry field, because the URI carries none. A grant that ran
	// out answers with a 401, which is a path the app has to handle regardless;
	// a second source of truth for the same fact would only be a way to
	// disagree with the server about whether the code still works.
	//
	// Empty only for a hand-written plain-HTTP link to a desk without auth;
	// see ParsePairURI.
	Token string
}

// LinkScheme is the URL scheme this build's shells claim with the OS. The
// app's links arrive under it, both the pairing link and the pane link
// (app/panelink.go).
//
// scripts/lib.sh stamps the scheme into the Android manifest and the iOS
// project, and it can be overridden there (CATS_URL_SCHEME). A build made
// that way receives catsdev://… from the OS, not cats://…. So the Go side
// cannot hard-code the default. The build scripts hand the stamped value to
// the linker:
//
//	-ldflags "-X github.com/rohanthewiz/cats-mobile/internal/catsclient.LinkScheme=<scheme>"
//
// It is exported so app tests can stand in for such a build. Nothing else
// writes it. A go/test build with no flag keeps the default, which matches the
// default stamp. TestLibShLinksLinkScheme fails if lib.sh's -X target and
// this variable's path stop agreeing, because the linker silently ignores a
// -X that names nothing.
var LinkScheme = "cats"

// IsLinkScheme reports whether scheme (compared case-insensitively, as RFC
// 3986 says schemes are) is one this app's links use: "cats", or this build's
// LinkScheme.
//
// "cats" is accepted whatever the build. It is what the desk writes: `catctl
// pair` prints cats://pair?…, and catway's documented push.click_url is
// cats://pane/. Pasted or scanned, that text reaches the parser without the
// OS ever routing it, so a build with its own scheme still has to read it.
// On a phone with both a cats and a catsdev build installed, the OS sends
// cats:// links to the other app, and accepting the name here changes nothing.
func IsLinkScheme(scheme string) bool {
	return strings.EqualFold(scheme, "cats") || strings.EqualFold(scheme, LinkScheme)
}

// ParsePairURI parses the cats://pair?u=…&t=…&f=… deep link that `catctl pair`
// renders into a QR code. The scheme may also be this build's own LinkScheme;
// see IsLinkScheme.
//
// The keys are single letters because the URI has to fit a scannable symbol: a
// typical LAN pairing URI is 141 bytes, which is a version-8 QR, and cats has a
// test (TestPairURIFitsAQRCode) asserting it stays there.
//
// The grant's expiry is deliberately NOT in the URI for the same reason. It is
// five minutes and single use; the honest signal that it has run out is the
// 401 from redeeming it, which the app has to handle anyway.
//
// Reports false rather than panicking or erroring on anything malformed. This
// arrives from a camera pointed at an arbitrary QR code in the world, so "not
// one of ours" is the common case, not an error.
func ParsePairURI(raw string) (PairGrant, bool) {
	u, err := url.Parse(raw)
	// Both halves are compared case-insensitively, because RFC 3986 says the
	// scheme and host are. url.Parse already lowercases the scheme, so "cats"
	// survives a keyboard that capitalizes the first letter; it does NOT
	// lowercase the host, so "cats://Pair?…" would otherwise be rejected —
	// and rejected as "That is not a cats pairing link", which sends the user
	// to fetch a fresh code for a link that was fine.
	//
	// That is not hypothetical: a link entered by hand on iOS came back
	// mangled by the keyboard's autocapitalization, and this comparison is
	// the half of it this module can make robust.
	if err != nil || !IsLinkScheme(u.Scheme) || !strings.EqualFold(u.Host, "pair") {
		return PairGrant{}, false
	}
	q := u.Query()
	target, token := q.Get("u"), q.Get("t")
	if target == "" {
		return PairGrant{}, false
	}
	t, err := url.Parse(target)
	if err != nil || t.Host == "" {
		return PairGrant{}, false
	}
	tls := t.Scheme == "https" || t.Scheme == "wss"
	// The grant may be left off a plain-HTTP link, and only there. catctl
	// pair always mints one, but a desk running --auth none has no grants
	// to mint (catctl pair refuses there), so a link to one is written by
	// hand: cats://pair?u=http://localhost:8422. Login then gets an empty
	// credential, and an auth-none desk answers with no /login (see
	// NoAuthSession) while a desk with auth answers 401, which the pair
	// screen words as "run catctl pair". A TLS link without a grant is still
	// rejected: every TLS link worth following came from catctl pair, so a
	// missing grant there means a damaged or foreign link.
	if token == "" && tls {
		return PairGrant{}, false
	}
	host, port, ok := splitHostPort(t, tls)
	if !ok {
		return PairGrant{}, false
	}
	return PairGrant{
		Endpoint: Endpoint{
			ID:   net.JoinHostPort(host, strconv.Itoa(port)),
			Host: host,
			Port: port,
			TLS:  tls,
			// Empty when catway is serving plain HTTP, in which case there is
			// nothing to pin and nothing pinning would protect.
			PinnedSHA256: q.Get("f"),
		},
		Token: token,
	}, true
}

// splitHostPort takes the host and port off a parsed URL, defaulting the port
// from the scheme the way a browser would.
func splitHostPort(t *url.URL, tls bool) (host string, port int, ok bool) {
	host = t.Hostname()
	if host == "" {
		return "", 0, false
	}
	if p := t.Port(); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n <= 0 || n > 65535 {
			return "", 0, false
		}
		return host, n, true
	}
	if tls {
		return host, 443, true
	}
	return host, 80, true
}

// hostPort is the authority the URLs below carry. IPv6 literals need brackets;
// net.JoinHostPort adds them only when needed.
func (e Endpoint) hostPort() string {
	return net.JoinHostPort(e.Host, strconv.Itoa(e.Port))
}

// WSURL is the WebSocket address: wss://host:port/ws, or ws:// without TLS.
func (e Endpoint) WSURL() string {
	scheme := "ws"
	if e.TLS {
		scheme = "wss"
	}
	return (&url.URL{Scheme: scheme, Host: e.hostPort(), Path: "/ws"}).String()
}

// HTTPURL is the base address for the HTTP side (POST /login, and the rest).
func (e Endpoint) HTTPURL() string {
	scheme := "http"
	if e.TLS {
		scheme = "https"
	}
	return (&url.URL{Scheme: scheme, Host: e.hostPort(), Path: "/"}).String()
}

// WithPin returns the endpoint with its pinned fingerprint replaced.
func (e Endpoint) WithPin(fingerprint string) Endpoint {
	e.PinnedSHA256 = fingerprint
	return e
}

// WithAddress returns the endpoint moved to another address: the same desk,
// with the same certificate pin, reached somewhere else.
//
// The ID moves with it, because every endpoint's ID is its address
// (ParsePairURI). Keeping the old one would leave a desk filed under an
// address it no longer has. Pairing with it again would then list it twice,
// and pairing with whatever machine has since taken the old address would
// overwrite it. The caller moves what is stored under the old ID; see
// store.MoveEndpoint.
//
// TLS does not change: a desk that moved on the LAN still serves what it
// served, and dropping to plain HTTP would send the credential in the clear
// on the strength of a typed address.
func (e Endpoint) WithAddress(host string, port int) Endpoint {
	e.Host, e.Port = host, port
	e.ID = net.JoinHostPort(host, strconv.Itoa(port))
	return e
}

// ParseAddress reads an address a person typed: "host", "host:port", an IPv6
// literal with or without brackets. defaultPort is used when none is given,
// so that correcting only the IP keeps the port.
//
// A URL is refused rather than unpacked. Its scheme would be a second opinion
// on TLS, which the endpoint already settled when it was paired, and a pasted
// pairing link belongs on the pair screen.
func ParseAddress(raw string, defaultPort int) (host string, port int, ok bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "/?#@% \t\n") {
		return "", 0, false
	}
	// A bare IPv6 literal is all colons, so it has to be recognised before the
	// split below reads its last group as a port.
	bare := strings.TrimSuffix(strings.TrimPrefix(raw, "["), "]")
	if ip := net.ParseIP(bare); ip != nil {
		return bare, defaultPort, true
	}
	if !strings.Contains(raw, ":") {
		return raw, defaultPort, !strings.ContainsAny(raw, "[]")
	}
	host, portText, err := net.SplitHostPort(raw)
	if err != nil || host == "" {
		return "", 0, false
	}
	port, err = strconv.Atoi(portText)
	if err != nil || port <= 0 || port > 65535 {
		return "", 0, false
	}
	return host, port, true
}

// Label is the endpoint as a person would name it: host:port. It is the form
// the UI shows wherever it names a desk (the More screen, the connecting
// strip). String below is the debugging form, with the ID and kind, and is
// what a log line wants; the two are separate so a change to either does
// not leak into the other.
func (e Endpoint) Label() string {
	return e.hostPort()
}

func (e Endpoint) String() string {
	s := "Endpoint(" + e.ID + ", " + e.Kind.String()
	if e.TLS {
		s += ", tls"
	}
	return s + ")"
}

// TrustStore remembers per-endpoint secrets. The app backs it with bytdb in
// mobile.DataDir(); tests use MemoryTrustStore.
//
// The session token IS the security model: there is no second factor and no
// refresh flow, so it never goes anywhere a preferences file would.
//
// A missing value is reported as ok == false, not as an error. An error is for
// the store itself failing (disk, corruption), which the app treats differently
// from "we have never met this server".
type TrustStore interface {
	ReadToken(endpointID string) (token string, ok bool, err error)
	WriteToken(endpointID, token string) error
	ClearToken(endpointID string) error

	// ReadPin is the pinned certificate fingerprint, or ok == false when this
	// endpoint has never been seen.
	ReadPin(endpointID string) (sha256Hex string, ok bool, err error)
	WritePin(endpointID, sha256Hex string) error
}

// MemoryTrustStore is a TrustStore for tests and for a demo build with no
// server. Safe for concurrent use; the real store is, so this one should not
// let a test pass that the real one would fail.
type MemoryTrustStore struct {
	mu     sync.Mutex
	tokens map[string]string
	pins   map[string]string
}

func NewMemoryTrustStore() *MemoryTrustStore {
	return &MemoryTrustStore{tokens: map[string]string{}, pins: map[string]string{}}
}

func (s *MemoryTrustStore) ReadToken(id string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tokens[id]
	return t, ok, nil
}

func (s *MemoryTrustStore) WriteToken(id, token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokens[id] = token
	return nil
}

func (s *MemoryTrustStore) ClearToken(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.tokens, id)
	return nil
}

func (s *MemoryTrustStore) ReadPin(id string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.pins[id]
	return p, ok, nil
}

func (s *MemoryTrustStore) WritePin(id, sha256Hex string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pins[id] = sha256Hex
	return nil
}
