package catsapp

import (
	"fmt"
	"strings"

	"github.com/rohanthewiz/cats-mobile/internal/catsclient"
	"github.com/rohanthewiz/cats/wire"
	"github.com/rohanthewiz/grmob/comps"
	"github.com/rohanthewiz/grmob/core"
)

// The agent grid: the running agents' terminals, live, on one screen. It is the
// desktop's ⌘J grid cut down to what a hand-held screen can show and still be
// read:
//
//	a phone, a folded Fold      2 tiles
//	an unfolded Fold, a tablet  4 tiles
//
//	PHONE               UNFOLDED, 4            UNFOLDED, 3
//	┌──────────────┐    ┌─────────┬─────────┐  ┌─────────┬─────────┐
//	│ ‹ grid    +2 │    │ ‹ grid          │  │ ‹ grid            │
//	├──────────────┤    ├─────────┼─────────┤  ├─────────┼─────────┤
//	│ agent 1      │    │ agent 1 │ agent 2 │  │ agent 1 │ agent 2 │
//	├──────────────┤    ├─────────┼─────────┤  ├─────────┴─────────┤
//	│ agent 2      │    │ agent 3 │ agent 4 │  │ agent 3           │
//	└──────────────┘    └─────────┴─────────┘  └───────────────────┘
//
// The server picks the agents: the ones that need the user first, when there are
// more than fit. A tile keeps its place once it has one. The rest are counted in
// the header, and that count is a way back to the roster, which lists them all.
//
// # Whose size
//
// The desk's. A terminal has one size, and it belongs to whoever is typing at
// the desk (see the README, "The organizing principle"), so a tile is a view of
// a screen far bigger than itself. It shows the part worth looking at: the last
// rows, from the first column, in type as small as is still readable. A tap
// opens the whole terminal, with the composer.
//
// # One flag, every layout
//
// The grid is a mode of the shell, held on Services for openPane's reasons, and
// it takes the whole window in both layouts. Beside a docked sidebar four tiles
// would get half of an unfolded screen between them, and the sidebar lists the
// same agents. So while it is up the shell draws the single arrangement whatever
// the window is, and a tile opened from it covers it, as a pane covers the roster
// on a phone:
//
//	roster ──header──▶ grid ──tap a tile──▶ pane
//	       ◀────‹─────      ◀──────‹───────
//
// Folding changes only how many tiles are asked for. An open tile stays open.

const (
	gridTilesSingle = 2
	gridTilesSplit  = 4
)

// gridTilesFor is how many agents a window has room for.
func gridTilesFor(layout shellLayout) int {
	if layout == layoutSplit {
		return gridTilesSplit
	}
	return gridTilesSingle
}

// gridPlace is the grid being up: on which desk, for paneRef's reason (a desk
// switch closes it by no longer matching), and what it covers. The zero value
// is no grid.
type gridPlace struct {
	Endpoint string
	// Under is the pane that was open beside the roster when the grid came up,
	// put back when it goes.
	Under paneRef
}

// OpenGrid shows the agent grid over whatever is on screen.
func (s *Services) OpenGrid() {
	endpoint := s.Conn.Info().Endpoint.ID
	s.paneMu.Lock()
	s.grid = gridPlace{Endpoint: endpoint, Under: s.openPane}
	s.openPane = paneRef{}
	s.peeking = false
	s.paneMu.Unlock()
	s.render()
}

// CloseGrid goes back to what the grid was opened over.
func (s *Services) CloseGrid() {
	s.paneMu.Lock()
	s.openPane = s.grid.Under
	s.grid = gridPlace{}
	s.paneMu.Unlock()
	s.render()
}

// GridUp reports whether the shell is showing the agent grid, or a tile opened
// from it.
func (s *Services) GridUp() bool {
	s.paneMu.Lock()
	place := s.grid
	s.paneMu.Unlock()
	return place.Endpoint != "" && place.Endpoint == s.Conn.Info().Endpoint.ID
}

// hasTile reports whether the grid the server is showing this phone has a tile
// for the pane.
func (s *Services) hasTile(pane uint32) (tile bool) {
	s.Conn.Read(func(session *catsclient.Session) {
		tiles, _, _ := session.GridTiles()
		for _, t := range tiles {
			tile = tile || t.Pane == pane
		}
	})
	return tile
}

