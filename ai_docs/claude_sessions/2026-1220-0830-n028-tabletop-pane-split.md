# Session: N-028, the pane split at a tabletop hinge

- **Session ID:** `4c5a0b69-221a-4d56-96d0-a0a6cfd3ed3b`
- **Date:** 2026-12-20, ~08:05 → 08:30
- **Branch:** `todo/n-028-tabletop-posture-for-the-p-8039` (worktree), fast-forwarded
  to `origin/main` at `3885961` before the docs were written, then merged
  into main (a fast-forward) and pushed
- **Previous session:** `2026-1220-0824-n032-link-scheme-into-the-app.md` (on main)
- **Requests, in order:**
  1. The Next list item N-028, as written. The item said it needed a device
     or an emulator posture, and that the keyboard behaviour should be
     picked by eye.
  2. "Let's merge these changes back to main, /sess-wrap, then push main."

## What changed

| Commit | Item | What |
|---|---|---|
| `147eeb3` | N-028 | The tabletop split: `app/layout.go`, `pane.go`, `root.go`, `services.go`, the tests, the two goldens, README |
| this doc's commit | N-028, N-033, N-027 | This doc and `next-list.md` |

## Results

| Item | Result |
|---|---|
| N-028 | Built, tested in Go, and seen on the `GrMob_Foldable` emulator against the live desk. Closed. |
| N-033 | Raised: Back hides the keyboard without taking focus, so the split waits. |
| N-027 | Tabletop added to the real-Fold-6 walk. |

## What tabletop looks like now

```
 tabletop, composer idle            tabletop, composer focused
 ┌───────────────────────────┐      ┌───────────────────────────┐
 │ header · chrome           │      │ header · chrome           │
 │ terminal                  │      │ terminal (shrinks)        │
 ├─────────── hinge ─────────┤      │ composer                  │
 │ composer                  │      ├─────────── hinge ─────────┤
 │ (surface to the bottom)   │      │ keyboard (whole lower half)│
 └───────────────────────────┘      └───────────────────────────┘
```

- `paneHingeFor(win, bannerUp)` (`app/layout.go`) gives the height above
  the hinge, `Fold.Bounds.Y − Insets.Top`, and an occluding seam's height.
  It returns zero (the plain column) when:
  - there is no separating horizontal fold;
  - the banner is up, since its height is unknown;
  - either half would get less than 160dp above or 120dp below.
- The pane is always three keyed parts: `above` (header, chrome, terminal),
  `seam`, and `below` (composer). `paneParts` (`app/pane.go`) gives their
  styles, and a posture change touches nothing else.
  - **Plain:** `above` grows from a zero basis, `seam` is hidden, and
    `below` takes its content's height.
  - **Split:** `above` has a fixed `Height` with `FlexShrink 0` (TwoPane's
    recipe), and `below` grows into the rest of the deck. `MinHeight 0` is
    there for the browser's flex minimum.
- The shell (`app/root.go`) decides and passes a `paneFold` down: the hinge
  (zero while the composer holds focus) and the composer's focus callback.

## The keyboard, decided by eye

- **What the emulator showed.** Gboard in tabletop takes the whole lower
  half, from the hinge down. With the keyboard up there is no room below
  the hinge for anything, so the pane must not be split.
- **Why flex can't do it.** grmob's Compose column (`ColumnChildren`)
  measures unweighted children first and gives the weighted ones what is
  left. A child with a fixed `Height` therefore never yields, and
  `FlexShrink` has no proportional meaning on Compose (`GrMobStyle.kt`
  says so). A percentage height would shrink in proportion and leave a gap
  above the keyboard.
- **Why focus.** Go has no keyboard signal: `Window.Insets` excludes the IME
  on purpose, and nothing on grmob's main reports one. It does have
  `core.OnFocus` / `OnBlur` on the text area, and on a phone, focus in the
  composer means the keyboard is up.

## The bug the emulator found, and the fix

- **The bug.** The first build kept a `Composing` flag in the pane's hook
  state. The sequence was:
  1. Focus the composer.
  2. Pick another pane.
  3. Pick the first pane again.
  The first pane came back unsplit with nobody typing. A text area torn
  down while focused never got its blur to Go: the pass that dropped it
  had already unregistered the callback.
- **The fix.** `Services.composer` is a `composerAt{Scope, Layout}`, a
  place rather than a flag. The shell calls `composerFocusedAt` on every
  pass with where the open pane is drawn, zero when no pane is open, and
  any mismatch drops the record. A blur clears only its own record, so a
  late one can't clear a newer focus.
- **On the emulator after the fix.** The same sequence now comes back split
  (text area at y=900px, just under the 884px hinge).

## Emulator log

`GrMob_Foldable`, headless, rotated to landscape (2208×1768, hinge across
at y=884px ≈ 336.8dp), `adb emu posture 2`. The pairing survived the
reinstall, so it ran against the live desk. Nothing was sent: no Send, Type
or Reveal was pressed.

