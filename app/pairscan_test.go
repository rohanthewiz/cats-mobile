package catsapp

import (
	"html"
	"strings"
	"testing"

	"github.com/rohanthewiz/grmob/core"
)

// The scanner journeys drive the pair screen exactly as a host would: tap the
// button, then fire the CameraView's own callbacks with the payloads the
// hosts send ("format\ntext" for a code, a reason for an error). No camera is
// involved; what the hosts do with real frames is grmob's to test.

// findType returns the first node of the given type, depth first.
func findType(node *core.Node, typ string) *core.Node {
	if node == nil {
		return nil
	}
	if node.Type == typ {
		return node
	}
	for _, child := range node.Children {
		if found := findType(child, typ); found != nil {
			return found
		}
	}
	return nil
}

// text is the screen's HTML with entities decoded, so an assertion can quote
// what a person reads ("phone's", "&" in a link) without guessing which
// characters the exporter escapes.
func (h *harness) text() string { return html.UnescapeString(h.html()) }

// viewfinder returns the pair screen's CameraView, failing if it is not up.
func (h *harness) viewfinder() *core.Node {
	h.t.Helper()
	cam := findType(h.node(), "CameraView")
	if cam == nil {
		h.t.Fatalf("no viewfinder on screen:\n%s", h.html())
	}
	return cam
}

// fireCamera sends a CameraView callback prop the payload a host would.
func (h *harness) fireCamera(prop, payload string) {
	h.t.Helper()
	id, _ := h.viewfinder().Props[prop].(string)
	if id == "" {
		h.t.Fatalf("the viewfinder has no %s callback", prop)
	}
	h.manager.DispatchTextCallback(id, payload)
	h.settle()
}

func TestScanningAPairingQRFillsTheLinkAndStopsTheCamera(t *testing.T) {
	h := newHarness(t, false)
	h.settle()
	if findType(h.node(), "CameraView") != nil {
		t.Fatal("the pair screen opened with the camera running")
	}

	h.tap("Scan QR code")
	h.settle()
	// QR alone: a product barcode in view must not be read at all.
	if got := h.viewfinder().Props["barcodes"]; got != "qr" {
		t.Errorf("the viewfinder scans %v, want only QR codes", got)
	}

	// A QR that is not a pairing link: say so, keep looking.
	h.fireCamera("onBarcode", "qr\nhttps://example.com/menu")
	if !strings.Contains(h.text(), "not a cats pairing link") {
		t.Errorf("a stray QR code was taken silently:\n%s", h.html())
	}
	h.viewfinder()

	// The real one: it fills the field, names the desk, and the camera goes.
	link := "cats://pair?u=https%3A%2F%2F192.168.2.26%3A8443&t=tok123&f=" + strings.Repeat("ab", 32)
	h.fireCamera("onBarcode", "qr\n"+link)
	screen := h.text()
	if findType(h.node(), "CameraView") != nil {
		t.Error("the camera kept running after a pairing link was scanned")
	}
	if !strings.Contains(screen, "Pairs with https://192.168.2.26:8443") {
		t.Errorf("the scanned link's desk is not named:\n%s", screen)
	}
	if strings.Contains(screen, "not a cats pairing link") {
		t.Error("the stray QR's note outlived the good scan")
	}
	// Filled, not redeemed: nothing dialled the desk.
	h.desk.mu.Lock()
	dialled := len(h.desk.opts)
	h.desk.mu.Unlock()
	if dialled != 0 {
		t.Errorf("a scan dialled the desk %d time(s); Pair is the person's tap", dialled)
	}
	if !strings.Contains(screen, `value="`+link+`"`) {
		t.Errorf("the link field does not hold the scanned link:\n%s", screen)
	}
}

func TestACameraErrorEndsTheScanWithAWayForward(t *testing.T) {
	for reason, want := range map[string]string{
		"denied":      "Allow it in the phone's settings",
		"unavailable": "No camera is available",
		"unsupported": "cannot scan QR codes",
		"busy":        "could not start (busy)",
	} {
		t.Run(reason, func(t *testing.T) {
			h := newHarness(t, false)
			h.settle()
			h.tap("Scan QR code")
			h.settle()
			h.fireCamera("onCameraError", reason)
			if findType(h.node(), "CameraView") != nil {
				t.Error("the viewfinder stayed up after the camera failed")
			}
			if screen := h.text(); !strings.Contains(screen, want) || !strings.Contains(screen, "Paste") {
				t.Errorf("after %q the screen does not say %q:\n%s", reason, want, screen)
			}
		})
	}
}

func TestTheScanButtonTogglesTheCamera(t *testing.T) {
	h := newHarness(t, false)
	h.settle()
	h.tap("Scan QR code")
	h.settle()
	h.viewfinder()
	h.tap("Stop scanning")
	h.settle()
	if findType(h.node(), "CameraView") != nil {
		t.Error("Stop scanning left the camera running")
	}
}
