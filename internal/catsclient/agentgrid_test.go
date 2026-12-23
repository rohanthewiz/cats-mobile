package catsclient

import (
	"context"
	"errors"
	"testing"

	"github.com/rohanthewiz/cats/wire"
)

// The grid goes out as the whole of what is wanted, never with a size, and is
// remembered only once the server has agreed to it.
func TestSetGrid(t *testing.T) {
	socket := newFakeSocket()
	conn := connected(t, socket, "", wire.CapViewer, wire.CapViewerGrid)
	want := AgentGrid{Tiles: 2, Open: 7}

	done := call(func() (struct{}, error) { return struct{}{}, conn.SetGrid(context.Background(), want) })
	socket.waitSent(t, 2)
	cmd := socket.last()
	params, _ := cmd["params"].(map[string]any)
	if cmd["name"] != wire.CmdAgentGrid || params["on"] != true || params["max"] != float64(2) || params["pane"] != float64(7) {
		t.Errorf("cmd = %v", cmd)
	}
	if params["cols"] != nil || params["rows"] != nil {
		t.Errorf("a viewer declared a size: %v", params)
	}
	if conn.Grid().On() {
		t.Error("remembered before the server answered")
	}
	socket.deliver(map[string]any{"t": "cmd_result", "id": cmd["id"], "ok": true})
	if r := <-done; r.err != nil {
		t.Fatal(r.err)
	}
	if conn.Grid() != want {
		t.Errorf("grid = %+v, want %+v", conn.Grid(), want)
	}

	// Off is said outright: an absent "on" toggles.
	done = call(func() (struct{}, error) { return struct{}{}, conn.SetGrid(context.Background(), AgentGrid{}) })
	socket.waitSent(t, 3)
	cmd = socket.last()
	if on, said := cmd["params"].(map[string]any)["on"]; !said || on != false {
		t.Errorf("params = %v, want on: false", cmd["params"])
	}
	socket.deliver(map[string]any{"t": "cmd_result", "id": cmd["id"], "ok": false, "error": "no"})
	if r := <-done; r.err == nil || conn.Grid() != want {
		t.Errorf("err = %v, grid = %+v, want the refusal and the old grid", r.err, conn.Grid())
	}
}

func TestSetGridRefusesAnOlderServer(t *testing.T) {
	socket := newFakeSocket()
	conn := connected(t, socket, "", wire.CapViewer, wire.CapWindow)
	before := socket.sentCount()
	var refused *CommandError
	if err := conn.SetGrid(context.Background(), AgentGrid{Tiles: 2}); !errors.As(err, &refused) {
		t.Errorf("err = %v", err)
	}
	if socket.sentCount() != before {
		t.Error("something was sent")
	}
}

// A server that would answer with an agent of its own choosing is not asked for
// one pane, by name or by accident.
func TestOnePaneNeedsItsCapability(t *testing.T) {
	grid := AgentGrid{Tiles: 2, Open: 7}
	for _, tc := range []struct {
		caps []string
		want AgentGrid // of OnePane(7)
	}{
		{[]string{wire.CapViewer, wire.CapViewerGrid, wire.CapViewerPane}, OnePane(7)},
		{[]string{wire.CapViewer, wire.CapViewerGrid}, AgentGrid{}},
	} {
		socket := newFakeSocket()
		conn := connected(t, socket, "", tc.caps...)
		if got := conn.Servable(OnePane(7)); got != tc.want {
			t.Errorf("%v: Servable(OnePane) = %+v, want %+v", tc.caps, got, tc.want)
		}
		if got := conn.Servable(grid); got != grid {
			t.Errorf("%v: Servable(%+v) = %+v, want it as it is", tc.caps, grid, got)
		}
		if tc.want.On() {
			continue
		}
		before := socket.sentCount()
		var refused *CommandError
		if err := conn.SetGrid(context.Background(), OnePane(7)); !errors.As(err, &refused) || socket.sentCount() != before {
			t.Errorf("SetGrid(OnePane) err = %v, sent %d, want a refusal and nothing sent", err, socket.sentCount()-before)
		}
	}
}

