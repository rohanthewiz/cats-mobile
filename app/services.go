package catsapp

import (
	"context"
	"sync"
	"time"

	"github.com/rohanthewiz/cats-mobile/internal/catsclient"
	"github.com/rohanthewiz/cats-mobile/internal/store"
	"github.com/rohanthewiz/grmob/core"
)

// Services holds the app's long-lived objects: the persistence store and the
// one connection to the active catway.
//
// # Why a package singleton rather than something threaded through the tree
//
// grmob's Context carries hook slots, a theme and a config struct, and
// nothing else an app can extend, so the choice is between a singleton and
// threading pointers through every screen signature. A singleton is also
// what the framework itself assumes: mobile.Register installs one root view
// for the process, mobile.DataDir names one writable directory, and bytdb
// takes an exclusive lock on the file underneath it. Same shape as
// church_mobile's services and grmob's own examples/todoapp.
//
// Everything here is safe for concurrent use: renders read it, tap handlers
// mutate it, and the socket's reader goroutine writes into it.
type Services struct {
	Store *store.Store
	Conn  *Connection
	// Images has the pictures of the open pane; see paneimages.go.
	Images *paneImages

	bootOnce sync.Once
	// navMu guards navCtx, the navigator's root context as the shell last
	// rendered it. A notification tap arrives on a host-event goroutine with
	// no context of its own, and opening the pane needs one; see
	// openFromNotification in attention.go.
	navMu  sync.Mutex
	navCtx *core.Context
	// stopTap cancels Bind's core.OnNotificationTap subscription, for the
	// same test-binary reason as stopLifecycle.
	stopTap func()
	// stopLifecycle cancels Bind's core.OnLifecycle subscription. The
	// subscription is process-wide and the app never needs it gone, but a
	// test binary builds many Services in one process and each one's
	// subscription would otherwise outlive it, resuming a connection whose
	// test has finished.
	stopLifecycle func()
	// stopDeepLink cancels Bind's core.OnDeepLink subscription, for the same
	// test-binary reason as stopLifecycle.
	stopDeepLink func()
	// requestRender asks the render loop for a pass. Held because a deep link
	// arrives on a host-event goroutine with no context of its own, and the
	// link it parks is only picked up by a render; see deeplink.go.
	requestRender func()
	// linkMu guards pendingLink, a cats://pair link the OS handed the app that
	// the pair screen has not taken yet.
	linkMu      sync.Mutex
	pendingLink string
	// paneLinkMu guards the pane link parked until a rollup can resolve it:
	// the handle, the rollup count it was checked against, and when it
	// arrived. A separate mutex from linkMu because it is held across a
	// Connection lookup, and nothing else should end up ordered under that.
	// See panelink.go.
	paneLinkMu   sync.Mutex
	pendingPane  string
	pendingSeen  uint64
	pendingSince time.Time
	// paneMu guards openPane, the pane the shell is showing: full screen on
	// a folded phone, beside the sidebar on an unfolded one. Held here, not
	// in a hook slot, because three places with no shared context set it (a
	// roster row, an alert row, a notification tap on a host-event
	// goroutine) and because it must outlive the layout that drew it: a fold
	// swaps the whole shell tree, and the open pane is what carries over.
	// See layout.go.
	paneMu   sync.Mutex
	openPane paneRef
	// grid is the agent grid being up, zero for not. Also under paneMu, since
	// opening and closing it swaps openPane too. See agentgrid.go.
	grid gridPlace
	// composer is where the composer holding input focus was drawn, zero
	// when none is known to. Also under paneMu. Read by the tabletop split,
	// which steps aside while someone is typing; see composerAt in
	// layout.go for why it is a place and not a flag on the pane.
	composer composerAt
	// keyboardSeen is whether the window has reported the software keyboard
	// up since the composer recorded in composer took focus. Also under
	// paneMu, and reset whenever that record changes. With it, a keyboard
	// reported down means Back put it away with focus kept, and the split
	// returns; see composingAt in layout.go.
	keyboardSeen bool
	// peeking is whether the roster is slid over the open pane while the
	// sidebar is hidden (the peek, see layout.go). Also under paneMu, and
	// here rather than in a hook slot for openPane's reason: the row that
	// closes it by opening a pane calls OpenPane, with no context to reach
	// a slot through.
	peeking bool
}

