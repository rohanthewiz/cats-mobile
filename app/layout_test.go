package catsapp

import (
	"strings"
	"testing"

	"github.com/rohanthewiz/cats-mobile/internal/catsclient"
	"github.com/rohanthewiz/grmob/core"
)

// The adaptive layout, tested against the windows a Galaxy Z Fold 6 reports.
// The geometry below is the device's at its default display size (420dpi):
// the cover screen 968×2376 px and the inner screen 1856×2160 px, divided by
// 2.625 to give dp. The flat inner screen reports a fold on the centre line
// that is not separating (one continuous panel); half-open it reports the
// same line as separating.

var (
	fold6Cover          = core.Window{Width: 369, Height: 905}
	fold6InnerPortrait  = core.Window{Width: 707, Height: 823, HasFold: true, Fold: fold6Hinge(core.FoldFlat, false)}
	fold6InnerLandscape = core.Window{Width: 823, Height: 707}
	fold6Book           = core.Window{Width: 707, Height: 823, HasFold: true, Fold: fold6Hinge(core.FoldHalfOpened, true)}
	phoneLandscape      = core.Window{Width: 915, Height: 412}
	tabletLandscape     = core.Window{Width: 1280, Height: 800}
)

// fold6Hinge is the inner screen's vertical hinge, a zero-width line down the
// middle (a folding OLED hides no pixels).
func fold6Hinge(state core.FoldState, separating bool) core.Fold {
	return core.Fold{
		State:       state,
		Orientation: core.FoldVertical,
		Separating:  separating,
		Bounds:      core.WindowRect{X: 353.5, Width: 0, Height: 823},
	}
}

// reportWindow delivers a window the way a host does, and restores a phone
// window when the test ends. The record is process-wide (one app, one
// window) and has no reset a test outside core can reach, so a phone-sized
// report is the way back to the layout every other test in the package
// assumes; it reads exactly as the unreported zero window does.
func (h *harness) reportWindow(w core.Window) {
	h.t.Helper()
	core.ReceiveWindow(w)
	h.t.Cleanup(func() { core.ReceiveWindow(core.Window{Width: 360, Height: 780}) })
}

// auditHooks turns on grmob's debug mode for one test and fails it if any
// pass raised a concern. The layouts lean on hook discipline more than any
// other screen: the shell renders the tabs, the pane or both depending on
// the window, and each must sit in its own scope or a fold would shift every
// later slot (cursor drift). Debug mode is what sees that; the test's own
// assertions would only see the garbled state it leaves behind.
//
// Process-wide, like the window record, so it is switched off again when the
// test ends; the package's tests do not run in parallel.
func auditHooks(t *testing.T) {
	t.Helper()
	core.SetDebugMode(true)
	core.ClearConcerns()
	t.Cleanup(func() {
		defer core.SetDebugMode(false)
		if c := core.DumpConcerns(); c != "" {
			t.Errorf("debug concerns raised:\n%s", c)
		}
	})
}

// keyedNode finds the node the shell keyed with key, or nil.
func keyedNode(node *core.Node, key string) *core.Node {
	if node == nil {
		return nil
	}
	if node.Key == key {
		return node
	}
	for _, child := range node.Children {
		if found := keyedNode(child, key); found != nil {
			return found
		}
	}
	return nil
}

// sidebarState reports whether the split is on screen and, if it is, whether
// its sidebar is hidden.
func (h *harness) sidebarState() (split, hidden bool) {
	sidebar := keyedNode(h.node(), "sidebar")
	if sidebar == nil {
		return false, false
	}
	return true, sidebar.Style != nil && sidebar.Style.Display == core.DisplayNone
}

// backClaim finds the innermost core.OnBack in the tree, "" for none.
func backClaim(node *core.Node) string {
	if node == nil {
		return ""
	}
	for _, child := range node.Children {
		if id := backClaim(child); id != "" {
			return id
		}
	}
	id, _ := node.Props["onBack"].(string)
	return id
}

