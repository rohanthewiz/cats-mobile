package catsapp

import (
	"context"
	"encoding/json"
	"errors"
	gohtml "html"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rohanthewiz/cats-mobile/internal/catsclient"
	"github.com/rohanthewiz/cats-mobile/internal/store"
	"github.com/rohanthewiz/cats/wire"
	"github.com/rohanthewiz/grmob/core"
	"github.com/rohanthewiz/grmob/htmlout"
	"github.com/rohanthewiz/grmob/mobile"
	"github.com/rohanthewiz/grmob/render"
)

// Tests that drive the app the way the native shells do (render.New,
// RenderInitial, DispatchCallback) against a fake desk: a Dialer that hands
// out in-memory sockets the test pushes wire messages through. Every screen
// therefore runs the real fold (catsclient.Session) over a real transcript,
// which is the whole reason the Socket seam exists.

// fakeSocket is one in-memory transport; the desk hands out one per dial.
type fakeSocket struct {
	in   chan string
	once sync.Once
	mu   sync.Mutex
	sent []map[string]any
	// pingErr is what Ping answers; nil is a healthy socket. Set by
	// failPings to stand in for a socket the OS severed while the phone was
	// in a pocket: nothing has errored from this side yet, and only a probe
	// finds out.
	pingErr error
}

func newFakeSocket() *fakeSocket { return &fakeSocket{in: make(chan string, 64)} }

func (s *fakeSocket) Recv() (string, error) {
	text, ok := <-s.in
	if !ok {
		return "", io.EOF
	}
	return text, nil
}

func (s *fakeSocket) Send(text string) error {
	var m map[string]any
	if err := json.Unmarshal([]byte(text), &m); err != nil {
		return err
	}
	s.mu.Lock()
	s.sent = append(s.sent, m)
	s.mu.Unlock()
	return nil
}

func (s *fakeSocket) Close() error {
	s.once.Do(func() { close(s.in) })
	return nil
}

// drop simulates the network going away under the connection.
func (s *fakeSocket) drop() { _ = s.Close() }

// Ping implements catsclient.Pinger so the app's resume probe has something
// to ask; see pingErr.
func (s *fakeSocket) Ping(context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pingErr
}

// failPings makes the socket look severed to a probe while Recv still
// blocks, which is exactly the half-open state a backgrounded phone comes
// back to.
func (s *fakeSocket) failPings() {
	s.mu.Lock()
	s.pingErr = io.ErrUnexpectedEOF
	s.mu.Unlock()
}

func (s *fakeSocket) deliver(m map[string]any) {
	raw, _ := json.Marshal(m)
	s.in <- string(raw)
}

// sentNamed returns every sent message whose "t" (or, for commands, whose
// "name") matches.
func (s *fakeSocket) sentNamed(name string) []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []map[string]any
	for _, m := range s.sent {
		if m["t"] == name || m["name"] == name {
			out = append(out, m)
		}
	}
	return out
}

// fakeDesk is the Dialer: it records every dial and can be told to fail.
type fakeDesk struct {
	mu      sync.Mutex
	sockets []*fakeSocket
	fail    error
	opts    []catsclient.DialOptions
	// endpoints is where each dial went, in step with opts.
	endpoints []catsclient.Endpoint
}

func (d *fakeDesk) dial(ctx context.Context, endpoint catsclient.Endpoint, opts catsclient.DialOptions) (catsclient.Socket, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.opts = append(d.opts, opts)
	d.endpoints = append(d.endpoints, endpoint)
	if d.fail != nil {
		return nil, d.fail
	}
	s := newFakeSocket()
	d.sockets = append(d.sockets, s)
	return s, nil
}

func (d *fakeDesk) dials() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.opts)
}

// socket waits for the n-th dial (0-based) and returns its socket.
func (d *fakeDesk) socket(t *testing.T, n int) *fakeSocket {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		d.mu.Lock()
		if len(d.sockets) > n {
			s := d.sockets[n]
			d.mu.Unlock()
			return s
		}
		d.mu.Unlock()
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("dial %d never happened", n)
	return nil
}

// --- wire fixtures ------------------------------------------------------------

func welcome(caps ...string) map[string]any {
	c := make([]any, len(caps))
	for i, s := range caps {
		c[i] = s
	}
	return map[string]any{"t": "welcome", "v": wire.ProtocolVersion, "caps": c}
}

func agentsRollup() map[string]any {
	return map[string]any{"t": "agents", "items": []any{
		map[string]any{"pane": 3, "pub": "w1:p3", "workspace": "w1", "tab": 1,
			"agent": "claude", "model": "claude-opus-5 · high", "state": "blocked", "seen": true, "since_ms": 120000},
		map[string]any{"pane": 5, "pub": "w1:p5", "workspace": "w1", "tab": 1,
			"agent": "codex", "state": "working", "seen": true, "since_ms": 3000},
		map[string]any{"pane": 7, "pub": "w2:p7", "workspace": "w2", "tab": 2,
			"agent": "claude", "state": "idle", "seen": false, "since_ms": 60000},
	}}
}

// frameFor is a 12×2 frame whose first row reads `text` (padded) in the
// defaults and whose second row is blank.
func frameFor(pane int, text string) map[string]any {
	const w = 12
	cells := make([]any, 0, w*2)
	padded := text + strings.Repeat(" ", w-len(text))
	for _, r := range padded {
		cells = append(cells, map[string]any{"s": string(r)})
	}
	for i := 0; i < w; i++ {
		cells = append(cells, map[string]any{"s": " "})
	}
	return map[string]any{"t": "pane_frame", "pane": pane, "w": w, "h": 2,
		"cur":    map[string]any{"x": 0, "y": 0, "vis": true, "shape": 0},
		"def_fg": 0x02e6e6e6, "def_bg": 0x02101010, "cells": cells}
}