func TestTheHandshakeCarriesTheGrid(t *testing.T) {
	for _, tc := range []struct {
		grid AgentGrid
		want map[string]any
	}{
		{AgentGrid{}, nil},
		{AgentGrid{Tiles: 4, Open: 9}, map[string]any{"cols": 0.0, "rows": 0.0, "max": 4.0, "pane": 9.0}},
	} {
		socket := newFakeSocket()
		conn := newTestConn(t, socket, Options{Grid: tc.grid})
		socket.waitSent(t, 1)
		area, _ := socket.last()["agent_grid"].(map[string]any)
		if len(area) != len(tc.want) {
			t.Errorf("%+v: agent_grid = %v, want %v", tc.grid, area, tc.want)
		}
		for k, v := range tc.want {
			if area[k] != v {
				t.Errorf("%+v: agent_grid[%q] = %v, want %v", tc.grid, k, area[k], v)
			}
		}
		if conn.Grid() != tc.grid {
			t.Errorf("Grid() = %+v, want %+v", conn.Grid(), tc.grid)
		}
	}
}

func TestGridTilesAndStreams(t *testing.T) {
	s := NewSession()
	if _, _, up := s.GridTiles(); up || !s.Streams(3) {
		t.Error("before a layout: a grid is up, or a pane is called stale on no evidence")
	}
	s.Layout = &wire.Layout{Panes: []wire.PaneRectInfo{{Pane: 3, Pub: "w1:p3"}}}
	if _, _, up := s.GridTiles(); up {
		t.Error("an ordinary layout reads as a grid")
	}
	if !s.Streams(3) || s.Streams(5) {
		t.Error("the layout's panes are the ones streamed")
	}

	s.Layout = &wire.Layout{
		Panes:     []wire.PaneRectInfo{{Pane: 5, Pub: "w2:p5"}, {Pane: 3, Pub: "w1:p3"}},
		AgentGrid: &wire.AgentGridInfo{More: 4},
	}
	s.Agents = []wire.AgentItem{{Pane: 5, Agent: "codex"}}
	s.Titles[5] = "Fix the reaper"
	tiles, info, up := s.GridTiles()
	if !up || info.More != 4 || len(tiles) != 2 {
		t.Fatalf("tiles = %+v info = %+v up = %v", tiles, info, up)
	}
	if tiles[0].Agent.Agent != "codex" || tiles[0].Title != "Fix the reaper" {
		t.Errorf("tile 0 = %+v, want it joined to its agent", tiles[0])
	}
	if tiles[1].Pane != 3 || tiles[1].Agent.Agent != "" {
		t.Errorf("tile 1 = %+v, want pane 3 with its agent gone", tiles[1])
	}
}

// Tail finds the end of what is drawn, not the end of the grid.
func TestTail(t *testing.T) {
	const fg, bg = 0x02c0c0c0, 0x02000000
	frame := func(inked ...int) *PaneGrid {
		f := testFrame(4, 10, fg, bg)
		for i := range f.Cells {
			f.Cells[i] = wire.Cell{S: " "}
		}
		for _, row := range inked {
			f.Cells[row*4+1] = wire.Cell{S: "x"}
		}
		f.Cur = wire.Cursor{}
		g := NewPaneGrid(1)
		g.ApplyFrame(f)
		return g
	}
	check := func(what string, g *PaneGrid, n, wantFrom, wantTo int) {
		t.Helper()
		if from, to := g.Tail(n); from != wantFrom || to != wantTo {
			t.Errorf("%s: Tail(%d) = %d,%d want %d,%d", what, n, from, to, wantFrom, wantTo)
		}
	}
	check("a full screen", frame(0, 9), 4, 6, 10)
	check("output that stops short", frame(0, 5), 4, 2, 6)
	check("less than fits", frame(0, 1), 4, 0, 2)
	check("a blank screen", frame(), 4, 0, 1)
	check("no room", frame(9), 0, 0, 0)
	check("before any frame", NewPaneGrid(1), 4, 0, 0)

	// A cursor waiting below the text is where the next line goes. Hidden, it
	// is wherever the program parked it.
	g := frame(0, 5)
	g.Cursor = wire.Cursor{Y: 7, Vis: true}
	check("a cursor below the text", g, 4, 4, 8)
	g.Cursor.Vis = false
	check("a hidden cursor", g, 4, 2, 6)

	// A reversed or coloured space is drawn; a bold one is not.
	g = frame(0)
	g.attr[8*4] = 0x1
	check("a bold space", g, 4, 0, 1)
	g.attr[8*4] = 0x40
	check("a reversed space", g, 4, 5, 9)
	g.attr[8*4], g.bg[7*4] = 0, 0x02ff0000
	check("a coloured space", g, 4, 4, 8)
}