// pressBack does what Android's system back does: runs the innermost claim.
func (h *harness) pressBack() {
	h.t.Helper()
	id := backClaim(h.node())
	if id == "" {
		h.t.Fatalf("nothing claims back:\n%s", h.html())
	}
	h.manager.DispatchCallback(id)
}

func TestLayoutForNeedsRoomInBothDirections(t *testing.T) {
	for _, tc := range []struct {
		name string
		win  core.Window
		want shellLayout
	}{
		{"before any report", core.Window{}, layoutSingle},
		{"Fold 6 cover screen", fold6Cover, layoutSingle},
		{"Fold 6 unfolded, portrait", fold6InnerPortrait, layoutSplit},
		{"Fold 6 unfolded, landscape", fold6InnerLandscape, layoutSplit},
		{"Fold 6 half-open like a book", fold6Book, layoutSplit},
		// Wide enough for a medium width class, but a sidebar here would
		// leave the pane a handful of rows high.
		{"phone in landscape", phoneLandscape, layoutSingle},
		{"tablet in landscape", tabletLandscape, layoutSplit},
	} {
		if got := layoutFor(tc.win); got != tc.want {
			t.Errorf("%s (%gx%g): layout %d, want %d", tc.name, tc.win.Width, tc.win.Height, got, tc.want)
		}
	}
}

func TestSplitForTakesTheHingeOnlyWhenItSeparates(t *testing.T) {
	near := func(a, b float64) bool { return a-b < 0.01 && b-a < 0.01 }

	// Flat: the panel is continuous, so the target width, capped at 45% of
	// a 707dp screen, and a hairline.
	if g := splitFor(fold6InnerPortrait); !near(g.Sidebar, 707*sidebarMaxShare) || g.OnHinge || g.Rule != 1 {
		t.Errorf("flat Fold 6: %+v", g)
	}
	// Landscape has room for the target itself.
	if g := splitFor(fold6InnerLandscape); !near(g.Sidebar, sidebarTarget) {
		t.Errorf("Fold 6 landscape: %+v", g)
	}
	// A big window keeps the roster from becoming a skinny column.
	if g := splitFor(tabletLandscape); !near(g.Sidebar, 1280*sidebarMinShare) {
		t.Errorf("tablet: %+v", g)
	}
	// Half-open: the sidebar ends exactly on the crease.
	if g := splitFor(fold6Book); !near(g.Sidebar, 353.5) || !g.OnHinge {
		t.Errorf("book posture: %+v", g)
	}
	// Window coordinates start under the left inset; the split starts after it.
	inset := fold6Book
	inset.Insets = core.SafeInsets{Left: 20}
	if g := splitFor(inset); !near(g.Sidebar, 333.5) {
		t.Errorf("book posture with a left inset: %+v", g)
	}
	// A seam that hides pixels gets nothing drawn under it.
	duo := core.Window{Width: 1114, Height: 720, HasFold: true, Fold: core.Fold{
		State: core.FoldFlat, Orientation: core.FoldVertical, Separating: true, Occluding: true,
		Bounds: core.WindowRect{X: 540, Width: 34, Height: 720},
	}}
	if g := splitFor(duo); !near(g.Sidebar, 540) || g.Rule != 34 {
		t.Errorf("occluding seam: %+v", g)
	}
	// Tabletop (a horizontal hinge) is not split around: sidebar and pane
	// both run past it.
	tabletop := core.Window{Width: 823, Height: 707, HasFold: true, Fold: core.Fold{
		State: core.FoldHalfOpened, Orientation: core.FoldHorizontal, Separating: true,
		Bounds: core.WindowRect{Y: 353.5, Width: 823},
	}}
	if g := splitFor(tabletop); g.OnHinge || !near(g.Sidebar, sidebarTarget) {
		t.Errorf("tabletop: %+v", g)
	}
}

