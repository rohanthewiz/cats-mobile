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

**Next ID:** N-037

## Open

Nothing is open.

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

- **N-008** · raised `2026-0915-0147-native-bridges-and-device-walk` · value medium
  **Background alerts that survive the pocket.** Both platforms stop a
  backgrounded socket within seconds, so a block minutes later raises nothing
  in this app. Decided 2026-12-20: catway's existing ntfy push bridge (cats
  `internal/push`) carries the alert, and this app answers its tap. catway's
  documented `push.click_url` is `cats://pane/` with the pane's handle
  appended, and until now `app/deeplink.go` dropped that link. Built the same
  day (`2026-1220-0816-n008-ntfy-pane-link`): `app/panelink.go` claims `cats://pane/<pub>` and opens that pane. A
  handle the session doesn't know yet (a cold launch, or a socket that died
  in the pocket) is parked until a newer rollup decides, and dropped after a
  minute. This app's own notification taps now take the same path, which
  fixes a cold-launch tap that used to open nothing. README "Alerts in a
  pocket" has the setup. The two alternatives were deferred to Roadmap, not
  declined (`2026-1220-1752-n008-native-routes-roadmapped`): an Android foreground service (N-034) and native
  APNs/FCM (N-035). Checked in Go journeys (`app/panelink_test.go`). The
  cold-launch and stale-session tests fail when the link is dropped instead
  of parked. Check on devices: with push enabled and the ntfy app subscribed,
  lock the phone for a minute or more, then block an agent. Tapping the ntfy
  banner should open cats-mobile on that pane on Android, from both a cold
  and a warm start. On iOS it is unknown whether the ntfy app opens a
  `cats://` click URL at all. If it doesn't, that is an issue for ntfy-ios,
  or a reason to look at APNs again.

- **N-010** · raised `2026-0915-0147-native-bridges-and-device-walk` · value low
  **Android notification small icon.** The shell falls back to a platform
  drawable until an app ships `res/drawable/ic_notification`. Built on
  2026-12-19 (`2026-1219-1948-n010-n012-n024-header-line-link-keyboard-notification-icon`): `android/res/drawable/ic_notification.xml`
  is cats's own mark (cats `cmd/catway/web/mark.svg`) made solid, a filled
  cat-head contour with the eyes cut out by even-odd, centred in a 160-unit
  viewport (19.7dp of 24dp). `scripts/lib.sh` lays `android/res/` over the
  extracted shell's `res/` on every build, outside the stamp guard, and
  never into an explicit `GRMOB`. Checked: `xmllint` passes, and a Quick
  Look render of the same geometry reads as the head. Sourcing `lib.sh`
  against a grmob v0.9.0 clone extracted `.shell/grmob-v0.9.0` with the
  file byte-identical under `res/drawable/`, the name `Notifications.kt`'s
  `smallIcon` looks up, and a second run still copied it. minSdk 24 covers
  `android:fillType`. Not built into an APK (no Android SDK on that machine).
  Check: `scripts/build-android.sh --install`, then trigger a notification
  (a blocked agent while the app is up, or `scripts/hook.py`). The status
  bar and the shade should show the white cat head, not the "i" in a
  circle, and Gradle's resource merge should accept the drawable.

- **N-011** · raised `2026-0915-0147-native-bridges-and-device-walk` · value low
  **Cancel-on-unblock on iOS.** It has been exercised on Android only.
  `scripts/hook.py` is the lever. The hard part is inspecting Notification
  Center from XCUITest to see a banner *removed*.