| Step | Seen |
|---|---|
| Open the idle agent's pane | Terminal grid ends at 872px (+4dp padding ≈ 883px), text area starts at 900px (884 + 6dp). On the hinge. |
| Tap into the composer | Gboard (split layout) fills 884px down. Plain column, composer on the keys, caret kept through the switch. |
| Type "half a reply", press Back | Keyboard hidden, caret still in the field, so the pane stays plain (N-033). |
| Another pane, then back (first build) | The first pane was unsplit: the stale flag. |
| The same after the fix | Split on return. Switching panes also hid the keyboard. |
| Plugin pane ("not on screen" body) | Split the same way. |
| Flat (`posture 3`) and back to `2`, idle | Plain, then split. The terminal kept its scroll (line 131 on top both times). |
| Focused in flat, type, bend to tabletop | Keyboard, caret and draft kept, pane stays plain. No Activity recreation. |

Also seen: Gboard's promo banner ("Check out useful Gboard tools") made the
keyboard taller still, and the plain column's terminal shrank to one line.
That's the plain column under a tall keyboard, as before this change.

Emulator housekeeping:
- **Storage.** The data partition had 337 MB free, under Android's
  ~5% reserve, so `adb install` failed.
- **Workaround.** `pm uninstall -k` on the cats app only, which keeps its
  data and so the pairing. Then `sys_storage_threshold_percentage` was set
  to 1 for each install and deleted again afterwards.
- **Not touched.** A stale 54 MB `/data/local/tmp/app-debug.apk` from
  2026-12-04 is still there.
- **Restored.** Rotation (`accelerometer_rotation 1`, `user_rotation 0`)
  and posture `3`. The emulator was then stopped with `adb emu kill`. It
  ran with `-no-snapshot-save`.

## Checks

- `gofmt`, `go vet ./...`, `go test -race ./...` and the WASM build are
  clean, on the old base and again after fast-forwarding to `3885961`.
- **Eight new tests in `app/layout_test.go`:**
  - `TestPaneHingeForLinesUpWithAHorizontalHinge`: insets, banner, flat,
    book, no fold, hinge too near either edge, occluding seam.
  - `TestTabletopSplitsThePaneAtTheHinge`: the Fold 6 split, with focus and
    blur.
  - `TestTabletopSplitsThePaneInTheSingleLayout`: a Flip in Flex mode.
  - `TestBendingTheHingeKeepsThePaneInPlace`: the tree's shape across a
    bend, and the draft.
  - `TestTabletopWaitsForTheBanner`.
  - `TestTabletopForgetsAComposerThatLeftTheScreen` and
    `TestTabletopForgetsAComposerWhenThePaneCloses`: the emulator bug.
  - `TestComposerFocusIsARecordOfAPlace`: late blur, arrangement change, no
    pane.
- **Mutation checks.** Each one failed the test meant to catch it:
  - ignoring focus;
  - ignoring the banner;
  - drawing the seam only in the plain column (the tree changes shape);
  - never dropping the focus record (all three staleness tests fail).
- **Goldens.** `testdata/pane.html` and `pane_unfolded.html` were
  re-recorded. The diff is the three wrappers, plus the focus and blur
  callbacks on the text area.

## Files

| File | Change |
|---|---|
| `app/layout.go` | "Tabletop" section in the file comment with a diagram; `paneHinge`, `paneHingeFor`, `paneFold`, `composerAt`, `composerFocusedAt`, `setComposerFocus`; `splitFor`'s comment |
| `app/pane.go` | `paneScreen` takes a `paneFold`; the keyed `above`/`seam`/`below` parts; `paneParts`; `composer` takes a focus callback |
| `app/root.go` | `shell` builds the banner first, computes the layout once, checks the focus record each pass, and passes `paneFold`; `openPaneView` signature |
| `app/services.go` | `composer composerAt` under `paneMu` |
| `app/layout_test.go` | The eight tests and their helpers |
| `app/testdata/pane.html`, `pane_unfolded.html` | Re-recorded |
| `README.md` | Tabletop paragraph under "Phones and foldables" |
| `ai_docs/todo/next-list.md` | N-028 closed, N-033 raised, N-027 updated, Next ID N-034 |

## The wrap

- **Main moved first.** Main gained four commits from other sessions while
  this one ran (N-008 and N-032, `bd72e9f`…`3885961`). They touched
  `app/services.go`, `README.md` and the Next list, as this branch did.
- **How the branch caught up.** It was fast-forwarded to `3885961` with no
  commit of its own: the work was set aside in a uniquely tagged stash,
  the branch was fast-forwarded, the stash was applied by SHA and then
  dropped. `services.go` merged cleanly, and the Go checks were re-run on
  the new base. The list edits and this doc were written against main's
  list (Next ID N-033 → N-034).
- **Merging and pushing.** The main checkout (`~/projs/go/cats-mobile`)
  was clean and at `3885961`, the same as `origin/main`. Main was
  fast-forwarded there to this branch's tip and pushed. The todo branch
  itself was not pushed.

## Left behind

- `.shell/grmob-v0.9.0` in the worktree (ignored), with the debug APK.
- The scratchpad screenshots (`t01`–`t16`).

## Next

Closed: N-028. Raised: N-033. Updated: N-027 (tabletop on the real phone).
Declined: None. Deferred: None. Promoted: None. Moved: None.
Full list: `ai_docs/todo/next-list.md`.
