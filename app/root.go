package catsapp

import (
	"github.com/rohanthewiz/cats-mobile/internal/catsclient"
	"github.com/rohanthewiz/cats/wire"
	"github.com/rohanthewiz/grmob/comps"
	"github.com/rohanthewiz/grmob/core"
	"github.com/rohanthewiz/grmob/hooks"
)

// App is the root view grmob renders. Registered with the mobile bridge in
// register.go's init.
//
// Two wrappers, in this order:
//
//	WithTheme    the server's palette once the `theme` message lands, the
//	             dark fallback before
//	  Navigator  the route stack, seeded with the shell
//
// The theme is outside the Navigator so a pushed pane screen wears it too.
func App(ctx *core.Context) core.View {
	services := Get()
	// Wires ctx.RequestRender and dials the active endpoint. Idempotent:
	// this runs on every pass, and only the first does anything.
	services.Bind(ctx)

	var serverTheme *wire.Theme
	services.Conn.Read(func(s *catsclient.Session) { serverTheme = s.Theme })
	return core.WithTheme(themeFor(serverTheme), core.Navigator(shell))
}

// tab is one entry in the bottom navigation.
type tab struct {
	// Key names the tab's context scope. Stable and distinct: the scope is
	// where the tab's hook slots live.
	Key    string
	Glyph  string
	Label  string
	Screen func(*core.Context) core.View
}

// tabs is the bottom nav, in order. Agents first because it is the product:
// "see what every agent is doing". Windows is how the phone chooses what to
// look through; Alerts is what the desk wanted the phone to know; More is
// the plumbing.
var tabs = []tab{
	{Key: "agents", Glyph: "🐾", Label: "Agents", Screen: agentsScreen},
	{Key: "windows", Glyph: "🪟", Label: "Windows", Screen: windowsScreen},
	{Key: "alerts", Glyph: "🔔", Label: "Alerts", Screen: alertsScreen},
	{Key: "more", Glyph: "☰", Label: "More", Screen: moreScreen},
}

