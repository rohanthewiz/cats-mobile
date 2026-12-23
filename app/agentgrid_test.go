package catsapp

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rohanthewiz/cats-mobile/internal/catsclient"
	"github.com/rohanthewiz/cats/wire"
	"github.com/rohanthewiz/grmob/core"
)

// gridLayout is the layout a desk sends while this phone's grid is up.
func gridLayout(more int, blocked bool, panes ...int) map[string]any {
	items := make([]any, len(panes))
	for i, p := range panes {
		ws := "w1"
		if p >= 7 {
			ws = "w2"
		}
		items[i] = map[string]any{"pane": p, "pub": fmt.Sprintf("%s:p%d", ws, p)}
	}
	l := deskLayout()
	l["panes"] = items
	l["agent_grid"] = map[string]any{"cols": 0, "rows": 0, "more": more, "more_blocked": blocked}
	return l
}

// deskLayout is the ordinary one: the window at the desk, on pane 3.
func deskLayout() map[string]any {
	return map[string]any{"t": "layout", "workspaces": []any{
		map[string]any{"id": "w1", "name": "cats", "active": true},
		map[string]any{"id": "w2", "name": "grmob"},
	}, "tabs": []any{}, "borders": []any{}, "panes": []any{
		map[string]any{"pane": 3, "pub": "w1:p3", "focused": true},
	}}
}

// noPane is a pane the desk of serveGrid does not have: closed, or asleep.
const noPane = 99

// serveGrid answers agents.grid on a socket as catway does (the layout, then the
// reply), for a desk where agents run in these panes, until the test ends. A
// pane asked for by name gets a tile, the last one if they are all taken.
func serveGrid(t *testing.T, s *fakeSocket, agents ...int) {
	stop, stopped := make(chan struct{}), make(chan struct{})
	t.Cleanup(func() { close(stop); <-stopped })
	go func() {
		defer close(stopped)
		for served := 0; ; {
			for _, cmd := range s.sentNamed(wire.CmdAgentGrid)[served:] {
				served++
				params, _ := cmd["params"].(map[string]any)
				if params["on"] == true {
					n := min(int(params["max"].(float64)), len(agents))
					tiles := slices.Clone(agents[:n])
					open, _ := params["pane"].(float64)
					if p := int(open); p != 0 && p != noPane && !slices.Contains(tiles, p) {
						tiles[n-1] = p
					}
					s.deliver(gridLayout(len(agents)-n, false, tiles...))
				} else {
					s.deliver(deskLayout())
				}
				s.deliver(map[string]any{"t": "cmd_result", "id": cmd["id"], "ok": true})
			}
			select {
			case <-stop:
				return
			case <-time.After(2 * time.Millisecond):
			}
		}
	}()
}