func diffFor(pane int, index int, text string) map[string]any {
	cells := make([]any, 0, len(text))
	for i, r := range text {
		cells = append(cells, map[string]any{"i": index + i, "s": string(r)})
	}
	return map[string]any{"t": "pane_diff", "pane": pane, "cells": cells}
}

// --- harness ------------------------------------------------------------------

type harness struct {
	t       *testing.T
	ctx     *core.Context
	manager *render.Manager
	desk    *fakeDesk
	tree    map[string]any
}

var testEndpoint = catsclient.Endpoint{ID: "desk", Host: "desk.test", Port: 8443, TLS: true,
	PinnedSHA256: "abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789"}

// resetServicesForTest points the process-wide services at a fresh store in
// a temp data directory and a fake desk. The services are a singleton by
// design (one app per process); a test binary runs many, so each starts
// clean. Lives in a _test.go file so nothing but a test can reach it.
func resetServicesForTest(t *testing.T) (*fakeDesk, *store.Store) {
	t.Helper()
	mobile.SetDataDir(t.TempDir())
	store.Close()
	st := store.Open()
	desk := &fakeDesk{}

	servicesOnce = sync.Once{}
	services = newServices(st, desk.dial)
	servicesOnce.Do(func() {})

	t.Cleanup(func() {
		services.Conn.Disconnect()
		if services.stopLifecycle != nil {
			services.stopLifecycle()
		}
		if services.stopTap != nil {
			services.stopTap()
		}
		if services.stopDeepLink != nil {
			services.stopDeepLink()
		}
		servicesOnce = sync.Once{}
		services = nil
		store.Close()
		mobile.SetDataDir("")
	})
	return desk, st
}

// newHarness mounts the app. paired pre-stores an endpoint and a token, so
// the boot sequence dials the fake desk.
func newHarness(t *testing.T, paired bool) *harness {
	t.Helper()
	desk, st := resetServicesForTest(t)
	if paired {
		if err := st.AddEndpoint(testEndpoint); err != nil {
			t.Fatal(err)
		}
		if err := st.WriteToken(testEndpoint.ID, "1700000000.abcd"); err != nil {
			t.Fatal(err)
		}
	}
	ctx := core.NewContext()
	manager := render.New(ctx, App)
	t.Cleanup(manager.Close)

	h := &harness{t: t, ctx: ctx, manager: manager, desk: desk}
	h.decode(manager.RenderInitial())
	return h
}

// connect is the fixture's connect burst: a welcome with the caps the
// screens gate on (extra adds to them), then the roster.
func (h *harness) connect(extra ...string) *fakeSocket {
	h.t.Helper()
	s := h.desk.socket(h.t, 0)
	s.deliver(welcome(append([]string{wire.CapViewer, wire.CapWindow, wire.CapClients, wire.CapKeyPane}, extra...)...))
	s.deliver(agentsRollup())
	return s
}

// settle waits for the rendered output to stop changing. It polls the
// output rather than ctx.IsDirty, which the pump goroutine owns and clears
// on its own schedule.
func (h *harness) settle() {
	h.t.Helper()
	const stableRuns = 3
	previous, stable := "", 0
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		h.decode(h.manager.RenderAgain())
		current := h.html()
		if current == previous {
			if stable++; stable >= stableRuns {
				return
			}
		} else {
			stable, previous = 0, current
		}
		time.Sleep(15 * time.Millisecond)
	}
	h.t.Fatal("app never settled: the tree was still changing after 5s")
}

