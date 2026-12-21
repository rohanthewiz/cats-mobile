# Session: N-033, the keyboard on grmob's window record

- **Session ID:** `232dab3e-7b71-4527-b3bb-8be27e585af9`
- **Date:** 2026-12-20, evening (the stem's 23:35 is when the grmob side was
  committed)
- **Branch:** `main`, in both cats-mobile and grmob (`master`)
- **Previous session:** `2026-1220-1752-n008-native-routes-roadmapped.md`
- **Requests, in order:**
  1. The Next list item N-033, as written. It ended "*Undecided: which, if
     either*": a keyboard-visibility signal from grmob, or a tap on the
     terminal that calls `core.DismissKeyboard`.
  2. Asked which fix to build, the user picked the grmob signal (the
     recommended option). That option covered committing and pushing grmob
     and moving cats-mobile's pin to the new commit.
  3. `/sw`: save the session doc, commit all, push.

## What changed

| Repo | Commit | What |
|---|---|---|
| grmob | `935f8c8` | `core.Window.KeyboardUp`, sent as `"keyboard"` by the Android and iOS shells; tests, API docs, a paragraph in `docs/concepts/views.md`, grmob N-187 (Validate). Pushed. |
| cats-mobile | `c293b96` | The tabletop split follows focus plus the keyboard (`app/layout.go`, `root.go`, `services.go`), two tests, the pin bump |
| cats-mobile | this doc's commit | This doc and `next-list.md` (N-033 closed, N-027 extended) |

## Results

| Item | Result |
|---|---|
| N-033 | Built, tested in Go, and seen on the `GrMob_Foldable` emulator. Closed. |
| N-027 | Samsung Keyboard's Back and hide key added to the real-Fold-6 walk. |
| grmob N-187 | Raised in grmob's Validate: iOS and the Android edge cases are unseen. |

## The decision

The tap-on-the-terminal gesture was not built. It wouldn't have fixed Back
by itself: after Back the person would still have to know to tap the
terminal. It would also have added the stray-tap dismissal that grmob's
`KeyboardAware` doc argues against for a chat composer. The signal turned out
cheap. grmob's Android window reporter already re-reads the root
`WindowInsetsCompat` on every global layout, so the IME's visibility rides
that read with no listener of its own.

## grmob: `core.Window.KeyboardUp`

- **A bool, not a height.** `KeyboardAware` already lays out around the
  keyboard natively, frame by frame. A height would also change on every frame
  of the slide on Android, and each change would be a window report and a
  render pass. A bool changes twice per show and hide, and dedupes with the
  rest of the record.
- **Android:** `root.isVisible(WindowInsetsCompat.Type.ime())` in
  `AppWindow.currentInsets`, carried in its `Insets` data class so the existing
  value comparison dedupes it.
- **iOS:** `keyboardWillShow` and `keyboardWillHide` drive `@State` in
  `AppWindowReader`, and a change reports like the colour scheme does. This is
  type-checked by `ios/verify/run.sh` (no new warnings), but nothing has run
  it yet.
- **Browser:** sends nothing, which decodes as false. `KeyboardAware` does
  nothing on the web either.
- **An old shell also sends nothing.** So false alone isn't "down". The
  `core.Window` doc says that an app that needs "down" has to see true once
  first.
- `TestWindowEventSpellingsAgree` now requires `"keyboard"` from both natives,
  and `TestWindowHostEventDecodesTheKeyboard` covers decoding, dedupe, and a
  non-bool value.

## cats-mobile: "typing" is focus, unless the keyboard was put away

`Services.composingAt(at, keyboardUp)` replaces `composerFocusedAt` in the
shell. `composerFocusedAt` is kept as the focus half, and the old tests still
use it. A new `keyboardSeen` bit sits beside the focus record under `paneMu`.

```
        focus                   keyboard up
split ─────────▶ typing ──────────────────────▶ typing, seen up
  ▲                                               │         ▲
  │                         keyboard down (Back)  │         │ keyboard up (a tap
  │                                               ▼         │ on the field)
  │                                             split, focus kept
  │
  └── blur, or the record dropped, from any state
```

- **Why focus still leads.** Focus arrives before the keyboard starts to
  slide, and the keyboard's report comes a bridge hop later. Keying off the
  keyboard alone would leave the split under a rising keyboard for that hop.
- **Why "seen up".** A host that never reports the keyboard (the web, an old
  shell) sends only false. Treating that as "down" would keep the split up
  while typing there. Until the keyboard has been seen up during a focus,
  focus decides, exactly as before.
