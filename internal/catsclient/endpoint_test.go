package catsclient

import (
	"strings"
	"testing"
)

// Ported from the Dart suite's endpoint_test.dart (deleted in phase 6). The sha256 vectors are
// gone with the hand-rolled hash: crypto/sha256 is the standard library's.

func TestFingerprintsCompareAcrossFormatting(t *testing.T) {
	if !FingerprintsMatch("AB:CD:EF", "abcdef") {
		t.Error("colons and case should not matter")
	}
	if !FingerprintsMatch("ab cd ef", "ABCDEF") {
		t.Error("spaces and case should not matter")
	}
	if FingerprintsMatch("abcdef", "abcdee") {
		t.Error("different digits must not match")
	}
}

func TestFingerprintSHA256IsTheStandardDigest(t *testing.T) {
	// FIPS 180-4's "abc" vector, so a wrong hash choice is caught here rather
	// than at the first mismatch against catway's printed fingerprint.
	got := FingerprintSHA256([]byte("abc"))
	if got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Errorf("sha256(abc) = %s", got)
	}
}

func TestParsePairURIParsesWhatCatctlPairMints(t *testing.T) {
	// Byte-for-byte the shape catctl's pairURI builds: single-letter keys, no
	// expiry. Verified against a live `catctl pair --json` run.
	grant, ok := ParsePairURI("cats://pair?f=aa11bb22&t=abc123&u=https%3A%2F%2F192.168.2.52%3A8443")
	if !ok {
		t.Fatal("expected a grant")
	}
	if grant.Token != "abc123" {
		t.Errorf("token = %q", grant.Token)
	}
	e := grant.Endpoint
	if e.Host != "192.168.2.52" || e.Port != 8443 || !e.TLS || e.PinnedSHA256 != "aa11bb22" {
		t.Errorf("endpoint = %+v", e)
	}
	if e.ID != "192.168.2.52:8443" {
		t.Errorf("id = %q", e.ID)
	}
}

func TestParsePairURIPlainHTTPHasNoPin(t *testing.T) {
	// Because there is nothing to pin.
	grant, ok := ParsePairURI("cats://pair?t=tok&u=http%3A%2F%2F10.0.0.5%3A8421")
	if !ok {
		t.Fatal("expected a grant")
	}
	if grant.Endpoint.TLS {
		t.Error("http is not tls")
	}
	if grant.Endpoint.PinnedSHA256 != "" {
		t.Errorf("pin = %q, want none", grant.Endpoint.PinnedSHA256)
	}
	if got := grant.Endpoint.WSURL(); got != "ws://10.0.0.5:8421/ws" {
		t.Errorf("ws url = %s", got)
	}
}

func TestParsePairURIRejectsEverythingElse(t *testing.T) {
	// Because a camera sees everything.
	for _, raw := range []string{
		"https://example.com",
		"cats://pair",
		"cats://pair?url=nonsense&token=t",
		"cats://pair?t=t&u=not%20a%20url",
		"cats://pair?t=t&u=https%3A%2F%2Fhost%3A99999",
		// A TLS link always comes from catctl pair, which always mints a grant.
		"cats://pair?u=https%3A%2F%2Fhost%3A9000",
		"cats://pair?u=wss%3A%2F%2Fhost%3A9000&t=",
		"WIFI:S:home;T:WPA;P:hunter2;;",
		"",
		"\x00\xff",
	} {
		if _, ok := ParsePairURI(raw); ok {
			t.Errorf("%q parsed; it should not", raw)
		}
	}
}

func TestParsePairURIIgnoresTheCaseOfTheSchemeAndHost(t *testing.T) {
	// RFC 3986 makes both case-insensitive. This is not academic: a link
	// entered by hand on iOS comes back with its first letter capitalized by
	// the keyboard, and rejecting it reads as "that is not a cats pairing
	// link" — sending the user to mint a fresh code for a link that was fine.
	//
	// url.Parse already lowercases the scheme, so the host is the half that
	// actually needed the fold; the scheme cases are here to pin that.
	for _, raw := range []string{
		"cats://pair?u=https%3A%2F%2Fhost%3A9000&t=t",
		"Cats://pair?u=https%3A%2F%2Fhost%3A9000&t=t",
		"CATS://PAIR?u=https%3A%2F%2Fhost%3A9000&t=t",
		"cats://Pair?u=https%3A%2F%2Fhost%3A9000&t=t",
	} {
		if _, ok := ParsePairURI(raw); !ok {
			t.Errorf("%q did not parse; scheme and host case must not matter", raw)
		}
	}
}

func TestParsePairURIBuildsAWSURLFromThePairedAddress(t *testing.T) {
	grant, ok := ParsePairURI("cats://pair?u=https%3A%2F%2Fhost%3A9000&t=t")
	if !ok {
		t.Fatal("expected a grant")
	}
	if got := grant.Endpoint.WSURL(); got != "wss://host:9000/ws" {
		t.Errorf("ws url = %s", got)
	}
	if got := grant.Endpoint.HTTPURL(); got != "https://host:9000/" {
		t.Errorf("http url = %s", got)
	}
}

func TestParsePairURIDefaultsThePortFromTheScheme(t *testing.T) {
	grant, _ := ParsePairURI("cats://pair?u=https%3A%2F%2Frelay.example&t=t")
	if grant.Endpoint.Port != 443 {
		t.Errorf("https port = %d, want 443", grant.Endpoint.Port)
	}
	grant, _ = ParsePairURI("cats://pair?u=http%3A%2F%2Fbox&t=t")
	if grant.Endpoint.Port != 80 {
		t.Errorf("http port = %d, want 80", grant.Endpoint.Port)
	}
}

