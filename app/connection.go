package catsapp

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/rohanthewiz/cats-mobile/internal/catsclient"
	"github.com/rohanthewiz/cats-mobile/internal/store"
	"github.com/rohanthewiz/cats/wire"
)

// Connection is the app's one live link to a catway: the reconnect loop,
// the Session it folds messages into, and the status the screens show.
//
// # The shape, as the plan drew it
//
//	WS reader goroutine ──► c.mu.Lock(); session.Apply(msg); Unlock()
//	                     ──► notify()   (ctx.RequestRender: the render manager
//	                                     coalesces a burst of PaneDiffs into
//	                                     one pass, because a pass drains the
//	                                     dirty flag rather than a queue)
//
// The Session has no lock of its own (see catsclient's package doc); this
// type holds it behind mu and takes that lock around Apply and around every
// read a render pass makes through Read. The connection lives at the root
// scope for the life of the process, not in a navigation frame: popping the
// pane screen must stop nothing.
//
// # Generations
//
// Connect may be called again (a new pairing, a switch of endpoint, a retry)
// while an old loop is still winding down. Every loop carries a generation
// number, and a message or status write from a loop that is no longer the
// current one is dropped. Without this an old socket's final "disconnected"
// could overwrite the new socket's "connected".
type Connection struct {
	mu       sync.Mutex
	session  *catsclient.Session
	conn     *catsclient.Conn
	status   Status
	lastErr  error
	endpoint catsclient.Endpoint
	// certSeen is the fingerprint the server presented when the pin refused
	// it, for the mismatch screen to show.
	certSeen string
	// agentsAt is when the last agents rollup arrived. since_ms is an age as
	// of the rollup, and the rollup only goes out on a change, so the label
	// has to tick from here (see AgentAge).
	agentsAt time.Time
	// watch remembers which agents were blocked in the last rollup, so the
	// next one can be read as a change (attention.go). Reset by Connect, kept
	// across a socket drop.
	watch blockedWatch
	// rollups counts agents rollups for the life of the process. It is never
	// reset, not even by Connect, so "a rollup has arrived since N" is always
	// a plain comparison. A pane link parked against a stale session waits
	// for the next rollup to decide whether its pane exists (panelink.go).
	rollups uint64
	// onRollup runs after every agents rollup has been folded, outside mu.
	// Services installs it once from Bind; until then it is a no-op.
	onRollup func()
	// grid is the agent grid the shell wants up, restated on every pass
	// (WantGrid): the tiles on screen, or the one pane that is open. What the
	// server was told lives on the Conn, and gridSender is the Conn whose
	// sender is closing the gap between the two, nil for none.
	// gridFailed is the last one that could not be sent, and on which Conn.
	grid       catsclient.AgentGrid
	gridSender *catsclient.Conn
	gridFailed struct {
		conn *catsclient.Conn
		grid catsclient.AgentGrid
	}
	gen    int
	cancel context.CancelFunc
	// wake is signalled by Retry so a loop sitting in its backoff wait tries
	// again now. Buffer of one: a second Retry during the same wait is the
	// same request.
	wake chan struct{}

	notify func()
	dialer Dialer
	store  *store.Store
}

// Status is where the connection is, for the banner and the More screen.
type Status int

const (
	// StatusIdle: no endpoint, nothing dialled.
	StatusIdle Status = iota
	// StatusConnecting: dialling, or waiting for the welcome.
	StatusConnecting
	StatusConnected
	// StatusReconnecting: the socket dropped and the backoff ladder is
	// running. The last session state stays on screen, marked stale.
	StatusReconnecting
	// StatusCertMismatch: a pin exists and the server's certificate is not
	// it. A hard stop, never retried: the only way out is "forget device"
	// and a fresh pairing.
	StatusCertMismatch
	// StatusUnauthorized: the server refused the credential. The device
	// grant was revoked at the desk, or (paired with an older desk) the
	// session expired or the desk restarted; re-pair.
	StatusUnauthorized
	// StatusVersionMismatch: the server speaks a protocol version this app
	// does not. "App update required."
	StatusVersionMismatch
)