// shell is the Navigator's root route.
//
// Until the phone has paired, the shell IS the pair screen: there is no
// session to show tabs over, and a pair screen pushed as a frame would
// invite backing out of it into an empty app. Once an endpoint exists the
// shell is one of three arrangements of the same two things, the tabs and
// the open pane, with a connection banner across the top whenever the socket
// is not up. Which arrangement is layout.go's decision, from the window:
//
//	folded / phone     the tabs over the bottom bar; an open pane covers them
//	unfolded           the tabs as a sidebar beside the pane, or the pane alone
//	agent grid up      the grid; an open tile covers it
//
// Hand-rolled rather than core.TabView for church_mobile's reasons: TabView
// is a top bar on the natives, the WASM runtime does not implement its
// selection, and it drops per-tab state on switch. Each tab renders into its
// own ctx.Scope so an unrendered tab keeps its state.
func shell(ctx *core.Context) core.View {
	// Hooks first, unconditionally, before the branch below.
	selected := core.NewState(ctx, 0)
	// The window's size and fold. Subscribing is what re-renders the shell
	// when the device folds, unfolds or bends, so the arrangement follows
	// the glass with nothing else to wire.
	win := hooks.UseWindow(ctx)
	// The peek's two focus targets (layout.go, "Peeking at a hidden
	// sidebar"): the panel's ✕, focused as the » slides the roster in, and
	// the », focused again as it slides out. Hooks, so here with the rest,
	// although only the split draws either.
	peekClose := core.UseFocusRef(ctx)
	peekLead := core.UseFocusRef(ctx)
	services := Get()
	// The root route's context is the one a notification tap clears the
	// stack on (Services.openFromNotification). Recorded before the branch
	// so it is there from the very first pass.
	services.SetNavigator(ctx)

	if !services.Paired() {
		return pairScreen(ctx.Scope("pair"))
	}

	index := selected.Get()
	if index < 0 || index >= len(tabs) {
		index = 0
	}
	active := tabs[index]
	open, hasOpen := services.OpenedPane()
	// Built before the body because whether it is up decides the tabletop
	// split: the banner's height is unknown to Go, so with it above the pane
	// the hinge cannot be lined up with (paneHingeFor). Nil while connected,
	// which is when the split applies.
	banner := connectionBanner(ctx, services.Conn)
	layout := layoutFor(win)

	// The agent grid (agentgrid.go) covers the split's sidebar as well, so with
	// it up the rest of the shell is the single arrangement in any window; only
	// the number of tiles follows the real one.
	//
	// The connection is told on every pass what this one shows, and passes on
	// what changed. An open pane is asked for whether or not the desk has it on
	// screen: it usually does not, and when it does it can stop at any moment.
	gridUp, room := services.GridUp(), layout
	var grid catsclient.AgentGrid
	switch {
	case gridUp:
		layout = layoutSingle
		grid = catsclient.AgentGrid{Tiles: gridTilesFor(room), Open: open.Pane}
	case hasOpen:
		grid = catsclient.OnePane(open.Pane)
	}
	services.Conn.WantGrid(grid)

	// The tabletop split (layout.go, "Tabletop"). One answer for both
	// arrangements: the pane starts under the safe area in the split's
	// detail column and in the single layout alike. The split steps aside
	// while someone is typing: the composer holds focus and the keyboard
	// has not been put away (win.KeyboardUp). That is checked against where
	// the pane is drawn this pass, on every pass, so a focus record whose
	// text area has left the screen is dropped (composerAt). Called with no
	// pane open too: that is the pass that forgets a closed pane's record.
	var at composerAt
	if hasOpen {
		at = composerAt{Scope: open.scope(), Layout: layout}
	}
	fold := paneFold{OnComposerFocus: func(focused bool) { services.setComposerFocus(at, focused) }}
	if !services.composingAt(at, win.KeyboardUp) {
		fold.Hinge = paneHingeFor(win, banner != nil)
	}

	// The stored sidebar mode applies only to the split, and only while
	// there is a pane to give the width to; with none, the sidebar is the
	// whole point of the screen.
	hidden := layout == layoutSplit && hasOpen && services.Store.SidebarHidden()
	// Asked on every pass, whatever the arrangement: a pass that draws no
	// hidden sidebar (docked, folded, no pane) is what forgets a peek left
	// open, so an unfold never brings an old one back.
	peeking := services.peekOpen(hidden)

	var body core.View
	switch {
	case layout == layoutSplit:
		dock := func() { services.SetSidebarHidden(false) }
		detail := detailPlaceholder(ctx)
		if hasOpen {
			lead := paneLead{Glyph: "«", Label: "Hide the sidebar",
				OnTap: func() { services.SetSidebarHidden(true) }}
			var back func()
			if hidden {
				// » peeks; the 📌 in the panel and back dock. See "Peeking
				// at a hidden sidebar" in layout.go for why.
				lead = paneLead{Glyph: "»", Label: "Show the sidebar", FocusRef: peekLead,
					OnTap: func() {
						services.SetPeek(true)
						core.Focus(peekClose)
					}}
				// Back docks only with the panel shut. While it is open the
				// Drawer claims back to slide it away, and the pane claims
				// nothing, so there is one claim to find.
				if !peeking {
					back = dock
				}
			}
			detail = openPaneView(ctx, open, lead, back, fold)
		}
		body = splitView(ctx, splitFor(win), hidden,
			tabColumn(ctx, active, index, selected.Set), detail,
			sidebarPeek{
				Open: peeking,
				OnDismiss: func() {
					services.SetPeek(false)
					core.Focus(peekLead)
				},
				OnDock:   dock,
				CloseRef: peekClose,
			})
	case hasOpen:
		lead := paneLead{Glyph: "‹", Label: "Back", OnTap: services.ClosePane}
		if gridUp {
			lead.Label = "Back to the grid"
		}
		body = openPaneView(ctx, open, lead, services.ClosePane, fold)
	case gridUp:
		body = gridScreen(ctx.Scope("grid"), win, room, paneHingeFor(win, banner != nil))
	default:
		body = tabColumn(ctx, active, index, selected.Set)
	}

	return comps.Screen{
		Fill: true,
		Children: []core.View{
			banner,
			body,
		},
		Style: []core.StyleProp{
			core.Gap(0),
			core.PaddingHorizontal(0),
			core.PaddingVertical(0),
			core.BackgroundColor(ctx.Theme().Colors.Background),
		},
	}
}

// tabColumn is the phone app: the selected tab's screen above the bottom
// bar. On a phone it is the whole shell; unfolded it is the sidebar.
//
// FlexGrow(1) on the content box is what pushes the nav bar to the bottom
// edge: the box claims the leftover height. The column grows too, so it
// fills the shell (single) or the sidebar's full height (split).
func tabColumn(ctx *core.Context, active tab, index int, onSelect func(int)) core.View {
	return core.Column(
		core.FlexGrow(1),
		core.Gap(0),
		core.PaddingHorizontal(0),
		core.PaddingVertical(0),
		core.BackgroundColor(ctx.Theme().Colors.Background),
		core.Box(
			core.FlexGrow(1),
			core.Overflow("hidden"),
			active.Screen(ctx.Scope("tab:"+active.Key)),
		),
		navBar(ctx, index, onSelect),
	)
}

