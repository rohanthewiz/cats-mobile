//go:build js && wasm

// Command wasm is the browser host for the cats app: the same Go code the
// native shells run, mounted into the DOM through grmob's WASM runtime.
//
// It exists so a change can be seen in seconds without a simulator or a
// device:
//
//	scripts/wasm.sh          # build + serve on :8080
//
// Everything the app does lives in the catsapp package. All of the host
// wiring (the GrMobWASM bindings, the render manager, the event and
// host-event bridges, the patch push channel) lives in grmob's webhost
// package:
//
//	index.html ── grmob-runtime.js ── GrMobWASM.* ── webhost ── catsapp.App
//	 (ours)        (pinned grmob,                    (pinned     (ours)
//	                copied by wasm.sh)                grmob)
//
// The two middle pieces are halves of one contract, and both now come from
// the grmob release go.mod names, so they move together. This file used to
// carry its own copy of the wiring, and the copy fell behind the runtime it
// was served with (N-036): it had no Resync, so a page that had drifted from
// Go's tree stayed wrong, and no PushGuard, so a pushed batch that called back
// into Go could deadlock the program. Add host behavior in grmob, not here.
//
// # What the browser target can and cannot do
//
// The WebSocket upgrade cannot carry a bearer, so the pair screen's POST
// /login sets a cookie and the socket rides that (catsclient/dial_js.go).
// The cookie is same-site strict, which means this page must be served from
// the catway's own origin, or the browser must be pointed at a catway on
// localhost with the page on localhost too. TLS is the browser's: a
// self-signed catway has to be trusted in the browser first.
//
// Notifications work while the tab is alive, hidden included. Chrome on
// Android posts them through grmob-sw.js, which scripts/wasm.sh puts beside
// the runtime.
package main

import (
	catsapp "github.com/rohanthewiz/cats-mobile/app"
	"github.com/rohanthewiz/grmob/webhost"
)

func main() {
	// nil asks for a fresh context. Not the one catsapp's init registered:
	// that one belongs to the mobile bridge, and the browser host drives its
	// own render manager.
	//
	// The fresh context carries core.DefaultTheme, which never shows: App
	// wraps the whole tree in the desk's palette (themeFor, app/theme.go).
	//
	// Run blocks until the page calls GrMobWASM.Shutdown.
	webhost.Run(nil, catsapp.App)
}