var (
	servicesOnce sync.Once
	services     *Services
)

// Get returns the process-wide services, building them on first use.
func Get() *Services {
	servicesOnce.Do(func() {
		services = newServices(store.Open(), realDialer)
	})
	return services
}

// newServices builds a Services around an explicit store and dialer. Tests
// use it with a memory store and a fake socket; Get uses it with the real
// ones.
func newServices(st *store.Store, dialer Dialer) *Services {
	s := &Services{
		Store: st,
		Conn:  newConnection(st, dialer),
	}
	s.Images = newPaneImages(s.Conn.PaneImage, s.Conn.redraw)
	return s
}

// Bind attaches the render loop and runs the boot sequence, exactly once.
// Called from the root view's first render, the earliest point at which a
// Context exists (mobile.Register runs in package init, before there is one).
//
// The boot sequence is one thing: if the phone has an active endpoint, dial
// it. Pairing state is read straight from the store on every pass, so there
// is nothing to restore into memory first.
func (s *Services) Bind(ctx interface{ RequestRender() }) {
	s.bootOnce.Do(func() {
		s.Conn.SetNotify(ctx.RequestRender)
		// A pane link that arrived before the session knew its pane is
		// resolved by the next rollup. Installed before the tap and deep-link
		// subscriptions below, which are what park one, and before Connect,
		// which is what brings the rollup. See panelink.go.
		s.Conn.SetOnRollup(s.resolvePendingPane)
		// Foreground → Resume. Subscribed here rather than in a component
		// because the connection outlives every screen, and because
		// core.OnLifecycle is process-wide: a component would have to guard
		// against subscribing on every render, and this runs once. Only the
		// active transition matters — there is nothing to do on the way
		// out, the socket is left to the OS — so the other two states are
		// ignored rather than mapped to anything.
		s.stopLifecycle = core.OnLifecycle(func(state core.LifecycleState) {
			if state == core.LifecycleActive {
				s.Conn.Resume()
			}
		})
		// Recorded before either subscription below, since both subscribers
		// call it (a deep link parks itself for a pass; a notification tap
		// opens a pane through OpenPane). Assigning it after a subscription
		// was live would leave a window where the subscriber reads it
		// unsynchronized.
		s.requestRender = ctx.RequestRender
		// A tapped notification names the pane that blocked. Subscribed here
		// for the lifecycle subscription's reasons, and before the shell's
		// first report can arrive: Android reports a cold-launch tap right
		// after the runtime starts, which is after this first pass.
		s.stopTap = core.OnNotificationTap(s.openFromNotification)
		// A cats://pair link the OS was asked to open. Subscribed here for the
		// reasons above, and the timing is the same as the notification tap's:
		// both shells report a cold-launch URL just after the runtime starts,
		// which is after this first pass. See deeplink.go.
		s.stopDeepLink = core.OnDeepLink(s.receiveDeepLink)
		if endpoint, ok := s.Store.Active(); ok {
			s.Conn.Connect(endpoint)
		}
	})
}

// Paired reports whether the phone has an endpoint to connect to. The shell
// shows the pair screen until this is true.
func (s *Services) Paired() bool {
	_, ok := s.Store.Active()
	return ok
}

// realDialer is the production Dialer: catsclient's own Dial, which on
// native sends the bearer and pins the certificate, and on WASM dials bare
// and relies on the cookie POST /login set (see catsclient/dial_js.go).
func realDialer(ctx context.Context, endpoint catsclient.Endpoint, opts catsclient.DialOptions) (catsclient.Socket, error) {
	socket, err := catsclient.Dial(ctx, endpoint, opts)
	if err != nil {
		// Returning a typed nil through an interface would be a non-nil
		// interface holding a nil pointer; the explicit nil keeps the
		// caller's `socket == nil` honest.
		return nil, err
	}
	return socket, nil
}