func (s Status) String() string {
	switch s {
	case StatusIdle:
		return "Not connected"
	case StatusConnecting:
		return "Connecting…"
	case StatusConnected:
		return "Connected"
	case StatusReconnecting:
		return "Reconnecting…"
	case StatusCertMismatch:
		return "Certificate changed"
	case StatusUnauthorized:
		return "Not recognised"
	case StatusVersionMismatch:
		return "App update required"
	}
	return "Unknown"
}

// Dialer opens the transport. It is the seam the tests use to replace the
// network with a fake socket, so every screen test runs the real fold over
// a recorded transcript rather than a mock of the session.
type Dialer func(ctx context.Context, endpoint catsclient.Endpoint, opts catsclient.DialOptions) (catsclient.Socket, error)

func newConnection(st *store.Store, dialer Dialer) *Connection {
	return &Connection{
		session:  catsclient.NewSession(),
		store:    st,
		dialer:   dialer,
		wake:     make(chan struct{}, 1),
		notify:   func() {},
		onRollup: func() {},
	}
}

// SetOnRollup installs the function run after every agents rollup. Called
// once from Bind, before Connect, so no rollup can arrive without it.
func (c *Connection) SetOnRollup(fn func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if fn != nil {
		c.onRollup = fn
	}
}

// FindAgent looks up an agent by its public handle ("w1:p3") in the latest
// rollup. It also returns how many rollups had arrived when it looked, from
// the same critical section. That lets a caller that finds nothing tell
// apart "the rollup it read already lacked the pane" and "a newer rollup
// arrived after it read".
func (c *Connection) FindAgent(pub string) (pane uint32, found bool, rollups uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, item := range c.session.Agents {
		if item.Pub == pub {
			return item.Pane, true, c.rollups
		}
	}
	return 0, false, c.rollups
}

// SetNotify installs the render trigger. Called once from Bind.
func (c *Connection) SetNotify(fn func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if fn != nil {
		c.notify = fn
	}
}

// redraw asks for a pass, for something that changed what a screen draws without a
// message from the desk (a picture that has arrived).
func (c *Connection) redraw() {
	c.mu.Lock()
	notify := c.notify
	c.mu.Unlock()
	notify()
}

// Connect starts (or restarts) the reconnect loop against endpoint. Any
// previous loop is cancelled; its socket closes on its own goroutine, so this
// never blocks a tap handler.
func (c *Connection) Connect(endpoint catsclient.Endpoint) {
	c.mu.Lock()
	if c.cancel != nil {
		c.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	c.gen++
	gen := c.gen
	if endpoint.ID != c.endpoint.ID {
		// Its open tile is a pane id, which would name some other pane on
		// another desk. A retry of the same desk keeps the grid it had.
		c.grid = catsclient.AgentGrid{}
	}
	c.endpoint = endpoint
	c.status = StatusConnecting
	c.lastErr = nil
	c.certSeen = ""
	c.conn = nil
	c.session = catsclient.NewSession()
	// A new pairing or endpoint is a different desk: its first rollup seeds
	// the watch again rather than announcing every agent already blocked.
	c.watch.reset()
	c.mu.Unlock()
	c.notify()

	go c.run(ctx, gen, endpoint)
}

// Disconnect stops the loop and drops the session. Used by "forget device"
// and by switching endpoints.
func (c *Connection) Disconnect() {
	c.mu.Lock()
	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
	}
	c.gen++
	c.status = StatusIdle
	c.conn = nil
	c.grid = catsclient.AgentGrid{}
	c.session = catsclient.NewSession()
	c.mu.Unlock()
	c.notify()
}

