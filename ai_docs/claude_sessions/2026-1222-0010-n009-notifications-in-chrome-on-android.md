# Session: N-009, notifications in Chrome on Android

- **Session ID:** `f8aa22d8-078e-42d2-af47-370622db8d03`
- **Date:** 2026-12-21, late evening, into 2026-12-22. The doc was saved at
  00:12. The stem keeps 00:10, the time grmob N-190 was written, because
  that entry cites the stem.
- **Branch:** `main` in cats-mobile, `master` in grmob
- **Previous session:** `2026-1221-0952-n029-peek-the-hidden-sidebar.md`
- **Requests, in order:**
  1. The Next list item N-009, as written.
  2. Asked whether to push grmob, pin it and commit cats-mobile, the user
     said yes, and to wrap up.

## What changed

| Repo | Commit | What |
|---|---|---|
| grmob | `1c7c9ed` | `wasm/grmob-sw.js`, the runtime's fallback to it, `build.sh`, the site workflow and the scaffold shipping it, docs, tests, grmob N-190 (Closed). Pushed. |
| cats-mobile | `6d93e77` | `scripts/wasm.sh` copies the worker, the pin moves to `v0.9.1-0.20261222061132-1c7c9edc489d`, README and comments |
| cats-mobile | this doc's commit | This doc, N-009 closed, N-036 raised |

## Results

| Item | Result |
|---|---|
| N-009 | Built, and seen end to end in Chrome 153 on an Android 16 emulator. Closed. Not run on a physical phone. |
| N-036 | Raised: cats' browser host is a hand copy of grmob's, and behind it. |

## The premise, checked first

On the emulator `new Notification("x")` throws `TypeError: Failed to
construct 'Notification': Illegal constructor. Use
ServiceWorkerRegistration.showNotification() instead.` It throws whatever
the permission. A worker registered under a scope with no pages in it can
still post, and `event.source` still names the uncontrolled page that asked.
The design rests on those two facts.

## The design

```
page (grmob-runtime.js)                  grmob-sw.js
new Notification throws
register("grmob-sw.js") ───────────────▶ installs, activates
postMessage {command: "post", …} ──────▶ showNotification, tag = the id
postMessage {command: "cancel", id} ───▶ close banners with that tag
{event: "notification_tap", id} ◀─────── tap: focus the page, or reopen it
   └──▶ GrMobWASM.HostEvent ──▶ core.OnNotificationTap
```

- **The throw selects the worker.** There is no way to ask in advance
  without showing something, and a user-agent test would be a guess. Desktop
  browsers never fetch the file.
- **A separate file, not the runtime doubling as its own worker.** That
  would have needed no build changes, but would mean guarding a 12,000-line
  page script to run in a worker. The cost is that an app scaffolded earlier
  must add one `sync` line. Without it, posts are dropped with a console
  warning that names the file.
- **Scope `grmob-notifications/`, a path with no pages.** A scope holds one
  worker, so taking the page's would evict an app's own. It also means a new
  version never waits for old pages to close. No fetch handler, no cache.
- **The worker posts, not the page**, because only the worker learns the
  page's client id. A tap goes to that id, then to the tab at the same
  address (a reload changes the id), then to `openWindow`.
- **Order is kept on both sides** by a promise chain, so a cancel cannot
  overtake the post before it.
- **A tap that opens the page waits** in `early` until `GrMob.mount`, so a
  first-render subscriber hears it.
- **`register()` runs for every post** and is not remembered: it answers at
  once for a worker the browser has, and a remembered one goes stale when
  site data is cleared. It never looks for a new version, so there is one
  `update()` per page load.
- **Nothing is registered ahead of time.** A first-ever post from a hidden
  page fetched the worker and showed the banner every time it was tried.

## Tests

- `wasm/verify/notificationworker_test.mjs` (grmob) runs the real runtime and
  the real worker against a model of the browser: 11 tests. Twelve
  deliberate breakages were each caught. One survived at first because the
  model's installing worker kept only one `statechange` listener; the model
  was fixed.
- `load.mjs` takes a `navigator`, because the runtime listens on
  `navigator.serviceWorker` at load.
- The scaffold test checks `grmob-sw.js` is copied byte for byte.
- All of grmob's Go tests and `wasm/verify` (Chrome checks included) passed
  on a clean clone with the change committed. cats' vet, race tests and wasm
  build passed on the pinned grmob.

## On the emulator

AVD `Medium_Phone_API_36.1` (Play Store image, so real Chrome).

| Check | Result |
|---|---|
| Post, replace, cancel, cancel from a later page load | as asked |
| First-ever post from a hidden page | the worker is fetched and the banner shows |
| Tap: tab open / page reloaded / tab closed and Chrome killed | Go heard the id each time |
| Worker file missing, then restored | a warning naming the file, then posts work |
| cats: agent blocks with the tab in front | no banner, as designed |
| cats: agent blocks with the tab hidden | banner; tap opens `w1:p1`; unblocking removes it |

Two things a user will meet:

- **"Possible spam".** Chrome's own filter covered "walkbot needs you". Show
  notification reveals it, and then Always allow is offered. That last button
  was not pressed.
- **The hidden signal is late.** `visibilitychange` came 0.9 to 1.6 s after
  Home. A block in that gap reaches Go while it still counts as foreground,
  so it only buzzes. This made the first cats attempt look like a failure.

## Doing this again

- Chrome's DevTools: `adb forward tcp:9333
  localabstract:chrome_devtools_remote`, then the usual `/json/list`. `adb
  reverse` for the page's port gives the phone a secure `localhost`.
- cats needs the page and catway on one origin (cookie, CORS). A small
  reverse proxy that keeps `Host` did it: static files from `wasm/dist`, the
  rest to catway.
- The desk was isolated: `../cats/bin/cathost` and `catway --auth none` on
  loopback, with their own sockets, state dir and `-config`. `catway` alone
  does not build without the ghostty tags; the prebuilt one runs. The pair
  link is `cats://pair?u=http://localhost:<port>`. `scripts/hook.py` with
  `CM_HOOK_SOCKET` flips the agent's state.
- To build cats against a grmob working tree without touching `go.mod`, copy
  go.mod and go.sum elsewhere, add the replace there, and set
  `GOFLAGS=-modfile=<copy>`. `scripts/wasm.sh` follows it.
- In the notification shade, a tap on a grouped banner's title line only
  folds it. Tap the body line. `uiautomator` sometimes stops seeing web
  content; tap by coordinates then.
- `am kill` works only once Chrome has been in the background a few seconds.

The emulator, the desk, the proxy and the test servers were all stopped. The
other catways running on this machine were left alone.

## Next

Closed: N-009. Declined: None. Raised: N-036. Deferred: None. Promoted: None.
Moved: None. Updated: None. Full list: `ai_docs/todo/next-list.md`.
(grmob: N-190 raised and closed in grmob's own list.)