- **It reads the keyboard as a level, not as edges.** An up keyboard means
  typing on any pass that sees it, so a coalesced report can't leave the split
  under the keys.
- **Hardware keyboard on a Fold:** the soft keyboard never comes up, so focus
  alone still draws the plain column while typing. That's the old behaviour,
  and the file comment says so.

## Emulator log

`GrMob_Foldable`, headless, landscape (`user_rotation 1`), `adb emu posture
2`, against the live desk on :8421. The pairing survived both installs.
Nothing was sent: no Send, Type, Enter or Reveal was pressed.

The first build was against the uncommitted grmob working tree. The Android
shell was copied into the scratchpad with cats' application id stamped in
(explicit `GRMOB=`), and Go came from a temporary `replace ../grmob`.

| Step | Seen |
|---|---|
| Open the dbc agent's pane (w13:p14) | Split: terminal down to the hinge, composer below |
| Tap into the composer | Gboard covers the lower half; plain column, composer on the keys |
| Back | Keyboard gone, caret still in the field, **split again** (the N-033 case) |
| Tap the still-focused field | Keyboard back, plain column (no new focus edge) |
| Gboard's own hide key (⌄) | Split again, caret kept |

The second build was the pinned one: `scripts/build-android.sh --apk` with
no overrides, which extracted `.shell/grmob-v0.9.1-0.20261221053604-935f8c816187`
and stamped cats' identity. After reinstalling: focus gave the plain column,
and Back brought the split back with the caret kept.

Emulator housekeeping, as in N-028:
- **Storage.** The data partition was at 95%, so
  `sys_storage_threshold_percentage` was set to 1 for each `adb install -r`
  and deleted again afterwards (it reads `null`, as before).
- **Restored.** Rotation (`accelerometer_rotation 1`, `user_rotation 0`) and
  posture `3`. Then `adb emu kill`. It ran with `-no-snapshot-save`.
- **Installed now.** The pinned build, which is what `main` builds.

## Checks

- grmob: `go test ./...` passes, `internal/apidoc` sees the regenerated pages
  as current, `ios/verify/run.sh` reports "app layer type-checks", and
  `gradle assembleDebug` compiled the Kotlin (through cats' build).
- cats-mobile, against the pinned grmob: `gofmt` and `go vet ./...` are
  clean, `go test -race ./...` passes, and the WASM build is clean.
- Two new tests in `app/layout_test.go`:
  - `TestTabletopSplitReturnsWhenTheKeyboardIsPutAway`: through the real
    shell; focus, keyboard up, Back, tap, blur. It fails when `root.go` reads
    focus alone (checked).
  - `TestComposingFollowsTheKeyboardOnlyOnceSeen`: the state machine,
    including a host that never reports the keyboard, and the resets on a new
    focus, a blur, and a dropped record.

## Files

- grmob: `core/window.go`, `core/window_test.go`,
  `android/app/src/main/java/com/grmob/app/AppWindow.kt`,
  `ios/GrMob/App/AppWindow.swift`, `mobile/verify/window_test.go`,
  `docs/api/core-device.md` (generated), `docs/concepts/views.md`,
  `ai_docs/todo/next-list.md`.
- cats-mobile: `app/layout.go`, `app/root.go`, `app/services.go`,
  `app/layout_test.go`, `go.mod`, `go.sum`, `ai_docs/todo/next-list.md`.

## The wrap

- **Nothing moved underneath.** At wrap time `origin/main` was still
  `44bae70`, where this session started, so `main` was 3 ahead with nothing
  to merge: `c293b96`, `68a4561` and this doc's update. grmob's `master`
  already matched `origin/master` at `935f8c8`, which was pushed before the
  pin bump, since the pseudo-version has to be fetchable.
- **One doc for the session.** The wrap updates this doc instead of starting
  a second one. Both Next lists already use this stem as `raised` and
  `closed`, so a second stem would leave two docs for one session.
- **Pushed.** cats-mobile `main` went to `origin/main`.

## Left behind

- `.shell/grmob-v0.9.0` is still on disk next to the new shell. `.shell` is
  disposable and git-ignored.
- The scratchpad shell copy and screenshots are in the session's scratchpad
  and nothing else uses them.

## Next

Closed: N-033. Declined: None. Raised: None (in grmob: N-187, KeyboardUp on
iOS and the Android edge cases, in its Validate). Deferred: None. Promoted:
None. Moved: None. Updated: N-027 (Samsung Keyboard's Back and hide key in
tabletop). Full list: `ai_docs/todo/next-list.md`.