// WantGrid states the agent grid the shell is drawing (the zero value for
// none) and sees that the server streams it. Called on every pass with
// whatever that pass draws, so it returns at once unless something changed:
// a fold, a pane opened, the grid closed.
//
// The shell states what it draws and not what the server can do about it. A
// server too old to stream one chosen pane is told there is no grid
// (catsclient.Conn.Servable), here rather than in the shell because the want
// also has to be right for a socket that has not said yet what it can do.
//
// The want lives here rather than on the Conn so that it outlasts one. A redial
// carries it in the handshake, and one stated while the phone was offline is
// sent on connecting.
func (c *Connection) WantGrid(g catsclient.AgentGrid) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.grid = g
	c.startGridSenderLocked()
}

// startGridSenderLocked runs a sender if the server has not been told about the
// current want and nobody is telling it already.
//
// One sender per Conn, and not a goroutine per change, because the changes come
// in bursts (a tile opened as the phone folds) and only the last one matters.
// Sent from separate goroutines they could arrive in any order, and the server
// would keep whichever came last.
//
// A want this socket has already refused is not asked for again: every pass
// restates it, and would get the same answer. A different one is, and so is the
// same one on the next socket, whose handshake carries it.
func (c *Connection) startGridSenderLocked() {
	conn := c.conn
	if conn == nil || c.status != StatusConnected || c.gridSender == conn {
		return
	}
	want := conn.Servable(c.grid)
	if conn.Grid() == want || (c.gridFailed.conn == conn && c.gridFailed.grid == want) {
		return
	}
	c.gridSender = conn
	go c.sendGrid(conn)
}

func (c *Connection) sendGrid(conn *catsclient.Conn) {
	for {
		c.mu.Lock()
		want := conn.Servable(c.grid)
		if c.conn != conn || conn.Grid() == want {
			if c.gridSender == conn {
				c.gridSender = nil
			}
			c.mu.Unlock()
			return
		}
		c.mu.Unlock()

		err := conn.SetGrid(context.Background(), want)
		if err == nil {
			continue
		}
		c.mu.Lock()
		if c.gridSender == conn {
			c.gridSender = nil
		}
		c.gridFailed.conn, c.gridFailed.grid = conn, want
		// What the shell wants may have moved on while this one was failing.
		c.startGridSenderLocked()
		c.mu.Unlock()
		// A socket that died under the call is the banner's to report.
		if want.On() && !conn.IsClosed() {
			what := "the agent grid"
			if want.Open != 0 {
				what = "the pane"
			}
			toast("Could not show " + what + ": " + err.Error())
		}
		return
	}
}

// paneFeed is why the server is, or is not, sending an opened pane's frames.
type paneFeed int

const (
	// feedComing: it has been asked for them, or is about to be. Also the
	// answer while disconnected, when the banner says why nothing moves.
	feedComing paneFeed = iota
	// feedAtDesk: a desk too old to be asked. It sends them while one of its
	// windows has the pane on screen, and at no other time.
	feedAtDesk
	// feedNone: it was asked and is not sending them, which leaves one reason:
	// there is no such terminal. The pane closed, or its workspace is asleep.
	feedNone
)

// PaneFeed says what to make of a pane that is open and not being streamed.
// streamed is catsclient.Session.Streams for it, read by the caller, who has the
// session locked for everything else it draws.
//
// Conn.Grid is only updated once the server has answered, and the layout with
// the result arrives before the answer. So a pane that Conn.Grid names and the
// layout lacks was refused, and not merely slow.
func (c *Connection) PaneFeed(pane uint32, streamed bool) paneFeed {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch conn := c.conn; {
	case conn == nil || c.status != StatusConnected:
		return feedComing
	case !conn.HasCap(wire.CapViewerPane):
		return feedAtDesk
	case !streamed && conn.Grid().Open == pane:
		return feedNone
	}
	return feedComing
}

// Retry asks a loop that is waiting out its backoff to try now, and restarts
// a loop that stopped on a hard error (the user tapped "try again" after
// fixing something). A user who asks is saying they think it should work;
// making them wait out a 30 s ladder answers that with a shrug.
func (c *Connection) Retry() {
	c.mu.Lock()
	status := c.status
	endpoint := c.endpoint
	running := c.cancel != nil
	c.mu.Unlock()

	if running && status == StatusReconnecting {
		select {
		case c.wake <- struct{}{}:
		default:
		}
		return
	}
	if endpoint.Host != "" {
		c.Connect(endpoint)
	}
}

