# cats-mobile: the Next list

This is the one living list of follow-ups for cats-mobile. Sessions edit it in
place rather than copying a `## Next` section forward from the previous session
doc. A session doc's `## Next` becomes a short summary instead, for example
`Closed: N-004. Raised: N-019. Moved: N-016 → Open.`

It was seeded on 2026-10-14 by `/next-list seed` from all 17 session docs,
`2026-0902-1316` to `2026-1014-1554`, in session `2026-1014-1610-next-list-seed-and-n005-windowless-view`.

cats and grmob each keep their own list with their own `N-###` IDs. A bare ID
here means this file. Write `cats N-020` or `grmob N-058` for the others.

## Conventions

- **IDs are permanent.** Once an ID is assigned it is never reused or
  renumbered, even after the item closes.
- **`raised`** is the session-doc stem (`ai_docs/claude_sessions/<stem>.md`)
  where the item first appeared, wherever that falls, not where it was last
  carried.
- **Age is computed, never stored.** It is the number of session docs since
  `raised`, so an item raised in the newest doc has age 0. `/next-list` works
  it out. A stored age would be stale after the next session.
- **Value** is the payoff of doing the item, not the effort:
  - `high`: something is being worked around today, or a second independent
    consumer has arrived.
  - `medium`: it blocks one named thing, or it is a visible defect nobody has
    to route around yet.
  - `low`: a gap nobody has bumped into, or contingent on something that
    doesn't exist.
- **Sections:**
  - **Open** is the next build work: code to write, a defect to fix, a
    decision to make.
  - **Validate** is the next testing. The remaining work is only a check: run,
    look, hear or measure, or write or repair the test that covers it. No
    product change is planned unless the check finds a defect.
  - **Roadmap** is work we want but won't start soon. It is parked, not
    declined.
  - **Non-goals** is work we are likely never to do.
- **Nothing leaves Open, Validate or Roadmap without a line in another
  section.** A finished item goes to Closed. A declined one goes to Non-goals.
  Two items that turn out to be one thing keep the older ID, and the other
  goes to Closed as `merged into N-xxx`.
- **Open, Validate and Roadmap stay in ID order.** Sort for reading with
  `/next-list [by value | by age]`, not by reordering the file.

**Next ID:** N-032

## Open

- **N-008** · raised `2026-0915-0147-native-bridges-and-device-walk` · value medium
  **Background alerts that survive the pocket.** Both platforms stop a
  backgrounded socket within seconds, so a block minutes later raises nothing.
  The options are push from catway (APNs/FCM, which needs a server side) or an
  Android foreground service (a persistent notification). *Undecided: it's a
  product call.*

- **N-009** · raised `2026-0915-0147-native-bridges-and-device-walk` · value low
  **Chrome on Android web notifications.** The `Notification` constructor
  needs a service worker there. The grmob web runtime has none, so the web
  build is silent. Contingent on anyone using the web build on a phone.

- **N-010** · raised `2026-0915-0147-native-bridges-and-device-walk` · value low
  **Android notification small icon.** The shell falls back to a platform
  drawable until an app ships `res/drawable/ic_notification`. cats-mobile
  still ships none.

- **N-012** · raised `2026-0916-1411-native-shell-contention-and-church-migration` · value medium
  **iOS mangles typed input in the pairing link field.** The keyboard
  autocapitalizes, and `core.Input` exposes no autocapitalization or
  autocorrect control, so this needs a grmob prop. At grmob v0.8.1-126
  (checked 2026-12-03) only `CodeEditor` turns them off. It is less pressing
  now that the paste and deep-link paths both avoid typing.

