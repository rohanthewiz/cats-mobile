package catsapp

import (
	"fmt"
	"log"

	"github.com/rohanthewiz/grmob/core"
)

// Adaptive layout: one shell for a phone, a foldable folded or unfolded, a
// tablet and a browser window. Built for the Galaxy Z Fold, whose two screens
// are the two cases this file exists to tell apart:
//
//	cover screen  ~370dp wide   compact      the phone layout
//	inner screen  ~700-820dp    medium       sidebar beside the pane
//
// # The three arrangements
//
//	SINGLE (compact)            SPLIT, sidebar docked             SPLIT, sidebar hidden
//	┌──────────────┐            ┌─────────────┬────────────────┐  ┌───────────────────────────┐
//	│ banner       │            │ banner (spans both sides)    │  │ banner                    │
//	├──────────────┤            ├─────────────┬────────────────┤  ├───────────────────────────┤
//	│ tab screen   │ tap a row  │ tab screen  │ « pane header  │  │ » pane header             │
//	│  (roster)    │ ─────────▶ │  (roster,   │   chrome       │  │   chrome                  │
//	│              │ the pane   │  open row   │   terminal     │  │   terminal, every column  │
//	│              │ covers it, │  tinted)    │                │  │   the screen has          │
//	├──────────────┤ ‹ returns  ├─────────────┤   composer     │  │   composer                │
//	│ nav bar      │            │ nav bar     │                │  │                           │
//	└──────────────┘            └─────────────┴────────────────┘  └───────────────────────────┘
//
// « hides the sidebar and » brings it back; the choice is stored (see
// store.SidebarHidden), so a person who reads panes full width unfolds into
// full width next time. With no pane open the sidebar is always drawn, hidden
// or not: an empty screen with only a » on it would be a dead end.
//
// # One state, every layout
//
// The open pane is not a route on the Navigator stack, as it used to be. It is
// one value on Services (openPane) that every layout reads, which is what makes
// folding and unfolding free:
//
//	open pane ──▶ folded:    the pane, full screen, ‹ closes it
//	          └─▶ unfolded:  the pane beside the roster (or alone)
//
// A pushed route could not do this. Unfolding with a pane pushed would leave
// the pushed screen covering the split; folding with a pane in the split
// would have to push one. Both would need navigation driven from a window
// effect, and both would drop the reply draft with the discarded frame. Here a
// fold changes only which arrangement draws the same value, and the draft
// lives in a scope keyed by the pane, which no layout owns.
//
// What the Navigator still holds is everything else that is pushed (the pair
// screen under More). Those cover the whole window in any layout, and system
// back pops them as before.
//
// # Back
//
// Android's system back is claimed with core.OnBack where it has a meaning:
//
//	single, pane open     back closes the pane (as the pushed route's pop did)
//	split, sidebar hidden back brings the sidebar back
//	anything else         unclaimed: the platform default, leaving the app
//
// iOS has no system back; the header's leading control does the same job on
// every platform.
//
// # Why the split is hand-rolled rather than comps.TwoPane
//
// TwoPane decides the same question this file does and lines its split up
// with a hinge the same way (splitFor follows its rules). It cannot hide a
// pane, though: the only way to give its Second the whole width is to stop
// rendering the TwoPane, which moves the pane view to a different place in
// the tree. Every host then rebuilds it natively, so hiding the sidebar would
// throw away the terminal's scroll position and drop the software keyboard
// mid-reply. The row below keeps all three children in place in every mode
// and only marks the sidebar Display none, so the pane view never moves.

// shellLayout is the arrangement the window calls for.
type shellLayout int

const (
	// layoutSingle shows one thing at a time: the tabs, or an open pane
	// over them. A phone, a folded foldable, a phone in landscape.
	layoutSingle shellLayout = iota
	// layoutSplit shows the tabs as a sidebar beside the pane. An unfolded
	// foldable, a tablet, a desktop browser window.
	layoutSplit
)

