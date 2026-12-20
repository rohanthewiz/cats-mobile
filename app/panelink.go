package catsapp

import (
	"net/url"
	"strings"
	"time"

	"github.com/rohanthewiz/cats-mobile/internal/catsclient"
	"github.com/rohanthewiz/grmob/core"
)

// Pane links: "open the pane w1:p3", from whichever notification was tapped.
//
// Two things ask for it, and they arrive by different routes:
//
//	this app's own notification ──▶ core.OnNotificationTap ──┐
//	                                                          ├──▶ openPaneLink(pub)
//	catway's push (ntfy) tap  ──▶ cats://pane/w1:p3           │
//	                              ──▶ core.OnDeepLink ────────┘
//	                                  (receiveDeepLink)
//
// # Why catway's push arrives as a deep link
//
// Neither platform keeps a backgrounded socket for more than a few seconds
// (attention.go measures it), so this app's own banner only covers an agent
// that blocks in that window. An agent that blocks after the phone has been in
// a pocket for minutes reaches it only through catway's push bridge. catway
// already POSTs those to an ntfy topic, and the ntfy app shows them. Its
// `push.click_url` setting adds a tap target with the pane's handle appended,
// and catway's documented value is "cats://pane/", so the tap arrives here as
// cats://pane/w1:p3. That is the whole of the phone's half of N-008. The push
// itself, its keys and its delivery are catway's and ntfy's, so this app needs
// no APNs or FCM registration and no service running in the background.
//
// # Why the link waits for a rollup
//
// A tap on this app's own banner used to resolve the handle against the
// session at once, and opened nothing if the session did not know it. That
// was right when the banner was minutes old at most and the app was still
// warm. A push tap is the opposite case almost by definition:
//
//   - Cold launch. The OS killed the app while it sat in the background. The
//     tap starts it, the session is empty, and the dial is still in flight.
//   - Warm but stale. The app was alive, but its socket died seconds after
//     the phone went into the pocket. The session holds the roster as it was
//     then, so an agent that started since is missing from it. Resume is
//     only now probing and redialling.
//
// In both, the first rollup that arrives after the tap is the one that can
// say whether the pane exists. So a handle the session does not know is
// parked together with the rollup count it was checked against, and
// resolvePendingPane, which runs after every rollup, decides once a newer
// one has arrived. If the pane is there, it opens. If not, the link is
// dropped. The app has already come forward, and the roster is the honest
// place to land, as before.
//
//	link ──▶ FindAgent(pub) ── found ──────────────────────────────▶ open
//	              │ not found (rollup #n)
//	              ▼
//	          park {pub, n, now}
//	              │
//	rollup #m ──▶ resolvePendingPane ── m ≤ n (raced in before the park) ──▶ keep
//	              │ m > n
//	              ├── older than paneLinkWait ─────────────────────────────▶ drop
//	              ├── found ───────────────────────────────────────────────▶ open
//	              └── not found ───────────────────────────────────────────▶ drop
//
// The count, rather than "the next rollup to call in", closes a race. The
// lookup and the park are two steps. A rollup can land between them, and its
// call to resolvePendingPane can find nothing parked yet. Holding paneLinkMu
// across both halves serializes the park with that call. The count then tells
// the call whether its rollup is newer than the one the link was checked
// against.
//
// # Why there is a time limit
//
// A desk that cannot be reached (the phone is off the network, or catway is
// down) delivers no rollup at all, and the link would sit parked
// indefinitely. Opening a pane when the desk finally answers, long after the
// person tapped and went on to something else, would pull the screen out
// from under them. paneLinkWait bounds how long the tap still counts as what
// they want.
//
// # Why it is safe to act on
//
// A custom scheme is claimable by any app, so any app can send this link. It
// does what a roster tap does and nothing more. It changes which pane this
// phone shows, and sends the desk nothing. Opening a pane on the phone is a
// local navigation, not agent.focus (see the README's organizing principle).
// Contrast a pairing link (deeplink.go), which would re-point the phone at
// another desk and is therefore only ever filled in, never acted on.