// --- geometry -------------------------------------------------------------------

// gridShape is how many tiles go in each row.
//
// Two share the longer side of the window, so each is nearer square and shows
// more of both its rows and its columns than half of the shorter side would.
// Three and four go two to a row, and an odd one takes the full width, where a
// fourth agent will join it without moving the others.
//
// A hinge that separates overrules the proportions: half-open like a book, one
// tile a page; like a laptop, one on each half.
func gridShape(win core.Window, n int) []int {
	switch {
	case n <= 0:
		return nil
	case n == 1:
		return []int{1}
	case n > 2:
		rows := make([]int, 0, (n+1)/2)
		for ; n > 0; n -= 2 {
			rows = append(rows, min(n, 2))
		}
		return rows
	}
	sideBySide := win.Width > win.Height
	if f, ok := win.SeparatingFold(); ok {
		sideBySide = f.Orientation == core.FoldVertical
	}
	if sideBySide {
		return []int{2}
	}
	return []int{1, 1}
}

// The height of what is not terminal, in layout units, with some to spare. Go
// has to know how many rows a tile can show, and is not told how tall anything
// came out, so these stand in for the measurement. They err on the tall side on
// purpose: a row too few leaves a sliver of empty tile, and a row too many puts
// the agent's last line under the bottom edge.
const (
	gridHeaderRoom   = 46.0 // the screen's header
	gridTileHeadRoom = 32.0 // a tile's header line, with the rule above the tile
	gridTilePad      = 4.0  // around a tile's terminal
	gridRowHeight    = 1.2  // a terminal row, in font sizes (grmob's web line height; the natives' monospace is just under)
	gridColWidth     = 0.6  // a terminal column, in font sizes
)

// The type size in a tile: the largest that fits every column of the desk's
// terminal across the tile, between a floor a phone at arm's length can still
// be read at and the size an opened pane has. Below the floor the terminal pans
// sideways instead, as it does in an opened pane.
const (
	fontTileMin = 8
	fontTileMax = fontGrid
)

func tileFont(width float64, cols int) float64 {
	if cols <= 0 {
		return fontTileMax
	}
	fit := (width - 2*gridTilePad) / (float64(cols) * gridColWidth)
	// Whole and half sizes only, so that a window drag in a browser does not
	// restyle every tile on every pixel.
	fit = float64(int(fit*2)) / 2
	return min(max(fit, fontTileMin), fontTileMax)
}

// tileRows is how many terminal rows fit in a tile of the given height.
func tileRows(height, font float64) int {
	return max(1, int((height-gridTileHeadRoom-2*gridTilePad)/(font*gridRowHeight)))
}

// gridWindow is the room for the tiles before a host has reported a window: a
// smallish phone's, the layout layoutFor assumes then too.
func gridWindow(win core.Window) (width, height float64) {
	if win.Width <= 0 || win.Height <= 0 {
		return 360, 640
	}
	return win.Width - win.Insets.Left - win.Insets.Right,
		win.Height - win.Insets.Top - win.Insets.Bottom
}

// --- the screen -----------------------------------------------------------------

// gridTile is one tile, ready to draw: everything read from the session, under
// its lock, before any of it is laid out.
type gridTile struct {
	catsclient.GridTile
	Workspace    string
	Rows         []core.GridRow
	Font         float64
	DefFg, DefBg string
}