// Unfolded, the roster stays on screen beside the pane it opened, the row
// says which one it is, and the sidebar hides and returns on request, with
// the choice stored.
func TestUnfoldedShowsTheRosterBesideThePane(t *testing.T) {
	auditHooks(t)
	h := newHarness(t, true)
	s := h.connect()
	s.deliver(frameFor(3, "$ make check"))
	h.waitFor("claude-opus-5")
	h.reportWindow(fold6InnerPortrait)
	h.waitFor("Pick an agent")

	if split, hidden := h.sidebarState(); !split || hidden {
		t.Fatalf("unfolded with nothing open: split=%v hidden=%v", split, hidden)
	}
	if backClaim(h.node()) != "" {
		t.Error("an unfolded roster claims back, so back would not leave the app")
	}

	h.tap("claude-opus-5")
	h.waitFor("$ make check")
	out := h.html()
	for _, want := range []string{"NEEDS YOU", "Reply to the pane", "Hide the sidebar", `aria-current="page"`} {
		if !shows(out, want) {
			t.Errorf("unfolded with a pane open, missing %q:\n%s", want, out)
		}
	}
	if shows(out, `aria-label="Back"`) {
		t.Errorf("the split offers a back arrow, which has nowhere to go:\n%s", out)
	}

	h.tap("Hide the sidebar")
	h.waitFor("Show the sidebar")
	if _, hidden := h.sidebarState(); !hidden {
		t.Error("the sidebar is still drawn after hiding it")
	}
	if !Get().Store.SidebarHidden() {
		t.Error("hiding the sidebar was not stored")
	}
	// The pane stays where it was: hiding is a style change, not a move.
	if keyedNode(h.node(), "detail") == nil {
		t.Error("hiding the sidebar moved the pane out of the split")
	}

	h.tap("Show the sidebar")
	h.waitFor("Hide the sidebar")
	if _, hidden := h.sidebarState(); hidden {
		t.Error("the sidebar is still hidden after showing it")
	}
	if Get().Store.SidebarHidden() {
		t.Error("showing the sidebar was not stored")
	}
}

// With the sidebar hidden, system back brings it back rather than leaving
// the app; with it docked, back is left to the platform.
func TestBackShowsAHiddenSidebar(t *testing.T) {
	auditHooks(t)
	h := newHarness(t, true)
	s := h.connect()
	s.deliver(frameFor(3, "$ make check"))
	h.waitFor("claude-opus-5")
	h.reportWindow(fold6InnerLandscape)
	h.waitFor("Pick an agent")
	h.tap("claude-opus-5")
	h.waitFor("Hide the sidebar")
	if backClaim(h.node()) != "" {
		t.Error("the docked split claims back")
	}

	h.tap("Hide the sidebar")
	h.waitFor("Show the sidebar")
	h.pressBack()
	h.waitFor("Hide the sidebar")
	if _, hidden := h.sidebarState(); hidden {
		t.Error("back did not bring the sidebar back")
	}
}

// The stored mode applies only while a pane is open: with nothing to give
// the width to, the roster is drawn whatever the preference says.
func TestAHiddenSidebarReturnsWhenNoPaneIsOpen(t *testing.T) {
	auditHooks(t)
	h := newHarness(t, true)
	if err := Get().Store.SetSidebarHidden(true); err != nil {
		t.Fatal(err)
	}
	s := h.connect()
	s.deliver(frameFor(3, "$ make check"))
	h.waitFor("claude-opus-5")
	h.reportWindow(fold6InnerPortrait)
	h.waitFor("Pick an agent")
	if _, hidden := h.sidebarState(); hidden {
		t.Fatal("the sidebar is hidden with no pane open")
	}

	// Opening one honours the stored mode: the pane takes the width.
	h.tap("claude-opus-5")
	h.waitFor("Show the sidebar")
	if _, hidden := h.sidebarState(); !hidden {
		t.Error("the stored full-width mode was not applied to the opened pane")
	}
}