// layoutFor picks the arrangement from the window record.
//
// Both size classes have to clear compact, not just the width. A phone in
// landscape is 800-930dp wide and so has a medium or expanded *width*, but
// only ~400dp of height, and a sidebar on that screen leaves a pane a handful
// of terminal rows high. Height is what tells the two apart: Material's
// compact height ends at 480dp, under every foldable's inner screen in either
// orientation and over every phone held sideways.
//
// The size classes, not the raw width, are what this branches on, as
// hooks.UseWindow recommends: the report changes on every pixel of a window
// drag in a browser, and the layout only needs to change when a bucket does.
//
// Before a host reports (headless tests, the first frame of a cold start) the
// record is zero and both classes read compact, so the phone layout is the
// default: the safest one to draw into a window of unknown size.
func layoutFor(win core.Window) shellLayout {
	if win.WidthClass() == core.SizeCompact || win.HeightClass() == core.SizeCompact {
		return layoutSingle
	}
	return layoutSplit
}

// The sidebar's width when no hinge decides it, in layout units (dp on
// Android). The target is a phone's roster width less the margin a list does
// not need beside a pane; the two shares bound it on screens far from a
// foldable's, so a small tablet still leaves the pane more than half and a
// desktop browser does not stretch the roster across a third of a monitor.
//
//	Z Fold 6 inner, portrait   ~707dp → 45% cap  → ~318dp sidebar, ~388dp pane
//	Z Fold 6 inner, landscape  ~823dp → target   →  320dp sidebar, ~502dp pane
//	tablet, landscape          1280dp → 28% floor → ~358dp sidebar
const (
	sidebarTarget   = 320.0
	sidebarMinShare = 0.28
	sidebarMaxShare = 0.45
)

// splitGeometry is the resolved width of each part of the split.
type splitGeometry struct {
	// Sidebar is the docked sidebar's width.
	Sidebar float64
	// Rule is the width between the sidebar and the pane: a hairline
	// normally, the hinge's own width when the hinge hides pixels.
	Rule float64
	// OnHinge reports that Sidebar was taken from a separating hinge rather
	// than from the target width.
	OnHinge bool
}

// splitFor resolves the split for a window. A separating vertical hinge
// decides the sidebar's width outright: half-open like a book, the roster is
// the left page and the pane the right, and a split anywhere else would put
// content on the crease. Otherwise the target width, clamped to the shares.
//
// The hinge rules are comps.TwoPane's, so the two agree on any device: fold
// bounds are in window coordinates, and the split starts at the left inset
// (comps.Screen's SafeArea), so that is subtracted; a hinge that leaves either
// side no room is ignored rather than honoured with a zero-width pane.
//
// A flat Z Fold reports its fold as not separating (the inner screen is one
// continuous panel) and so gets the target width, not the hinge: a 50/50
// split would cost the terminal ~35dp of columns for a crease the panel says
// content may cross. A horizontal hinge (tabletop) is not split around
// either; sidebar and pane both run top to bottom, and each scrolls past it.
func splitFor(win core.Window) splitGeometry {
	const hairline = 1.0
	originX := win.Insets.Left
	if f, ok := win.SeparatingFold(); ok && f.Orientation == core.FoldVertical {
		lead := f.Bounds.X - originX
		if lead > 0 && f.Bounds.X+f.Bounds.Width < win.Width {
			rule := hairline
			if f.Occluding && f.Bounds.Width > rule {
				rule = f.Bounds.Width
			}
			return splitGeometry{Sidebar: lead, Rule: rule, OnHinge: true}
		}
	}
	usable := win.Width - win.Insets.Left - win.Insets.Right
	width := sidebarTarget
	if lo := usable * sidebarMinShare; width < lo {
		width = lo
	}
	if hi := usable * sidebarMaxShare; width > hi {
		width = hi
	}
	return splitGeometry{Sidebar: width, Rule: hairline}
}

// splitView lays the sidebar and the detail side by side.
//
// The three children (sidebar, rule, detail) are present in every mode, in
// the same order, so hiding the sidebar is a style change on two of them and
// the detail is diffed in place (see "Why the split is hand-rolled" above).
// A hidden sidebar's hooks still run every pass, because the shell builds it
// either way, which also keeps its tab's state.
//
// The sidebar has a fixed width and FlexShrink 0, so a wide terminal in the
// detail scrolls sideways inside its own box instead of squeezing the roster.
// The detail grows into the rest from a zero basis: its content's natural
// width (an 80-column grid) must not be what sizes it.
func splitView(ctx *core.Context, geo splitGeometry, sidebarHidden bool, sidebar, detail core.View) core.View {
	theme := ctx.Theme()
	hide := core.MaybeProp(sidebarHidden, core.Display(core.DisplayNone))
	return core.Row(
		core.FlexGrow(1),
		core.AlignItemsProp(core.AlignItemsStretch),
		core.Gap(0),
		core.Padding(0),
		core.Keyed("sidebar", core.Column(
			core.Width(layoutLength(geo.Sidebar)),
			core.FlexShrink(0),
			core.Gap(0),
			core.Padding(0),
			hide,
			sidebar,
		)),
		core.Keyed("rule", core.Box(
			core.Width(layoutLength(geo.Rule)),
			core.FlexShrink(0),
			core.Padding(0),
			core.BackgroundColor(theme.Colors.BorderColor()),
			core.AccessibilityHidden(),
			hide,
		)),
		core.Keyed("detail", core.Column(
			core.FlexGrow(1),
			core.FlexBasis("0"),
			core.Gap(0),
			core.Padding(0),
			detail,
		)),
	)
}