// paneLinkWait is how long a parked pane link stays worth opening. A minute is
// generous for a cold launch over a mobile network to a tailnet host (dial,
// TLS, login, welcome, rollup), and short enough that it is still the thing
// the person is waiting for. A var so a test can expire a link without
// sleeping.
var paneLinkWait = time.Minute

// parsePaneLink reports the pane handle in a cats://pane/<pub> link.
//
// The scheme is "cats" or this build's own (catsclient.IsLinkScheme), so a
// build stamped with CATS_URL_SCHEME answers the links the OS routes to it.
// The scheme and host are compared case-insensitively, as ParsePairURI does
// and for its reason. The handle is taken as one path segment and not
// otherwise validated. Its shape is catway's business, and the session lookup
// that follows is the real check: a handle no rollup carries opens nothing.
// Anything after the handle (a second segment, a query) means the link is
// not one this app wrote down, so it is refused instead of guessed at.
func parsePaneLink(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !catsclient.IsLinkScheme(u.Scheme) || !strings.EqualFold(u.Host, "pane") {
		return "", false
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", false
	}
	pub := strings.TrimPrefix(u.Path, "/")
	if pub == "" || strings.Contains(pub, "/") {
		return "", false
	}
	return pub, true
}

// openPaneLink opens the pane a tapped notification or a pane link names, or
// parks the handle until a rollup can say whether that pane exists. See the
// file comment.
//
// It runs on the host-event goroutine. On the natives that goroutine is
// inside the render manager's dispatch, the same place a tap handler runs.
func (s *Services) openPaneLink(pub string) {
	// An unpaired phone has no desk to look the pane up on, and the pair
	// screen is what it should keep showing.
	if !s.Paired() {
		return
	}
	s.paneLinkMu.Lock()
	pane, found, seen := s.Conn.FindAgent(pub)
	if found {
		// A link that resolves at once replaces any older parked one: the
		// latest tap is what the person wants.
		s.pendingPane = ""
		s.paneLinkMu.Unlock()
		s.openPaneNow(pane, pub)
		return
	}
	s.pendingPane, s.pendingSeen, s.pendingSince = pub, seen, time.Now()
	s.paneLinkMu.Unlock()
}

// resolvePendingPane is Connection's onRollup hook: it runs on the socket's
// reader goroutine after every agents rollup, outside Connection's lock.
//
// Most calls find nothing parked and return after one mutex and one compare.
func (s *Services) resolvePendingPane() {
	s.paneLinkMu.Lock()
	pub := s.pendingPane
	if pub == "" {
		s.paneLinkMu.Unlock()
		return
	}
	pane, found, seen := s.Conn.FindAgent(pub)
	if seen <= s.pendingSeen {
		// This call's rollup is the one the link was already checked
		// against. It arrived between openPaneLink's lookup and its park, so
		// the link keeps waiting for a newer one.
		s.paneLinkMu.Unlock()
		return
	}
	expired := time.Since(s.pendingSince) > paneLinkWait
	s.pendingPane = ""
	s.paneLinkMu.Unlock()
	if found && !expired && s.Paired() {
		s.openPaneNow(pane, pub)
	}
}

// openPaneNow opens a resolved pane with the roster beneath it.
//
// The stack is cleared first so the shell is what shows, and back from the
// pane lands on the roster. A person who came in from a notification expects
// "back" to go there, not to whatever screen (a pushed pair screen) the app
// happened to be showing before it was backgrounded.
//
// The pane opens through OpenPane like a roster tap, so the shell decides
// where it goes: full screen on a folded phone, the detail side unfolded.
//
// It may run on the socket's reader goroutine (a parked link resolving).
// grmob's navigation stack takes its own lock, and the frames it pops are
// disposed of by the next render pass, not here, so that is safe. Navigation
// is documented to happen from outside a render, for example from a deep-link
// handler before the Navigator's first pass.
func (s *Services) openPaneNow(pane uint32, pub string) {
	s.navMu.Lock()
	ctx := s.navCtx
	s.navMu.Unlock()
	// No navigator yet means the shell has never rendered, so there is no
	// stack to clear. OpenPane still records the pane, and the first pass
	// shows it.
	if ctx != nil {
		core.PopToRoot(ctx)
	}
	s.OpenPane(pane, pub)
}