// Resume is the foreground transition: the app is back on screen after
// some time away, and whatever the socket was doing while the phone sat in
// a pocket is suspect. It is the reason the lifecycle event exists (plan
// §12: a long-backgrounded phone used to reconnect on its first failed
// write, not on foreground). Called from Services.Bind's lifecycle
// subscription; safe from any goroutine and never blocks the caller.
//
// What it does depends on where the loop is:
//
//   - Reconnecting: the loop is asleep in its backoff, possibly for the full
//     30 s ceiling after an hour of failed dials in the background. Wake it,
//     so the first dial happens now — the same nudge Retry gives, minus the
//     restart of a hard-stopped loop, which is the user's call and stays
//     behind the button.
//   - Connected: probe the socket. The OS may have severed it without a
//     word; the probe fails the Conn if so, Done fires, and the loop redials
//     from the bottom of its ladder. Bounded so a socket that is merely slow
//     to answer is treated as dead — for a probe, a fast wrong answer beats
//     a slow right one, and a healthy socket answers in one round trip.
//   - Anything else (idle, a hard stop, mid-dial): nothing to do. A dial in
//     flight already is the reconnect.
func (c *Connection) Resume() {
	c.mu.Lock()
	status := c.status
	conn := c.conn
	c.mu.Unlock()

	switch status {
	case StatusReconnecting:
		select {
		case c.wake <- struct{}{}:
		default:
		}
	case StatusConnected:
		if conn == nil {
			return
		}
		// Off the caller's goroutine: the lifecycle event is delivered on
		// the bridge's serial executor, and a ping round trip there would
		// hold up every tap behind it.
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
			defer cancel()
			_ = conn.Probe(ctx)
		}()
	}
}

// probeTimeout bounds the resume probe. Long enough for a cellular round
// trip after a radio wake-up, short enough that a dead socket is replaced
// before the user has finished reading the screen.
const probeTimeout = 5 * time.Second