// layoutLength formats a length in layout units as the dimension string
// Width takes. "px" is grmob's spelling for a layout unit on every host (dp on
// Android, points on iOS). Two decimals, as comps.TwoPane writes them: dp
// conversion yields values like 352.57142857, and the extra digits would only
// make the patch stream noisier.
func layoutLength(v float64) string {
	return fmt.Sprintf("%.2fpx", v)
}

// detailPlaceholder fills the detail side before any pane is open.
func detailPlaceholder(ctx *core.Context) core.View {
	return core.Column(
		core.FlexGrow(1),
		core.Justify(core.JustifyCenter),
		core.Padding(0),
		core.BackgroundColor(ctx.Theme().Colors.Background),
		emptyNote(ctx, "Pick an agent or a plugin to watch its pane here."),
	)
}

// --- the open pane ---------------------------------------------------------------

// paneRef names the pane the shell shows.
type paneRef struct {
	// Endpoint is the id of the desk the pane was opened on. A handle like
	// "w1:p3" means nothing on another desk, so switching desks (More)
	// closes the pane by making this stop matching, with no hook into the
	// switch itself. See OpenedPane.
	Endpoint string
	Pane     uint32
	Pub      string
}

// scope is the context scope the pane's screen state lives in: the reply
// draft and which confirmation is open. Keyed by desk and pane so each pane
// keeps its own draft, and nothing about the layout is in the key, so a fold
// or a sidebar toggle finds the same draft.
func (r paneRef) scope() string { return "pane:" + r.Endpoint + "/" + r.Pub }

// OpenPane shows a pane: full screen when folded, beside the roster when
// unfolded. The one way any screen opens a pane, so the layout decision is
// made in one place (the shell) and not at every row.
//
// Safe from any goroutine: a notification tap calls it from a host event.
func (s *Services) OpenPane(pane uint32, pub string) {
	ref := paneRef{Endpoint: s.Conn.Info().Endpoint.ID, Pane: pane, Pub: pub}
	s.paneMu.Lock()
	s.openPane = ref
	s.paneMu.Unlock()
	s.render()
}

// ClosePane returns to the roster. Only the single layout offers it: in the
// split the roster is already on screen, and the pane stays until another
// row is picked.
func (s *Services) ClosePane() {
	s.paneMu.Lock()
	s.openPane = paneRef{}
	s.paneMu.Unlock()
	s.render()
}

// OpenedPane is the pane to show, if any. A pane opened on a desk other than
// the one the connection now points at reads as none.
//
// The connection is read outside paneMu so the two locks are never held
// together, whatever order another caller takes them in.
func (s *Services) OpenedPane() (paneRef, bool) {
	s.paneMu.Lock()
	ref := s.openPane
	s.paneMu.Unlock()
	if ref.Pub == "" || ref.Endpoint != s.Conn.Info().Endpoint.ID {
		return paneRef{}, false
	}
	return ref, true
}

// SetSidebarHidden switches the unfolded layout between the docked sidebar
// and the full-width pane, and remembers the choice. A store failure is
// logged and otherwise ignored: the toggle still works for this run (the
// store's cache is written first), and only the relaunch forgets it, which
// is not worth interrupting the person over.
func (s *Services) SetSidebarHidden(hidden bool) {
	if err := s.Store.SetSidebarHidden(hidden); err != nil {
		log.Printf("layout: storing the sidebar mode: %v", err)
	}
	s.render()
}

// render asks the render loop for a pass. A tap already gets one on its way
// out of the dispatch; a host event (the notification tap) does not, and
// this is the call that covers it. Nil before Bind, which no caller reaches.
func (s *Services) render() {
	if s.requestRender != nil {
		s.requestRender()
	}
}
