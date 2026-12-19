package catsapp

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/rohanthewiz/cats-mobile/internal/catsclient"
)

// Pairing with a desk that has no auth (Cats.app's own catway, --auth none
// on loopback), end to end through the pair screen: the link has no grant,
// the desk has no /login, and the phone ends up paired and dialling with no
// bearer. The login is a real HTTP round trip to a stand-in desk; only the
// WebSocket side is the fake desk every other journey uses.
func TestPairingWithADeskWithoutAuth(t *testing.T) {
	// An --auth none catway registers no /login, so the redemption is a 404.
	server := httptest.NewServer(http.HandlerFunc(http.NotFound))
	t.Cleanup(server.Close)

	h := newHarness(t, false)
	h.settle()

	link := "cats://pair?u=" + url.QueryEscape(server.URL)
	h.typeInto("cats://pair?u=…", link) // the link field, by its placeholder
	h.settle()
	h.tap("Pair")

	// The dial is the proof that pairing succeeded: the shell only connects
	// once the endpoint and its token are stored.
	h.desk.socket(t, 0)

	h.desk.mu.Lock()
	opts := h.desk.opts[0]
	h.desk.mu.Unlock()
	if opts.Token != "" {
		t.Errorf("a desk without auth was dialled with bearer %q, want none", opts.Token)
	}

	endpoint, ok := Get().Store.Active()
	if !ok {
		t.Fatal("no active endpoint after pairing")
	}
	if endpoint.TLS {
		t.Errorf("a plain-HTTP desk was stored as TLS: %+v", endpoint)
	}
	// Stored as the marker, so the next launch reads "paired" and dials the
	// same way, rather than as "" (which the store would report as unpaired).
	deadline := time.Now().Add(2 * time.Second)
	for {
		token, ok, err := Get().Store.ReadToken(endpoint.ID)
		if err != nil {
			t.Fatal(err)
		}
		if ok && token == catsclient.NoAuthSession {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("stored token = %q (ok %v), want the NoAuthSession marker", token, ok)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// The name a phone pairs under says which platform it is, so the desk's
// `catctl device-grants` row is recognisable without a label.
func TestPlatformName(t *testing.T) {
	for goos, want := range map[string]string{"android": "Android", "ios": "iOS", "darwin": "macOS", "plan9": "plan9"} {
		if got := platformName(goos); got != want {
			t.Errorf("platformName(%q) = %q, want %q", goos, got, want)
		}
	}
	if name := deviceName(); !strings.HasPrefix(name, "cats app on ") {
		t.Errorf("deviceName() = %q", name)
	}
}

// The label every handshake carries names the phone in the desk's connections
// list, in the desk page's own "what · where" shape. The web build says "web",
// not platformName's sentence form "the web".
func TestClientLabel(t *testing.T) {
	for goos, want := range map[string]string{
		"android": "cats-mobile · Android",
		"ios":     "cats-mobile · iOS",
		"js":      "cats-mobile · web",
		"darwin":  "cats-mobile · macOS",
	} {
		if got := clientLabel(goos); got != want {
			t.Errorf("clientLabel(%q) = %q, want %q", goos, got, want)
		}
	}
}