- **N-020** · raised `2026-1203-1630-cats-mobile-device-walk-n004-n017-n018-n019` · value medium
  **A dead socket keeps the app "connected" 5s longer than the probe
  allows.** `WSSocket.Close` calls coder/websocket's `Close`, which writes a
  close frame and then waits up to 5s for the peer's (v1.8.14, `close.go`).
  A socket that is dead without having said so never answers, so a failed
  resume probe (5s) holds the Conn another 5s before `Done` fires. Measured
  on 2026-12-03: 10.9s and 10.8s from foregrounding to the redial. All that
  time the status stays Connected, so the app shows the stale roster as live
  with no banner. The keepalive's failure path pays the same 5s (20s ping
  timeout, then the handshake). Proposed fix: `CloseNow()` on the dead-socket
  paths (a failed probe, a failed keepalive ping), keeping `Close` for a
  deliberate disconnect. `CatsResumeUITests/testResumeProbeFindsASilentSocket`
  measures it; expect about 5.5s after the fix (its window is 15s).

- **N-022** · raised `2026-1203-1630-cats-mobile-device-walk-n004-n017-n018-n019` · value medium
  **iOS: a keyed row that changes index shows up twice.** On the Windows
  tab, closing the followed window whose row sat between two others should
  give census, notice strip, desk, level. iOS drew census, desk, desk,
  level: a second copy of the moved `win:w1` row, "Primary" badge included,
  where the strip belongs. It stayed after leaving the tab and coming back.
  Android drew it correctly, and so did iOS when no keyed row moved (the
  closed window's row was first). grmob fixed keyed reorders on every host
  in `21d203b` (grmob N-129, 2026-12-02), after v0.8.1 and in no tag yet,
  so the fix arrives with a grmob release that contains it. After the
  upgrade, re-run `CatsWalkScreensUITests/testFollowedWindowClosesLeavesTheNotice`
  with `TEST_RUNNER_WALK_SIDE` naming the middle window.

- **N-024** · raised `2026-1203-1630-cats-mobile-device-walk-n004-n017-n018-n019` · value low
  **The Agents header can be a pane's full terminal title.** The header is
  `Session.AppTitle`, the followed view's title, which follows its focused
  pane. With the walk's walkbot fixture focused it was a three-line bold
  heading at 360dp ("walkbot: reviewing internal/catsclient/session.go
  against the v0.5.1 wire contract (12 of 40 files)"). With a titleless pane
  focused it read "level", the workspace. Decide whether the phone wants the
  workspace name, one ellipsized line, or the title at all.
  2026-12-03, `2026-1203-1859-foldable-layouts-and-type-scale`: unfolded, the ~300dp sidebar
  wrapped the desk's title onto two lines at the new 17pt header size, and
  the pane header beside it did the same with the pane's title. One
  ellipsized line would also give the split its rows back.

- **N-025** · raised `2026-1203-1630-cats-mobile-device-walk-n004-n017-n018-n019` · value low
  **Two daemons from the 2026-09-02 walk are still running.** catway pid
  47364 (`--addr :8421`) and cathost pid 43451, both started 2026-09-02 from
  that session's scratchpad `catsbin/`, were up on 2026-12-03. N-003's
  closure, which found none on 2026-10-14, was wrong. Stopping them by pid
  is the user's call. Never by name: the live cats daemons share the names.

- **N-026** · raised `2026-1203-1734-cats-mobile-run-against-live-desk` · value high
  **The app cannot pair with a Cats.app desk.** Cats.app runs its catway
  with `--auth none` on `127.0.0.1` and an ephemeral port (`cmd/catapp/supervise.go`,
  `startBackend`: "a login prompt would be pure friction"). That catway serves
  no `/login`, so it answers the pair step's `POST /login` with 404 and the app
  shows "Could not reach the desk: … login answered 404 Not Found".
  `catctl pair` refuses too ("pairing unavailable … auth is disabled"). On
  2026-12-03 the simulator reached the live desk (`:8422`) only through a
  scratch shim that answered `/login` itself and reverse-proxied the rest.
  There are two halves, and either can come first:
  - **App: done 2026-12-03.** `catsclient.Login` reads a 404 from `/login`
    on a plain-HTTP endpoint as a desk without auth and returns the
    `NoAuthSession` marker. The store keeps that marker as the token, and
    `BearerFor` dials with no bearer. A TLS 404 is still refused.
    `ParsePairURI` accepts a plain-HTTP link with no grant, because a desk
    without auth has none to mint, so a hand-written
    `cats://pair?u=http%3A%2F%2Flocalhost%3A8422` pairs. Tests:
    `TestLoginTreatsAMissingLoginRouteAsADeskWithoutAuth`,
    `TestLoginRefusesAMissingLoginRouteOverTLS`,
    `TestParsePairURIAllowsAPlainHTTPLinkWithoutAGrant`, and the journey
    `app/pair_test.go`. `scripts/ios-walk.sh` takes `LINK=` in place of
    minting with catctl. On the iOS simulator the app paired with the live
    Cats.app desk with no shim and connected straight to `:8422`. Because
    the port is ephemeral, that pairing breaks at the next Cats.app launch.
  - **cats:** even with the app fixed, the loopback bind and the ephemeral
    port mean only a simulator or emulator on the same Mac can reach a
    Cats.app desk. A real phone needs Cats.app to offer a "reachable from
    my phone" mode: a fixed port, a LAN bind, `--auth password` and TLS, so
    that `catctl pair` works. That is cats work, to be raised in cats's
    list.

- **N-028** · raised `2026-1203-1859-foldable-layouts-and-type-scale` · value low
  **Tabletop posture for the pane.** Half-open with a horizontal hinge (the
  Fold standing like a laptop), the split ignores the hinge and the pane runs
  straight across it. The natural layout is the terminal above the hinge and
  the composer, with the keyboard, below. `core.Window.Posture()` reports
  `PostureTabletop`, and `comps.TwoPane`'s horizontal-fold rule shows the
  arithmetic (`Origin.Y` from `Insets.Top` plus the header).

- **N-029** · raised `2026-1203-1859-foldable-layouts-and-type-scale` · value low
  **Peek the hidden sidebar.** With the sidebar hidden, switching panes
  takes three taps: `»`, pick a row, `«`. A `»` that slides the roster over
  the pane as an overlay (`comps.Drawer`) and closes it on a pick would keep
  full-width mode on. Decide whether the overlay replaces the docked toggle
  or sits beside it.

- **N-030** · raised `2026-1203-1859-foldable-layouts-and-type-scale` · value medium
  **`TestFollowSurvivesASocketDrop` flakes.** It fails about 1 run in 10
  with "the second socket got 0 init messages" (`app/app_test.go` ~line
  930): 4 of 40 runs at `b93e943`, before this session's changes, and 2 of
  40 after. Unknown whether the race is in the test's fake desk or in the
  reconnect path. CI runs the suite once, so it can fail a push at random.

## Validate

These items need testing only: run, look, hear or measure, or write or repair
a test. No product change is planned unless a check finds a defect. They are
batched into testing sessions, so a device walk can work through several at
once.

- **N-001** · raised `2026-0902-1522-phase-4-the-app-on-wasm` · value medium
  **Camera QR pairing.** Built on 2026-12-05
  (`2026-1205-1545-pair-screen-qr-scanner`). The pair screen has a **Scan QR
  code** button that opens a viewfinder (`app/pairscan.go`). grmob's new
  `core.OnBarcode` (grmob `9ade5ad`, released in grmob v0.9.0, which is
  the pin) runs the
  platform detector: ML Kit on Android, AVCaptureMetadataOutput on iOS,
  BarcodeDetector on the web. A pairing link fills the field, names the desk
  ("Pairs with …") and stops the camera. Pair is still a tap. Gozxing was not
  needed. Checked in Go journeys (`pairscan_test.go`) and live in headless
  Chrome, where the real BarcodeDetector read a fake camera playing a pairing
  QR in 0.3–1.5s, and a non-pairing QR showed the note and kept scanning.
  The Android half passed on the Fold 6 the same day. The APK was installed
  with `adb install -r`, then More → Forget, Scan QR code, and the camera was
  allowed (CAMERA `granted=true, USER_SET`). The scan read the `catctl pair
  device fold` QR off the desk, and Pair made grant `cd433132` "fold"
  (15:51). Forget had revoked the old grant `076b6637`, and the phone
  reconnected on `:8443`. Still to check: a denial on Android shows the
  settings hint. On an iPhone, the camera alert shows the cats wording that
  `scripts/lib.sh` stamps, and the same scan works.

- **N-006** · raised `2026-0902-2224-phase-6-retire-the-dart` · value medium
  **iOS `App/` Swift is compiled only by a local xcodebuild.** It shipped one
  broken tag (v0.2.2). The gap is CI: `.github/workflows/ci.yml` has only
  ubuntu jobs (Go and WASM, Android AAR). A macOS job could also run the
  tracked XCUITests in `ios/uitests/`.

- **N-011** · raised `2026-0915-0147-native-bridges-and-device-walk` · value low
  **Cancel-on-unblock on iOS.** It has been exercised on Android only.
  `scripts/hook.py` is the lever. The hard part is inspecting Notification
  Center from XCUITest to see a banner *removed*.

- **N-015** · raised `2026-0916-1451-ios-walk-harness-and-app-identity` · value medium
  **iOS deep link unverified end to end.** The scheme is claimed and the
  handler is tested, but iOS raises an "Open in …?" confirmation that needs a
  tap. The pattern exists: `CatsPairUITests` already dismisses a SpringBoard
  alert.

- **N-016** · raised `2026-0916-1451-ios-walk-harness-and-app-identity` · value low
  **`CatsPairUITests` cannot re-run against a paired app.** It looks for the
  Paste button, which only the pair screen has, so a second run fails with
  "no Paste button". If the walk forgets the device first (More → forget), the
  test becomes repeatable. Today it works once per fresh install.

- **N-021** · raised `2026-1203-1630-cats-mobile-device-walk-n004-n017-n018-n019` · value medium
  **iOS: `comps.Separator` draws nothing, and a FullWidth button hugs its
  label.** At grmob v0.5.0 on the iOS simulator, no Separator renders: not
  the hairline between plugin blocks (N-018), not the rule under the screen
  header, not the one above the tab bar. A pixel scan of the band between
  the plugin rows was pure background (`#14161C`). Android draws all three.
  The Windows tab's "Follow the primary view" (`FullWidth: true`) spans the
  column on Android and fits its label on iOS. Both look like the iOS stack
  not stretching a child that has no width of its own (Separator is a
  1px-high Box with no width). Check against a newer grmob during the grmob
  migration before working around it here.
  2026-12-03, `2026-1203-1859-foldable-layouts-and-type-scale`: the app moved to grmob v0.8.1,
  and only Android was looked at (separators and rules drew there). What
  remains is the iOS check at v0.8.1: re-run the walk screens and look for
  the three separators and the FullWidth button. If they still fail, raise
  the workaround or the grmob fix as a new Open item. The unfolded split's
  hairline is a 1px-wide Box with no height of its own, so it may be hit by
  the same stretch gap on an iPad (see N-031).

- **N-023** · raised `2026-1203-1630-cats-mobile-device-walk-n004-n017-n018-n019` · value low
  **`CatsPairUITests` reads the link field as empty after a paste that
  worked.** On iOS 26.5, polling `link.value` for 10s after Paste returned
  "" every time, so the assertion failed. The test carried on, pressed Pair,
  and paired: the app reached the desk at that tap. The field is matched by
  its placeholder (`cats://pair?u=…`). Repair the check: read the field
  another way, or rely on the pairing result, which the test already
  asserts.
  2026-12-03, a later session: iOS 26.5 put up an "Allow Paste" prompt,
  and the test's SpringBoard query for "Allow Paste", "Paste" and "Allow"
  did not find it. With nobody at the simulator the prompt stayed up, the
  field stayed empty, and the test tapped Pair on an empty link. A person
  answering the prompt let the paste land. The empty reads may come from
  this unanswered prompt rather than from reading the field, so look at
  the prompt first.

- **N-027** · raised `2026-1203-1859-foldable-layouts-and-type-scale` · value medium
  **The foldable layouts on a real Galaxy Z Fold 6.** Built and checked on
  the `GrMob_Foldable` emulator (7.6in, 420dpi) against the live desk:
  docked and hidden sidebar, book posture on the hinge, system back. The
  headless emulator never resized on `adb emu fold`, so the cover screen
  was simulated with `wm size 884x2208`. On the phone, check the real
  fold and unfold (each recreates the Activity), the draft surviving it, and
  Samsung's Screen zoom: at a larger zoom the inner screen may fall under
  600dp and get the phone layout, which `layoutFor` would then be right
  about but which may not be what the user wants. Install with
  `scripts/build-android.sh --install`.

- **N-031** · raised `2026-1203-1859-foldable-layouts-and-type-scale` · value low
  **The split is unseen on iOS (iPad) and in the browser.** Only the
  Android emulator has drawn it. An iPad in regular width and a desktop
  browser window both get the split. On iOS look at the hairline and the
  column heights (N-021's stretch gap), and in `scripts/wasm.sh` check that
  the browser's `OnBack` history entry behaves with the sidebar hidden.

## Roadmap

Wanted, but deferred: not the next thing to pick up, and not declined. Empty
at seeding. No session doc parked an item explicitly, and deciding next versus
later is the user's call.

## Non-goals

- **N-007** · declined `2026-0902-2321-grmob-lifecycle-and-cosmetics`. Row
  cross axis and native Box still pack. This is a deliberate non-goal (plan
  §14), and nothing in the app depends on it. grmob has since added
  `core.AlignSelf` on Compose and SwiftUI (`99dc23e`, after v0.5.0), which
  would be the tool if a screen ever needs it.

## Closed

Newest first. Closures from before this file existed are recorded in the
session docs' `## Next` sections and closing notes.

- **N-004** · raised `2026-0902-1545-phase-5-android-bring-up-wip` ·
  closed 2026-12-03, `2026-1203-1630-cats-mobile-device-walk-n004-n017-n018-n019`. **Resume's probe-and-redial on iOS,
  measured.** On the iPhone 17 Pro simulator against a scratch desk, with
  `scripts/deskdrop.py` between the app and catway. The simulator never
  suspends a backgrounded app (process state `Ss`, catway's pings answered
  for 160s), so the old 20s walk and a 120s one both came back on the socket
  they left on. Desk cut while away: the banner was up 1.1s after
  foregrounding and cleared 7.1s after the desk returned (twice). Socket
  left open but silent: the resume probe found it, and the app redialled
  10.9s and 10.8s after foregrounding, before its own keepalive could have.
  The 5s over `probeTimeout` is coder/websocket's close handshake, raised as
  N-020. The walks are tracked in `CatsResumeUITests`. A device's real
  suspension is still unseen; there was no device.

- **N-017** · raised `2026-0916-1611-git-sync-dot-on-window-rows` ·
  closed 2026-12-03, `2026-1203-1630-cats-mobile-device-walk-n004-n017-n018-n019`. **The git dot on glass.** Seen on the iOS
  simulator (402pt) and the Android emulator at 360dp. Muted, amber and
  green read apart, the amber row says "main behind origin", and at 360dp
  the dot sits about 20px clear of Showing, so it is not crowded. Across
  rows the dots share no column: a row with no badges puts its dot at the
  right edge, one with badges puts it ahead of them. Not raised.

- **N-018** · raised `2026-1014-1554-n020-plugin-panes-split-by-type` ·
  closed 2026-12-03, `2026-1203-1630-cats-mobile-device-walk-n004-n017-n018-n019`. **Plugin sections on glass.** AGENT PLUGINS
  and PLUGINS headings and the type badges read cleanly beside a three-line
  terminal title at 360dp (Android) and 402pt (iOS). On Android the hairline
  between blocks reads as a block break. On iOS it is not drawn at all, nor
  is any other `comps.Separator`: raised as N-021.

- **N-019** · raised `2026-1014-1610-next-list-seed-and-n005-windowless-view` ·
  closed 2026-12-03, `2026-1203-1630-cats-mobile-device-walk-n004-n017-n018-n019`. **The windowless-view notice on glass.**
  After the followed window closed, the census line read "showing <name>
  (no window)" and the notice strip wrapped cleanly: three lines on Android
  at 360dp, two on iOS. On iOS, when the closed window's row sat between two
  others, the strip was missing and a copy of another window row took its
  slot: raised as N-022.

- **N-014** · raised `2026-0916-1451-ios-walk-harness-and-app-identity` ·
  closed 2026-12-03, `2026-1203-1544-cats-mobile-status-wire-bump-and-n014-wasm-runtime`
  (`6c2ba5b`). **`scripts/wasm.sh` read `../grmob`'s working tree.** By then
  that tree was at v0.8.1-126 against the v0.5.0 pin. The fix doesn't use
  `.shell/` as first proposed, because that copy exists only after a native
  build, which needs gomobile and a grmob git checkout. Instead it copies
  `grmob-runtime.js` from `go list -m -f {{.Dir}}`, which is the pinned
  release in the module cache, or the replacement under a replace directive.
  `wasm_exec.js` comes from `$(go env GOROOT)/lib/wasm`, because the shim
  pairs with the compiler, not with grmob. These are the sources that
  `grmob new`'s `build.sh` template uses. An explicit `GRMOB=` still takes the
  runtime from that checkout, with lib.sh's drift warning. Checked: two runs,
  including a read-only stale copy being replaced; `dist/` byte-equal to the
  v0.5.0 module and to GOROOT; the GRMOB warning and bad-path error; and the
  app booting to the pair screen in headless Chrome.

- **N-005** · raised `2026-0902-2211-phase-5-windows-follow-walk` · closed
  2026-10-14, `2026-1014-1610-next-list-seed-and-n005-windowless-view`. **Followed window closes: no badge, no census note.** Fixed by
  the new `Session.ViewWithoutWindow()`, which reports the view's workspace
  when the census has no window showing it. When that happens, the Windows
  tab's census line reads "showing <name> (no window)" and a notice strip
  says the phone stays on it until a window is picked or the primary view is
  followed. Deliberately no Showing badge, since no row is honest to put it
  on. Tests: `TestWindowsAViewWhoseWindowClosedIsReportedByName`,
  `TestWindowsViewWithoutWindowWaitsForBothCensusAndLayout` and
  `TestWindowsTabSaysSoWhenTheFollowedWindowCloses`. Device check is N-019.

- **N-013** · raised `2026-0916-1411-native-shell-contention-and-church-migration`
  · closed 2026-10-14, `2026-1014-1610-next-list-seed-and-n005-windowless-view`. **church_mobile has no pre-migration test baseline.**
  Dropped as a repo mixup, the same as N-002: church has nothing to do with
  cats. It came in with the church grmob migration done during that session.

- **N-002** · raised `2026-0902-1522-phase-4-the-app-on-wasm` · closed
  2026-10-14, `2026-1014-1610-next-list-seed-and-n005-windowless-view`. **church_mobile form copy-on-write race.** Dropped as a repo
  mixup: church has nothing to do with cats, so the item never belonged on
  this list. It came in through phase 4, which used church_mobile's `app/` as
  a model.

- **N-003** · raised `2026-0902-1545-phase-5-android-bring-up-wip` · closed
  2026-10-14, `2026-1014-1610-next-list-seed-and-n005-windowless-view`. **Leftover processes.** These were `catway`/`cathost`
  processes started by earlier sessions, plus a shared emulator and
  simulator. On 2026-10-14, `ps` showed none of them. The only
  `catway`/`cathost` running were `/Applications/Cats.app`'s own pair,
  started 2026-10-09, which are the installed app rather than session
  leftovers. No emulator or simulator was running. Correction 2026-12-03:
  two of them were still running all along; see N-025.
