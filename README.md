# cats-mobile

The phone client for [cats](https://github.com/rohanthewiz/cats): see what
every agent across every workspace is doing, get pushed when one blocks, and
reply, without needing a laptop.

Written in Go on [grmob](https://github.com/rohanthewiz/grmob), so one codebase
builds for Android, iOS and the browser, and the wire layer is not generated
into a second language: the app imports cats's own `wire` package, and `go.mod`
is the pin.

Its own repo, following the `cats-todo` precedent: cats's CI is Go + Zig + a
vendored libghostty build, and the Android SDK and Xcode would triple that
matrix for a repo where almost no commits touch the phone.

## Layout

```
app/                     the UI: one file per screen, grmob nodes over catsclient
  register.go            registers the root view with grmob's mobile bridge
  connection.go          pair → dial → reconnect loop; owns the catsclient.Conn
  agents.go, windows.go, pane.go, alerts.go, more.go, pair.go
  layout.go              phone / foldable / tablet arrangements of the shell
  address.go             "Edit address": a paired desk that moved
  agentgrid.go           the agent grid: 2 live agents on a phone, 4 unfolded
  panelink.go            cats://pane/<pub>: a push tap opens that pane
  theme.go               palette from the desk, and the app's type scale
  gridview.go            catsclient.Grid → core.TextGrid
  paneimages.go          the pictures on a pane: a strip of thumbnails, opened by a tap
  app_test.go            bridge journeys against a fake catway
  snapshot_test.go       htmlout goldens under testdata/
internal/catsclient/     the protocol layer: Endpoint, Conn, Session, Grid
  session.go             the switch over every down-message type
  paneimage.go           a picture's pixels, by key, over HTTP
  coverage_test.go       fails when wire grows a down type session.go ignores
  viewer_mode_test.go    the go/ast guard described below
internal/store/          bytdb persistence: endpoints, tokens, certificate pins
wasm/                    the browser entry point (scripts/wasm.sh)
android/res/             Android resources lib.sh lays over the shell (the notification icon)
scripts/                 build-android.sh, build-ios.sh, wasm.sh, lib.sh
```

The split keeps grmob out of `internal/`: `catsclient` imports only `wire` and
`coder/websocket`, so "no UI types in the protocol layer" is a compile-time
fact, and it is where most of the tests live.

## The organizing principle

**The phone observes and replies; it never rearranges the desktop.**

catway takes the session grid from the *first* connection that declares one,
and shares it with every other. A phone honestly reporting 40×20 would reflow
every pane for everybody at the desk. So a cats client always connects as a
viewer, and four independent layers enforce it:

1. `catsclient.Conn` builds the `Init` itself, with zero cols and rows and
   `Viewer: true`. App code cannot supply one.
2. `Conn.Send` refuses a `Resize` outright. It also refuses `Focus` (the
   server folds every connection's focus into one "is anyone looking" bit that
   parks a TUI's caret at the desk) and the deprecated pre-encoded `Raw`.
3. `FollowWorkspace` and `FollowPrimaryView` check for `wire.CapWindow` before
   sending `workspace.focus`; on an older server the same command is a
   session-wide switch.
4. `viewer_mode_test.go` walks `app/` and `internal/` with `go/ast` and fails
   on any `wire.Resize` literal and any non-zero `Cols`/`Rows` in an `Init`.
   It sees through import aliases, which a grep would not.

Anything that *would* move the desktop's viewport (`agent.focus`, `tab.focus`,
`pane.zoom`) stays behind an explicit confirmed gesture, never a side effect of
navigating the app.

`workspace.focus` is the exception, on a server that advertises the `window`
capability: there a connection is a **view**, the command moves only the
connection that sent it, and picking which desktop window to watch disturbs
nobody. The pin rides `Init.Workspace` through a reconnect. Which window the
phone is *actually* looking through comes from the server, not the pin:
`Session.ViewWorkspace` reads the layout's own active flag, because a pinned
workspace can be closed at the desk and the server falls back silently.

The agent grid is another exception, on a server that advertises
`viewer.grid`. A viewer's grid only chooses which terminals this connection is
streamed. Nothing at the desk is resized and no focus moves, so the four layers
hold: `Conn.SetGrid` sends a tile count and never a size.

An open pane is the same call for one tile, naming the pane. On a server that
advertises `viewer.pane` the phone is streamed that pane wherever it is, so an
agent opened from the roster is live although no window at the desk shows it. An
older server streams a pane only while a window has it on screen; there the pane
screen says so, and following its window (Windows tab) is the way to watch it.

## The agent grid

The four squares in the Agents header show the running agents' terminals, live,
on one screen: two on a phone or a folded Fold, four on an unfolded one or a
tablet. It is the desktop's `⌘J` grid, and the desk picks the agents the same
way: the ones that need you first, each keeping its place once it has one. `+3
more` in the header counts the rest, in red when one of them is blocked, and
goes to the roster. Tap a tile to open that agent and reply to it; `‹` or system
back returns to the grid, and once more to the roster.

A tile is a window onto a much bigger terminal, since the terminal keeps the
desk's size. It shows the last rows, where an agent's question is, in type
between 8 and 11 points, and pans sideways for the rest.

The button is there only when the desk's cats is new enough and an agent is
running. `app/agentgrid.go` has the reasoning.

## Phones and foldables

The shell picks its arrangement from the window grmob reports
(`hooks.UseWindow`), so one build serves a phone, both screens of a Galaxy Z
Fold, a tablet and a desktop browser:

| Window | Arrangement |
|---|---|
| compact width *or* compact height: a phone, a folded Fold (cover screen), any phone in landscape | the tabs over the bottom bar; an open pane covers them, `‹` or system back closes it |
| medium+ in both directions: an unfolded Fold, a tablet, a browser | the tabs as a sidebar (≈320dp) beside the open pane |

Unfolded, `«` in the pane's header hides the sidebar so the terminal gets the
whole width, and `»` (or system back) brings it back. The choice is stored, so
it holds across launches. With no pane open the sidebar always shows. Half
open like a book, the split moves onto the hinge. A flat Fold reports its
crease as crossable, so it isn't split there.

Half open like a laptop (tabletop: a Fold standing on its edge, a Flip in Flex
mode), the open pane splits itself at the horizontal hinge. The header and
terminal sit above it, and the composer sits on the half lying on the table.
Tapping into the composer brings the keyboard up over that whole lower half,
so the pane goes back to its plain column until the field loses focus, with
the composer riding on the keys. While the connection banner is up the hinge
can't be lined up with, and the pane stays plain too. Bending the hinge only
restyles the pane's three parts, so the terminal's scroll, the keyboard and
the draft all survive it. One gap: Back hides the keyboard without taking
focus from the field, so the split waits until the field loses focus some
other way (N-033).

The open pane is one value on `Services`, not a pushed route. Folding or
unfolding redraws the same pane in the other arrangement, and the half-typed
reply survives, because each pane's draft lives in a scope keyed by the pane.
`app/layout.go` has the reasoning; `app/layout_test.go` drives every
arrangement with the Z Fold 6's real window sizes.

All font sizes live in one scale in `app/theme.go`, a step under Material's
body size. The terminal grid never wraps, so its size is what decides how
many columns fit without panning sideways. The system font-size setting
still applies on top.

## Alerts in a pocket

The app raises its own banner when an agent blocks, but only for a few
seconds after it leaves the screen. iOS suspends it, and Android's background
firewall cuts its socket after about 5 s, so an agent that blocks minutes
later never reaches it (`app/attention.go` has the measurements).

That case belongs to catway's push bridge, which POSTs to an
[ntfy](https://ntfy.sh) topic when an agent needs attention. The ntfy app
shows the notification, and a tap on it opens that agent's pane in this app:

1. In catway's config, turn push on and set the tap target to this app's pane
   link. The pane's handle is appended to it, so a tap opens
   `cats://pane/w1:p3`:

   ```json
   "push": {
     "enabled": true,
     "url": "https://ntfy.sh/cats-SOMETHING-UNGUESSABLE",
     "click_url": "cats://pane/"
   }
   ```

   catway reads this once at startup, so restart it. cats's
   `docs/reference/configuration.md` (`push`) has the other keys, including
   `actions`, which puts the agent's own Yes/No choices on the notification.
2. Install the ntfy app on the phone and subscribe to the same topic.

Things worth knowing:

- **The topic is a capability.** Anyone who knows it can read the alerts,
  which name the agent and the workspace. Pick an unguessable topic, or run
  your own ntfy server.
- **The tap waits for the desk.** It usually cold-launches the app or wakes
  it with a dead socket. The link is held until the reconnect brings a roster
  and then opens the pane, or opens nothing if the pane has closed. It is
  dropped after a minute if the desk never answers (`app/panelink.go`).
- **Two banners, sometimes.** An agent that blocks within those first few
  seconds is announced by both this app and ntfy.
- **iOS is unverified.** ntfy's Android app opens a `cats://` click URL as
  any link. Its iOS app supports click URLs, but whether it opens a custom
  scheme has not been checked on a device.

## Keeping the phone in lockstep with cats

`go.mod` pins the cats commit the app is built against. That is the whole
mechanism: there is no generated mirror, no golden, no separate revision file.

```sh
go get github.com/rohanthewiz/cats@<sha> && go mod tidy
go test ./...
```

Two things can go wrong on a bump, and each has a test:

- **A new down-message type.** The compiler adds the type but has no opinion
  about what the session does with one. `TestEveryDownTypeHasAnArm` fails on a
  type that `session.go` neither folds nor lists as deliberately ignored, and
  on a listed type the decoder no longer produces.
- **A new command the app should refuse.** `viewer_mode_test.go` is the guard,
  and `Conn.Send`'s refusal list is the place to extend.

At runtime, a `welcome.v` mismatch shows "app update required" rather than a
stream of decode failures: catway requires exact protocol-version equality and
closes the socket, so there is no partial-compatibility mode to guess at.

## Develop

```sh
go test -race ./...            # the race build matters: the reader goroutine is the design
go vet ./...
scripts/wasm.sh                # build + serve the browser preview on :8080
```

The browser preview pairs through `POST /login` and a same-site cookie, so run
catway on the same host and trust its certificate in the browser first.

`scripts/wasm.sh` needs no grmob checkout. It copies `grmob-runtime.js` and
`grmob-sw.js` from the grmob release `go.mod` pins (via `go list -m`, so a
replace directive is followed), and `wasm_exec.js` from the Go toolchain that
built `main.wasm`. Set `GRMOB` to a checkout to take the first two from there
instead.

To try the preview on an Android phone, forward its port and catway's with
`adb reverse` and open `http://localhost:8080` in the phone's Chrome.
Notifications need a secure origin, and over plain http only `localhost` is
one. `grmob-sw.js` is the service worker Chrome on Android posts them through;
copy it along with the other files if you host `wasm/dist` somewhere. Chrome
may cover the first ones with a "Possible spam" warning: tap **Show
notification**, then **Always allow**.

### Devices

Both scripts bind grmob's `mobile` bridge plus `./app` from *this* module into
grmob's native shells, so a grmob checkout is needed beside this one (or set
`GRMOB_SRC`). The Kotlin/Swift half and the Go half are versioned together, so
`scripts/lib.sh` does not build against that checkout's working tree. It
`git archive`s the tag `go.mod` pins into `.shell/` — reading committed objects
only, so a grmob checkout that is dirty, mid-rebase or in use elsewhere is
fine — and stamps cats-mobile's own identity onto the copy:

| | shell's own | ours |
|---|---|---|
| application / bundle id | `com.grmob.app`, `com.grmob.demo` | `com.rohanthewiz.catsmobile` |
| launcher label | GrMob | Cats |
| URL scheme | `grmob://` | `cats://` |

That is what lets this app and grmob's own demo sit on one emulator or
simulator without installing over each other. Override any of it with
`CATS_APP_ID` / `CATS_APP_LABEL` / `CATS_URL_SCHEME`; set `GRMOB` to a
directory to build against that shell verbatim instead, unpatched and under
grmob's identity, which is the workflow for editing the shell itself.

The scheme also reaches the Go side. The build scripts link it into
`catsclient.LinkScheme` (`-X`, from `lib.sh`'s `CATS_LINK_LDFLAGS`), so a
`CATS_URL_SCHEME=catsdev` build answers `catsdev://pair…` and
`catsdev://pane/…`. It also still reads `cats://`, which is what `catctl pair`
prints for pasting or scanning. With an explicit `GRMOB` the shell claims
`grmob://`, and that is the scheme the app is linked with. A desk talking to
a renamed build should set its `push.click_url` to that build's scheme.

```sh
go install golang.org/x/mobile/cmd/gomobile golang.org/x/mobile/cmd/gobind
scripts/build-android.sh --install     # AAR, then gradle + adb install
scripts/build-ios.sh --sim             # xcframework, then xcodegen + xcodebuild
```

No server URL is baked in: the phone learns its catway by pairing. On the
Android emulator the host is `10.0.2.2`; on the iOS simulator it is
`localhost`. Both shells already permit cleartext to those, so a catway
started without `--tls` works for development. A real device talks `wss` with
the certificate pinned on first pair.

A desk paired by its LAN IP goes quiet when the router gives it a new one. The
pairing is still good, so don't forget the device: **More → Edit address**,
type the new IP (the port is kept unless you give one), and the phone
reconnects with the credential it has. The certificate pin moves with it, so a
different machine at that address is refused before it is sent anything.
`app/address.go` has the reasoning.

Pairing takes the link three ways: typed, pasted (the **Paste link** button),
or handed to the app by the OS as a `cats://pair` deep link. A deep link fills
the field and stops there — it never pairs on arrival. A custom scheme is
claimable by any app on the device and verified by nobody, so the address and
the Pair button stay in front of the person holding the phone; see
`app/deeplink.go`. Firing one during development:

```sh
adb shell am start -a android.intent.action.VIEW -d "cats://pair?u=…&t=…&f=…"
xcrun simctl openurl booted "cats://pair?u=…&t=…&f=…"
```

## CI

`.github/workflows/ci.yml` runs gofmt, `go vet`, `go test -race`, the WASM
build, and a `gomobile bind` of the Android AAR, on every push and pull
request.
