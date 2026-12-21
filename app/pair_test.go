package catsapp

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/rohanthewiz/cats-mobile/internal/catsclient"
	"github.com/rohanthewiz/grmob/core"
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

// The pairing link and Host fields ask the keyboard to leave what is typed
// alone (N-012): the URL keyboard, no automatic shift, no autocorrect. The
// fields are found by their placeholders, as TestPairingWithADeskWithoutAuth
// types into the link field. The props are checked rather than the HTML so a
// rename of htmlout's attributes can't break the test while the app's intent
// stands.
func TestPairingFieldsAreTypedLiterally(t *testing.T) {
	h := newHarness(t, false)
	h.settle()
	root := h.node()

	want := map[string]string{"keyboard": "url", "autocapitalize": "none", "autocorrect": "off"}
	for _, placeholder := range []string{"cats://pair?u=…", "192.168.1.20 or desk.tailnet.ts.net"} {
		field := findInputByPlaceholder(root, placeholder)
		if field == nil {
			t.Fatalf("no input with placeholder %q on the pair screen", placeholder)
		}
		for key, value := range want {
			if field.Props[key] != value {
				t.Errorf("%q field: %s = %v, want %q", placeholder, key, field.Props[key], value)
			}
		}
	}
}

// findInputByPlaceholder returns the first node, depth first, whose
// placeholder prop is placeholder.
func findInputByPlaceholder(node *core.Node, placeholder string) *core.Node {
	if node == nil {
		return nil
	}
	if p, _ := node.Props["placeholder"].(string); p == placeholder {
		return node
	}
	for _, child := range node.Children {
		if found := findInputByPlaceholder(child, placeholder); found != nil {
			return found
		}
	}
	return nil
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
