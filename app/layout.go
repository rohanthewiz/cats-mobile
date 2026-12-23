package catsapp

import (
	"fmt"
	"log"

	"github.com/rohanthewiz/grmob/comps"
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
// « hides the sidebar; the choice is stored (see store.SidebarHidden), so a
// person who reads panes full width unfolds into full width next time. With
// no pane open the sidebar is always drawn, hidden or not: an empty screen
// with only a » on it would be a dead end.
//
// The agent grid (agentgrid.go) is a mode over all three: it takes the whole
// window, so while it is up the shell draws SINGLE whatever the window is, with
// the grid where the tabs would be.
//
// # Peeking at a hidden sidebar
//
// With the sidebar hidden, » does not dock it. It slides the roster over the
// pane (a comps.Drawer), and a row picked there opens its pane and slides
// the roster away, so full width stays on:
//
//	SPLIT, sidebar hidden, peeking
//	┌───────────────────────────────┐
//	│ banner                        │
//	├──────────────┬────────────────┤
//	│        📌 ✕  │░░░░░░░░░░░░░░░░│  the roster at the docked sidebar's
//	│ tab screen   │░ pane, dimmed ░│  width, over the pane. A row opens
//	│  (roster)    │░░░░░░░░░░░░░░░░│  its pane and slides the roster out;
//	│              │░░░░░░░░░░░░░░░░│  ✕, a tap on the dimmed pane, back
//	├──────────────┤░░░░░░░░░░░░░░░░│  and Escape slide it out; 📌 docks
//	│ nav bar      │░░░░░░░░░░░░░░░░│  the sidebar (the stored mode too)
//	└──────────────┴────────────────┘
//
// Why » peeks rather than docks. Hiding the sidebar is a stored preference
// for reading panes full width, and what a person in that mode does with the
// roster is mostly switch panes. With » docking, a switch took three taps
// (», a row, «) and left the sidebar hidden only if the third was
// remembered. Now a switch takes two (», a row) and docking takes two (»,
// 📌), and docking is the rare one. The other choice was a second control
// in the pane header for the peek, beside a » that docks; that put two
// leading controls that both show the roster side by side.
//
// The panel is as wide as the docked sidebar (splitGeometry.Sidebar), so on a
// half-open book hinge it covers the left page, as the docked sidebar does.
// It is drawn over the detail side only, which in hidden mode is the whole
// width under the banner.
//
// The peek is a flag on Services (peeking), not a hook, for openPane's
// reason: the row that closes it calls OpenPane, which has no context. Every
// change that ends what it was drawn over clears it: OpenPane, ClosePane,
// SetSidebarHidden, and any pass where the sidebar is not hidden (a fold, a
// desk switch that drops the pane), so an unfold never finds an old peek
// open.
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
//	single, pane open        back closes the pane (as the pushed route's pop did)
//	agent grid               back closes it; with a tile open, the tile first
//	split, peeking           back slides the roster away (the Drawer's claim)
//	split, sidebar hidden    back docks the sidebar again
//	anything else            unclaimed: the platform default, leaving the app
//
// While peeking the pane makes no claim of its own, so the Drawer's is the
// only one. Compose would pick the Drawer's anyway (the later-composed
// handler wins), but a single claim leaves nothing to rank.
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
//
// The peek's comps.Drawer is drawn in every mode for the same reason. A
// Drawer puts its Content in a ZStack layer, so wrapping the pane only while
// the sidebar is hidden would move it under the ZStack on every «. The
// detail side is a Drawer whether the sidebar is docked or hidden, shut
// while docked, and a « or a peek changes only the Drawer's props and its
// panel's children:
//
//	Row ─┬─ "sidebar"  Column  Display none while hidden; the roster when docked
//	     ├─ "rule"     Box     Display none while hidden
//	     └─ "detail"   Column
//	                    └─ Drawer's ZStack
//	                        ├─ content layer ── the pane, at one path in every mode
//	                        └─ panel layer ──── shut while docked; the roster when hidden
//
// # Tabletop: the pane split at a horizontal hinge
//
// Half-open with the hinge running across the window (a Fold standing like a
// laptop, a Flip in Flex mode), the open pane puts its terminal above the
// hinge and its composer below it, on the half that lies on the table:
//
//	plain column            tabletop, keyboard down       tabletop, typing
//	┌──────────────┐        ┌──────────────────────┐      ┌──────────────────────┐
//	│ header       │        │ header               │      │ header               │
//	│ chrome       │        │ chrome               │      │ chrome               │
//	│ terminal     │        │ terminal             │ tap  │ terminal             │
//	│              │ fold ─▶├──────────────────────┤ ───▶ │ composer             │
//	│              │ half-  │ composer             │      ├──────────────────────┤
//	│ composer     │ open   │ (rest of the deck)   │ ◀─── │ keyboard             │
//	└──────────────┘        └──────────────────────┘ Back └──────────────────────┘
//
// The split is the pane's own (paneScreen), not a third shell arrangement:
// a horizontal hinge leaves the sidebar's width question alone (splitFor
// ignores it), and the same tabletop pane serves the split on a Fold's inner
// screen and the single layout on a Flip. paneHingeFor below is the geometry;
// paneScreen draws it.
//
// While someone is typing the pane goes back to the plain column. The
// software keyboard is about as tall as the lower half (a ~280dp landscape
// keyboard on the Fold 6's ~330dp), and the pane's column is
// core.KeyboardAware, so it shrinks by the keyboard's height. A terminal held
// to the hinge would then leave the composer ~50dp, under the keys, exactly
// when it is needed. The plain column gives the terminal the shrink instead,
// so the composer rides on top of the keyboard. Flex cannot express "pinned
// until the keyboard comes up": grmob's Compose column measures a fixed-height
// child first and gives what is left to the growers, so the pinned part never
// yields (FlexShrink has no proportional meaning there). So Go decides, from
// two facts it is told:
//
//	focus      core.OnFocus / OnBlur on the composer's text area. Arrives
//	           as the tap lands, before the keyboard starts to slide.
//	keyboard   core.Window.KeyboardUp (grmob's window record). Arrives as
//	           the slide starts, a bridge hop after the focus.
//
// "Typing" is the composer holding focus, unless the keyboard has been seen
// up during that focus and is down now:
//
//	        focus                   keyboard up
//	split ─────────▶ typing ──────────────────────▶ typing, seen up
//	  ▲                                               │         ▲
//	  │                         keyboard down (Back)  │         │ keyboard up (a tap
//	  │                                               ▼         │ on the field)
//	  │                                             split, focus kept
//	  │
//	  └── blur, or the record dropped, from any state
//
// Focus alone is not enough. Android's Back and the keyboard's own hide key
// put the keyboard away and leave focus in the field (the caret stays), and
// with focus alone the pane kept its plain column, terminal across the
// hinge, until focus left some other way (another pane, the pane closed, a
// fold). The keyboard alone is not enough either: it is reported a bridge hop
// later than the focus, so the split would stay under a rising keyboard for
// that long; and a host that never reports it (the browser, a shell older
// than the field) would leave the split up while typing, under a keyboard it
// cannot see. Hence "seen up": until the keyboard has been reported up once
// in this focus, a false says nothing, and focus rules as it did before the
// keyboard was reported at all.
//
// Services keeps where the focused composer is drawn (composerAt), not a
// flag, because a blur can go missing.
//
// On the 7.6" foldable emulator in tabletop, Gboard takes the whole lower
// half, from the hinge down. So with the keyboard up, the plain column's
// composer sits just above the hinge, on top of the keys.
//
// With a hardware keyboard on a Fold the soft one never comes up, so focus
// alone still draws the plain column while typing. That is the layout every
// posture drew before this one existed, so nothing breaks; the split is just
// not used while typing on a hardware keyboard.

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
// content may cross. A horizontal hinge (tabletop) does not move the sidebar
// either: the roster runs top to bottom and scrolls past it, and the pane
// splits itself at the hinge (paneHingeFor).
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

// sidebarPeek is what the split needs for the peek, the roster slid over a
// pane while the sidebar is hidden (see "Peeking at a hidden sidebar" above).
type sidebarPeek struct {
	// Open slides the roster over the detail. Read only while the sidebar
	// is hidden: a docked sidebar has nothing to peek at.
	Open bool
	// OnDismiss slides it away: ✕, a tap on the dimmed pane, back, Escape.
	OnDismiss func()
	// OnDock docks the sidebar again, from the 📌 in the panel's heading.
	OnDock func()
	// CloseRef names the panel's ✕, which the » focuses on opening so a
	// screen reader starts inside the panel and not on a node it hides.
	CloseRef *core.FocusRef
}

// splitView lays the sidebar and the detail side by side.
//
// The three children (sidebar, rule, detail) are present in every mode, in
// the same order, so hiding the sidebar is a style change on two of them and
// the detail is diffed in place (see "Why the split is hand-rolled" above).
//
// The roster is drawn once per pass: in the sidebar column while docked, in
// the peek's panel while hidden. Drawing it in both would run each tab's
// hooks twice in one pass, in the same scope, which shifts every slot after
// the first copy's. Its state is safe either way, because it lives in the
// tab's scope (tabColumn renders into ctx.Scope("tab:"+key)), not at a place
// in the tree. Moving it costs only what a native list keeps, such as its
// scroll offset, and the Display none it had while hidden cost that too:
// both natives drop a node that is not displayed.
//
// In hidden mode the shut panel is composed off screen, with the roster in
// it, so that it has something to slide in with. A handful of rows is
// cheap. Leaving the roster out while shut would make the panel slide out
// empty after a pick.
//
// The sidebar has a fixed width and FlexShrink 0, so a wide terminal in the
// detail scrolls sideways inside its own box instead of squeezing the roster.
// The detail grows into the rest from a zero basis: its content's natural
// width (an 80-column grid) must not be what sizes it.
func splitView(ctx *core.Context, geo splitGeometry, sidebarHidden bool, roster, detail core.View, peek sidebarPeek) core.View {
	theme := ctx.Theme()
	hide := core.MaybeProp(sidebarHidden, core.Display(core.DisplayNone))
	docked, peeked := roster, core.View(nil)
	var pin core.View
	if sidebarHidden {
		docked, peeked = nil, roster
		pin = headerAction("📌", "Keep the sidebar open", peek.OnDock)
	}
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
			docked,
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
			comps.Drawer{
				Open:      sidebarHidden && peek.Open,
				OnDismiss: peek.OnDismiss,
				// No drawn title: the tab screen's own header sits right
				// under the heading row and names what is in the panel.
				// The landmark is named through PanelStyle instead.
				Actions:    []core.View{pin},
				Body:       peeked,
				Content:    detail,
				CloseLabel: "Close the sidebar",
				CloseRef:   peek.CloseRef,
				Width:      layoutLength(geo.Sidebar),
				PanelStyle: []core.StyleProp{
					core.AccessibilityLabel("Sidebar"),
					// The docked sidebar's box: no inset and no gap, so
					// the roster in the panel lines up with the roster
					// beside the pane.
					core.Padding(0),
					core.Gap(0),
				},
				// The ZStack is the detail column's one child and takes
				// all of it. FlexBasis 0 and MinHeight 0 for the browser,
				// as on paneParts' columns: the terminal's grid must not
				// be what sizes the stack.
				Style: []core.StyleProp{
					core.FlexGrow(1),
					core.FlexBasis("0"),
					core.MinHeight("0"),
				},
			},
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

// paneHinge is where a horizontal hinge crosses the open pane: the
// tabletop split (see "Tabletop" in the file comment). The zero value means
// no hinge to line up with, and the pane draws its plain column.
type paneHinge struct {
	// Above is the distance from the pane's top edge down to the hinge, in
	// layout units: the height the header, chrome and terminal are given.
	Above float64
	// Seam is the hinge's own height when it hides pixels (a seam between
	// two panels), left empty between the halves. Zero on a folding OLED,
	// whose hinge is a line.
	Seam float64
}

// split reports whether there is a hinge to split the pane at.
func (h paneHinge) split() bool { return h.Above > 0 }

// The least each half of a tabletop pane must get for the split to be worth
// drawing, in layout units. Above: the ~36dp header, the ~40dp facts strip
// and enough terminal (~6 rows at fontGrid) to read an agent's question.
// Below: the composer (a two-row text area over a row of buttons, ~100dp)
// with a margin for a larger font scale. A hinge closer to an edge than that
// is not lined up with; the plain column is drawn instead, as for a window
// with no hinge at all.
const (
	hingeMinAbove = 160.0
	hingeMinBelow = 120.0
)

// paneHingeFor resolves where a horizontal hinge falls in the open pane.
//
// It follows comps.TwoPane's horizontal-fold rule (rule 2). Fold bounds are
// in window coordinates and the pane's top is not the window's, so the
// pane's own origin is subtracted:
//
//	window top ─┬─ Insets.Top          the status bar; comps.Screen's SafeArea
//	pane top   ─┤                      (the banner, when up, would sit here)
//	            │  Above = Fold.Y − Insets.Top
//	hinge      ─┼─ Fold.Bounds.Y       (+ Fold.Bounds.Height, the seam)
//	            │  below = Height − Insets.Bottom − (Fold.Y + Fold.Height)
//	pane bottom ┘
//
// In both arrangements the pane starts right under the safe area: in the
// single layout it is the shell's whole body, and in the split the detail
// column spans the shell's height. The one thing that can sit above it is the
// connection banner, whose height Go does not know (it is wrapped text), so
// with the banner up (bannerUp) there is no hinge: the plain column is
// right while the socket is down, and the split returns with the connection.
//
// Only a separating fold counts, as for the sidebar. That covers tabletop
// (a half-open hinge always separates) and a dual-screen seam held sideways
// (flat, but separating and occluding, with pixels missing under it), and
// leaves a flat Fold's crease alone, which the panel says content may
// cross.
func paneHingeFor(win core.Window, bannerUp bool) paneHinge {
	if bannerUp {
		return paneHinge{}
	}
	f, ok := win.SeparatingFold()
	if !ok || f.Orientation != core.FoldHorizontal {
		return paneHinge{}
	}
	above := f.Bounds.Y - win.Insets.Top
	below := win.Height - win.Insets.Bottom - (f.Bounds.Y + f.Bounds.Height)
	if above < hingeMinAbove || below < hingeMinBelow {
		return paneHinge{}
	}
	var seam float64
	if f.Occluding && f.Bounds.Height > 0 {
		seam = f.Bounds.Height
	}
	return paneHinge{Above: above, Seam: seam}
}

// paneFold is what the shell tells the open pane about a horizontal hinge.
// The shell decides and the pane draws: the pane does not know which
// arrangement it is in, and the focus record lives on Services (composerAt).
type paneFold struct {
	// Hinge is where to split the pane. Zero for the plain column: no
	// hinge, the banner up, or someone typing (composingAt).
	Hinge paneHinge
	// OnComposerFocus hears the composer's text area gain (true) and lose
	// (false) input focus. Nil is allowed and ignores both.
	OnComposerFocus func(focused bool)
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
//
// It also slides the peek away: a row picked in the peek's panel lands here,
// and the pane it opens is what the person wanted to see.
//
// With the agent grid up, a tile opens over it, and any other pane closes it.
// That is a notification tap. Opening it over the grid would mean a tile for it,
// and with them all taken, that is some other agent gone from the grid the
// person comes back to.
func (s *Services) OpenPane(pane uint32, pub string) {
	ref := paneRef{Endpoint: s.Conn.Info().Endpoint.ID, Pane: pane, Pub: pub}
	tile := s.hasTile(pane)
	s.paneMu.Lock()
	s.openPane = ref
	s.peeking = false
	if !tile {
		s.grid = gridPlace{}
	}
	s.paneMu.Unlock()
	s.render()
}

// ClosePane returns to the roster, or to the agent grid when that is up. Only
// the single layout offers it: in the split the roster is already on screen, and
// the pane stays until another row is picked.
func (s *Services) ClosePane() {
	s.paneMu.Lock()
	s.openPane = paneRef{}
	s.peeking = false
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
//
// Either way the peek ends: docking puts the roster beside the pane, and
// hiding starts from the pane alone.
func (s *Services) SetSidebarHidden(hidden bool) {
	if err := s.Store.SetSidebarHidden(hidden); err != nil {
		log.Printf("layout: storing the sidebar mode: %v", err)
	}
	s.paneMu.Lock()
	s.peeking = false
	s.paneMu.Unlock()
	s.render()
}

// SetPeek slides the roster over the open pane (true) or away (false). See
// "Peeking at a hidden sidebar" in the file comment. Only the hidden
// sidebar's » opens it; peekOpen ignores it anywhere else.
func (s *Services) SetPeek(open bool) {
	s.paneMu.Lock()
	s.peeking = open
	s.paneMu.Unlock()
	s.render()
}

// peekOpen reports whether the peek is open this pass. hidden is whether
// the shell is drawing the split with the sidebar hidden. Anywhere else (the
// sidebar docked, the single layout, no pane) a peek left open is forgotten,
// so a fold, an unfold or a desk switch never brings back an old one. The
// shell asks once per pass, as it asks composingAt.
func (s *Services) peekOpen(hidden bool) bool {
	s.paneMu.Lock()
	defer s.paneMu.Unlock()
	if !hidden {
		s.peeking = false
	}
	return s.peeking
}

// --- the composer's focus (tabletop) ----------------------------------------------

// composerAt is a place the open pane's composer can be drawn: which pane,
// in which arrangement. The zero value is no pane at all.
//
// # Why a place and not a flag
//
// The tabletop split steps aside while the composer holds focus, and focus
// arrives as OnFocus / OnBlur edges from the host. The blur is not reliable.
// A text area that leaves the screen while focused (another pane picked, the
// pane closed, a fold moving the pane between arrangements) is torn down
// natively, and its blur, if the host sends one at all, carries a callback
// the pass that dropped the field has already unregistered. Seen on the
// emulator: focus a pane's composer, pick another pane, pick the first again,
// and a plain "composing" flag left it unsplit with nobody typing.
//
// Recording where the focused composer was drawn turns that into something
// the shell can check on every pass. If the open pane, or the arrangement it
// sits in, is not the one recorded, the text area that had focus is no longer
// on screen (each arrangement puts the pane at a different place in the tree,
// so the hosts rebuild it), and so it cannot hold focus now. The record is
// dropped, and a blur that turns up late finds nothing to clear.
type composerAt struct {
	Scope  string
	Layout shellLayout
}

// composerFocusedAt reports whether the composer drawn at at holds focus,
// and forgets a record of a composer that is no longer drawn there. See
// composerAt. The shell asks composingAt, which adds the keyboard; this is
// the focus half alone.
func (s *Services) composerFocusedAt(at composerAt) bool {
	s.paneMu.Lock()
	defer s.paneMu.Unlock()
	return s.composerFocusedAtLocked(at)
}

// composingAt reports whether someone is typing into the composer drawn at
// at, which is when the tabletop split steps aside: the composer holds focus
// and the keyboard has not been put away since it was seen up (the state
// diagram under "Tabletop" in the file comment). keyboardUp is the window
// record's core.Window.KeyboardUp for this pass.
//
// The shell calls it once per pass with where the open pane is drawn (zero
// with none open), which is what keeps the focus record honest (see
// composerAt) and what lets it see the keyboard at every report: the window
// record re-renders the shell whenever KeyboardUp changes. It reads the
// keyboard as a level, not as edges between passes, so a report the passes
// coalesced cannot leave the split under a keyboard that is up: an up
// keyboard means typing on any pass that sees it.
func (s *Services) composingAt(at composerAt, keyboardUp bool) bool {
	s.paneMu.Lock()
	defer s.paneMu.Unlock()
	if !s.composerFocusedAtLocked(at) {
		return false
	}
	if keyboardUp {
		s.keyboardSeen = true
		return true
	}
	// Down, with focus held. Before the keyboard has been seen up this says
	// nothing (it has not risen yet, or this host never reports it), and
	// focus rules. After, it was put away with the caret left in the field.
	return !s.keyboardSeen
}

// composerFocusedAtLocked is composerFocusedAt with paneMu held. Dropping
// the record drops what was seen of the keyboard with it: that belonged to
// the focus being forgotten.
func (s *Services) composerFocusedAtLocked(at composerAt) bool {
	if s.composer != at {
		s.composer = composerAt{}
		s.keyboardSeen = false
		return false
	}
	return at.Scope != ""
}

// setComposerFocus records a focus edge from the composer drawn at at. A
// blur clears only its own record: one from a composer that has since been
// replaced (late, see composerAt) must not clear the record of the composer
// that took focus after it.
//
// Either edge starts the keyboard's story over (keyboardSeen): a new focus
// has not brought its keyboard up yet, and a blur has nothing left to type
// into.
func (s *Services) setComposerFocus(at composerAt, focused bool) {
	s.paneMu.Lock()
	switch {
	case focused:
		s.composer = at
		s.keyboardSeen = false
	case s.composer == at:
		s.composer = composerAt{}
		s.keyboardSeen = false
	}
	s.paneMu.Unlock()
}

// render asks the render loop for a pass. A tap already gets one on its way
// out of the dispatch; a host event (the notification tap) does not, and
// this is the call that covers it. Nil before Bind, which no caller reaches.
func (s *Services) render() {
	if s.requestRender != nil {
		s.requestRender()
	}
}