// gridScreen draws the agent grid. hinge is where a horizontal hinge crosses
// the screen (paneHingeFor), zero for none.
func gridScreen(ctx *core.Context, win core.Window, layout shellLayout, hinge paneHinge) core.View {
	services := Get()
	conn := services.Conn
	width, height := gridWindow(win)

	var (
		tiles []gridTile
		shape []int
		info  wire.AgentGridInfo
		up    bool
	)
	conn.Read(func(s *catsclient.Session) {
		var from []catsclient.GridTile
		from, info, up = s.GridTiles()
		// Folding shut asks for fewer, and until the server's answer the layout
		// still has them all.
		from = from[:min(len(from), gridTilesFor(layout))]
		shape = gridShape(win, len(from))
		for row, i := 0, 0; row < len(shape); row++ {
			tileHeight := (height - gridHeaderRoom) / float64(len(shape))
			if hinge.split() && len(shape) == 2 {
				tileHeight = hinge.Above - gridHeaderRoom
				if row == 1 {
					tileHeight = height - hinge.Above - hinge.Seam
				}
			}
			for range shape[row] {
				t := gridTile{GridTile: from[i], Workspace: s.WorkspaceLabel(workspaceOf(from[i].Pub))}
				if g := s.Grids[t.Pane]; g != nil && g.HasFullFrame() {
					t.Font = tileFont(width/float64(shape[row]), g.Width())
					first, end := g.Tail(tileRows(tileHeight, t.Font))
					t.Rows = gridRowsIn(g, first, end)
					t.DefFg, t.DefBg = cssColor(g.DefFg()), cssColor(g.DefBg())
				}
				tiles = append(tiles, t)
				i++
			}
		}
	})

	header := headerBar(ctx, leadButton("‹", "Back to the roster", services.CloseGrid, nil),
		"Agent grid", gridMore(ctx, info, services.CloseGrid))

	root := []core.PropsAndChildren{
		core.FlexGrow(1),
		core.Gap(0),
		core.Padding(0),
		core.BackgroundColor(ctx.Theme().Colors.Background),
		core.OnBack(services.CloseGrid),
	}
	if len(tiles) == 0 {
		return core.Column(append(root, header, core.Box(core.FlexGrow(1),
			emptyNote(ctx, gridEmptyText(conn.Info().Status, up, conn.HasCap(wire.CapViewerGrid)))))...)
	}

	rows := make([]core.View, len(shape))
	for row, i := 0, 0; row < len(shape); row++ {
		rows[row] = gridRow(ctx, tiles[i:i+shape[row]])
		i += shape[row]
	}
	if hinge.split() && len(rows) == 2 {
		// The first row ends at the hinge, so its height includes the header's.
		// paneParts is the pane's own split at the same line, minus its reply bar.
		above, seam, below := paneParts(ctx, hinge)
		return core.Column(append(root,
			core.Column(append(above, header, rows[0])...),
			core.Box(seam...),
			core.Column(append(below, rows[1])...),
		)...)
	}
	root = append(root, header)
	for _, row := range rows {
		root = append(root, row)
	}
	return core.Column(root...)
}

// gridRow lays tiles side by side in equal widths. Every grower here and in
// gridTileView has a zero basis and a zero minimum, because a terminal is wider
// and taller than its tile and would otherwise be what sizes it.
func gridRow(ctx *core.Context, tiles []gridTile) core.View {
	items := []core.PropsAndChildren{
		core.FlexGrow(1),
		core.FlexBasis("0"),
		core.MinHeight("0"),
		core.AlignItemsProp(core.AlignItemsStretch),
		core.Gap(0),
		core.Padding(0),
	}
	for i, t := range tiles {
		if i > 0 {
			items = append(items, core.Box(
				core.Width("1px"),
				core.FlexShrink(0),
				core.Padding(0),
				core.BackgroundColor(ctx.Theme().Colors.BorderColor()),
				core.AccessibilityHidden(),
			))
		}
		// Keyed by pane, so an agent that takes over a slot is not diffed into
		// the one that left it, sideways pan and all.
		items = append(items, core.Keyed(t.Pub, gridTileView(ctx, t)))
	}
	return core.Row(items...)
}