// waitFor settles repeatedly until the output shows want, so a test can wait
// on a message that has not landed yet without a fixed sleep.
func (h *harness) waitFor(want string) {
	h.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		h.decode(h.manager.RenderAgain())
		if shows(h.html(), want) {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	h.t.Fatalf("never saw %q:\n%s", want, h.html())
}

func (h *harness) decode(payload string) {
	var parsed map[string]any
	if err := json.Unmarshal([]byte(payload), &parsed); err != nil {
		return // patches decode as an array; expected
	}
	if _, isNode := parsed["Type"]; isNode {
		h.tree = parsed
	}
}

func (h *harness) node() *core.Node {
	return core.Render(h.ctx, core.ComponentFunc(func(ctx *core.Context) *core.Node {
		return App(ctx).Render(ctx)
	}))
}

func (h *harness) html() string { return htmlout.ExportHTML(h.node()) }

// shows reports whether the rendered screen contains want as a reader would
// see it (htmlout entity-escapes text, so "·" and "&" are unescaped first).
func shows(rendered, want string) bool {
	return strings.Contains(gohtml.UnescapeString(rendered), want)
}

// tap dispatches the callback of the innermost node whose text or
// accessibility label contains label.
func (h *harness) tap(label string) {
	h.t.Helper()
	node := h.node()
	id := findCallbackFor(node, label, "onClick", "onTap")
	if id == "" {
		h.t.Fatalf("no tappable node labelled %q in:\n%s", label, htmlout.ExportHTML(node))
	}
	h.manager.DispatchCallback(id)
}

// typeInto sets the value of the input whose accessibility label contains
// label, the way a native text change event does.
func (h *harness) typeInto(label, value string) {
	h.t.Helper()
	node := h.node()
	id := findCallbackFor(node, label, "onChange", "onInput")
	if id == "" {
		h.t.Fatalf("no input labelled %q in:\n%s", label, htmlout.ExportHTML(node))
	}
	h.manager.DispatchTextCallback(id, value)
}

func findCallbackFor(node *core.Node, label string, keys ...string) string {
	if node == nil {
		return ""
	}
	for _, child := range node.Children {
		if id := findCallbackFor(child, label, keys...); id != "" {
			return id
		}
	}
	if !strings.Contains(textOf(node), label) {
		return ""
	}
	for _, key := range keys {
		if id, ok := node.Props[key].(string); ok && id != "" {
			return id
		}
	}
	return ""
}

func textOf(node *core.Node) string {
	if node == nil {
		return ""
	}
	var b strings.Builder
	for _, key := range []string{"content", "label", "placeholder"} {
		if s, ok := node.Props[key].(string); ok {
			b.WriteString(s)
			b.WriteString(" ")
		}
	}
	if node.Style != nil && node.Style.AccessibilityLabel != "" {
		b.WriteString(node.Style.AccessibilityLabel)
		b.WriteString(" ")
	}
	for _, child := range node.Children {
		b.WriteString(textOf(child))
	}
	return b.String()
}

// --- the tests ------------------------------------------------------------------

func TestUnpairedAppShowsThePairScreen(t *testing.T) {
	h := newHarness(t, false)
	h.settle()
	out := h.html()
	if !shows(out, "Pair with a desk") || !shows(out, "Pairing link") {
		t.Errorf("the pair screen did not render:\n%s", out)
	}
	if shows(out, "Agents, selected") {
		t.Errorf("the tab shell rendered without an endpoint:\n%s", out)
	}
	if h.desk.dials() != 0 {
		t.Errorf("an unpaired app dialled %d times", h.desk.dials())
	}
}

// The first message on the socket is the handshake, and it is a viewer's:
// no grid, Viewer set, the bearer from the store on the dial. This is the
// app-level half of the "phone never resizes the desktop" guard.
func TestBootDialsTheActiveEndpointAsAViewer(t *testing.T) {
	h := newHarness(t, true)
	s := h.desk.socket(t, 0)

	deadline := time.Now().Add(2 * time.Second)
	for len(s.sentNamed("init")) == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	inits := s.sentNamed("init")
	if len(inits) != 1 {
		t.Fatalf("want one init, got %d", len(inits))
	}
	init := inits[0]
	if init["viewer"] != true {
		t.Errorf("init is not a viewer: %v", init)
	}
	for _, key := range []string{"cols", "rows"} {
		if v, ok := init[key]; ok && v != float64(0) {
			t.Errorf("init declared a grid: %s=%v", key, v)
		}
	}
	h.desk.mu.Lock()
	opts := h.desk.opts[0]
	h.desk.mu.Unlock()
	if opts.Token != "1700000000.abcd" {
		t.Errorf("the stored token did not reach the dial: %q", opts.Token)
	}
	if opts.StoredPin != testEndpoint.PinnedSHA256 {
		t.Errorf("the pairing pin did not reach the dial: %q", opts.StoredPin)
	}
}

func TestRosterGroupsAgentsByStateOnceTheRollupLands(t *testing.T) {
	h := newHarness(t, true)
	s := h.connect()
	// Name w2 only: w1's rows must fall back to the bare id, w2's must show
	// the name.
	s.deliver(map[string]any{"t": "layout", "workspaces": []any{
		map[string]any{"id": "w1", "active": true},
		map[string]any{"id": "w2", "name": "grmob"},
	}})
	h.waitFor("grmob")
	h.settle()

	out := gohtml.UnescapeString(h.html())
	for _, want := range []string{"NEEDS YOU", "WORKING", "IDLE", "claude-opus-5 · high", "codex", "grmob", "Done"} {
		if !strings.Contains(out, want) {
			t.Errorf("roster is missing %q:\n%s", want, out)
		}
	}
	// The workspace is named once: the pane handle, which embeds the
	// workspace id, is no longer printed beside it. Checked against what a
	// reader sees and hears (textOf: text, labels, placeholders), not the
	// HTML: grmob's callback ids carry each row's key, which is the handle,
	// so the export legitimately contains it in data-onclick attributes.
	if seen := textOf(h.node()); strings.Contains(seen, "w2:p7") || strings.Contains(seen, "w1:p3") {
		t.Errorf("roster still prints pane handles:\n%s", seen)
	}
	// Grouped by attention: the blocked section precedes the working one,
	// which precedes idle.
	blocked, working, idle := strings.Index(out, "NEEDS YOU"), strings.Index(out, "WORKING"), strings.Index(out, "IDLE")
	if !(blocked < working && working < idle) {
		t.Errorf("roster groups out of order: blocked=%d working=%d idle=%d", blocked, working, idle)
	}
	// Connected: no banner.
	if strings.Contains(out, "Connecting to") || strings.Contains(out, "Reconnecting") {
		t.Errorf("the connection banner is still up while connected:\n%s", out)
	}
}

// The Agents header is the followed view's title, which follows its focused
// pane, so it can be a whole terminal title. It is held to one line, cut with
// an ellipsis (N-024): wrapped, the walk's walkbot title was a three-line
// heading at 360dp. The cut must be visual only, so the node still carries
// the whole title for a screen reader.
func TestALongDeskTitleStaysOneLineInTheHeader(t *testing.T) {
	h := newHarness(t, true)
	s := h.connect()
	const long = "walkbot: reviewing internal/catsclient/session.go against the v0.5.1 wire contract (12 of 40 files)"
	s.deliver(map[string]any{"t": "title", "title": long})
	h.waitFor("walkbot: reviewing")
	h.settle()

	var header *core.Node
	var find func(n *core.Node)
	find = func(n *core.Node) {
		if n == nil || header != nil {
			return
		}
		if c, _ := n.Props["content"].(string); c == long {
			header = n
			return
		}
		for _, child := range n.Children {
			find(child)
		}
	}
	find(h.node())
	if header == nil {
		t.Fatalf("no text node carries the whole title %q:\n%s", long, h.html())
	}
	if header.Style == nil || header.Style.MaxLines != 1 {
		got := 0
		if header.Style != nil {
			got = header.Style.MaxLines
		}
		t.Errorf("the header title's MaxLines = %d, want 1", got)
	}
}

// agentsRollupWithPlugins is the standard roster plus one plugin pane of each
// kind: an agent-typed plugin, and two tool plugins (an editor and an untyped
// backlog), in the rollup's own plugin-id order.
func agentsRollupWithPlugins() map[string]any {
	m := agentsRollup()
	m["plugins"] = []any{
		map[string]any{"pane": 11, "pub": "w1:p11", "workspace": "w1", "tab": 1,
			"plugin": "acme.helper-bot", "type": "agent", "title": "helper ready"},
		map[string]any{"pane": 12, "pub": "w1:p12", "workspace": "w1", "tab": 1,
			"plugin": "ced", "type": "editor", "title": "main.go — ced"},
		map[string]any{"pane": 13, "pub": "w2:p13", "workspace": "w2", "tab": 2,
			"plugin": "rohanthewiz.cats-todo", "type": "todos_mgr", "title": "todo: cats (3)"},
	}
	return m
}

// Plugin panes split by type the way the desktop sidebar splits them: the
// agent-typed one under the roster in a section of its own, the rest under
// PLUGINS. The roster itself is untouched: no plugin row borrows a state
// badge, since a plugin has no state to report.
func TestPluginPanesSplitBetweenAgentsAndPlugins(t *testing.T) {
	h := newHarness(t, true)
	s := h.connect()
	s.deliver(agentsRollupWithPlugins())
	s.deliver(map[string]any{"t": "layout", "workspaces": []any{
		map[string]any{"id": "w1", "name": "cats", "active": true},
		map[string]any{"id": "w2", "name": "grmob"},
	}})
	h.waitFor("grmob")
	h.settle()

	out := gohtml.UnescapeString(h.html())
	for _, want := range []string{
		"AGENT PLUGINS", "helper-bot", "helper ready",
		"ced", "main.go — ced", "editor",
		"cats-todo", "todo: cats (3)", "todos", "todo: cats (3) · grmob",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("agents screen is missing %q:\n%s", want, out)
		}
	}
	// The owner prefix is dropped from the row, and the type's role suffix
	// from the badge.
	if strings.Contains(out, "rohanthewiz.cats-todo") || strings.Contains(out, "todos_mgr") {
		t.Errorf("plugin row shows the long id or the raw type:\n%s", out)
	}
	// Order: the state groups, then the agent plugin, then the tools. "PLUGINS"
	// is looked for after "AGENT PLUGINS" so the first does not match inside
	// the second.
	idle := strings.Index(out, "IDLE")
	agentSec := strings.Index(out, "AGENT PLUGINS")
	bot := strings.Index(out, "helper-bot")
	toolSec := agentSec + len("AGENT PLUGINS") + strings.Index(out[agentSec+len("AGENT PLUGINS"):], "PLUGINS")
	todo := strings.Index(out, "todo: cats (3)")
	if !(idle < agentSec && agentSec < bot && bot < toolSec && toolSec < todo) {
		t.Errorf("sections out of order: idle=%d agent-plugins=%d bot=%d plugins=%d todo=%d",
			idle, agentSec, bot, toolSec, todo)
	}
	// The three agents still carry the only state badges.
	if strings.Contains(out, "Unknown") {
		t.Errorf("a plugin row drew a state badge:\n%s", out)
	}
}