- **N-012** · raised `2026-0916-1411-native-shell-contention-and-church-migration` · value medium
  **iOS mangles typed input in the pairing link field.** The keyboard
  autocapitalizes, and `core.Input` exposes no autocapitalization or
  autocorrect control, so this needs a grmob prop. At grmob v0.8.1-126
  (checked 2026-12-03) only `CodeEditor` turns them off. It is less pressing
  now that the paste and deep-link paths both avoid typing.
  2026-12-19, `2026-1219-1948-n010-n012-n024-header-line-link-keyboard-notification-icon`: still true at grmob v0.9.0. Neither
  v0.9.0 nor grmob's live list has an autocapitalization prop or an item
  for one. Its "capitalize-words" field is a tutorial field whose value Go
  rewrites, not a keyboard trait. v0.9.0 does have `core.Keyboard`, so the
  link and Host fields now ask for `KeyboardURL` (`app/pair.go`; iOS `.URL`,
  Android `KeyboardType.Uri`, web `inputmode="url"`), which puts `/ . :` on
  the first layer. UIKit's `autocapitalizationType` is a separate trait that
  defaults to sentences whatever the keyboard type, so iOS presumably still
  capitalizes the first letter; that is unchecked (no simulator). What is
  left: raise an autocapitalize/autocorrect prop in grmob's list (the
  natives' text fields would set `autocapitalizationType = .none` and
  `autocorrectionType = .no`, and Compose its `KeyboardOptions` autocorrect flag),
  then use it on these two fields once a grmob release carries it. The
  scanner (N-001) is a third path that avoids typing.
  2026-12-21, `2026-1221-0003-n012-autocapitalize-and-autocorrect`: built. grmob `1a671ad` adds
  `core.Autocapitalize` and `core.Autocorrect` (grmob N-188), and the pin
  moved to it. The link and Host fields now ask for `CapitalizeNone` and
  `Autocorrect(false)` beside `KeyboardURL` (`app/pair.go`). On iOS that is
  `autocapitalizationType = .none` with autocorrect, spell check, smart
  quotes and smart dashes off; Compose turns `autoCorrectEnabled` off; the
  web and the golden (`app/testdata/pair.html`) carry
  `autocapitalize="none" autocorrect="off" spellcheck="false"`.
  `TestPairingFieldsAreTypedLiterally` holds the props. A capital first
  letter was survivable all along (`ParsePairURI` compares the scheme and
  host case-insensitively); the exact token and fingerprint are what
  autocorrect could damage. Still to check, on the iOS simulator or a
  device: the empty link field opens an unshifted keyboard, and a link
  typed by hand arrives unchanged. The simulator is usable through
  `scripts/ios-walk.sh`, but this needs an unpaired app (N-016) and a new
  XCUITest that types. Whether `typeText` drives the shift itself, which
  would hide the difference, is the first thing to find out.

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

