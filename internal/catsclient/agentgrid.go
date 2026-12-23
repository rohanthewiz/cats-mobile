package catsclient

import (
	"context"

	"github.com/rohanthewiz/cats/wire"
)

// The agent grid: several agents' live terminals at once, from any workspace.
//
// A connection is streamed the panes of the window it looks through, and
// nothing else. The grid is the one way to be streamed others: the server
// picks the agents (neediest first when there are more than fit, and a tile
// never moves once placed) and sends their frames instead of the window's.
//
//	                 layout.panes          frames for
//	grid off         the window's tab      the window's tab
//	grid on          the tiles             the tiles          layout.agent_grid set
//	OnePane          that pane             that pane          the same
//
// It is safe for a viewer by construction on a server advertising
// wire.CapViewerGrid: such a grid resizes no terminal, moves no focus and
// leaves the followed window as it was. So, like FollowWorkspace, it needs no
// confirmation, and like it, it is not sent to a server without the
// capability.

// AgentGrid is what a connection asks to be shown. The zero value is no grid.
// Comparable, which is how the app tells whether the server already has it.
type AgentGrid struct {
	// Tiles is the most agents to show. The screen decides: two on a phone,
	// four on an unfolded foldable.
	Tiles int
	// Open is the pane opened full size to read and reply to, 0 for none. The
	// server keeps its frames coming for as long as it is named here, even if
	// its agent quits, and counts an agent that finishes there as seen.
	Open uint32
}

// OnePane is the grid that shows a single pane: any pane in the session, agent
// or plugin, whether or not a window at the desk has it on screen. It needs
// wire.CapViewerPane on top of the grid's own capability; see Conn.Servable.
func OnePane(pane uint32) AgentGrid { return AgentGrid{Tiles: 1, Open: pane} }

// On reports whether this asks for a grid at all.
func (g AgentGrid) On() bool { return g.Tiles > 0 }

// onePane reports whether the grid is an OnePane. No screen asks for a grid of
// one agent of the server's choosing, so one tile with a pane named is enough
// to tell.
func (g AgentGrid) onePane() bool { return g.Tiles == 1 && g.Open != 0 }

// area is the handshake's form of it, nil for no grid. Never any Cols or Rows:
// the tiles are drawn at the size the desk gave them.
func (g AgentGrid) area() *wire.AgentGridArea {
	if !g.On() {
		return nil
	}
	return &wire.AgentGridArea{Max: g.Tiles, Pane: g.Open}
}

// Grid is the agent grid the server was last told about: in the handshake, or
// by a SetGrid it accepted.
func (c *Conn) Grid() AgentGrid {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.grid
}

// Servable is what to ask this server for when the screen wants g: g itself, or
// no grid when that is a OnePane the server does not know how to give.
//
// It has to be checked rather than tried. A server with the grid but not
// wire.CapViewerPane accepts the call, ignores a pane that is not a tile
// already, and fills the one tile with the agent it thinks needs the user most.
// Streamed the desk's window instead, the phone at least shows the pane when the
// desk does.
func (c *Conn) Servable(g AgentGrid) AgentGrid {
	if g.onePane() && !c.HasCap(wire.CapViewerPane) {
		return AgentGrid{}
	}
	return g
}

// SetGrid turns this connection's agent grid on, off, or into another one. The
// call states the whole grid, so the last one sent is the one that holds.
//
// By the time it returns the layout that shows the result has already been
// folded into the session: the server sends the layout first and the reply
// after it.
func (c *Conn) SetGrid(ctx context.Context, g AgentGrid) error {
	if _, err := c.Welcome(ctx); err != nil {
		return err
	}
	if !c.HasCap(wire.CapViewerGrid) {
		return &CommandError{Command: wire.CmdAgentGrid, Message: "this desk's cats is too old to show the agent grid on a phone"}
	}
	if c.Servable(g) != g {
		return &CommandError{Command: wire.CmdAgentGrid, Message: "this desk's cats is too old to show a phone a pane that is not on its own screen"}
	}
	on := g.On()
	if _, err := c.Invoke(ctx, wire.CmdAgentGrid, wire.AgentGridParams{On: &on, Max: g.Tiles, Pane: g.Open}); err != nil {
		return err
	}
	c.mu.Lock()
	c.grid = g
	c.mu.Unlock()
	return nil
}

