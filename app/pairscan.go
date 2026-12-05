package catsapp

import (
	"strings"

	"github.com/rohanthewiz/cats-mobile/internal/catsclient"
	"github.com/rohanthewiz/grmob/core"
)

// Scanning the pairing QR code from inside the pair screen.
//
// `catctl pair` prints a QR code that holds the cats://pair link. Before this
// file the phone had two ways to take it in: the system camera app (which
// reads the QR and hands the link over as a deep link, deeplink.go), or
// copying the link and pressing Paste. The first leaves the app and depends on
// the camera app recognising QR codes and offering to open a custom scheme;
// the second needs the link on the phone's clipboard, which it usually is not.
// A viewfinder on the pair screen itself is the direct path: tap Scan, point
// at the desk, and the link lands in the field.
//
//	Scan QR code ─▶ Scanning = true ─▶ core.CameraView + core.OnBarcode(QR)
//	                                        │ the host's detector (ML Kit,
//	                                        │ AVFoundation, BarcodeDetector)
//	                                        ▼
//	                                  scannedCode(text)
//	                       ┌────────────────┴────────────────┐
//	                 a pairing link                     anything else
//	          URI = link, Scanning = false        ScanNote says so; the
//	          (the camera is released)            camera keeps looking
//
// # Why the scan fills the field instead of pairing
//
// The same reason a deep link does (deeplink.go): redeeming the grant spends
// it, pins a certificate and connects the phone to whatever server the link
// names. A QR code is just as able to name a desk the person did not mean —
// one on someone else's screen, a sticker over the real one — so the scan
// ends where a paste ends: the link in the field, the address it pairs with
// spelled out under it (pairTarget), and a Pair button the person presses.
//
// # Why detection is grmob's and not a Go decoder here
//
// grmob's CameraView once offered only stills (Capture), and the plan was to
// decode those in Go with gozxing. A still per attempt is slow, and on iOS
// every one plays the shutter sound, so grmob grew core.OnBarcode instead: the
// platform's own detector reads every preview frame and Go hears only the
// codes. This screen asks for QR codes alone, so a product barcode in view
// cannot be mistaken for anything.
//
// # No hook of its own
//
// The scanner's state lives in pairForm (Scanning, ScanNote), in the pair
// screen's one slot, so turning it on and off is the same copy-on-write
// update as every other field. CameraView claims no hook slot and the view is
// rendered without a CameraRef (nothing here takes a picture), so showing it
// conditionally is safe.

// scannerView is the viewfinder shown while the form is scanning: the live
// preview with a square guide over it, and a line saying what to point at.
func scannerView(ctx *core.Context, update func(func(*pairForm))) core.View {
	theme := ctx.Theme()
	return core.Column(
		core.Gap(8),
		core.Padding(0),
		core.CameraView(
			core.OnBarcode(func(code core.Barcode) {
				update(func(f *pairForm) { scannedCode(f, code.Text) })
			}, core.BarcodeQR),
			core.OnError(func(reason string) {
				update(func(f *pairForm) {
					f.Scanning = false
					f.ScanNote = cameraProblem(reason)
				})
			}),
			core.CameraStyle(
				core.Width("100%"),
				core.Height("300px"),
				core.BorderRadius(12),
				core.AccessibilityLabel("Camera viewfinder for the pairing QR code"),
			),
			core.WithOverlay(scanGuide()),
		),
		core.Text("Point the camera at the QR code `catctl pair` shows at the desk.",
			core.TextColor(theme.Colors.TextSecondary)),
	)
}

// scanGuide is the square drawn over the preview: where to put the code. A
// guide only — the detectors read the whole frame, so a code off-centre
// still scans — but it tells the person what the camera is for at a glance.
func scanGuide() core.View {
	return core.Box(
		core.Width("100%"),
		core.Height("100%"),
		core.Justify(core.JustifyCenter),
		core.Align(core.AlignCenter),
		// Two rings, dark outside white: a QR code's quiet zone is white and
		// a terminal around it is dark, and the guide sits on either, so a
		// single ring of either colour vanishes on one of them. (The first
		// cut was white alone, and in a live check it disappeared exactly
		// over the code it was framing.) No theme colour can promise contrast
		// over a camera image, so these are fixed.
		core.Box(
			core.Width("206px"),
			core.Height("206px"),
			core.BorderWidth(3),
			core.BorderColor("#000000A6"),
			core.BorderRadius(18),
			core.Justify(core.JustifyCenter),
			core.Align(core.AlignCenter),
			core.Box(
				core.Width("200px"),
				core.Height("200px"),
				core.BorderWidth(3),
				core.BorderColor("#FFFFFFE6"),
				core.BorderRadius(15),
			),
		),
	)
}

// scannedCode applies one code the scanner read to the form. A pairing link
// fills the link field and ends the scan (Scanning false releases the
// camera); anything else leaves the scanner running with a note saying why
// nothing happened. The detector reports a code once while it stays in view,
// so the note does not flicker for a code held still.
func scannedCode(f *pairForm, text string) {
	link := strings.TrimSpace(text)
	if _, ok := catsclient.ParsePairURI(link); !ok {
		f.ScanNote = "That QR code is not a cats pairing link. Scan the one `catctl pair` shows."
		return
	}
	f.URI = link
	f.Err = ""
	f.ScanNote = ""
	f.Scanning = false
}

// cameraProblem words a CameraView error (core.CameraView's OnError
// vocabulary) for the pair screen. Each one ends the scan, and each points at
// the paths that still work.
func cameraProblem(reason string) string {
	switch reason {
	case "denied":
		return "Cats is not allowed to use the camera. Allow it in the phone's settings, or paste the link instead."
	case "unavailable":
		return "No camera is available. Paste the link instead."
	case "unsupported":
		// A browser without BarcodeDetector (the web build in Firefox or
		// desktop Safari): the preview would run, but nothing would read it.
		return "This browser cannot scan QR codes. Paste the link instead."
	default:
		return "The camera could not start (" + reason + "). Paste the link instead."
	}
}

// pairTarget is the line under a pairing link that says where it pairs: the
// desk's address, so a scanned or pasted link is never trusted unread. ""
// when the field holds no link that parses.
func pairTarget(uri string) string {
	grant, ok := catsclient.ParsePairURI(strings.TrimSpace(uri))
	if !ok {
		return ""
	}
	// HTTPURL ends in "/", which is noise in a sentence.
	return "Pairs with " + strings.TrimSuffix(grant.Endpoint.HTTPURL(), "/")
}