// With no agents at all, tool plugins still show, and the empty note still
// says there are no agents: a backlog open in a pane is not one.
func TestToolPluginsAloneKeepTheNoAgentsNote(t *testing.T) {
	h := newHarness(t, true)
	s := h.connect()
	s.deliver(map[string]any{"t": "agents", "items": []any{}, "plugins": []any{
		map[string]any{"pane": 13, "pub": "w1:p13", "workspace": "w1",
			"plugin": "rohanthewiz.cats-todo", "type": "todos_mgr", "title": "todo: cats (3)"},
	}})
	h.waitFor("todo: cats (3)")
	h.settle()

	out := gohtml.UnescapeString(h.html())
	if !strings.Contains(out, "No agents running") || !strings.Contains(out, "PLUGINS") {
		t.Errorf("want the no-agents note and a PLUGINS section:\n%s", out)
	}
	if strings.Contains(out, "AGENT PLUGINS") {
		t.Errorf("an empty AGENT PLUGINS section was drawn:\n%s", out)
	}
}

func TestOpeningAPaneShowsItsGridAndADiffUpdatesIt(t *testing.T) {
	h := newHarness(t, true)
	s := h.connect()
	s.deliver(map[string]any{"t": "pane_title", "pane": 3, "title": "vim README.md"})
	s.deliver(map[string]any{"t": "pane_cwd", "pane": 3, "cwd": "~/projs/cats"})
	s.deliver(frameFor(3, "$ make check"))
	h.waitFor("claude-opus-5")

	h.tap("claude-opus-5")
	h.waitFor("$ make check")
	out := gohtml.UnescapeString(h.html())
	for _, want := range []string{"vim README.md", "~/projs/cats", "w1:p3", "Needs you", "Reply to the pane"} {
		if !strings.Contains(out, want) {
			t.Errorf("pane screen is missing %q:\n%s", want, out)
		}
	}
	// The grid rendered as TextGrid rows, and the blank second row is an
	// empty row rather than a missing one.
	if !strings.Contains(out, "<pre") {
		t.Errorf("no TextGrid in the pane screen:\n%s", out)
	}

	// A diff overwrites "make" with "test": only that row changes.
	s.deliver(diffFor(3, 2, "test "))
	h.waitFor("$ test check")

	h.tap("Back")
	h.waitFor("NEEDS YOU")
}