// gridTileView is one agent: a line saying which and what it needs, over the
// end of its terminal. All of it is one button that opens the pane, and to a
// screen reader it is only that button, named for the agent: the terminal's text
// read out a row at a time is what the opened pane is for.
func gridTileView(ctx *core.Context, t gridTile) core.View {
	theme := ctx.Theme()
	state, _ := stateLabel(t.Agent.State, t.Agent.Seen)
	badge := stateBadge(ctx, t.Agent.State, t.Agent.Seen)
	who := agentTitle(t.Agent)
	if t.Agent.Agent == "" {
		// Its agent quit. The tile is held a moment in case it is a restart.
		state, who, badge = "Agent gone", "", comps.Badge{Text: "Agent gone"}
	}

	var body core.View
	if t.Rows == nil {
		body = core.Box(core.FlexGrow(1), core.Padding(8), mutedText(ctx, "Waiting for its screen…"))
	} else {
		// A Scroll although the rows were cut to fit: the system's font scale
		// also applies to them, Go is not told what it is, and at a large one
		// the last rows are below the edge.
		body = core.Scroll(
			core.FlexGrow(1),
			core.FlexBasis("0"),
			core.MinHeight("0"),
			core.Padding(gridTilePad),
			core.BackgroundColor(t.DefBg),
			core.TextGrid(t.Rows,
				core.FontSize(t.Font),
				core.TextColor(t.DefFg),
				core.Background(t.DefBg),
			),
		)
	}

	pane, pub := t.Pane, t.Pub
	return core.Column(
		core.OnClick(func() { Get().OpenPane(pane, pub) }),
		core.AccessibilityRole(core.RoleButton),
		core.AccessibilityLabel(joinNonEmpty(", ", "Open "+t.Workspace, who, state)),
		core.FlexGrow(1),
		core.FlexBasis("0"),
		core.MinHeight("0"),
		core.Gap(0),
		core.Padding(0),
		core.Row(
			core.BackgroundColor(theme.Colors.Surface),
			core.AlignItemsProp(core.AlignItemsCenter),
			core.Gap(6),
			core.PaddingHorizontal(8),
			core.PaddingVertical(3),
			core.Box(
				core.FlexGrow(1),
				core.Padding(0),
				// Workspace first: a tile is found by its project. The title is
				// what the agent says it is doing, and the first to be cut.
				core.Text(joinNonEmpty(bullet, t.Workspace, who, t.Title),
					core.FontSize(fontMeta),
					core.TextColor(theme.Colors.TextPrimary),
					core.MaxLines(1),
				),
			),
			badge,
		),
		body,
	)
}

// gridAction is the roster header's way into the grid: four small squares, drawn
// rather than typed. The characters that look like this (▦, ⊞) are a smudge at
// the size of a header action, and which of them a phone's fonts have differs by
// maker. The padding makes the target as tall as headerAction's.
func gridAction(ctx *core.Context, onTap func()) core.View {
	square := func() core.View {
		return core.Box(core.Width("6px"), core.Height("6px"), core.Padding(0), core.FlexShrink(0),
			core.BorderRadius(1), core.BackgroundColor(ctx.Theme().Colors.Primary))
	}
	pair := func() core.View {
		return core.Row(core.Gap(2), core.Padding(0), square(), square())
	}
	return core.Column(
		core.OnClick(onTap),
		core.AccessibilityRole(core.RoleButton),
		core.AccessibilityLabel("Show the agents as a grid"),
		core.FlexShrink(0),
		core.Gap(2),
		core.PaddingHorizontal(10),
		core.PaddingVertical(9),
		pair(),
		pair(),
	)
}

// gridMore is the header's count of agents without a tile, nil when every one
// has. It goes to the roster, where they are. In the error ink, the badge's for
// "Needs you", when one of them is waiting on the user: that one cannot wait for
// a tile to come free.
func gridMore(ctx *core.Context, info wire.AgentGridInfo, onTap func()) core.View {
	if info.More == 0 {
		return nil
	}
	ink, label := ctx.Theme().Colors.TextSecondary, fmt.Sprintf("%d more running", info.More)
	if info.MoreBlocked {
		ink, label = ctx.Theme().Colors.Error, label+", at least one needs you"
	}
	return comps.Button{
		Label:              fmt.Sprintf("+%d more", info.More),
		Emphasis:           comps.EmphasisGhost,
		OnTap:              onTap,
		AccessibilityLabel: label,
		AccessibilityHint:  "Shows the roster",
		Style:              []core.StyleProp{core.FontSize(fontSmallButton), core.TextColor(ink)},
	}
}

// gridEmptyText says why there are no tiles.
func gridEmptyText(status Status, up, supported bool) string {
	switch {
	case status == StatusConnected && !supported:
		// Only by reconnecting to a desk that was put back to an older cats
		// while the grid was up: the button is not drawn without the capability.
		return "This desk's cats is too old to show the agent grid on a phone."
	case status == StatusConnected && !up:
		return "Opening the agent grid…"
	default:
		return rosterEmptyText(status)
	}
}

// workspaceOf is the workspace id in a pane's public handle: "w1" of "w1:p3".
func workspaceOf(pub string) string {
	id, _, _ := strings.Cut(pub, ":")
	return id
}