// tiles is the panes with a tile on screen, by handle, in order.
func (h *harness) tiles() []string {
	var out []string
	var walk func(*core.Node)
	walk = func(n *core.Node) {
		if n == nil {
			return
		}
		if n.Style != nil && strings.HasPrefix(n.Style.AccessibilityLabel, "Open ") && n.Key != "" {
			out = append(out, n.Key)
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(h.node())
	return out
}

// waitTiles waits for exactly these tiles.
func (h *harness) waitTiles(want ...string) {
	h.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		h.decode(h.manager.RenderAgain())
		if slices.Equal(h.tiles(), want) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	h.t.Fatalf("tiles = %v, want %v:\n%s", h.tiles(), want, h.html())
}

// lastGrid waits for the phone to have asked for this grid, last of all.
func lastGrid(t *testing.T, s *fakeSocket, on bool, tiles, open float64) {
	t.Helper()
	var last map[string]any
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cmds := s.sentNamed(wire.CmdAgentGrid); len(cmds) > 0 {
			last, _ = cmds[len(cmds)-1]["params"].(map[string]any)
			max, _ := last["max"].(float64)
			pane, _ := last["pane"].(float64)
			if last["on"] == on && max == tiles && pane == open {
				return
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("last agents.grid = %v, want on=%v max=%v pane=%v", last, on, tiles, open)
}

// gridHarness is a connected phone whose desk can give it a grid.
func gridHarness(t *testing.T, win core.Window, agents ...int) (*harness, *fakeSocket) {
	t.Helper()
	auditHooks(t)
	h := newHarness(t, true)
	h.reportWindow(win)
	s := h.connect(wire.CapViewerGrid)
	s.deliver(deskLayout())
	for _, p := range agents {
		s.deliver(frameFor(p, fmt.Sprintf("screen %d", p)))
	}
	serveGrid(t, s, agents...)
	h.waitFor("claude-opus-5")
	return h, s
}

const gridButtonLabel = "Show the agents as a grid"

// An agent opened from the roster is asked for by name, wherever it is, so its
// screen arrives although no window at the desk shows it.
func TestAPaneFromTheRosterIsStreamed(t *testing.T) {
	const old = "This is the last it showed"
	h := newHarness(t, true)
	h.reportWindow(fold6Cover)
	s := h.connect(wire.CapViewerGrid, wire.CapViewerPane)
	s.deliver(deskLayout()) // the desk is on pane 3
	serveGrid(t, s, 3, 5, 7)
	h.waitFor("claude-opus-5")
	h.settle()
	if n := len(s.sentNamed(wire.CmdAgentGrid)); n != 0 {
		t.Errorf("%d agents.grid sent with nothing open", n)
	}

	h.tap("codex")
	lastGrid(t, s, true, 1, 5)
	h.waitFor("Waiting for its screen")
	s.deliver(frameFor(5, "screen 5"))
	h.waitFor("screen 5")
	if shows(h.html(), old) || Get().GridUp() {
		t.Errorf("grid up = %v, or a live pane is called old:\n%s", Get().GridUp(), h.html())
	}
	h.pressBack()
	lastGrid(t, s, false, 0, 0)
	h.waitFor("NEEDS YOU")

	// The pane the desk does show is asked for too: it may not stay there.
	h.tap("claude-opus-5")
	lastGrid(t, s, true, 1, 3)

	// Straight from one to the next, as unfolded or from a notification. The
	// one left behind has a last screen, and coming back to it says nothing
	// about its age: the next frame is on its way.
	Get().OpenPane(5, "w1:p5")
	h.settle()
	lastGrid(t, s, true, 1, 5)
	h.waitFor("screen 5")
	if shows(h.html(), old) {
		t.Error("a pane about to be streamed again is called old")
	}

	// It closes at the desk. Its last screen stays, and says what it is.
	s.deliver(gridLayout(0, false, 3))
	h.waitFor("This pane has closed, or its workspace is asleep. " + old)

	// One that is gone before it is opened has nothing to show.
	Get().OpenPane(noPane, "w1:p99")
	h.waitFor("This pane has closed, or its workspace is asleep.")
	if shows(h.html(), old) {
		t.Error("a pane never seen is said to have a last screen")
	}
}

// Every other pane of an older desk is as it was before: the phone does not ask,
// since that desk would answer with an agent of its own choosing.
func TestAnOlderDeskIsNotAskedForAPane(t *testing.T) {
	h, s := gridHarness(t, fold6Cover, 3, 5, 7)
	h.tap("codex")
	h.waitFor("Not on screen at the desk now")
	h.settle()
	if cmds := s.sentNamed(wire.CmdAgentGrid); len(cmds) != 0 {
		t.Errorf("asked an older desk for a pane: %v", cmds)
	}
	Get().OpenPane(8, "w2:p8") // no frame of this one yet
	h.waitFor("This pane is not on screen at the desk")
}

// A dropped socket comes back to the open pane from the handshake. If what
// answers is an older cats, it is told to stop: it will have put up a grid of
// one agent of its own choosing.
func TestTheOpenPaneSurvivesAReconnect(t *testing.T) {
	for _, older := range []bool{false, true} {
		t.Run(fmt.Sprintf("older=%v", older), func(t *testing.T) {
			h := newHarness(t, true)
			h.reportWindow(fold6Cover)
			s1 := h.connect(wire.CapViewerGrid, wire.CapViewerPane)
			s1.deliver(deskLayout())
			serveGrid(t, s1, 3, 5, 7)
			h.waitFor("claude-opus-5")
			h.tap("codex")
			lastGrid(t, s1, true, 1, 5)
			h.settle()
			s1.drop()

			caps := []string{wire.CapViewer, wire.CapWindow, wire.CapViewerGrid}
			if !older {
				caps = append(caps, wire.CapViewerPane)
			}
			s2 := h.desk.socket(t, 1)
			s2.deliver(welcome(caps...))
			s2.deliver(agentsRollup())
			if older {
				s2.deliver(gridLayout(2, false, 3))
			} else {
				s2.deliver(gridLayout(2, false, 5))
				s2.deliver(frameFor(5, "still here"))
			}
			area, _ := s2.sentNamed("init")[0]["agent_grid"].(map[string]any)
			if area["max"] != 1.0 || area["pane"] != 5.0 {
				t.Errorf("agent_grid = %v, want pane 5 alone", area)
			}
			if older {
				lastGrid(t, s2, false, 0, 0)
				return
			}
			h.waitFor("still here")
			h.settle()
			if n := len(s2.sentNamed(wire.CmdAgentGrid)); n != 0 {
				t.Errorf("%d agents.grid sent for what the handshake had asked for", n)
			}
		})
	}
}

// The button is there only when it leads somewhere.
func TestTheGridButtonNeedsADeskThatCan(t *testing.T) {
	t.Run("an older desk", func(t *testing.T) {
		h := newHarness(t, true)
		h.connect()
		h.waitFor("claude-opus-5")
		h.settle()
		if shows(h.html(), gridButtonLabel) {
			t.Error("the grid was offered by a desk that cannot give one")
		}
	})
	t.Run("no agents", func(t *testing.T) {
		h := newHarness(t, true)
		s := h.connect(wire.CapViewerGrid)
		h.waitFor(gridButtonLabel)
		s.deliver(map[string]any{"t": "agents", "items": []any{}})
		h.waitFor("No agents running")
		h.settle()
		if shows(h.html(), gridButtonLabel) {
			t.Error("the grid was offered with nothing to put on it")
		}
	})
}

// The whole trip on a phone: two tiles, one opened and closed, and back to the
// roster, with the desk told each step and never told a size.
func TestThePhoneGridShowsTwoAndOpensOne(t *testing.T) {
	h, s := gridHarness(t, fold6Cover, 3, 5, 7)
	h.settle()
	if n := len(s.sentNamed(wire.CmdAgentGrid)); n != 0 {
		t.Fatalf("%d agents.grid sent before anyone asked for one", n)
	}

	h.tap(gridButtonLabel)
	h.waitTiles("w1:p3", "w1:p5")
	lastGrid(t, s, true, 2, 0)
	for _, want := range []string{"screen 3", "screen 5", "cats · claude-opus-5 · high", "Needs you", "+1 more"} {
		if !shows(h.html(), want) {
			t.Errorf("the grid does not show %q", want)
		}
	}
	if shows(h.html(), "screen 7") {
		t.Error("a third agent is on a phone's grid")
	}

	h.tap("Open cats, codex")
	h.waitFor("Reply to the pane")
	lastGrid(t, s, true, 2, 5)
	if !shows(h.html(), "Back to the grid") || shows(h.html(), "screen 3") {
		t.Errorf("the opened tile does not cover the grid:\n%s", h.html())
	}

	h.pressBack()
	h.waitTiles("w1:p3", "w1:p5")
	lastGrid(t, s, true, 2, 0)

	h.pressBack()
	h.waitFor(gridButtonLabel)
	lastGrid(t, s, false, 0, 0)

	for _, cmd := range s.sentNamed(wire.CmdAgentGrid) {
		if p := cmd["params"].(map[string]any); p["cols"] != nil || p["rows"] != nil {
			t.Errorf("the phone declared a size: %v", p)
		}
	}
	for _, name := range []string{"resize", wire.CmdPaneFocus, wire.CmdWorkspaceFocus} {
		if len(s.sentNamed(name)) != 0 {
			t.Errorf("looking at the grid sent a %s", name)
		}
	}
}

// Unfolding asks for four, folding for two again, and a tile open across the
// fold stays open.
func TestFoldingChangesHowManyTiles(t *testing.T) {
	h, s := gridHarness(t, fold6Cover, 3, 5, 7, 8, 9)
	h.tap(gridButtonLabel)
	h.waitTiles("w1:p3", "w1:p5")

	h.reportWindow(fold6InnerPortrait)
	h.waitTiles("w1:p3", "w1:p5", "w2:p7", "w2:p8")
	lastGrid(t, s, true, 4, 0)
	if split, _ := h.sidebarState(); split {
		t.Error("the grid shares an unfolded screen with the sidebar")
	}

	h.tap("Open grmob, claude, Done")
	h.waitFor("Reply to the pane")
	h.typeInto("Reply to the pane", "half a reply")
	lastGrid(t, s, true, 4, 7)
	h.reportWindow(fold6Cover)
	h.settle()
	lastGrid(t, s, true, 2, 7)
	if !shows(h.html(), "half a reply") || !shows(h.html(), "Back to the grid") {
		t.Errorf("the open tile did not survive the fold:\n%s", h.html())
	}
}

// Between the fold and the desk's answer the layout still lists four.
func TestAFoldInFlightDrawsOnlyWhatFits(t *testing.T) {
	h := newHarness(t, true)
	h.reportWindow(fold6InnerPortrait)
	s := h.connect(wire.CapViewerGrid)
	h.waitFor(gridButtonLabel)
	h.tap(gridButtonLabel)
	s.deliver(gridLayout(0, false, 3, 5, 7, 8))
	h.waitTiles("w1:p3", "w1:p5", "w2:p7", "w2:p8")
	h.reportWindow(fold6Cover)
	h.waitTiles("w1:p3", "w1:p5")
}

// Closing the grid puts back the pane it covered. Any pane but a tile takes the
// grid down on opening: it is not being streamed, and would be blank over it.
func TestTheGridGivesBackWhatItCovered(t *testing.T) {
	h, s := gridHarness(t, fold6InnerPortrait, 3, 5)
	h.tap("claude-opus-5")
	h.waitFor("Hide the sidebar")
	h.tap(gridButtonLabel)
	h.waitTiles("w1:p3", "w1:p5")
	h.tap("Back to the roster")
	h.waitFor("Hide the sidebar")
	if open, _ := Get().OpenedPane(); open.Pub != "w1:p3" {
		t.Errorf("open pane = %+v, want the one the grid covered", open)
	}

	h.tap(gridButtonLabel)
	h.waitTiles("w1:p3", "w1:p5")
	Get().OpenPane(7, "w2:p7") // a notification tap
	h.settle()
	if Get().GridUp() {
		t.Error("the grid stayed up under a pane that has no tile")
	}
	lastGrid(t, s, false, 0, 0)
}

// The grid is back with the socket, tiles and open pane both, from the
// handshake alone. Another desk starts without it.
func TestTheGridSurvivesAReconnect(t *testing.T) {
	h, s1 := gridHarness(t, fold6Cover, 3, 5)
	h.tap(gridButtonLabel)
	h.waitTiles("w1:p3", "w1:p5")
	h.tap("Open cats, codex")
	lastGrid(t, s1, true, 2, 5)
	h.settle()
	s1.drop()

	s2 := h.desk.socket(t, 1)
	s2.deliver(welcome(wire.CapViewer, wire.CapWindow, wire.CapViewerGrid))
	s2.deliver(agentsRollup())
	s2.deliver(gridLayout(0, false, 3, 5))
	s2.deliver(frameFor(5, "still here"))
	h.waitFor("still here")
	h.settle()
	area, _ := s2.sentNamed("init")[0]["agent_grid"].(map[string]any)
	if area["max"] != 2.0 || area["pane"] != 5.0 || area["cols"] != 0.0 || area["rows"] != 0.0 {
		t.Errorf("agent_grid = %v, want 2 tiles, pane 5 and no size", area)
	}
	if n := len(s2.sentNamed(wire.CmdAgentGrid)); n != 0 {
		t.Errorf("%d agents.grid sent for a grid the handshake had asked for", n)
	}

	Get().Conn.Connect(catsclient.Endpoint{ID: "other", Host: "other.test", Port: 8443, TLS: true})
	s3 := h.desk.socket(t, 2)
	s3.deliver(welcome(wire.CapViewer, wire.CapViewerGrid))
	s3.deliver(agentsRollup())
	h.waitFor(gridButtonLabel)
	if init := s3.sentNamed("init")[0]; init["agent_grid"] != nil {
		t.Errorf("another desk was asked for this one's grid: %v", init["agent_grid"])
	}
}

// A refusal is asked for once, not on every pass, and does not stop the grid
// from being turned off or asked for differently.
func TestARefusedGridIsNotAskedForAgain(t *testing.T) {
	h := newHarness(t, true)
	h.reportWindow(fold6Cover)
	s := h.connect(wire.CapViewerGrid)
	h.waitFor(gridButtonLabel)
	h.tap(gridButtonLabel)
	lastGrid(t, s, true, 2, 0)
	s.deliver(map[string]any{"t": "cmd_result", "id": s.sentNamed(wire.CmdAgentGrid)[0]["id"], "ok": false, "error": "no"})
	h.settle()
	h.settle()
	if n := len(s.sentNamed(wire.CmdAgentGrid)); n != 1 {
		t.Errorf("a refused grid was asked for %d times", n)
	}
	h.reportWindow(fold6InnerPortrait)
	h.settle()
	lastGrid(t, s, true, 4, 0)
}

func TestTheMoreCountSaysWhenOneNeedsYou(t *testing.T) {
	h := newHarness(t, true)
	h.reportWindow(fold6Cover)
	s := h.connect(wire.CapViewerGrid)
	h.waitFor(gridButtonLabel)
	h.tap(gridButtonLabel)
	s.deliver(gridLayout(3, true, 5, 7))
	h.waitFor("+3 more")
	if !shows(h.html(), "3 more running, at least one needs you") {
		t.Errorf("the count does not say an agent off the grid is blocked:\n%s", h.html())
	}
	h.tap("+3 more")
	h.waitFor("NEEDS YOU")
}

// A tile whose agent quit says so while the desk holds it, and the grid stays up
// with none left.
func TestTheGridOutlivesItsAgents(t *testing.T) {
	h, s := gridHarness(t, fold6Cover, 3, 5)
	h.tap(gridButtonLabel)
	h.waitTiles("w1:p3", "w1:p5")
	s.deliver(map[string]any{"t": "agents", "items": []any{}})
	h.waitFor("Agent gone")
	s.deliver(gridLayout(0, false))
	h.waitFor("No agents running")
	s.deliver(agentsRollup())
	s.deliver(gridLayout(0, false, 7))
	h.waitTiles("w2:p7")
}

// A pane keeps its last screen when the desk stops streaming it, and says so.
func TestAPaneNoLongerStreamedSaysSo(t *testing.T) {
	const note = "This is the last it showed"
	h, s := gridHarness(t, fold6Cover, 3, 5)
	h.tap(gridButtonLabel)
	h.waitTiles("w1:p3", "w1:p5")
	h.pressBack()
	lastGrid(t, s, false, 0, 0)
	h.settle()
	h.tap("codex")
	h.waitFor("screen 5")
	if !shows(h.html(), note) {
		t.Errorf("pane 5 is not at the desk's window, and nothing says its screen is old:\n%s", h.html())
	}
	h.pressBack()
	h.tap("claude-opus-5")
	h.waitFor("screen 3")
	if shows(h.html(), note) {
		t.Error("pane 3 is on screen at the desk and is called old")
	}
}

func TestGridShape(t *testing.T) {
	for _, tc := range []struct {
		name string
		win  core.Window
		want [][]int // by tile count, from none
	}{
		{"before any report", core.Window{}, [][]int{nil, {1}, {1, 1}}},
		{"cover screen", fold6Cover, [][]int{nil, {1}, {1, 1}}},
		{"phone on its side", phoneLandscape, [][]int{nil, {1}, {2}}},
		{"unfolded, portrait", fold6InnerPortrait, [][]int{nil, {1}, {1, 1}, {2, 1}, {2, 2}}},
		{"unfolded, landscape", fold6InnerLandscape, [][]int{nil, {1}, {2}, {2, 1}, {2, 2}}},
		{"half-open like a book", fold6Book, [][]int{nil, {1}, {2}, {2, 1}, {2, 2}}},
		{"half-open like a laptop", fold6Tabletop, [][]int{nil, {1}, {1, 1}, {2, 1}, {2, 2}}},
	} {
		for n, want := range tc.want {
			if got := gridShape(tc.win, n); !slices.Equal(got, want) {
				t.Errorf("%s, %d tiles: %v, want %v", tc.name, n, got, want)
			}
		}
	}
}

func TestTileFont(t *testing.T) {
	for _, tc := range []struct {
		width float64
		cols  int
		want  float64
	}{
		{369, 200, fontTileMin}, // a wide desk on a phone: the floor, and it pans
		{353, 70, 8},
		{353, 60, 9.5},
		{707, 80, fontTileMax}, // more room than it needs
		{369, 0, fontTileMax},
	} {
		if got := tileFont(tc.width, tc.cols); got != tc.want {
			t.Errorf("tileFont(%g, %d) = %g, want %g", tc.width, tc.cols, got, tc.want)
		}
	}
}

// Standing like a laptop, the first row of tiles ends on the hinge.
func TestTheGridSplitsAtATabletopHinge(t *testing.T) {
	h, _ := gridHarness(t, fold6Tabletop, 3, 5, 7, 8)
	h.tap(gridButtonLabel)
	h.waitTiles("w1:p3", "w1:p5", "w2:p7", "w2:p8")
	var found bool
	var walk func(*core.Node)
	walk = func(n *core.Node) {
		if n.Style != nil && n.Style.Height == "329.50px" {
			found = strings.Contains(textOf(n), "Open cats, codex") && !strings.Contains(textOf(n), "Open grmob")
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(h.node())
	if !found {
		t.Errorf("no part ends at the hinge with the first row in it:\n%s", h.html())
	}
}

// BenchmarkGridPass is what a pass over an unfolded grid converts: the last rows
// of four busy 120x50 terminals.
func BenchmarkGridPass(b *testing.B) {
	const w, height = 120, 50
	cells := make([]wire.Cell, w*height)
	for i := range cells {
		cells[i] = wire.Cell{S: string(rune('a' + i%26)), F: 0x02000000 | uint32(i/12%7)*0x202020}
	}
	g := catsclient.NewPaneGrid(1)
	g.ApplyFrame(&wire.PaneFrame{W: w, H: height, DefFg: 0x02e6e6e6, DefBg: 0x02101010, Cells: cells})
	for b.Loop() {
		for range 4 {
			from, to := g.Tail(tileRows(388, 8))
			gridRowsIn(g, from, to)
		}
	}
}