- **N-022** · raised `2026-1203-1630-cats-mobile-device-walk-n004-n017-n018-n019` · value medium
  **iOS: a keyed row that changes index shows up twice.** On the Windows
  tab, closing the followed window whose row sat between two others should
  give census, notice strip, desk, level. iOS drew census, desk, desk,
  level: a second copy of the moved `win:w1` row, "Primary" badge included,
  where the strip belongs. It stayed after leaving the tab and coming back.
  Android drew it correctly, and so did iOS when no keyed row moved (the
  closed window's row was first). grmob fixed keyed reorders on every host
  in `21d203b` (grmob N-129, 2026-12-02) with a `move-children` patch that
  `TreeStore.swift` applies in one step. That fix shipped in grmob v0.9.0,
  which has been the pin since `64f72f3` (2026-12-05), so only the check
  remains. Moved to Validate on 2026-12-19
  (`2026-1219-1941-n020-n025-n026-n030-dead-socket-and-stale-items`): v0.9.0's `reconcile/patch.go`
  has the patch, and its list has N-129 closed. Check: re-run
  `CatsWalkScreensUITests/testFollowedWindowClosesLeavesTheNotice` with
  `TEST_RUNNER_WALK_SIDE` naming the middle window, and look for census,
  notice strip, desk, level with no duplicate row.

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
  2026-12-20, `2026-1220-0830-n028-tabletop-pane-split`: add tabletop (N-028, built and seen on
  the emulator). Stand the phone like a laptop with a pane open. The
  terminal should end on the crease and the composer sit on the lower half.
  Tap into the composer: the emulator's Gboard took the whole lower half and
  the composer rode just above the hinge, so check what Samsung Keyboard
  does. Then flatten it with the keyboard down and back. Bending did not
  recreate the Activity on the emulator (the keyboard stayed up through it);
  check that on the device too.
  2026-12-20, `2026-1220-2335-n033-keyboard-up-on-the-window-record`: in tabletop, with
  the composer focused, put Samsung Keyboard away with Back and with its own
  hide key. The split should come back at once with the caret still in the
  field, and a tap on the field should bring the keyboard back over the
  plain column (N-033, seen with Gboard on the emulator).

- **N-029** · raised `2026-1203-1859-foldable-layouts-and-type-scale` · value low
  **Peek the hidden sidebar.** With the sidebar hidden, switching panes
  takes three taps: `»`, pick a row, `«`. A `»` that slides the roster over
  the pane as an overlay (`comps.Drawer`) and closes it on a pick would keep
  full-width mode on. Decide whether the overlay replaces the docked toggle
  or sits beside it.
  2026-12-21, `2026-1221-0952-n029-peek-the-hidden-sidebar`: built. Decided
  (asked): the overlay **replaces** the docking `»`. With the sidebar
  hidden, `»` slides the roster over the pane at the docked sidebar's
  width. A row there opens its pane and slides the roster away, so a switch
  is two taps. The panel's heading has a 📌 "Keep the sidebar open" that
  docks it again (the stored mode too) and a ✕. A tap on the dimmed pane,
  back and Escape also slide it away. Back with the panel shut still docks,
  as before. The 📌 needed `comps.Drawer.Actions` (grmob N-189, `face88d`,
  pushed, the pin moved). The Drawer wraps the detail side in every split
  mode, so the pane stays at one path in the tree through «, » and the
  peek (`TestThePaneStaysPutThroughEverySidebarMode`). Five layout tests
  and the `pane_peek` golden hold it. In Chrome, the exported goldens
  pinned to 707×823 put the composer and terminal box where the old golden
  did, and the peek drew as designed. Nothing has run on a device. Check:
  - Android (Fold or the `GrMob_Foldable` emulator): the panel slides in
    and out, and taps, scrolling the terminal and typing in the composer
    all reach the pane through the shut panel layer, which stays over it
    in every split mode. Back closes an open panel first. A pick with the
    keyboard up (the composer focused) leaves no stale keyboard.
  - Book posture: the panel ends on the hinge, as the docked sidebar does.
  - iPad and the browser (with N-031): the same, plus the ✕ taking focus
    as the panel opens and `»` getting it back on dismiss, under
    VoiceOver.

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

- **N-034** · raised `2026-1220-1752-n008-native-routes-roadmapped` · value low
  **An Android foreground service that keeps the socket alive.** The native
  alternative to N-008's ntfy route, on Android only. A foreground service
  (a persistent notification) keeps the process's network through the
  background firewall and Doze, so `attention.go`'s own banners keep firing,
  including cancel-on-unblock, which the ntfy route lacks, and nothing else
  needs installing. Needs grmob work (a Kotlin service in the shell, a
  foreground service type and its permissions; `dataSync` is time-capped on
  Android 15, `specialUse` needs a Play justification) and a lighter
  subscription while backgrounded, since the socket also streams pane
  frames. Leaves iOS out. Worth it only if needing the ntfy app, or banners
  that outlive the block, start to bite.

- **N-035** · raised `2026-1220-1752-n008-native-routes-roadmapped` · value low
  **Native push (APNs/FCM) from catway.** The other native alternative to
  N-008's ntfy route, and the only one on iOS, which allows no long-lived
  background socket. Needs a paid Apple developer account and an APNs key,
  a Firebase project with the SDK in grmob's Android shell, the keys held by
  catway, and a wire message for the phone to register its push token.
  Contingent on the app shipping through the stores, or on ntfy-ios not
  opening a `cats://` click (N-008's iOS check).

## Non-goals

- **N-007** · declined `2026-0902-2321-grmob-lifecycle-and-cosmetics`. Row
  cross axis and native Box still pack. This is a deliberate non-goal (plan
  §14), and nothing in the app depends on it. grmob has since added
  `core.AlignSelf` on Compose and SwiftUI (`99dc23e`, after v0.5.0), which
  would be the tool if a screen ever needs it.

## Closed

Newest first. Closures from before this file existed are recorded in the
session docs' `## Next` sections and closing notes.

- **N-036** · raised `2026-1222-0010-n009-notifications-in-chrome-on-android` ·
  closed 2027-01-01, `2027-0101-1006-n036-webhost-run-replaces-the-host-copy`.
  **`wasm/main.go` was a hand copy of grmob's browser host, and behind it.**
  It is now `webhost.Run(nil, catsapp.App)`, from the same pinned grmob that
  `scripts/wasm.sh` copies the runtime from, so the Go and JS halves move
  together. That brings `Resync`, `PushGuard` and `Shutdown`. `index.html`
  hands `go.run`'s promise to `GrMob.watchExit`. The theme check: a context
  with no theme already answers `core.DefaultTheme`, and `App` wraps the tree
  in its own palette anyway. Old and new builds were compared in headless
  Chrome 159 against an isolated desk. The pair screen, the roster and all
  four tabs had the same DOM (the address each was served from aside), and a
  pane showed output and sent a reply on both. With a subtree emptied by
  hand, the old page never got it back and the new one redrew it on Go's next
  push. With a panic planted in a goroutine, the old page kept looking alive
  and the new one drew "The app stopped", which a deliberate `Shutdown` does
  not. `PushGuard` was not provoked here; grmob's own tests cover it. The
  page defines no `GrMobHost`, so grmob's `serve -dev` would reload the page
  rather than hot-swap the module; `scripts/wasm.sh` does not use it.

- **N-009** · raised `2026-0915-0147-native-bridges-and-device-walk` ·
  closed 2026-12-22, `2026-1222-0010-n009-notifications-in-chrome-on-android`.
  **Chrome on Android web notifications.** grmob's runtime now posts through a
  service worker, `grmob-sw.js`, when the constructor is refused (grmob N-190,
  `1c7c9ed`, pushed, the pin moved), and `scripts/wasm.sh` copies it beside
  the runtime. Seen in Chrome 153 on an Android 16 emulator against an
  isolated desk: an agent that blocked behind a hidden tab raised a banner,
  the tap opened `w1:p1`, and unblocking took the banner down. Chrome covers
  the banner with "Possible spam" until the user picks **Always allow** (not
  pressed). Chrome reports a page hidden 0.9 to 1.6 s after Home, so a block
  in that gap only buzzes. Not run on a physical phone.

- **N-033** · raised `2026-1220-0830-n028-tabletop-pane-split` ·
  closed 2026-12-20, `2026-1220-2335-n033-keyboard-up-on-the-window-record`. **Tabletop: the split
  waited after Back hid the keyboard.** The undecided "which, if either" went
  to the grmob signal (the user's call). grmob `935f8c8` adds
  `core.Window.KeyboardUp` (grmob N-187): Android reads the IME's visibility
  from the root insets it already re-reads on each layout pass, and iOS uses
  keyboardWillShow and keyboardWillHide. The pin moves from v0.9.0 to
  `v0.9.1-0.20261221053604-935f8c816187`. The tap-to-dismiss gesture was not
  built; it would not have fixed Back by itself, and grmob's `KeyboardAware`
  doc argues against it for a chat composer. The split now steps aside while
  the composer holds focus, unless the keyboard has been seen up during that
  focus and is down now (`composingAt`, layout.go "Tabletop"). Focus still
  leads, so the column steps aside before the keyboard slides. A host that
  never reports the keyboard (the web) behaves as before. Seen on the
  `GrMob_Foldable` emulator, Gboard, landscape, posture 2, live desk, nothing
  sent: focus, Back and Gboard's hide key each brought the split back with the
  caret kept, and a tap on the focused field stepped it aside again. Both the
  build against the working tree and the pinned build were checked.
  `TestTabletopSplitReturnsWhenTheKeyboardIsPutAway` fails with the shell
  reading focus alone.

- **N-028** · raised `2026-1203-1859-foldable-layouts-and-type-scale` ·
  closed 2026-12-20, `2026-1220-0830-n028-tabletop-pane-split`. **Tabletop posture for the pane.**
  Built and checked on the `GrMob_Foldable` emulator (landscape, `adb emu
  posture 2`) against the live desk. With a separating horizontal hinge,
  the open pane puts its header, chrome and terminal above the hinge
  (`Height` = `Fold.Y − Insets.Top`, `FlexShrink 0`) and the composer on
  the lower half, which grows to the bottom edge. `paneHingeFor` holds the
  geometry. It drops the split while the connection banner is up, and when
  either half would get too little room (160dp above, 120dp below).
  The keyboard question, answered by eye: the emulator's Gboard takes the
  whole lower half, so no layout can keep the composer below the hinge with
  the keyboard up. The pane goes back to its plain column while the composer
  holds focus (`core.OnFocus` / `OnBlur`), and the composer rides on the
  keys. Flex couldn't do it: grmob's Compose column measures a fixed-height
  child first, so a pinned terminal never yields, and Go has no keyboard
  signal. The pane is always the same keyed `above`/`seam`/`below` parts and
  only their styles change. Bending the hinge kept the keyboard, the caret,
  the draft and the terminal's scroll on the emulator. The focus record is a
  place (pane scope plus arrangement) on `Services`, checked every pass. The
  first build kept a flag in the pane's state, and the emulator showed it
  going stale. A text area torn down while focused never delivers its blur,
  so a pane opened again stayed unsplit. Tests: 8 new (geometry, both
  arrangements, focus, banner, tree shape across a bend, the stale cases),
  each mutation-checked. The two pane goldens were re-recorded for the
  wrappers. Left: N-033 (Back hides the keyboard but keeps focus), and the
  real-device walk in N-027.

- **N-032** · raised `2026-1220-0816-n008-ntfy-pane-link` ·
  closed 2026-12-20, `2026-1220-0824-n032-link-scheme-into-the-app`. **A build with another URL scheme
  couldn't answer its own links.** `scripts/lib.sh` stamps
  `CATS_URL_SCHEME` onto the shells, but `ParsePairURI` and
  `parsePaneLink` accepted only `cats`. Fixed by passing the scheme into the
  app rather than dropping the override, which the README documents.
  `lib.sh` now sets `CATS_LINK_LDFLAGS` (`-X …/internal/catsclient.LinkScheme=<scheme>`,
  or `grmob` with an explicit `GRMOB`), and both build scripts put it ahead
  of the caller's `LDFLAGS`. Both parsers go through `catsclient.IsLinkScheme`,
  which accepts `cats` plus the build's scheme. `cats` stays because
  `catctl pair` prints it, and pasted or scanned text never passes through
  the OS. `lib.sh` also rejects a scheme that isn't a lowercase RFC 3986
  scheme. Checked: tests for both parsers and for an OS deep link under
  `catsdev`. `TestLibShLinksLinkScheme` pins the `-X` target, because a real
  wasm build showed the linker ignores a `-X` that names no variable.
  Building with a real `-X` embeds the value as data, and a caller's later
  `-X` wins. CI's iOS job runs `build-ios.sh`, so it exercises the flag with
  the default scheme.

- **N-006** · raised `2026-0902-2224-phase-6-retire-the-dart` ·
  closed 2026-12-19, `2026-1219-1956-n006-n028-ios-ci-job-and-tabletop-notes`. **iOS Swift was compiled only by a
  local xcodebuild.** The premise had half moved on. grmob's own CI now
  type-checks its `App/` Swift against the iOS SDK (`ios/verify/run.sh`, "app
  layer type-checks"), so a v0.2.2-style break is caught upstream. What only
  this repo can check had no CI: `scripts/lib.sh`'s extract and stamp, the
  iOS bind of `./app`, the link into the stamped shell, and
  `ios/uitests/*.swift`. `.github/workflows/ci.yml` now has an `ios` job on
  `macos-latest` for that. It clones grmob blob-less as `GRMOB_SRC`,
  installs xcodegen, puts the pinned gomobile and gobind on PATH, runs
  `scripts/build-ios.sh --sim` unchanged, and then runs `xcodebuild
  build-for-testing` on the same derived data. Checked on a trial branch
  through `workflow_dispatch`. Run 50567420758 passed all three jobs on
  Xcode 26.6 (17F113), with the iOS job at about 4 min (bind 104s,
  xcodebuild 58s, UI tests 15s). Run 50567808757 had a deliberate type error
  planted in `CatsPairUITests.swift` and failed at "Compile the UI tests"
  with `TEST BUILD FAILED`, which proves the step compiles this repo's tests.
  The trial branch was deleted. The XCUITests are compiled, not run: each
  one drives a live desk (catway and cathost, whose build needs Zig and
  libghostty), which a runner doesn't have, so running them stays a device
  walk.

- **N-024** · raised `2026-1203-1630-cats-mobile-device-walk-n004-n017-n018-n019` ·
  closed 2026-12-19, `2026-1219-1948-n010-n012-n024-header-line-link-keyboard-notification-icon`. **The Agents header could be a pane's full
  terminal title.** It is now one line, cut with an ellipsis. The decision was
  to keep the title rather than swap in the workspace name, because the start
  of a terminal title usually says the most ("walkbot: reviewing …") and a
  titleless pane already falls back to the workspace. The cap is
  `core.MaxLines(1)` on the title in `headerBar` (`app/ui.go`), so every
  screen header gets it and so does the pane header beside the sidebar. The
  slot already has the zero flex minimum that CSS needs, because grmob writes
  `min-width:0` on every FlexGrow slot. A screen reader still reads the whole
  title. Checked by the new `TestALongDeskTitleStaysOneLineInTheHeader` (the
  walk's walkbot title, which fails without the cap) and by the eight
  regenerated goldens, which now carry `overflow:hidden; white-space:nowrap;
  text-overflow:ellipsis` on the header title. Not yet seen on glass; the next
  device walk will show it at 360dp and in the unfolded sidebar.

- **N-030** · raised `2026-1203-1859-foldable-layouts-and-type-scale` ·
  closed 2026-12-19, `2026-1219-1941-n020-n025-n026-n030-dead-socket-and-stale-items`. **`TestFollowSurvivesASocketDrop`
  flaked.** The race was in the test, not in the reconnect path. The test
  read the second socket's `init` as soon as the dial returned, but the
  client writes its `init` on its own goroutine after that. `c7d161d`
  (2026-12-05, the N-001 commit) made the test poll for the frame for up to
  2s, as it already did for `workspace.focus`. That session measured 60 of 60
  passes and did not update this item. Re-checked on 2026-12-19 at `b2186c9`:
  100 of 100 under `-race`, and 400 of 400 without it (`-count=200 -cpu=1,4`).

- **N-020** · raised `2026-1203-1630-cats-mobile-device-walk-n004-n017-n018-n019` ·
  closed 2026-12-19, `2026-1219-1941-n020-n025-n026-n030-dead-socket-and-stale-items`. **A dead socket kept the app
  "connected" 5s longer than the probe allows.** The dead-socket paths now skip
  the close handshake. `WSSocket.CloseNow` wraps coder/websocket's `CloseNow`
  and shares `Close`'s once. The keep-alive's failed ping calls it. A failed
  `Conn.Probe` goes through the new `Conn.abandon`, which uses the new
  optional `Abandoner` interface and falls back to `Close` on a transport
  without it. `Conn.Close`, the deliberate disconnect, still sends a normal
  closure. A failed probe's `Err` is now the `<probe>` DisconnectedError with
  the ping's cause, where it used to be `<close>`, so the More screen names
  the probe while the app reconnects. Checked with a real WebSocket desk that
  goes silent after the upgrade (`internal/catsclient/ws_test.go`). From a
  failed 200ms probe to `Done` took 5.20s before the fix and 0.20s after.
  From a dial with a 150ms keep-alive to `Done` took 5.30s before and 0.30s
  after. A live desk still reads `StatusNormalClosure` on `Close`. The tests
  passed 30 of 30 runs under `-race`. The iOS walk
  `CatsResumeUITests/testResumeProbeFindsASilentSocket` was not re-run (no
  simulator on this machine). It should now read about 5.5s from
  foregrounding to the redial, down from 10.9s.

- **N-025** · raised `2026-1203-1630-cats-mobile-device-walk-n004-n017-n018-n019` ·
  closed 2026-12-19, `2026-1219-1941-n020-n025-n026-n030-dead-socket-and-stale-items`. **Two daemons from the 2026-09-02
  walk were still running.** By 2026-12-19 they were gone, so there was nothing
  left to stop. `ps -o pid,lstart,command -p 47364,43451` listed neither pid,
  and no process ran from a scratchpad `catsbin/` or with `--addr :8421`. The
  only catway and cathost running were Cats.app's own pair (pids 16016 and
  16017, started 2026-12-11), which are the installed app.

- **N-026** · raised `2026-1203-1734-cats-mobile-run-against-live-desk` ·
  closed 2026-12-19, `2026-1219-1941-n020-n025-n026-n030-dead-socket-and-stale-items`. **The app cannot pair with a Cats.app
  desk.** Both halves are done. The app half landed on 2026-12-03 (`1c8912d`):
  `catsclient.Login` reads a plain-HTTP 404 from `/login` as a desk without
  auth, and `ParsePairURI` takes a plain-HTTP link with no grant. The desk
  half landed in cats as N-081 (cats `c3a6047`, closed 2026-12-04 in cats
  `2026-1204-1104-fold6-wifi-tls-lan-listener`). Cats.app's catway gained a
  LAN listener (`server.lan_addr`, `--lan-addr`) with TLS and `catctl pair`
  codes, alongside the loopback `--auth none` one. The Galaxy Z Fold 6 then
  paired over Wi-Fi and connected to `:8443`, and it has stayed paired that
  way since (cats N-082's device grants, this list's N-001). Checked by
  reading cats's list and session doc. No new test was needed here.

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
