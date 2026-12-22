package catsapp

import (
	"slices"

	"github.com/rohanthewiz/cats/wire"
	"github.com/rohanthewiz/grmob/comps"
	"github.com/rohanthewiz/grmob/core"
	"github.com/rohanthewiz/grmob/hooks"
	"github.com/rohanthewiz/grmob/permission"
)

// Attention: telling the person holding the phone that an agent needs them.
//
// The roster already sorts a blocked agent to the top, but only for someone
// looking at it. This file turns the change — an agent that was not blocked
// in the last rollup and is in this one — into the two things a phone can do
// about it without being looked at:
//
//	agents rollup ──▶ Connection.onMessage ──▶ blockedWatch.observe
//	                                              │ became blocked / cleared
//	                                              ▼
//	                                           announce (outside the lock)
//	                                    ┌─────────┼──────────────────────┐
//	                           core.Haptic   core.PostNotification   core.CancelNotification
//	                            (always)     (only when not active)   (when it unblocks)
//
//	notification tap ──▶ core.OnNotificationTap ──▶ Services.openFromNotification
//	                                                   └──▶ openPaneLink (panelink.go)
//	                                                          └──▶ Services.OpenPane
//
// # Why the buzz in the foreground and the banner only in the background
//
// A phone in the hand is looking at the app: the roster has already moved the
// agent to "Needs you", and a banner over it — which iOS draws for a
// foreground post — would say the same thing on top of itself. The buzz is
// what reaches a phone lying on the desk with the screen on. A phone in a
// pocket or on another app gets the banner, and the banner is taken down
// again when the agent unblocks, so the notification list never holds a
// request nobody can answer any more.
//
// announce calls core.Haptic on every block, but it only lands in the
// foreground: Android 12+ drops a background app's vibration
// (ignored_background), and a suspended iOS app runs nothing.
//
// # What the background actually gets
//
// Less than the paragraph above implies, and the device walk measured it. The
// banner needs a rollup to arrive, and both platforms stop that within seconds
// of the app leaving the screen: iOS suspends the process, and Android's
// background firewall cuts the socket after about 5 s (API 36 emulator). So
// the first block in that window posts; a later block, or the agent
// unblocking, reaches the app only once it is back in front, when the
// reconnect rollup is compared with the watch as usual. An agent that blocks
// minutes after the phone went into a pocket raises nothing here. That case
// belongs to catway's push bridge (ntfy), whose tap reaches this app as a
// cats://pane/<pub> link. See panelink.go and the README's "Alerts in a
// pocket".
//
// A browser tab is the third case. Hidden, it keeps running for as long as
// the browser lets it, so a desktop tab posts whenever an agent blocks, and a
// tab on a phone does until Android suspends Chrome or takes its network away,
// like any other app. Chrome on Android posts through grmob's service worker,
// and its banner outlives the tab: a tap opens the page again, and the id waits
// for a rollup as a cold launch's does (openFromNotification below). Chrome
// there calls a page hidden only about a second after it leaves the screen
// (0.9 to 1.6 s on Chrome 153), so a block in that second still counts as
// foreground and only buzzes.
//
// # Why the first rollup after a pairing is silent
//
// The first rollup describes the desk as it already is; announcing every
// agent that happened to be blocked when the app opened would buzz for news
// that is on screen. So the first observation only seeds the set. Connect
// resets the watch (a different desk is a different set), but a socket drop
// does not: the rollup after a reconnect is compared with the one before the
// drop, so an agent that blocked during the gap is announced and one that was
// already blocked is not.
//
// # Identity
//
// An agent is its pane's public handle (item.Pub, "w1:p3"). That is also the
// notification id, so a second block of the same pane replaces its banner
// rather than stacking one, and a tap names the pane to open.

// blockedWatch remembers which agents were blocked in the last rollup. It has
// no lock of its own: Connection holds it under mu, beside the session it
// shadows.
type blockedWatch struct {
	seeded  bool
	blocked map[string]wire.AgentItem
}