// GridTile is one tile of the agent grid, joined to what the roster knows
// about its agent.
type GridTile struct {
	Pane uint32
	Pub  string
	// Agent is the roster's row for the pane. Its Agent field is "" when there
	// is none: the server holds a tile for a few seconds after its agent quits,
	// so that a restart does not shuffle the grid.
	Agent wire.AgentItem
	// Title is the terminal's own title, "" when it has set none. Agents put
	// the task they are on there.
	Title string
}

// GridTiles is the agent grid as the server is showing it, in tile order, and
// how many agents it left out. It reports false while no grid is up, which
// includes the moment between asking for one and its first layout.
func (s *Session) GridTiles() ([]GridTile, wire.AgentGridInfo, bool) {
	if s.Layout == nil || s.Layout.AgentGrid == nil {
		return nil, wire.AgentGridInfo{}, false
	}
	tiles := make([]GridTile, 0, len(s.Layout.Panes))
	for _, p := range s.Layout.Panes {
		tile := GridTile{Pane: p.Pane, Pub: p.Pub, Title: s.Titles[p.Pane]}
		for _, a := range s.Agents {
			if a.Pane == p.Pane {
				tile.Agent = a
				break
			}
		}
		tiles = append(tiles, tile)
	}
	return tiles, *s.Layout.AgentGrid, true
}

// Streams reports whether the server is sending this pane's frames now. The
// layout's panes are exactly the ones it streams, for a window and for a grid
// alike.
//
// A grid that stops being streamed keeps its last frame in Grids, and nothing
// about that frame says it is old. Closing the agent grid leaves every one of
// its tiles in that state, so a screen that draws a grid asks this too. True
// before the first layout, when there is nothing to say either way.
func (s *Session) Streams(pane uint32) bool {
	if s.Layout == nil {
		return true
	}
	for _, p := range s.Layout.Panes {
		if p.Pane == pane {
			return true
		}
	}
	return false
}

// Tail is the span of rows, from up to but not including to, that shows the
// end of what is on the screen in at most n rows.
//
// A tile has room for part of a desktop terminal, and the part that matters is
// the bottom: an agent's prompt, its question, the line it is writing now. The
// end is the last row with anything drawn on it, or the cursor's when that is
// lower, and not the last row of the grid. A program that has not filled the
// screen yet leaves blank rows below it, and a tail of those would show an
// agent at work as an empty tile.
func (g *PaneGrid) Tail(n int) (from, to int) {
	if g.h == 0 || n <= 0 {
		return 0, 0
	}
	last := g.h - 1
	for last > 0 && g.blankRow(last) {
		last--
	}
	if g.Cursor.Vis {
		last = max(last, min(int(g.Cursor.Y), g.h-1))
	}
	return max(0, last+1-n), last + 1
}

// inkOnSpace is the cell attributes that draw something on a space: underline,
// reverse and strike, as ratatui Modifier bits (app/gridview.go has the set).
// Bold, dim and italic change only a glyph, and programs leave them on blanks.
const inkOnSpace uint16 = 0x8 | 0x40 | 0x100

// blankRow reports whether nothing is drawn on a row: only spaces, on the
// frame's own background.
func (g *PaneGrid) blankRow(row int) bool {
	for i := row * g.w; i < (row+1)*g.w; i++ {
		if (g.glyph[i] != " " && g.glyph[i] != "") || g.bg[i] != g.defBg || g.attr[i]&inkOnSpace != 0 {
			return false
		}
	}
	return true
}
