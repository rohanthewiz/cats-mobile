package catsapp

import (
	"fmt"
	"strings"
	"testing"

	"github.com/rohanthewiz/cats-mobile/internal/catsclient"
	"github.com/rohanthewiz/cats/wire"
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
// the choice stored. Returning goes through the peek: » slides the roster
// over the pane, and its 📌 docks it.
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
	h.settle()
	if !h.peekState() {
		t.Fatal("» did not slide the roster over the pane")
	}
	h.tap("Keep the sidebar open")
	h.waitFor("Hide the sidebar")
	if _, hidden := h.sidebarState(); hidden {
		t.Error("the sidebar is still hidden after docking it")
	}
	if h.peekState() {
		t.Error("docking left the peek open")
	}
	if Get().Store.SidebarHidden() {
		t.Error("docking the sidebar was not stored")
	}
}

// peekState reports whether the peek's panel is open: the Drawer in the
// split's detail side has its panel layer reachable. False with no split.
//
// The Drawer's shape is grmob's: ZStack(content layer, panel layer), and a
// shut panel layer is inert. That is read here rather than a label because
// the panel and its rows are in the tree whether open or shut.
func (h *harness) peekState() bool {
	h.t.Helper()
	_, layer := h.peekLayers()
	return layer != nil && (layer.Style == nil || !layer.Style.Inert)
}

// peekLayers returns the two layers of the Drawer in the detail side, or
// nils with no split.
func (h *harness) peekLayers() (content, panel *core.Node) {
	h.t.Helper()
	detail := keyedNode(h.node(), "detail")
	if detail == nil {
		return nil, nil
	}
	if len(detail.Children) != 1 || detail.Children[0].Type != "ZStack" || len(detail.Children[0].Children) != 2 {
		h.t.Fatalf("the detail side is not one Drawer (ZStack of two layers):\n%s", h.html())
	}
	stack := detail.Children[0]
	return stack.Children[0], stack.Children[1]
}

// pathTo spells the route from node to the node keyed key: each step's type,
// key and index among its siblings. "" when key is not in the tree. Two
// passes that give the same path put the node at the same place, which is
// what keeps a host from rebuilding it.
func pathTo(node *core.Node, key string) string {
	if node == nil {
		return ""
	}
	if node.Key == key {
		return node.Type + "[" + node.Key + "]"
	}
	for i, child := range node.Children {
		if rest := pathTo(child, key); rest != "" {
			return fmt.Sprintf("%s[%s]/%d:%s", node.Type, node.Key, i, rest)
		}
	}
	return ""
}

// countTappable counts the nodes with a tap handler whose text includes
// label: how many copies of a roster row are in the tree.
func countTappable(node *core.Node, label string) int {
	if node == nil {
		return 0
	}
	n := 0
	for _, child := range node.Children {
		n += countTappable(child, label)
	}
	if n == 0 && strings.Contains(textOf(node), label) {
		if id, _ := node.Props["onClick"].(string); id != "" {
			n = 1
		}
	}
	return n
}

// With the sidebar hidden, » slides the roster over the pane, and a row
// picked there opens its pane and slides the roster away: two taps, and the
// pane keeps the whole width.
func TestThePeekSwitchesPanesAndKeepsFullWidth(t *testing.T) {
	auditHooks(t)
	h := newHarness(t, true)
	s := h.connect()
	s.deliver(frameFor(3, "$ make check"))
	h.waitFor("claude-opus-5")
	h.reportWindow(fold6InnerLandscape)
	h.waitFor("Pick an agent")
	h.tap("claude-opus-5")
	h.waitFor("Hide the sidebar")
	h.tap("Hide the sidebar")
	h.waitFor("Show the sidebar")
	if h.peekState() {
		t.Fatal("hiding the sidebar opened the peek")
	}

	h.tap("Show the sidebar")
	h.settle()
	if !h.peekState() {
		t.Fatal("» did not slide the roster over the pane")
	}
	if _, hidden := h.sidebarState(); !hidden {
		t.Error("peeking docked the sidebar")
	}
	content, panel := h.peekLayers()
	if content.Style == nil || !content.Style.AccessibilityHidden {
		t.Error("the pane under the peek is still in the accessibility tree")
	}
	if !strings.Contains(textOf(panel), "codex") {
		t.Errorf("the peek's panel does not hold the roster:\n%s", h.html())
	}
	if !strings.Contains(textOf(panel), "Keep the sidebar open") {
		t.Error("the peek's panel has no 📌 to dock the sidebar")
	}

	h.tap("codex")
	h.settle()
	if open, _ := Get().OpenedPane(); open.Pub != "w1:p5" {
		t.Fatalf("picking codex in the peek opened %q, want w1:p5", open.Pub)
	}
	if h.peekState() {
		t.Error("the peek stayed open after a pick")
	}
	if _, hidden := h.sidebarState(); !hidden {
		t.Error("a pick in the peek docked the sidebar")
	}
	if !Get().Store.SidebarHidden() {
		t.Error("a pick in the peek changed the stored mode")
	}

	// The ✕ slides it away and leaves the pane as it was.
	h.tap("Show the sidebar")
	h.settle()
	h.tap("Close the sidebar")
	h.settle()
	if h.peekState() {
		t.Error("the ✕ left the peek open")
	}
	if open, _ := Get().OpenedPane(); open.Pub != "w1:p5" {
		t.Errorf("closing the peek changed the open pane to %q", open.Pub)
	}
}