// observe folds one rollup's agents into the watch and reports what changed:
// the agents that are blocked now and were not before, and the handles of
// agents that were blocked and are not any more (finished, answered, or gone
// from the rollup entirely). Both lists are sorted by handle, so a rollup
// that blocks two agents announces them in a stable order.
//
// The first call after a reset reports nothing; see the file comment.
func (w *blockedWatch) observe(items []wire.AgentItem) (became []wire.AgentItem, cleared []string) {
	next := make(map[string]wire.AgentItem, len(items))
	for _, item := range items {
		if item.State == wire.AgentBlocked && item.Pub != "" {
			next[item.Pub] = item
		}
	}
	if w.seeded {
		for pub, item := range next {
			if _, was := w.blocked[pub]; !was {
				became = append(became, item)
			}
		}
		for pub := range w.blocked {
			if _, still := next[pub]; !still {
				cleared = append(cleared, pub)
			}
		}
		slices.SortFunc(became, func(a, b wire.AgentItem) int {
			if a.Pub < b.Pub {
				return -1
			}
			if a.Pub > b.Pub {
				return 1
			}
			return 0
		})
		slices.Sort(cleared)
	}
	w.blocked = next
	w.seeded = true
	return became, cleared
}

// reset forgets everything, so the next rollup seeds again. Connect calls it
// for a new pairing or endpoint.
func (w *blockedWatch) reset() {
	w.seeded = false
	w.blocked = nil
}

// announce plays what observe found. It sends system events, which reach a
// native shell synchronously, so Connection calls it after releasing its
// lock rather than while a render pass might be waiting on it.
//
// One buzz per rollup however many agents blocked in it: three pulses for
// three agents arriving together would read as an error, not as "look".
//
// The body names the workspace once, by display name (wsLabels, keyed by
// workspace id). The pane handle is not repeated beside it: "w17:pJ · w17"
// said the workspace id twice and never said its name.
func announce(became []wire.AgentItem, cleared []string, wsLabels map[string]string) {
	for _, pub := range cleared {
		core.CancelNotification(pub)
	}
	if len(became) == 0 {
		return
	}
	core.Haptic(core.HapticWarning)
	if core.CurrentLifecycle() == core.LifecycleActive {
		return
	}
	for _, item := range became {
		core.PostNotification(core.LocalNotification{
			ID:    item.Pub,
			Title: agentTitle(item) + " needs you",
			Body:  wsLabels[item.Workspace],
		})
	}
}

// SetNavigator records the navigator's root context. The shell calls it on
// every pass; only the latest matters, and the context is stable for the life
// of the Navigator in practice, so this is a cheap overwrite.
func (s *Services) SetNavigator(ctx *core.Context) {
	s.navMu.Lock()
	s.navCtx = ctx
	s.navMu.Unlock()
}

// openFromNotification opens the pane a tapped notification named. It is
// the core.OnNotificationTap subscriber, and the notification's id is the
// pane's handle (see Identity above).
//
// It shares openPaneLink with catway's push links (panelink.go), and that is
// a behaviour change from the original, which resolved the handle at once and
// opened nothing on a miss. That missed the tap that cold-launches the app
// (the OS killed it while its banner sat in the list): the session was still
// empty when the tap arrived. Now a handle the session does not know yet
// waits for the next rollup. A handle that rollup lacks (the pane closed
// while the banner sat in the list) still opens nothing. The app has already
// come forward, and the roster is the honest place to land.
func (s *Services) openFromNotification(pub string) {
	s.openPaneLink(pub)
}

// notificationsRow is More's control for the one permission this app asks
// for. It holds a hook (hooks.UsePermission, which checks on mount), so
// moreScreen calls it on every pass in the same place.
//
// The ask lives here, behind a button with the reason next to it, rather than
// at the first blocked agent: a prompt that appears because something
// happened at the desk while the user was looking elsewhere is a prompt that
// gets refused, and iOS never asks twice.
func notificationsRow(ctx *core.Context) core.View {
	status := hooks.UsePermission(ctx, permission.Notifications)
	var subtitle string
	var action core.View
	switch status {
	case permission.Granted:
		subtitle = "On · a blocked agent notifies you while the app is in the background"
	case permission.Prompt:
		subtitle = "Off · allow them to hear about a blocked agent while the app is in the background"
		action = comps.Button{Label: "Allow", Emphasis: comps.EmphasisGhost,
			OnTap: func() { permission.Request(permission.Notifications) },
			Style: []core.StyleProp{core.FontSize(fontSmallButton)}}
	case permission.Denied:
		subtitle = "Turned off in this phone's settings"
	case permission.Unavailable:
		subtitle = "Not available here"
	default:
		// permission.Unknown: the check has been sent and not answered yet.
		subtitle = "Checking…"
	}
	return contentRow(ctx, "🔔", "Notifications", subtitle, nil, action)
}