// run is one generation of the reconnect loop. It returns when ctx is
// cancelled or on a hard stop (certificate mismatch, refused credential,
// protocol mismatch); every other failure walks the backoff ladder.
func (c *Connection) run(ctx context.Context, gen int, endpoint catsclient.Endpoint) {
	backoff := catsclient.NewBackoff(nil)
	// workspace is the follow pin carried from one socket to the next. A pin
	// lives on the Conn that set it (FollowWorkspace updates it only after the
	// server said ok), and that Conn dies with its socket; without this the
	// redial would open on the primary view and a phone watching a side
	// window would silently jump back on every network blip. Scoped to the
	// generation on purpose: Connect starts a fresh loop, and a new pairing or
	// endpoint has no business inheriting a workspace id from another desk.
	workspace := ""
	for {
		if !c.setStatus(gen, StatusConnecting, nil) {
			return
		}

		token, _, _ := c.store.ReadToken(endpoint.ID)
		pin, _, _ := c.store.ReadPin(endpoint.ID)
		if pin == "" {
			// The pairing QR carried one; the dial should check against it
			// even before the first successful connect has stored it.
			pin = endpoint.PinnedSHA256
		}

		// The decision callback runs synchronously inside the TLS handshake,
		// so by the time the dial returns it has either fired or there was
		// no self-signed certificate to decide about.
		var decision *catsclient.CertDecision
		socket, err := c.dialer(ctx, endpoint, catsclient.DialOptions{
			// BearerFor drops the NoAuthSession marker a desk without auth
			// was paired with, so that desk is dialled with no bearer.
			Token:     catsclient.BearerFor(token),
			StoredPin: pin,
			OnCertDecision: func(d catsclient.CertDecision) {
				decision = &d
			},
		})
		if ctx.Err() != nil {
			if socket != nil {
				_ = socket.Close()
			}
			return
		}
		if decision != nil && decision.Verdict == catsclient.VerdictFirstUse {
			// Trust on first use: remember what we saw, so a later change is
			// a mismatch rather than another first use.
			_ = c.store.WritePin(endpoint.ID, decision.Fingerprint)
		}
		if err != nil {
			switch {
			case errors.Is(err, catsclient.ErrCertMismatch):
				seen := ""
				if decision != nil {
					seen = decision.Fingerprint
				}
				c.mu.Lock()
				if gen == c.gen {
					c.certSeen = seen
				}
				c.mu.Unlock()
				c.setStatus(gen, StatusCertMismatch, err)
				return
			case isUnauthorized(err):
				c.setStatus(gen, StatusUnauthorized, err)
				return
			}
			if !c.setStatus(gen, StatusReconnecting, err) {
				return
			}
			if !c.wait(ctx, backoff.Next()) {
				return
			}
			continue
		}

		// A new socket: the grids from the old one are corruption waiting to
		// happen (diff indices relative to another frame's width), so the
		// session drops them before the first message can arrive.
		c.mu.Lock()
		if gen != c.gen {
			c.mu.Unlock()
			_ = socket.Close()
			return
		}
		c.session.ResetForNewSocket()
		conn := catsclient.New(socket, catsclient.Options{
			Endpoint:  endpoint,
			Workspace: workspace,
			Client:    clientLabel(runtime.GOOS),
			Grid:      c.grid,
			OnMessage: func(msg any) { c.onMessage(gen, msg) },
		})
		c.conn = conn
		c.mu.Unlock()

		if _, err := conn.Welcome(ctx); err != nil {
			_ = conn.Close()
			if ctx.Err() != nil {
				return
			}
			var mismatch *catsclient.VersionMismatchError
			var refused *catsclient.CommandError
			if errors.As(err, &mismatch) || errors.As(err, &refused) {
				// The server said no to the handshake itself. Retrying
				// cannot change its mind; the app needs updating (or the
				// server does).
				c.setStatus(gen, StatusVersionMismatch, err)
				return
			}
			if !c.setStatus(gen, StatusReconnecting, err) {
				return
			}
			if !c.wait(ctx, backoff.Next()) {
				return
			}
			continue
		}

		backoff.Reset()
		if !c.setStatus(gen, StatusConnected, nil) {
			_ = conn.Close()
			return
		}

		select {
		case <-ctx.Done():
			_ = conn.Close()
			return
		case <-conn.Done():
		}
		cause := conn.Err()
		// Whatever the user last asked to follow on this socket is what the
		// next one asks for in its Init. An id the server no longer knows is
		// fine to send: the server falls back to the primary view, and the
		// Windows screen marks "Showing" from the server's layout, not from
		// this pin.
		workspace = conn.PinnedWorkspace()
		c.mu.Lock()
		if gen == c.gen && c.conn == conn {
			c.conn = nil
		}
		c.mu.Unlock()
		if !c.setStatus(gen, StatusReconnecting, cause) {
			return
		}
		if !c.wait(ctx, backoff.Next()) {
			return
		}
	}
}

// wait sleeps out one backoff step, cut short by Retry or cancellation.
// Reports false when the loop should stop.
func (c *Connection) wait(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-c.wake:
		return true
	case <-timer.C:
		return true
	}
}

// setStatus records a status change for generation gen, and reports false
// if that generation is no longer the current one (so the loop exits).
func (c *Connection) setStatus(gen int, status Status, err error) bool {
	c.mu.Lock()
	if gen != c.gen {
		c.mu.Unlock()
		return false
	}
	c.status = status
	c.lastErr = err
	// Connected is the first moment a want that changed during the dial, after
	// the handshake had been written, can be sent. Nothing to do otherwise.
	c.startGridSenderLocked()
	c.mu.Unlock()
	c.notify()
	return true
}