// The pane is at one place in the tree whether the sidebar is docked,
// hidden or peeked at, so no mode change makes a host rebuild it (its
// terminal scroll, the keyboard mid-reply). And the roster is drawn exactly
// once in each, or its tab's hooks would run twice in one pass.
func TestThePaneStaysPutThroughEverySidebarMode(t *testing.T) {
	auditHooks(t)
	h := newHarness(t, true)
	s := h.connect()
	s.deliver(frameFor(3, "$ make check"))
	h.waitFor("claude-opus-5")
	h.reportWindow(fold6InnerPortrait)
	h.waitFor("Pick an agent")
	h.tap("claude-opus-5")
	h.waitFor("Hide the sidebar")

	open, ok := Get().OpenedPane()
	if !ok {
		t.Fatal("no pane open")
	}
	key := open.scope()
	docked := pathTo(h.node(), key)
	if docked == "" {
		t.Fatalf("the pane keyed %q is not in the tree", key)
	}

	modes := []struct {
		name string
		to   func()
	}{
		{"docked", func() {}},
		{"hidden", func() { h.tap("Hide the sidebar"); h.waitFor("Show the sidebar") }},
		{"peeking", func() { h.tap("Show the sidebar"); h.settle() }},
	}
	for _, m := range modes {
		m.to()
		if got := pathTo(h.node(), key); got != docked {
			t.Errorf("%s: the pane moved\n got %s\nwant %s", m.name, got, docked)
		}
		if n := countTappable(h.node(), "codex"); n != 1 {
			t.Errorf("%s: the codex row is drawn %d times, want once", m.name, n)
		}
	}
}

// Back slides an open peek away and nothing else; the next back docks the
// sidebar, as it did before the peek existed.
func TestBackSlidesThePeekAwayBeforeDocking(t *testing.T) {
	auditHooks(t)
	h := newHarness(t, true)
	s := h.connect()
	s.deliver(frameFor(3, "$ make check"))
	h.waitFor("claude-opus-5")
	h.reportWindow(fold6InnerLandscape)
	h.waitFor("Pick an agent")
	h.tap("claude-opus-5")
	h.waitFor("Hide the sidebar")
	h.tap("Hide the sidebar")
	h.waitFor("Show the sidebar")
	h.tap("Show the sidebar")
	h.settle()

	h.pressBack()
	h.settle()
	if h.peekState() {
		t.Fatal("back left the peek open")
	}
	if _, hidden := h.sidebarState(); !hidden {
		t.Fatal("back docked the sidebar while the peek was open")
	}

	h.pressBack()
	h.waitFor("Hide the sidebar")
	if _, hidden := h.sidebarState(); hidden {
		t.Error("the second back did not dock the sidebar")
	}
}

