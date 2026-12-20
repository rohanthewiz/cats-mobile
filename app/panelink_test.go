package catsapp

import (
	"testing"

	"github.com/rohanthewiz/cats-mobile/internal/catsclient"
	"github.com/rohanthewiz/cats/wire"
)

// Pane links (panelink.go): cats://pane/<pub>, the tap target catway's push
// bridge puts on an ntfy notification, and the path a tap on this app's own
// banner shares. Delivered the way a native shell delivers them, through
// core.ReceiveHostEvent inside the render manager's dispatch.

// paneLink delivers a pane link the way a shell does: as a deep link, inside
// the render manager's dispatch.
func (h *harness) paneLink(url string) {
	h.manager.Dispatch("deep link", func() { deepLink(url) })
}

// rollupPlus is agentsRollup with one more agent appended: one that started
// at the desk after the phone last heard from it.
func rollupPlus(pub string, pane int, workspace, agent string) map[string]any {
	msg := agentsRollup()
	msg["items"] = append(msg["items"].([]any), map[string]any{
		"pane": pane, "pub": pub, "workspace": workspace, "tab": 1,
		"agent": agent, "state": "blocked", "seen": false, "since_ms": 1000,
	})
	return msg
}

func TestParsePaneLink(t *testing.T) {
	for raw, want := range map[string]string{
		"cats://pane/w1:p3":   "w1:p3",
		"CATS://Pane/w17:pJ":  "w17:pJ", // scheme and host fold, the handle does not
		"  cats://pane/w2:p7": "w2:p7",  // a shell may hand over surrounding space
		"cats://pane/":        "",       // catway's click_url with no handle appended
		"cats://pane":         "",
		"cats://pane/w1:p3/x": "", // a second segment: not a link catway wrote
		"cats://pane/w1:p3?x": "", // nor a query
		"cats://pair/w1:p3":   "",
		"grmob://pane/w1:p3":  "",
		"https://pane/w1:p3":  "",
		"not a url at all":    "",
	} {
		got, ok := parsePaneLink(raw)
		if ok != (want != "") || got != want {
			t.Errorf("parsePaneLink(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
}

// A build stamped with CATS_URL_SCHEME=catsdev gets its pane links from the OS
// as catsdev://pane/…, which is what that desk's click_url would be set to.
// It still reads cats://, and refuses a third scheme.
func TestParsePaneLinkAcceptsTheBuildsOwnScheme(t *testing.T) {
	old := catsclient.LinkScheme
	catsclient.LinkScheme = "catsdev"
	t.Cleanup(func() { catsclient.LinkScheme = old })

	for raw, want := range map[string]string{
		"catsdev://pane/w1:p3": "w1:p3",
		"cats://pane/w1:p3":    "w1:p3",
		"grmob://pane/w1:p3":   "",
	} {
		got, ok := parsePaneLink(raw)
		if ok != (want != "") || got != want {
			t.Errorf("parsePaneLink(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
}

// The ordinary case: the session already knows the pane, so it opens at once,
// with the roster underneath it.
func TestPaneLinkOpensAKnownPane(t *testing.T) {
	h := newHarness(t, true)
	s := h.connect()
	s.deliver(frameFor(3, "$ make check"))
	h.waitFor("claude-opus-5")

	h.paneLink("cats://pane/w1:p3")
	h.waitFor("$ make check")
	h.waitFor("Reply to the pane")

	h.tap("Back")
	h.waitFor("NEEDS YOU")
}

// A tap that cold-launches the app arrives before the socket has said
// anything. The link waits for the first rollup instead of finding an empty
// session and giving up.
func TestPaneLinkOnAColdLaunchWaitsForTheFirstRollup(t *testing.T) {
	h := newHarness(t, true)
	s := h.desk.socket(t, 0)

	h.paneLink("cats://pane/w1:p3")
	h.settle()
	if shows(h.html(), "Reply to the pane") {
		t.Fatalf("a pane opened before any rollup named it:\n%s", h.html())
	}

	s.deliver(welcome(wire.CapViewer, wire.CapWindow, wire.CapClients, wire.CapKeyPane))
	s.deliver(agentsRollup())
	s.deliver(frameFor(3, "$ make check"))
	h.waitFor("$ make check")
	h.waitFor("Reply to the pane")
}

// The warm-but-stale case: the session holds the roster from before the
// socket died, and the agent the push was about started after that. The next
// rollup is the one that knows it.
func TestPaneLinkToAPaneTheSessionHasNotSeenWaitsForTheNextRollup(t *testing.T) {
	h := newHarness(t, true)
	s := h.connect()
	h.waitFor("claude-opus-5")

	h.paneLink("cats://pane/w3:p9")
	h.settle()
	if shows(h.html(), "Reply to the pane") {
		t.Fatalf("a pane opened for a handle no rollup has named:\n%s", h.html())
	}

	s.deliver(rollupPlus("w3:p9", 9, "w3", "gemini"))
	s.deliver(frameFor(9, "$ go test"))
	h.waitFor("$ go test")
	h.waitFor("Reply to the pane")
}

// The rollup after the link is the one that decides. If it lacks the pane,
// the link is dropped, and a later rollup that does name a pane with that
// handle does not pull the screen out from under someone who has moved on.
func TestPaneLinkTheNextRollupLacksIsDropped(t *testing.T) {
	h := newHarness(t, true)
	s := h.connect()
	h.waitFor("claude-opus-5")

	h.paneLink("cats://pane/w3:p9")
	s.deliver(agentsRollup()) // decides: no w3:p9, so the link is dropped
	s.deliver(rollupPlus("w3:p9", 9, "w3", "gemini"))
	// The reader goroutine folds messages in order, so seeing gemini on the
	// roster means both rollups have been through resolvePendingPane.
	h.waitFor("gemini")
	h.settle()
	if shows(h.html(), "Reply to the pane") {
		t.Fatalf("a dropped link opened its pane on a later rollup:\n%s", h.html())
	}
}

// A link that has waited longer than paneLinkWait (the desk was unreachable)
// is dropped by the rollup that finally comes, even one that names the pane.
func TestPaneLinkExpires(t *testing.T) {
	old := paneLinkWait
	paneLinkWait = 0
	t.Cleanup(func() { paneLinkWait = old })

	h := newHarness(t, true)
	s := h.connect()
	h.waitFor("claude-opus-5")

	h.paneLink("cats://pane/w3:p9")
	s.deliver(rollupPlus("w3:p9", 9, "w3", "gemini"))
	h.waitFor("gemini")
	h.settle()
	if shows(h.html(), "Reply to the pane") {
		t.Fatalf("an expired link opened its pane:\n%s", h.html())
	}
}

// An unpaired phone has no desk to look a pane up on. The link must neither
// park nor reach the pair screen's field (TestDeepLinkIgnoresWhatItDoesNotClaim
// covers the field).
func TestPaneLinkIsIgnoredWhenUnpaired(t *testing.T) {
	h := newHarness(t, false)
	h.paneLink("cats://pane/w1:p3")
	h.settle()

	services.paneLinkMu.Lock()
	parked := services.pendingPane
	services.paneLinkMu.Unlock()
	if parked != "" {
		t.Fatalf("an unpaired phone parked a pane link: %q", parked)
	}
}