// onMessage is the fold: runs on the socket's reader goroutine, one message
// at a time, under the lock a render pass also takes.
func (c *Connection) onMessage(gen int, msg any) {
	c.mu.Lock()
	if gen != c.gen {
		c.mu.Unlock()
		return
	}
	c.session.Apply(msg)
	var became []wire.AgentItem
	var cleared []string
	// wsLabels is resolved under the lock for the same reason the roster
	// screen resolves it there: announce runs after the lock is released and
	// must not read the session.
	wsLabels := map[string]string{}
	_, isRollup := msg.(*wire.Agents)
	onRollup := c.onRollup
	if isRollup {
		c.agentsAt = time.Now()
		c.rollups++
		// Read off the folded session rather than the message, so the watch
		// sees exactly the roster the screens will draw.
		became, cleared = c.watch.observe(c.session.Agents)
		for _, item := range became {
			wsLabels[item.Workspace] = c.session.WorkspaceLabel(item.Workspace)
		}
	}
	c.mu.Unlock()
	// Outside the lock: announce sends system events, which a native shell
	// handles synchronously, and a render pass may be waiting on mu.
	announce(became, cleared, wsLabels)
	// Also outside the lock: a parked pane link resolves here, which reads
	// the session back through FindAgent (mu) and may navigate.
	if isRollup {
		onRollup()
	}
	c.notify()
}

// Read runs fn with the session under the lock. Every render-pass read goes
// through here; fn must not block and must not call back into Connection.
func (c *Connection) Read(fn func(s *catsclient.Session)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	fn(c.session)
}

// Update runs fn with the session under the lock and then triggers a render,
// for the few places the phone changes what it knows without a message from
// the wire (an answered notification, say). Same rules as Read: fn must not
// block and must not call back into Connection.
func (c *Connection) Update(fn func(s *catsclient.Session)) {
	c.mu.Lock()
	fn(c.session)
	c.mu.Unlock()
	c.notify()
}

// Info is a snapshot of the connection's state for a render pass.
type Info struct {
	Status   Status
	Err      error
	Endpoint catsclient.Endpoint
	CertSeen string
	// Caps is the server's advertised capability set, empty when not
	// connected. Screens gate window-following and pane-addressed input on
	// it.
	Caps []string
}

func (c *Connection) Info() Info {
	c.mu.Lock()
	defer c.mu.Unlock()
	info := Info{
		Status:   c.status,
		Err:      c.lastErr,
		Endpoint: c.endpoint,
		CertSeen: c.certSeen,
	}
	if c.conn != nil {
		info.Caps = c.conn.Caps()
	}
	return info
}

// HasCap reports whether the live server advertised a capability. False
// when disconnected.
func (c *Connection) HasCap(name string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.conn != nil && c.conn.HasCap(name)
}

// Live is the current Conn for issuing commands, or nil while disconnected.
// Callers hold it only for the duration of one command; a reconnect makes a
// new one.
func (c *Connection) Live() *catsclient.Conn {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil || c.conn.IsClosed() {
		return nil
	}
	return c.conn
}

// AgentAge is how long an agent has been in its state, as of now: the
// rollup's since_ms plus the time since the rollup arrived. Negative
// since_ms means the age was never published; that is reported as -1 so a
// label can say nothing rather than "0s".
func (c *Connection) AgentAge(item wire.AgentItem) time.Duration {
	if item.SinceMs < 0 {
		return -1
	}
	c.mu.Lock()
	at := c.agentsAt
	c.mu.Unlock()
	age := time.Duration(item.SinceMs) * time.Millisecond
	if !at.IsZero() {
		age += time.Since(at)
	}
	return age
}

// isUnauthorized recognises a refused credential in a dial error.
//
// coder/websocket reports a non-101 upgrade as an error whose text carries
// the status code, and there is no typed error to unwrap for it. Matching on
// the code is a string test, and it is here in one place with this note so
// that a library change that reshapes the message breaks one function.
func isUnauthorized(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "401") || strings.Contains(msg, "403")
}