// A peek does not outlive the arrangement it was drawn in: fold with it
// open and unfold, and the pane is back full width with the roster away.
func TestAFoldForgetsThePeek(t *testing.T) {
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
	h.tap("claude-opus-5")
	h.waitFor("Show the sidebar")
	h.tap("Show the sidebar")
	h.settle()
	if !h.peekState() {
		t.Fatal("» did not open the peek")
	}

	h.reportWindow(fold6Cover)
	h.waitFor(`aria-label="Back"`)
	h.reportWindow(fold6InnerPortrait)
	h.waitFor("Show the sidebar")
	if h.peekState() {
		t.Error("the peek came back open after a fold and an unfold")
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

// --- tabletop ---------------------------------------------------------------------

// Tabletop windows. The Fold 6 is the inner screen in landscape, half-open
// with the hinge across it at 353.5dp, under a status bar and over a gesture
// bar. The Flip is a Z Flip-style phone in Flex mode: compact, so the single
// layout, with its hinge across the middle of a tall screen.
var (
	fold6Tabletop = core.Window{Width: 823, Height: 707, HasFold: true,
		Fold:   horizontalHinge(353.5, 823, core.FoldHalfOpened),
		Insets: core.SafeInsets{Top: 24, Bottom: 20}}
	flipTabletop = core.Window{Width: 412, Height: 1004, HasFold: true,
		Fold:   horizontalHinge(502, 412, core.FoldHalfOpened),
		Insets: core.SafeInsets{Top: 36, Bottom: 24}}
)

// horizontalHinge is a zero-height hinge across the window at y. Half-open,
// a hinge always separates; flat, a folding panel's never does.
func horizontalHinge(y, width float64, state core.FoldState) core.Fold {
	return core.Fold{
		State:       state,
		Orientation: core.FoldHorizontal,
		Separating:  state == core.FoldHalfOpened,
		Bounds:      core.WindowRect{Y: y, Width: width},
	}
}

func TestPaneHingeForLinesUpWithAHorizontalHinge(t *testing.T) {
	near := func(a, b float64) bool { return a-b < 0.01 && b-a < 0.01 }

	// The pane starts under the status bar, so the terminal's half is the
	// hinge's window y less that inset.
	if g := paneHingeFor(fold6Tabletop, false); !near(g.Above, 353.5-24) || g.Seam != 0 || !g.split() {
		t.Errorf("Fold 6 tabletop: %+v", g)
	}
	if g := paneHingeFor(flipTabletop, false); !near(g.Above, 502-36) {
		t.Errorf("Flip in Flex mode: %+v", g)
	}

	// With the banner over the pane its top is unknown, so no split.
	if g := paneHingeFor(fold6Tabletop, true); g.split() {
		t.Errorf("the banner is up but the pane still splits: %+v", g)
	}

	// A flat Fold's crease is not separating: nothing to avoid.
	flat := fold6Tabletop
	flat.Fold = horizontalHinge(353.5, 823, core.FoldFlat)
	if g := paneHingeFor(flat, false); g.split() {
		t.Errorf("flat: %+v", g)
	}
	// Book posture is the sidebar's business, not the pane's.
	if g := paneHingeFor(fold6Book, false); g.split() {
		t.Errorf("book posture: %+v", g)
	}
	// No fold at all.
	if g := paneHingeFor(fold6InnerLandscape, false); g.split() {
		t.Errorf("no fold: %+v", g)
	}

	// A hinge too near either edge leaves one half no room: the composer
	// would be squeezed below it, or the terminal above it.
	low := fold6Tabletop
	low.Fold = horizontalHinge(707-20-100, 823, core.FoldHalfOpened)
	if g := paneHingeFor(low, false); g.split() {
		t.Errorf("a hinge 100dp above the gesture bar: %+v", g)
	}
	high := fold6Tabletop
	high.Fold = horizontalHinge(24+120, 823, core.FoldHalfOpened)
	if g := paneHingeFor(high, false); g.split() {
		t.Errorf("a hinge 120dp under the status bar: %+v", g)
	}

	// A dual-screen seam held sideways: flat but separating, and pixels are
	// missing under it, so the seam is kept empty.
	duo := core.Window{Width: 720, Height: 1114, HasFold: true, Fold: core.Fold{
		State: core.FoldFlat, Orientation: core.FoldHorizontal, Separating: true, Occluding: true,
		Bounds: core.WindowRect{Y: 540, Width: 720, Height: 34},
	}}
	if g := paneHingeFor(duo, false); !near(g.Above, 540) || g.Seam != 34 {
		t.Errorf("occluding seam: %+v", g)
	}
}

// paneParts reads the three parts' layout off the tree: whether the pane is
// split at the hinge, and if so how far down the hinge is.
func (h *harness) paneParts() (split bool, above string) {
	h.t.Helper()
	node := h.node()
	top, seam, bottom := keyedNode(node, "above"), keyedNode(node, "seam"), keyedNode(node, "below")
	if top == nil || seam == nil || bottom == nil {
		h.t.Fatalf("the pane is not built from its three parts:\n%s", h.html())
	}
	if top.Style == nil || bottom.Style == nil {
		h.t.Fatalf("a part has no style:\n%s", h.html())
	}
	if top.Style.Height == "" {
		// The plain column: the terminal's part grows, the composer's does not.
		if top.Style.FlexGrow != 1 || bottom.Style.FlexGrow != 0 {
			h.t.Errorf("plain column, but above grows %g and below %g", top.Style.FlexGrow, bottom.Style.FlexGrow)
		}
		return false, ""
	}
	// The split: above fixed at the hinge and pinned, below takes the rest.
	if top.Style.FlexGrow != 0 || top.Style.FlexShrink != core.ShrinkNone {
		h.t.Errorf("above is %s high but grows %g / shrinks %g", top.Style.Height, top.Style.FlexGrow, top.Style.FlexShrink)
	}
	if bottom.Style.FlexGrow != 1 {
		h.t.Errorf("split, but the composer's half grows %g", bottom.Style.FlexGrow)
	}
	return true, top.Style.Height
}

// focusComposer and blurComposer deliver the text area's focus edges, as the
// natives do when it is tapped into and out of.
func (h *harness) focusComposer(focused bool) {
	h.t.Helper()
	prop := "onBlur"
	if focused {
		prop = "onFocus"
	}
	id := findCallbackFor(h.node(), "Reply to the pane", prop)
	if id == "" {
		h.t.Fatalf("the composer has no %s:\n%s", prop, h.html())
	}
	h.manager.DispatchCallback(id)
	h.settle()
}

// Standing like a laptop, the pane's terminal ends on the hinge and the
// composer sits below it. Tapping into the composer gives the keyboard the
// lower half (the plain column), and tapping out brings the split back, with
// the draft kept throughout.
func TestTabletopSplitsThePaneAtTheHinge(t *testing.T) {
	auditHooks(t)
	h := newHarness(t, true)
	s := h.connect()
	s.deliver(frameFor(3, "$ make check"))
	h.waitFor("claude-opus-5")
	h.reportWindow(fold6Tabletop)
	h.waitFor("Pick an agent")
	h.tap("claude-opus-5")
	h.waitFor("$ make check")

	// The Fold 6 here is the split arrangement: roster beside the pane.
	if split, _ := h.sidebarState(); !split {
		t.Fatalf("Fold 6 tabletop is not the split arrangement:\n%s", h.html())
	}
	if split, above := h.paneParts(); !split || above != "329.50px" {
		t.Fatalf("tabletop: split=%v above=%q, want the hinge at 329.50px", split, above)
	}

	h.focusComposer(true)
	if split, _ := h.paneParts(); split {
		t.Error("the composer is focused (keyboard up) but the pane is still split")
	}
	h.typeInto("Reply to the pane", "half a reply")
	h.waitFor("half a reply")

	h.focusComposer(false)
	if split, _ := h.paneParts(); !split {
		t.Error("the composer lost focus but the split did not come back")
	}
	if !shows(h.html(), "half a reply") {
		t.Errorf("the draft was lost across the focus change:\n%s", h.html())
	}
}

// A Flip-style phone in Flex mode is compact, so the pane covers the tabs,
// and it splits at the hinge the same way.
func TestTabletopSplitsThePaneInTheSingleLayout(t *testing.T) {
	auditHooks(t)
	h := newHarness(t, true)
	s := h.connect()
	s.deliver(frameFor(3, "$ make check"))
	h.waitFor("claude-opus-5")
	h.reportWindow(flipTabletop)
	h.tap("claude-opus-5")
	h.waitFor(`aria-label="Back"`)
	if split, _ := h.sidebarState(); split {
		t.Fatal("a compact window drew the split arrangement")
	}
	if split, above := h.paneParts(); !split || above != "466.00px" {
		t.Errorf("Flip tabletop: split=%v above=%q, want 466.00px", split, above)
	}
}

// Bending the hinge changes the parts' styles and nothing else: the same
// three parts in the same places, so the hosts keep the terminal's scroll
// and the text area (with its keyboard) where they are. The draft survives
// flat → tabletop → flat.
func TestBendingTheHingeKeepsThePaneInPlace(t *testing.T) {
	auditHooks(t)
	h := newHarness(t, true)
	s := h.connect()
	s.deliver(frameFor(3, "$ make check"))
	h.waitFor("claude-opus-5")
	flat := fold6Tabletop
	flat.Fold = horizontalHinge(353.5, 823, core.FoldFlat)
	h.reportWindow(flat)
	h.waitFor("Pick an agent")
	h.tap("claude-opus-5")
	h.waitFor("$ make check")
	h.typeInto("Reply to the pane", "half a reply")
	h.waitFor("half a reply")
	if split, _ := h.paneParts(); split {
		t.Fatal("flat, but the pane is split")
	}
	before := paneShape(h.node())
	if before == "" {
		t.Fatalf("no pane tree to compare:\n%s", h.html())
	}

	core.ReceiveWindow(fold6Tabletop)
	h.settle()
	if split, _ := h.paneParts(); !split {
		t.Fatal("half-open, but the pane did not split")
	}
	if after := paneShape(h.node()); after != before {
		t.Errorf("the pane's tree changed shape when the hinge bent:\nflat:     %s\ntabletop: %s", before, after)
	}

	core.ReceiveWindow(flat)
	h.settle()
	if split, _ := h.paneParts(); split {
		t.Error("flat again, but the pane is still split")
	}
	if !shows(h.html(), "half a reply") {
		t.Errorf("bending the hinge lost the draft:\n%s", h.html())
	}
}

// paneShape is the open pane's tree as node types and keys, without styles
// or text: what a host's diff keys its native views on.
func paneShape(node *core.Node) string {
	pane := keyedNode(node, "above")
	if pane == nil {
		return ""
	}
	var b strings.Builder
	var walk func(n *core.Node)
	walk = func(n *core.Node) {
		b.WriteString(n.Type)
		if n.Key != "" {
			b.WriteString("#" + n.Key)
		}
		b.WriteString("(")
		for _, c := range n.Children {
			walk(c)
		}
		b.WriteString(")")
	}
	// From the pane's root, the parent of its three parts.
	if root := parentOf(node, pane); root != nil {
		walk(root)
	}
	return b.String()
}

// parentOf finds the node whose child is target.
func parentOf(node, target *core.Node) *core.Node {
	if node == nil {
		return nil
	}
	for _, c := range node.Children {
		if c == target {
			return node
		}
		if p := parentOf(c, target); p != nil {
			return p
		}
	}
	return nil
}

// While the socket is down the banner sits over the pane and its height is
// unknown, so the pane draws its plain column; the split returns with the
// connection.
func TestTabletopWaitsForTheBanner(t *testing.T) {
	h := newHarness(t, true)
	s1 := h.connect()
	s1.deliver(frameFor(3, "$ make check"))
	h.waitFor("claude-opus-5")
	h.reportWindow(fold6Tabletop)
	h.tap("claude-opus-5")
	h.waitFor("$ make check")
	if split, _ := h.paneParts(); !split {
		t.Fatal("connected in tabletop, but the pane is not split")
	}

	s1.drop()
	h.waitFor("Reconnecting")
	if split, _ := h.paneParts(); split {
		t.Error("the banner is up, but the pane is still split at a hinge it cannot line up with")
	}

	s2 := h.desk.socket(t, 1)
	s2.deliver(welcome(wire.CapViewer, wire.CapWindow, wire.CapClients, wire.CapKeyPane))
	s2.deliver(agentsRollup())
	h.waitFor("claude-opus-5")
	h.settle()
	if shows(h.html(), "Reconnecting") {
		t.Fatalf("still reconnecting:\n%s", h.html())
	}
	if split, _ := h.paneParts(); !split {
		t.Error("reconnected, but the split did not come back")
	}
}

// The emulator case: focus one pane's composer, pick another pane, pick the
// first again. The first text area left the screen while focused, and its
// blur never reached Go, so a flag would still say "typing" and keep the
// pane unsplit. The record is of a place, and the place was left.
func TestTabletopForgetsAComposerThatLeftTheScreen(t *testing.T) {
	auditHooks(t)
	h := newHarness(t, true)
	s := h.connect()
	s.deliver(frameFor(3, "$ make check"))
	s.deliver(frameFor(5, "$ go test"))
	h.waitFor("claude-opus-5")
	h.reportWindow(fold6Tabletop)
	h.waitFor("Pick an agent")

	h.tap("claude-opus-5")
	h.waitFor("$ make check")
	h.focusComposer(true)
	if split, _ := h.paneParts(); split {
		t.Fatal("focused, but still split")
	}

	// No blur delivered: the host tore the text area down instead.
	h.tap("codex")
	h.waitFor("$ go test")
	if split, _ := h.paneParts(); !split {
		t.Error("a pane nobody has typed into opened unsplit")
	}
	h.tap("claude-opus-5")
	h.waitFor("$ make check")
	if split, _ := h.paneParts(); !split {
		t.Error("back on the first pane, its stale focus kept it unsplit")
	}
}

// The same on a Flip: focus, close the pane with back, open it again.
func TestTabletopForgetsAComposerWhenThePaneCloses(t *testing.T) {
	auditHooks(t)
	h := newHarness(t, true)
	s := h.connect()
	s.deliver(frameFor(3, "$ make check"))
	h.waitFor("claude-opus-5")
	h.reportWindow(flipTabletop)
	h.tap("claude-opus-5")
	h.waitFor("$ make check")
	h.focusComposer(true)

	h.pressBack()
	h.waitFor("NEEDS YOU")
	h.tap("claude-opus-5")
	h.waitFor("$ make check")
	if split, _ := h.paneParts(); !split {
		t.Error("reopened after closing mid-reply, but the pane is unsplit")
	}
}

// A blur is only its own composer's: one that arrives late, from a text area
// already replaced, must not clear the record of the one that took focus
// after it. And any pass drawing something else drops the record.
func TestComposerFocusIsARecordOfAPlace(t *testing.T) {
	var s Services
	a := composerAt{Scope: "pane:desk/w1:p3", Layout: layoutSplit}
	b := composerAt{Scope: "pane:desk/w1:p5", Layout: layoutSplit}

	s.setComposerFocus(a, true)
	if !s.composerFocusedAt(a) {
		t.Fatal("focused at a, but not reported there")
	}
	s.setComposerFocus(b, true)
	s.setComposerFocus(a, false) // late, from the replaced text area
	if !s.composerFocusedAt(b) {
		t.Error("a late blur from a cleared b's focus")
	}

	// The same pane in another arrangement is another text area.
	if s.composerFocusedAt(composerAt{Scope: b.Scope, Layout: layoutSingle}) {
		t.Error("b's focus carried into the single layout")
	}
	if s.composerFocusedAt(b) {
		t.Error("the record outlived a pass that drew b elsewhere")
	}

	// No pane open: nothing is focused, and nothing is remembered.
	s.setComposerFocus(a, true)
	if s.composerFocusedAt(composerAt{}) || s.composerFocusedAt(a) {
		t.Error("a closed pane's focus was remembered")
	}
}

// N-033, the case focus alone got wrong: Back (or the keyboard's hide key)
// puts the keyboard away and leaves the caret in the field. The window
// record says the keyboard went down, and the split comes back at once,
// with focus and the draft still in the composer. A tap on the field brings
// the keyboard back with no new focus edge, and the split steps aside again.
func TestTabletopSplitReturnsWhenTheKeyboardIsPutAway(t *testing.T) {
	auditHooks(t)
	h := newHarness(t, true)
	s := h.connect()
	s.deliver(frameFor(3, "$ make check"))
	h.waitFor("claude-opus-5")
	h.reportWindow(fold6Tabletop)
	h.waitFor("Pick an agent")
	h.tap("claude-opus-5")
	h.waitFor("$ make check")

	keyboard := func(up bool) {
		w := fold6Tabletop
		w.KeyboardUp = up
		core.ReceiveWindow(w)
		h.settle()
	}

	// The focus edge lands before the keyboard's report, and the column
	// steps aside on it alone: a keyboard reported down (it has not risen
	// yet) says nothing until it has been seen up.
	h.focusComposer(true)
	if split, _ := h.paneParts(); split {
		t.Fatal("focused, but still split before the keyboard's report")
	}
	keyboard(true)
	if split, _ := h.paneParts(); split {
		t.Fatal("focused with the keyboard up, but split")
	}
	h.typeInto("Reply to the pane", "half a reply")
	h.waitFor("half a reply")

	// Back: the keyboard goes, focus stays (no blur is delivered).
	keyboard(false)
	if split, above := h.paneParts(); !split || above != "329.50px" {
		t.Errorf("the keyboard was put away, but the split did not come back: split=%v above=%q", split, above)
	}
	if !shows(h.html(), "half a reply") {
		t.Errorf("putting the keyboard away lost the draft:\n%s", h.html())
	}

	// A tap on the still-focused field: the keyboard returns, no focus edge.
	keyboard(true)
	if split, _ := h.paneParts(); split {
		t.Error("the keyboard came back to the focused field, but the pane stayed split")
	}

	// Blur with the keyboard still reported up (its hide report not in yet):
	// nobody is typing, so the split returns on the blur.
	h.focusComposer(false)
	if split, _ := h.paneParts(); !split {
		t.Error("blurred, but the pane is not split")
	}
	keyboard(false)
}

// The keyboard half of the record, without a shell. A host that never
// reports the keyboard (only false) leaves focus in charge; once seen up in
// a focus, down means put away; and a new focus, a blur or a dropped record
// each start over, so one focus's keyboard cannot speak for the next.
func TestComposingFollowsTheKeyboardOnlyOnceSeen(t *testing.T) {
	var s Services
	a := composerAt{Scope: "pane:desk/w1:p3", Layout: layoutSplit}
	b := composerAt{Scope: "pane:desk/w1:p5", Layout: layoutSplit}

	if s.composingAt(a, true) {
		t.Fatal("nothing focused, but composing (a keyboard up for some other field)")
	}

	s.setComposerFocus(a, true)
	for i := 0; i < 2; i++ {
		if !s.composingAt(a, false) {
			t.Fatalf("pass %d: focused on a host that has not reported the keyboard, but not composing", i)
		}
	}
	if !s.composingAt(a, true) {
		t.Fatal("focused with the keyboard up, but not composing")
	}
	if s.composingAt(a, false) {
		t.Error("the keyboard was put away with focus kept, but still composing")
	}
	if !s.composingAt(a, true) {
		t.Error("the keyboard came back to the focused field, but not composing")
	}

	// A new focus has not brought its keyboard up yet.
	s.setComposerFocus(b, true)
	if !s.composingAt(b, false) {
		t.Error("a fresh focus inherited the last focus's keyboard")
	}

	// A blur, then a focus: the same.
	s.composingAt(b, true)
	s.setComposerFocus(b, false)
	s.setComposerFocus(b, true)
	if !s.composingAt(b, false) {
		t.Error("a focus after a blur inherited the keyboard seen before the blur")
	}

	// The record dropped by a pass drawing elsewhere takes what was seen of
	// the keyboard with it.
	s.composingAt(b, true)
	s.composingAt(composerAt{}, false)
	if s.keyboardSeen {
		t.Error("a dropped record kept its keyboard")
	}
}

// In a browser a width is the content's, so a node as wide as its parent that
// has side padding as well is wider than its parent, and its text runs off the
// edge. The empty notes did that. This walks a screen of each kind they are on.
func TestNothingIsFullWidthPlusPadding(t *testing.T) {
	h := newHarness(t, true)
	h.reportWindow(fold6InnerPortrait)
	h.connect().deliver(deskLayout())
	check := func(screen string) {
		t.Helper()
		var walk func(*core.Node)
		walk = func(n *core.Node) {
			if n == nil {
				return
			}
			if s := n.Style; s != nil && s.Width == "100%" && s.Padding.Left+s.Padding.Right+s.Padding.Horizontal > 0 {
				t.Errorf("%s: a %s is 100%% wide with padding %+v: %q", screen, n.Type, s.Padding, textOf(n))
			}
			for _, c := range n.Children {
				walk(c)
			}
		}
		walk(h.node())
	}
	h.waitFor("Pick an agent")
	check("no pane open")
	h.tap("codex")
	h.waitFor("This pane is not on screen at the desk")
	check("a pane with no frame")
	h.tap("Alerts")
	h.settle()
	check("no alerts")
}
