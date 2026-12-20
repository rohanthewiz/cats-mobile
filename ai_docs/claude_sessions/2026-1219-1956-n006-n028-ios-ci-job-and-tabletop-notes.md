# Session: an iOS CI job (N-006), and tabletop looked at (N-028)

- **Session ID:** `e25df86b-d099-4052-a8ab-82ae9e578b45`
- **Date:** 2026-12-19, ~19:56 → 20:05
- **Branch:** main
- **Previous session:** `2026-1219-1948-n010-n012-n024-header-line-link-keyboard-notification-icon.md`
  (the same `/work-next-list` run's second wrap)
- **Run:** `/work-next-list`, third and final wrap. It covers N-006 (closed)
  and N-028 (looked at, left Open with findings). The end of this doc has
  the whole run's summary.

## What changed

| Commit | Item | What |
|---|---|---|
| `3290d7d` | N-028 | Findings written into the item, which stays Open. |
| `0b82c80` | N-006 | `.github/workflows/ci.yml` gets an `ios` job on `macos-latest`, and the header comment's runner table and rationale are rewritten. |

### N-006: the premise check, then the job

- **Premise.** The item came from grmob v0.2.2 shipping an `App/` that
  didn't compile, because grmob's `ios/verify` type-checked only
  `Runtime/`. grmob v0.9.0's `ios/verify/run.sh` now type-checks
  `../GrMob/App/*.swift` against the iPhoneOS SDK too ("OK: app layer
  type-checks against the iOS SDK"), and grmob's CI runs it on
  `macos-latest`. So the original gap is closed upstream.
- **What only this repo can check:** `scripts/lib.sh` (extract plus stamp;
  `patch_file` exits non-zero when a stamp's pattern is gone), the iOS
  `gomobile bind` of `./app`, the link into the stamped shell, and the four
  `ios/uitests/*.swift` files. No CI touched any of these before.
- **The job:** checkout, then setup-go, then print the Xcode and SDK
  versions, then `git clone --filter=blob:none --no-checkout` grmob into
  `$RUNNER_TEMP/grmob` (`GRMOB_SRC`), then `brew install xcodegen`, then
  build gomobile and gobind from go.mod's tool block onto `$GITHUB_PATH`,
  then `scripts/build-ios.sh --sim` unchanged, then `xcodebuild -quiet …
  build-for-testing` in `.shell/grmob-<pin>/ios` with the same
  `-derivedDataPath build`.
- **How it was tried without red commits on main:** the job went onto a
  throwaway branch, `n006-ios-ci`, and ran through `gh workflow run CI --ref
  n006-ios-ci`. CI's `push` trigger is main-only, so the branch never ran
  on its own.
  - Run **50567420758**: all three jobs passed. Xcode 26.6 (17F113). The
    iOS job took about 4 min: setup-go 21s, xcodegen 5s, tools 14s, then
    `build-ios.sh --sim` 166s (extract and stamp 3s, bind 104s, xcodegen
    plus xcodebuild 58s), then build-for-testing 15s.
  - Run **50567808757**: the canary. One line was added to
    `CatsPairUITests.swift`: `let ciCanary: Int = "not an int"`. The job
    failed at "Compile the UI tests" with `CatsPairUITests.swift:141:21:
    error: cannot convert value of type 'String' to specified type 'Int'`
    and `** TEST BUILD FAILED **`. That rules out a 15s step that compiles
    nothing.
  - The workflow file was then checked out from the commit before the
    canary onto main as `0b82c80`. The branch was deleted on origin and
    locally (`git ls-remote --heads origin` shows none).
- **Not done:** running the XCUITests. Each one drives a live desk (catway
  plus cathost, often with `scripts/deskdrop.py` in front), and cathost's
  build needs Zig and libghostty. The workflow's header comment says so.

### N-028: why it wasn't built

The arithmetic is easy. `comps.Screen` (Fill) puts the shell below
`Insets.Top`, and the connection banner is nil while connected, so the pane
starts at `Insets.Top` in both layouts. The Fold 6 in tabletop is
`layoutSplit` (823×707dp, hinge at y≈353). A Z Flip-style device in Flex
mode is `layoutSingle`. Both reach `paneScreen`.

The keyboard is what's undecided. The pane's column is `core.KeyboardAware`
(`imePadding()` on Android, the keyboard safe area on iOS), so the keyboard
shrinks it. A ~100dp composer plus a ~280dp landscape keyboard don't fit in
the Fold's ~354dp lower half. So a terminal pinned to the hinge with
TwoPane's recipe (fixed `Height`, `FlexShrink(0)`) would push the composer
under the keyboard. The pinned part has to give way, and whether grmob's
Compose and SwiftUI flex honour `FlexShrink(1)` against a `Height` (or a px
`FlexBasis`) is unverified. Nothing on this machine can render the natives.
Keeping the terminal's scroll and the keyboard through a posture change
would also mean always rendering keyed above/seam/below children, which
changes the pane's tree in every layout. All of this is in the item now,
with what it needs: a device or an emulator posture, and a reply typed in
tabletop.

## Checks

- `0b82c80` touches only CI and the list. The Go checks from the previous
  wraps (vet, the race suite, the WASM build) stand.
- The `ios` job's first run on main comes from this wrap's push, because
  the workflow's `cancel-in-progress` cancels `0b82c80`'s run. The final
  report records its result.

## Left behind

- `.shell/grmob-v0.9.0` (ignored), from the second wrap's `lib.sh` dry run.
- The scratchpad: the grmob clone, the scratch gomobile and gobind, the
  icon previews, and `movelist.py` (the helper that moved items between
  sections). All disposable.

## The run as a whole (three wraps)

- **Closed (6):** N-020 (`b2186c9`), N-025 (`fe66827`), N-026 (`3d18a80`),
  N-030 (`36b4d67`), N-024 (`66a35d9`), N-006 (`0b82c80`).
- **Moved to Validate (2):** N-022 (`819b6c4`: the fix is in grmob v0.9.0;
  re-run the iOS walk test), N-010 (`4e7592d`: build the APK and look at the
  status bar).
- **Partly done, still Open (1):** N-012 (`fac4608`: the URL keyboard; the
  grmob autocapitalize prop is still wanted).
- **Looked at, still Open (1):** N-028 (`3290d7d`: the keyboard question).
- **Skipped as needing the user:** N-008 and N-029 (product calls), N-009
  (contingent), N-001 and N-027 (hardware), and N-011, N-015, N-016, N-021,
  N-023 and N-031 (the iOS simulator; this machine first needs `sudo
  xcode-select -s /Applications/Xcode.app` and `sudo xcodebuild -license
  accept`, and N-031's browser half needs Chrome).

## Next

Closed: N-006. Declined: None. Raised: None. Deferred: None. Promoted: None.
Moved: None. Updated: N-028 (findings; the keyboard is the open question).
Full list: `ai_docs/todo/next-list.md`.