func TestReplySendsPaneAddressedInput(t *testing.T) {
	h := newHarness(t, true)
	s := h.connect()
	s.deliver(frameFor(3, "> "))
	h.waitFor("claude-opus-5")
	h.tap("claude-opus-5")
	h.waitFor("Reply to the pane")

	h.typeInto("Reply to the pane", "yes, go ahead")
	h.settle()
	h.tap("Send")

	// The command lands on the socket; answer it so the composer clears.
	deadline := time.Now().Add(2 * time.Second)
	var cmds []map[string]any
	for time.Now().Before(deadline) {
		if cmds = s.sentNamed("pane.send_input"); len(cmds) > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if len(cmds) != 1 {
		t.Fatalf("want one pane.send_input, got %d", len(cmds))
	}
	params, _ := cmds[0]["params"].(map[string]any)
	if params["pane"] != float64(3) || params["text"] != "yes, go ahead" || params["submit"] != true {
		t.Errorf("send_input params = %v", params)
	}
	s.deliver(map[string]any{"t": "cmd_result", "id": cmds[0]["id"], "ok": true})
	h.settle()

	// Nothing else left the phone: no key, no paste, no focus, no resize.
	for _, forbidden := range []string{"key", "paste", "focus", "resize", "mouse"} {
		if n := len(s.sentNamed(forbidden)); n != 0 {
			t.Errorf("the phone sent %d %q message(s)", n, forbidden)
		}
	}
}

func TestSocketDropReconnectsWithAFreshHandshake(t *testing.T) {
	h := newHarness(t, true)
	s1 := h.connect()
	h.waitFor("claude-opus-5")

	s1.drop()
	h.waitFor("Reconnecting")

	// The ladder's first step is ~500 ms; the second dial arrives on its own.
	s2 := h.desk.socket(t, 1)
	s2.deliver(welcome(wire.CapViewer, wire.CapWindow))
	s2.deliver(map[string]any{"t": "agents", "items": []any{
		map[string]any{"pane": 9, "pub": "w1:p9", "workspace": "w1", "agent": "claude",
			"model": "claude-sonnet-5", "state": "idle", "seen": true, "since_ms": 0},
	}})
	h.waitFor("claude-sonnet-5")
	out := h.html()
	if shows(out, "Reconnecting") {
		t.Errorf("banner still up after reconnect:\n%s", out)
	}
	// The old roster is gone: the new socket's state replaced it.
	if shows(out, "claude-opus-5") {
		t.Errorf("the previous socket's roster survived the reconnect:\n%s", out)
	}
	if n := len(s2.sentNamed("init")); n != 1 {
		t.Errorf("the second socket got %d init messages", n)
	}
}

// A pin mismatch is a hard stop: one dial, a banner that names the problem,
// and no ladder. Retrying a wrong certificate is how people get trained to
// tap through warnings.
func TestCertificateMismatchIsAHardStop(t *testing.T) {
	desk, st := resetServicesForTest(t)
	_ = st.AddEndpoint(testEndpoint)
	_ = st.WriteToken(testEndpoint.ID, "tok")
	desk.fail = errors.Join(catsclient.ErrCertMismatch, errors.New("tls: handshake failure"))

	ctx := core.NewContext()
	manager := render.New(ctx, App)
	t.Cleanup(manager.Close)
	h := &harness{t: t, ctx: ctx, manager: manager, desk: desk}
	h.decode(manager.RenderInitial())

	h.waitFor("certificate changed")
	time.Sleep(700 * time.Millisecond) // past the first backoff step
	if desk.dials() != 1 {
		t.Errorf("a certificate mismatch was retried: %d dials", desk.dials())
	}
	h.tap("More")
	h.waitFor("Certificate changed")
	if !shows(h.html(), "Forget this device") {
		t.Errorf("the More tab offers no way out:\n%s", h.html())
	}
}

func TestWindowsTabFollowsAWindowThroughTheCapability(t *testing.T) {
	h := newHarness(t, true)
	s := h.connect()
	s.deliver(map[string]any{"t": "clients", "total": 3, "sizers": 2, "cols": 200, "rows": 60, "views": []any{
		map[string]any{"workspace": "w1", "cols": 200, "rows": 60, "focused": true, "primary": true},
		map[string]any{"workspace": "w2", "cols": 120, "rows": 40},
		map[string]any{"workspace": "w1", "viewer": true},
	}})
	s.deliver(map[string]any{"t": "layout", "workspaces": []any{
		map[string]any{"id": "w1", "name": "cats", "active": true},
		map[string]any{"id": "w2", "name": "grmob"},
	}, "tabs": []any{}, "panes": []any{}, "borders": []any{}})
	h.waitFor("claude-opus-5")

	h.tap("Windows")
	h.waitFor("grmob")
	out := gohtml.UnescapeString(h.html())
	for _, want := range []string{"cats", "grmob", "Showing", "Primary", "3 connected", "1 viewing"} {
		if !strings.Contains(out, want) {
			t.Errorf("windows tab is missing %q:\n%s", want, out)
		}
	}

	h.tap("grmob")
	deadline := time.Now().Add(2 * time.Second)
	var cmds []map[string]any
	for time.Now().Before(deadline) {
		if cmds = s.sentNamed("workspace.focus"); len(cmds) > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if len(cmds) != 1 {
		t.Fatalf("want one workspace.focus, got %d", len(cmds))
	}
	params, _ := cmds[0]["params"].(map[string]any)
	if params["id"] != "w2" {
		t.Errorf("workspace.focus params = %v", params)
	}
}

// The followed window closes and the phone stays on its workspace (a pin
// names a workspace, not a window). Nothing in the list can wear the Showing
// badge, so the census line and a notice must say what the phone is on, and
// both must go again once a window shows that workspace.
func TestWindowsTabSaysSoWhenTheFollowedWindowCloses(t *testing.T) {
	h := newHarness(t, true)
	s := h.connect()
	layout := map[string]any{"t": "layout", "workspaces": []any{
		map[string]any{"id": "w1", "name": "cats"},
		map[string]any{"id": "w2", "name": "grmob", "active": true},
	}, "tabs": []any{}, "panes": []any{}, "borders": []any{}}
	s.deliver(layout)
	// Only the w1 window is left; the phone's view is still w2.
	s.deliver(map[string]any{"t": "clients", "total": 2, "sizers": 1, "cols": 200, "rows": 60, "views": []any{
		map[string]any{"workspace": "w1", "cols": 200, "rows": 60, "focused": true, "primary": true},
		map[string]any{"workspace": "w2", "viewer": true},
	}})
	h.waitFor("claude-opus-5")

	h.tap("Windows")
	h.waitFor("No desktop window is showing grmob")
	out := gohtml.UnescapeString(h.html())
	if !strings.Contains(out, "showing grmob (no window)") {
		t.Errorf("the census line does not say what the phone is on:\n%s", out)
	}
	if strings.Contains(out, "Showing") {
		t.Errorf("a window row claims to be showing what no window shows:\n%s", out)
	}

	// A window opens on w2 again: the ordinary badge and line come back and
	// the notice goes.
	s.deliver(map[string]any{"t": "clients", "total": 3, "sizers": 2, "cols": 200, "rows": 60, "views": []any{
		map[string]any{"workspace": "w1", "cols": 200, "rows": 60, "focused": true, "primary": true},
		map[string]any{"workspace": "w2", "cols": 120, "rows": 40},
		map[string]any{"workspace": "w2", "viewer": true},
	}})
	h.waitFor("Showing")
	out = gohtml.UnescapeString(h.html())
	if strings.Contains(out, "No desktop window is showing") || strings.Contains(out, "(no window)") {
		t.Errorf("the windowless notice outlived the window's return:\n%s", out)
	}
}

// The git rollup reaches the window rows, and a workspace the sweep said
// nothing about stays silent rather than borrowing its neighbour's answer.
// That is the whole risk in drawing this: the rollup is keyed by workspace and
// the rows are drawn from the census, so a join that slipped would colour the
// wrong tree with real-looking data.
func TestWindowRowsCarryTheGitSyncRollup(t *testing.T) {
	h := newHarness(t, true)
	s := h.connect()
	s.deliver(map[string]any{"t": "clients", "total": 3, "sizers": 2, "cols": 200, "rows": 60, "views": []any{
		map[string]any{"workspace": "w1", "cols": 200, "rows": 60, "focused": true, "primary": true},
		map[string]any{"workspace": "w2", "cols": 120, "rows": 40},
		map[string]any{"workspace": "w1", "viewer": true},
	}})
	s.deliver(map[string]any{"t": "layout", "workspaces": []any{
		map[string]any{"id": "w1", "name": "cats", "active": true},
		map[string]any{"id": "w2", "name": "grmob"},
	}, "tabs": []any{}, "panes": []any{}, "borders": []any{}})
	// Only w1 is in the sweep. w2 is a workspace the server has nothing to say
	// about, which is the ordinary case, not a failure.
	s.deliver(map[string]any{"t": "ws_git", "workspaces": []any{
		map[string]any{"ws": "w1", "sync": "ahead", "branch": "main", "remote": "origin", "ahead": 2},
	}})
	h.waitFor("claude-opus-5")

	h.tap("Windows")
	h.waitFor("grmob")
	out := gohtml.UnescapeString(h.html())

	// The branch and the remote are named, because neither is safe to assume.
	if !strings.Contains(out, "main 2 ahead of origin") {
		t.Errorf("w1's git state is not on its row:\n%s", out)
	}
	// Said once: the phrase belongs to the workspace it was reported for.
	if n := strings.Count(out, "ahead"); n != 1 {
		t.Errorf("the git phrase appears %d times; only w1 was in the rollup:\n%s", n, out)
	}
	// Both rows carry a dot. The one with no answer draws the plain one rather
	// than nothing, so the column does not jump as sweeps come and go.
	if n := strings.Count(out, "●"); n != 2 {
		t.Errorf("want a dot on each of the 2 window rows, got %d:\n%s", n, out)
	}
	// Colour is reinforcement, so the dot is out of the accessibility tree and
	// the words in the subtitle are what a screen reader hears.
	if !strings.Contains(h.html(), `aria-hidden="true"`) {
		t.Errorf("the git dot is announced to screen readers as well as drawn:\n%s", h.html())
	}
}

// The checked-out branch is said after the trunk, on the row it was reported
// for, and it never takes the trunk's place: not in the words, and not in the
// dot's colour.
func TestWindowRowsSayWhetherTheCheckedOutBranchIsPushed(t *testing.T) {
	h := newHarness(t, true)
	s := h.connect()
	s.deliver(map[string]any{"t": "clients", "total": 2, "sizers": 2, "cols": 200, "rows": 60, "views": []any{
		map[string]any{"workspace": "w1", "cols": 200, "rows": 60, "focused": true, "primary": true},
		map[string]any{"workspace": "w2", "cols": 120, "rows": 40},
	}})
	s.deliver(map[string]any{"t": "layout", "workspaces": []any{
		map[string]any{"id": "w1", "name": "cats", "active": true},
		map[string]any{"id": "w2", "name": "grmob"},
	}, "tabs": []any{}, "panes": []any{}, "borders": []any{}})
	// w2 is listed for its branch alone: a repository with no main or master.
	s.deliver(map[string]any{"t": "ws_git", "workspaces": []any{
		map[string]any{"ws": "w1", "sync": "synced", "branch": "main", "remote": "origin",
			"head": map[string]any{"sync": "unpublished", "branch": "topic", "remote": "origin", "ahead": 2}},
		map[string]any{"ws": "w2", "sync": "", "branch": "", "remote": "",
			"head": map[string]any{"sync": "ahead", "branch": "spike", "remote": "fork", "ahead": 3}},
	}})
	h.waitFor("claude-opus-5")

	h.tap("Windows")
	h.waitFor("grmob")
	out := gohtml.UnescapeString(h.html())

	// The whole subtitle, so the order and the separators are pinned with it.
	// w2's shows that a missing trunk phrase leaves no gap behind.
	for _, want := range []string{
		"w1 · 200×60 · main in sync with origin · topic not on origin, 2 commits only here<",
		"w2 · 120×40 · spike 3 ahead of fork<",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no row says %q:\n%s", want, out)
		}
	}

	// w1's dot is the trunk's green under an unpushed branch, and w2's stays
	// muted: a branch with commits to push is not a trunk with commits to push.
	// Read in row order, so the two inks cannot pass by being swapped. The
	// theme is the one the app falls back to, as this desk has sent none.
	colors := themeFor(nil).Colors
	rest := out
	for _, dot := range []struct{ name, ink string }{
		{"w1", string(colors.Success)}, {"w2", string(colors.TextSecondary)},
	} {
		before, after, found := strings.Cut(rest, `; font-size:10px" aria-hidden="true">●`)
		if !found || !strings.HasSuffix(before, "color:"+dot.ink) {
			t.Errorf("%s's dot is not %s:\n%s", dot.name, dot.ink, out)
		}
		rest = after
	}
}

// Every state the server can send for the checked-out branch, in the row's
// words, and the cases that must say nothing at all.
func TestGitHeadPhrase(t *testing.T) {
	head := func(sync string, ahead int) wire.GitHeadInfo {
		return wire.GitHeadInfo{Sync: sync, Branch: "topic", Remote: "origin", Ahead: ahead}
	}
	for _, c := range []struct {
		name string
		head wire.GitHeadInfo
		want string
	}{
		{"unpushed work", head(wire.GitUnpublished, 2), "topic not on origin, 2 commits only here"},
		{"one commit is singular", head(wire.GitUnpublished, 1), "topic not on origin, 1 commit only here"},
		{"just cut, nothing to lose", head(wire.GitUnpublished, 0), "topic not on origin"},
		{"ahead", head(wire.GitAhead, 2), "topic 2 ahead of origin"},
		{"behind", head(wire.GitBehind, 0), "topic behind origin"},
		{"diverged", head(wire.GitDiverged, 3), "topic diverged from origin, 3 ahead"},
		{"diverged, uncounted", head(wire.GitDiverged, 0), "topic diverged from origin"},
		// Said, because a phone has no tooltip to say it in.
		{"in sync", head(wire.GitSynced, 0), "topic in sync with origin"},

		{"no remote named", wire.GitHeadInfo{Sync: wire.GitUnpublished, Branch: "topic"}, "topic not on the remote"},
		{"diverged, no remote named", wire.GitHeadInfo{Sync: wire.GitDiverged, Branch: "topic"}, "topic diverged"},

		{"no other branch checked out", wire.GitHeadInfo{}, ""},
		{"no branch name", wire.GitHeadInfo{Sync: wire.GitAhead, Remote: "origin", Ahead: 2}, ""},
		{"a newer server's state", head("sideways", 2), ""},
	} {
		if got := gitHeadPhrase(c.head); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestAlertsShowNotificationsNewestFirstAndNoRecordUntilTold(t *testing.T) {
	h := newHarness(t, true)
	s := h.connect()
	s.deliver(map[string]any{"t": "notify", "kind": "attention", "message": "Claude needs input", "pane": 3, "pub": "w1:p3"})
	s.deliver(map[string]any{"t": "notify", "kind": "finished", "message": "Build finished", "body": "exit 0"})
	h.waitFor("claude-opus-5")

	h.tap("Alerts")
	h.waitFor("Build finished")
	out := gohtml.UnescapeString(h.html())
	if strings.Index(out, "Build finished") > strings.Index(out, "Claude needs input") {
		t.Errorf("notifications are not newest first:\n%s", out)
	}
	if strings.Contains(out, "Recording") {
		t.Errorf("a record indicator was drawn before the server sent one:\n%s", out)
	}

	s.deliver(map[string]any{"t": "record", "recording": true, "steps": 4})
	h.waitFor("Recording 4 steps")
}

// Each keystroke arrives as the input's whole value and re-renders the
// form; the value must survive that round trip, and a keystroke in one
// field must not reset another. This is the copy-on-write update helper's
// contract, and the bug a stale closure over the form struct would cause.
func TestTypedInputPersistsAcrossKeystrokes(t *testing.T) {
	h := newHarness(t, false)
	h.settle()
	h.typeInto("192.168.1.20", "1")
	h.settle()
	if !strings.Contains(h.html(), `value="1"`) {
		t.Fatalf("after the first keystroke:\n%s", h.html())
	}
	h.typeInto("192.168.1.20", "12")
	h.settle()
	if !strings.Contains(h.html(), `value="12"`) {
		t.Fatalf("after the second keystroke:\n%s", h.html())
	}
	h.typeInto("shared password", "s")
	h.settle()
	out := h.html()
	if !strings.Contains(out, `value="12"`) || !strings.Contains(out, `value="s"`) {
		t.Fatalf("a keystroke in one field disturbed another:\n%s", out)
	}
}

// A follow is a property of the phone's view, not of one socket. When the
// socket drops, the redial's Init must name the same workspace, or a phone
// watching a side window jumps back to the primary view on every network
// blip. The pin is only carried once the server has acknowledged it.
func TestFollowSurvivesASocketDrop(t *testing.T) {
	h := newHarness(t, true)
	s1 := h.connect()
	s1.deliver(map[string]any{"t": "clients", "total": 3, "sizers": 2, "cols": 200, "rows": 60, "views": []any{
		map[string]any{"workspace": "w1", "cols": 200, "rows": 60, "focused": true, "primary": true},
		map[string]any{"workspace": "w2", "cols": 120, "rows": 40},
		map[string]any{"workspace": "w1", "viewer": true},
	}})
	s1.deliver(map[string]any{"t": "layout", "workspaces": []any{
		map[string]any{"id": "w1", "name": "cats", "active": true},
		map[string]any{"id": "w2", "name": "grmob"},
	}, "tabs": []any{}, "panes": []any{}, "borders": []any{}})
	h.waitFor("claude-opus-5")
	if init := s1.sentNamed("init"); len(init) != 1 || init[0]["workspace"] != nil {
		t.Fatalf("first init should follow the primary view: %v", init)
	}

	h.tap("Windows")
	h.waitFor("grmob")
	h.tap("grmob")
	deadline := time.Now().Add(2 * time.Second)
	var cmds []map[string]any
	for time.Now().Before(deadline) {
		if cmds = s1.sentNamed("workspace.focus"); len(cmds) > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if len(cmds) != 1 {
		t.Fatalf("want one workspace.focus, got %d", len(cmds))
	}
	s1.deliver(map[string]any{"t": "cmd_result", "id": cmds[0]["id"], "ok": true})
	// The pin lands on the Conn only after the ok; give the reply a moment.
	time.Sleep(50 * time.Millisecond)

	s1.drop()
	h.waitFor("Reconnecting")
	// While the socket is down the screen must not blame the server's
	// version for the phone's inability to follow right now.
	if shows(h.html(), "does not support per-window following") {
		t.Errorf("the reconnect gap is reported as a missing capability:\n%s", h.html())
	}

	s2 := h.desk.socket(t, 1)
	// The socket exists once the dial returns, but the client writes its
	// init on its own goroutine after that, so the frame is polled for as
	// workspace.focus is above. Read at once, this raced: it failed about
	// one run in fifteen once grmob's render loop moved the timing.
	var init []map[string]any
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if init = s2.sentNamed("init"); len(init) > 0 {
			break
		}
	}
	if len(init) != 1 {
		t.Fatalf("the second socket got %d init messages", len(init))
	}
	if init[0]["workspace"] != "w2" {
		t.Errorf("redial init lost the follow pin: %v", init[0])
	}
}

// The foreground transition finds a severed socket at once. Nothing has
// failed from the phone's side — Recv is still blocked, the keep-alive has
// not ticked — so only the probe Resume sends can tell, and it has to fail
// the connection so the loop redials with a fresh handshake. This runs the
// whole chain: core's lifecycle record → Services.Bind's subscription →
// Connection.Resume → Conn.Probe → the socket's Ping → the reconnect loop.
func TestForegroundProbesTheSocketAndRedials(t *testing.T) {
	t.Cleanup(func() { core.ReceiveLifecycle(core.LifecycleActive) })
	h := newHarness(t, true)
	s1 := h.connect()
	h.waitFor("claude-opus-5")

	// A healthy socket survives a foreground: no redial, no banner.
	core.ReceiveLifecycle(core.LifecycleBackground)
	core.ReceiveLifecycle(core.LifecycleActive)
	time.Sleep(50 * time.Millisecond)
	if n := h.desk.dials(); n != 1 {
		t.Fatalf("a healthy socket was redialled: %d dials", n)
	}

	// The phone goes away; the OS severs the socket without a word.
	core.ReceiveLifecycle(core.LifecycleBackground)
	s1.failPings()
	core.ReceiveLifecycle(core.LifecycleActive)

	h.waitFor("Reconnecting")
	s2 := h.desk.socket(t, 1)
	s2.deliver(welcome(wire.CapViewer, wire.CapWindow))
	s2.deliver(agentsRollup())
	h.waitFor("claude-opus-5")
	if n := len(s2.sentNamed("init")); n != 1 {
		t.Errorf("the second socket got %d init messages", n)
	}
	if shows(h.html(), "Reconnecting") {
		t.Errorf("banner still up after the resume redial")
	}
}