// Folding and unfolding swap the arrangement around the same open pane, and
// the half-typed reply survives both ways.
func TestFoldingKeepsTheOpenPaneAndItsDraft(t *testing.T) {
	auditHooks(t)
	h := newHarness(t, true)
	s := h.connect()
	s.deliver(frameFor(3, "$ make check"))
	h.waitFor("claude-opus-5")
	h.reportWindow(fold6InnerPortrait)
	h.waitFor("Pick an agent")
	h.tap("claude-opus-5")
	h.waitFor("Reply to the pane")
	h.typeInto("Reply to the pane", "half a reply")
	h.waitFor("half a reply")

	// Fold: the phone layout, with the pane full screen and a way back.
	core.ReceiveWindow(fold6Cover)
	h.waitFor(`aria-label="Back"`)
	if split, _ := h.sidebarState(); split {
		t.Fatal("folded, but the split is still drawn")
	}
	if out := h.html(); !shows(out, "half a reply") || !shows(out, "$ make check") {
		t.Fatalf("folding lost the pane or its draft:\n%s", out)
	}
	if shows(h.html(), "NEEDS YOU") {
		t.Error("folded, the roster is drawn under the open pane")
	}

	// Unfold again: back beside the roster, draft still there.
	core.ReceiveWindow(fold6InnerPortrait)
	h.waitFor("Hide the sidebar")
	if out := h.html(); !shows(out, "half a reply") || !shows(out, "NEEDS YOU") {
		t.Fatalf("unfolding lost the draft or the roster:\n%s", out)
	}

	// And folded, system back closes the pane onto the roster.
	core.ReceiveWindow(fold6Cover)
	h.waitFor(`aria-label="Back"`)
	h.pressBack()
	h.waitFor("NEEDS YOU")
	if shows(h.html(), "Reply to the pane") {
		t.Error("back did not close the pane")
	}
}

// Each pane keeps its own draft: switching panes in the split does not carry
// a reply meant for one into the other.
func TestEachPaneKeepsItsOwnDraft(t *testing.T) {
	auditHooks(t)
	h := newHarness(t, true)
	s := h.connect()
	s.deliver(frameFor(3, "$ make check"))
	s.deliver(frameFor(5, "$ go test"))
	h.waitFor("claude-opus-5")
	h.reportWindow(fold6InnerPortrait)
	h.waitFor("Pick an agent")

	h.tap("claude-opus-5")
	h.waitFor("$ make check")
	h.typeInto("Reply to the pane", "for pane three")
	h.waitFor("for pane three")

	h.tap("codex")
	h.waitFor("$ go test")
	if shows(h.html(), "for pane three") {
		t.Fatalf("pane three's draft followed into pane five:\n%s", h.html())
	}

	h.tap("claude-opus-5")
	h.waitFor("for pane three")
}

// A pane opened on one desk is not shown once the phone points at another:
// a handle like w1:p3 names a different pane there, or none.
func TestSwitchingDesksClosesThePane(t *testing.T) {
	h := newHarness(t, true)
	s := h.connect()
	s.deliver(frameFor(3, "$ make check"))
	h.waitFor("claude-opus-5")
	h.tap("claude-opus-5")
	h.waitFor("Reply to the pane")
	if _, ok := Get().OpenedPane(); !ok {
		t.Fatal("the tapped pane is not open")
	}

	other := catsclient.Endpoint{ID: "other", Host: "other.test", Port: 8443, TLS: true}
	Get().Conn.Connect(other)
	if ref, ok := Get().OpenedPane(); ok {
		t.Errorf("a pane from the previous desk is still open: %+v", ref)
	}
	h.settle()
	if strings.Contains(h.html(), "Reply to the pane") {
		t.Error("the previous desk's pane is still drawn")
	}
}