// openPaneView renders the open pane in its own scope, keyed by the pane.
//
// The scope holds the pane screen's hook state (the draft), and is the same
// in every layout, so a fold keeps the draft. The Keyed wrapper gives each
// pane its own identity in the tree: switching panes in the split puts a
// different pane in the same position, and without a key every host would
// diff one into the other in place and carry the first pane's terminal
// scroll offset over to the second. (A pushed route got this from the
// Navigator's frame key; the pane is no longer a route.)
//
// fold is what the pane needs to know about a horizontal hinge; see
// paneFold.
func openPaneView(ctx *core.Context, open paneRef, lead paneLead, back func(), fold paneFold) core.View {
	return core.Keyed(open.scope(),
		paneScreen(ctx.Scope(open.scope()), open.Pane, open.Pub, lead, back, fold))
}

// connectionBanner is the strip under the status bar that says why the
// screen might be stale. Nil (no node at all) while connected.
//
// The hard stops get their own wording because each asks the user for a
// different thing: a changed certificate is the one that deserves alarm and
// a "forget device" path, and first the innocent reading, that the desk moved
// and another machine now answers at its old address; a refused credential
// wants a fresh QR; a protocol mismatch wants an app update. Reconnecting gets
// a "Retry" that resets the backoff ladder.
func connectionBanner(ctx *core.Context, conn *Connection) core.View {
	info := conn.Info()
	switch info.Status {
	case StatusConnected:
		return nil
	case StatusConnecting:
		return noticeStrip(ctx, "Connecting to "+info.Endpoint.Label()+"…", "", nil)
	case StatusReconnecting:
		return noticeStrip(ctx, "Reconnecting… showing the last known state", "Retry", conn.Retry)
	case StatusCertMismatch:
		return noticeStrip(ctx,
			"This is not the server you paired with: its certificate changed ("+
				shortFingerprint(info.CertSeen)+"). If the desk moved to another address, edit it under More. "+
				"Forget the device and pair again only if you trust this one.",
			"", nil)
	case StatusUnauthorized:
		return noticeStrip(ctx, "The desk no longer recognises this phone. Pair again from More.", "", nil)
	case StatusVersionMismatch:
		return noticeStrip(ctx, "This app is too old for that server. Update the app.", "", nil)
	default:
		return noticeStrip(ctx, "Not connected.", "Connect", conn.Retry)
	}
}

// navBar draws the four destinations. The selected one takes the theme's
// Primary ink; the rest are muted.
func navBar(ctx *core.Context, selected int, onSelect func(int)) core.View {
	theme := ctx.Theme()
	items := []core.PropsAndChildren{
		core.BackgroundColor(theme.Colors.Background),
		core.Justify(core.JustifyAround),
		core.AlignItemsProp(core.AlignItemsCenter),
		core.PaddingHorizontal(4),
		core.PaddingVertical(2),
		core.Gap(0),
	}
	for i, t := range tabs {
		active := i == selected
		ink := theme.Colors.TextSecondary
		if active {
			ink = theme.Colors.Primary
		}
		index := i
		items = append(items, core.Keyed(t.Key, core.Box(
			core.OnClick(func() { onSelect(index) }),
			core.FlexGrow(1),
			core.AlignItemsProp(core.AlignItemsCenter),
			core.PaddingVertical(2),
			core.AccessibilityLabel(navLabel(t.Label, active)),
			core.Column(
				core.AlignItemsProp(core.AlignItemsCenter),
				core.Gap(0),
				core.PaddingHorizontal(0),
				core.PaddingVertical(0),
				core.Text(t.Glyph, core.FontSize(fontNavGlyph)),
				core.Text(t.Label, core.FontSize(fontNavLabel), core.TextColor(ink)),
			),
		)))
	}
	return core.Column(
		core.Gap(0),
		core.PaddingHorizontal(0),
		core.PaddingVertical(0),
		comps.Separator{},
		core.Row(items...),
	)
}

// navLabel spells the selection out for a screen reader; the visual cue is a
// colour change, which assistive tech cannot see.
func navLabel(label string, selected bool) string {
	if selected {
		return label + ", selected"
	}
	return label
}