func TestEndpointIPv6IsBracketedInURLs(t *testing.T) {
	e := Endpoint{ID: "v6", Host: "fe80::1", Port: 8443, TLS: true}
	if got := e.WSURL(); got != "wss://[fe80::1]:8443/ws" {
		t.Errorf("ws url = %s", got)
	}
}

func TestDecideCert(t *testing.T) {
	der := []byte("a certificate, pretend")
	fingerprint := FingerprintSHA256(der)

	t.Run("a matching pin is accepted", func(t *testing.T) {
		d := DecideCert(der, fingerprint, "")
		if d.Verdict != VerdictPinned || !d.Accepted() {
			t.Errorf("decision = %+v", d)
		}
	})
	t.Run("the pin from pairing counts before anything is stored", func(t *testing.T) {
		d := DecideCert(der, "", fingerprint)
		if d.Verdict != VerdictPinned {
			t.Errorf("verdict = %v", d.Verdict)
		}
	})
	t.Run("a CHANGED pin is refused, and says so distinctly", func(t *testing.T) {
		// The two rejections need different words. "We have not met" asks
		// the user to pair; "this is not the certificate we pinned" is the
		// one that deserves alarm, and conflating them trains people to tap
		// through both.
		d := DecideCert(der, strings.Repeat("ff", 32), "")
		if d.Verdict != VerdictMismatch || d.Accepted() {
			t.Errorf("decision = %+v", d)
		}
		if d.Fingerprint != fingerprint {
			t.Error("the decision should carry what it saw, so the UI can show it")
		}
	})
	t.Run("an unpinned endpoint is trust-on-first-use", func(t *testing.T) {
		d := DecideCert(der, "", "")
		if d.Verdict != VerdictFirstUse || !d.Accepted() {
			t.Errorf("decision = %+v", d)
		}
	})
}

func TestMemoryTrustStoreKeepsTokensAndPinsApart(t *testing.T) {
	store := NewMemoryTrustStore()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(store.WriteToken("e1", "sess"))
	must(store.WritePin("e1", "aa"))
	if tok, ok, _ := store.ReadToken("e1"); !ok || tok != "sess" {
		t.Errorf("token = %q %v", tok, ok)
	}
	if pin, ok, _ := store.ReadPin("e1"); !ok || pin != "aa" {
		t.Errorf("pin = %q %v", pin, ok)
	}
	must(store.ClearToken("e1"))
	if _, ok, _ := store.ReadToken("e1"); ok {
		t.Error("token should be gone")
	}
	if pin, ok, _ := store.ReadPin("e1"); !ok || pin != "aa" {
		t.Error("signing out must not forget which server this is")
	}
	if _, ok, _ := store.ReadToken("never"); ok {
		t.Error("an unknown endpoint has no token")
	}
}

func TestParsePairURIAllowsAPlainHTTPLinkWithoutAGrant(t *testing.T) {
	// The hand-written link to a desk without auth (Cats.app's own catway),
	// for which catctl pair has nothing to mint.
	grant, ok := ParsePairURI("cats://pair?u=http%3A%2F%2Flocalhost%3A8422")
	if !ok {
		t.Fatal("a grantless plain-HTTP link was rejected")
	}
	if grant.Token != "" {
		t.Errorf("token = %q, want none", grant.Token)
	}
	if grant.Endpoint.TLS || grant.Endpoint.Host != "localhost" || grant.Endpoint.Port != 8422 {
		t.Errorf("endpoint = %+v", grant.Endpoint)
	}
}

// ParseAddress reads what a person types into "Edit address". The port is
// optional because the usual edit is the IP alone.
func TestParseAddress(t *testing.T) {
	for _, tc := range []struct {
		in   string
		host string
		port int
		ok   bool
	}{
		{"192.168.2.24", "192.168.2.24", 8443, true},
		{" 192.168.2.24:9000\n", "192.168.2.24", 9000, true},
		{"desk.tailnet.ts.net", "desk.tailnet.ts.net", 8443, true},
		{"desk.tailnet.ts.net:443", "desk.tailnet.ts.net", 443, true},
		{"fe80::1", "fe80::1", 8443, true},
		{"[fe80::1]", "fe80::1", 8443, true},
		{"[fe80::1]:9000", "fe80::1", 9000, true},
		{"", "", 0, false},
		{":8443", "", 0, false},
		{"desk:", "", 0, false},
		{"desk:0", "", 0, false},
		{"desk:65536", "", 0, false},
		{"desk:http", "", 0, false},
		{"my desk", "", 0, false},
		{"[desk", "", 0, false},
		{"https://192.168.2.24:8443", "", 0, false},
		{"cats://pair?u=x&t=y", "", 0, false},
		{"me@desk", "", 0, false},
	} {
		host, port, ok := ParseAddress(tc.in, 8443)
		if ok != tc.ok || (ok && (host != tc.host || port != tc.port)) {
			t.Errorf("ParseAddress(%q) = %q, %d, %v; want %q, %d, %v", tc.in, host, port, ok, tc.host, tc.port, tc.ok)
		}
	}
}

// A moved endpoint is filed exactly as a fresh pairing at that address would
// be, which is what makes pairing there again replace it rather than add to it.
func TestWithAddressMatchesAPairingThere(t *testing.T) {
	paired, ok := ParsePairURI("cats://pair?u=https%3A%2F%2F192.168.2.24%3A8443&t=grant&f=aa")
	if !ok {
		t.Fatal("the pairing link did not parse")
	}
	old := Endpoint{ID: "192.168.1.14:8443", Host: "192.168.1.14", Port: 8443, TLS: true, PinnedSHA256: "aa"}
	if moved := old.WithAddress("192.168.2.24", 8443); moved != paired.Endpoint {
		t.Errorf("moved = %+v, paired = %+v", moved, paired.Endpoint)
	}
}
