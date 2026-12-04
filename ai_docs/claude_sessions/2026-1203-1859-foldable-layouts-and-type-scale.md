# Session: foldable layouts (Z Fold 6) and a denser type scale

- **Session ID:** `bad98b6b-1707-4de5-b0ce-44416bd7d257`
- **Date:** 2026-12-03
- **Branch:** main
- **Previous session:** `2026-1203-1734-cats-mobile-run-against-live-desk.md`
- **Run from:** the cats-mobile checkout. grmob was read at `~/projs/go/grmob`
  (master, and the tags `v0.5.0`…`v0.8.1`). Nothing outside this repo was
  changed.

## Requests, in order

1. "Create layouts for foldable Android phones - I have a ZFold6. When
   unfolded allow modes where a left side bar can be shown and another where
   the left sidebar is hidden and right-side content (typically the pane)
   takes up the entire screen."
2. (Mid-turn) "While you are at it, make sure our font-sizes are not too
   large, wasting vital screen space."
3. `/sw`.

## Results

| Request | Result |
|---|---|
| Foldable layouts | Done. Folded: the phone layout. Unfolded: the roster as a sidebar beside the pane, or the pane alone at full width (`«` / `»`, stored). The split follows a half-open hinge. Tested in Go and seen on the `GrMob_Foldable` emulator against the live desk. |
| Font sizes | Done. One type scale in `app/theme.go`; the theme's iOS-sized defaults (17pt body, 28pt title, 10/16 button padding) pulled down to it. |
| grmob | Bumped `v0.5.0` → `v0.8.1`, which the window API needs. `go` directive `1.26.1` → `1.26.8` (grmob v0.8.1's minimum). |

## Why grmob had to move

The window record (`core.Window`: size classes, fold, posture, insets),
`hooks.UseWindow`, the hinge-aware `comps.TwoPane`, `core.OnBack`, and the
Android shell's `AppWindow.kt` (Jetpack WindowManager → the "window" host
event) all landed in grmob `08cdf15`, first tagged in `v0.6.0`. The app was
pinned at `v0.5.0`, so it had no way to know it had been unfolded.

The bump to `v0.8.1` needed no app-code changes. What moved:

- **Goldens.** htmlout now writes `<head>`, logical paddings
  (`padding-block` / `padding-inline`), `min-width:0` on flex children, and
  callback ids that carry the key path (`cb_nav:frame:0~2/w1:p3/0`). All
  seven goldens were re-recorded; the diffs were cosmetic.
- **One test.** `TestRosterGroupsAgentsByStateOnceTheRollupLands` checked the
  HTML for `w1:p3` to prove the pane handle is not printed. The handle is now
  in every row's `data-onclick` (it is the row's key), so the check moved to
  `textOf(node)`: what a reader sees and hears.
- **The shell.** `scripts/lib.sh`'s seven patch anchors all still match at
  `v0.8.1`, so `build-android.sh` extracted and stamped `.shell/grmob-v0.8.1`
  with no script change. `MainActivity` there calls `AppWindow.attach`.

## Design

`app/layout.go` holds all of it, with a diagram in the file comment.

### The three arrangements

| Window | Arrangement |
|---|---|
| compact width *or* compact height | **single**: tabs over the bottom bar; an open pane covers them; `‹` or system back closes it |
| medium+ both ways | **split**: tabs (with their nav bar) as a sidebar beside the pane; `«` hides the sidebar, `»` or system back shows it |

`layoutFor` checks both size classes. A phone held sideways has a medium or
expanded *width* (800–930dp) but ~400dp of height, and a sidebar there leaves
the terminal a handful of rows. Compact height ends at 480dp, under every
foldable's inner screen in either orientation.

With no pane open the sidebar is always drawn, whatever the stored mode: a
screen with only `»` on it would be a dead end. The stored mode applies the
moment a pane opens.

### The open pane is state, not a route

The pane used to be `core.Push(paneScreen)`. It is now one value on
`Services` (`openPane`, a `paneRef{Endpoint, Pane, Pub}`) behind
`OpenPane` / `ClosePane` / `OpenedPane`, and every layout draws it:

- A fold or unfold only changes which arrangement draws the same value. With
  a pushed route, unfolding would leave the pushed screen covering the split,
  and folding would have to push one, both from a window effect, and both
  would drop the draft with the frame.
- The pane screen renders in `ctx.Scope("pane:<endpoint>/<pub>")`, so the
  draft is per pane and survives every layout change.
- It is wrapped in `core.Keyed(<same key>)`. The Navigator used to give each
  pushed screen a fresh identity (`withFrameKey`); without the key, switching
  panes in the split would diff one terminal into the other and carry its
  scroll offset over.
- `paneRef.Endpoint` makes switching desks close the pane with no hook into
  the switch: `OpenedPane` reports none once the connection points elsewhere.
- Back is claimed with `core.OnBack` only where it means something: single
  layout with a pane open (close it), split with the sidebar hidden (show
  it). Otherwise back is left to the platform, which leaves the app.
- `openFromNotification` now does `PopToRoot` + `OpenPane`. The pair screen
  under More is still a pushed route.

### Why not `comps.TwoPane`

TwoPane makes the same decision and lines up with a hinge the same way, but it
can only drop a pane by not being rendered. That moves the pane view in the
tree, every host rebuilds it, and hiding the sidebar would lose the
terminal's scroll position and dismiss the keyboard mid-reply. The split is a
hand-rolled row of three keyed children (sidebar, rule, detail), always
present. Hiding sets `Display(none)` on two of them, so the pane never moves.
(Compose skips composing a `display:none` node, so the sidebar's own scroll
offset is lost when hidden; the pane's is kept.)

### Widths

- No separating hinge: 320dp, clamped to 28–45% of the usable width. That
  gives ≈318dp on a Fold 6 portrait inner screen (707dp), 320dp in landscape
  (823dp), and ≈358dp on a 1280dp tablet.
- A separating vertical hinge (book posture): the sidebar ends exactly on it,
  minus the left inset. An occluding seam becomes the rule's width.
- A flat Fold reports its crease as not separating, so it is not split there.
  A 50/50 split would cost the terminal ~35dp of columns.
- A horizontal hinge (tabletop) is ignored by the split: N-028.

## The type scale

All sizes are named constants in `app/theme.go`. `applyTypeScale` writes
them into the theme, because the library widgets read it: ListRow's title is
`Typography.Body`, its subtitle and Badge are `Caption`, and `comps.Button`,
Input and TextArea start from `Components`.

| Role | Was | Now |
|---|---|---|
| Header title | 20 | 17 |
| Header lead glyph (`‹ « »`) | 26 | 20 |
| Header action (`👁 ↻`) | 18 | 16 |
| Row title, button, input | 17 | 15 |
| Meta line (subtitle, badge, facts) | 13 | 12 |
| Small ghost button | 13 | 12 |
| Section heading | 13 | 11 |
| Nav glyph / label | 20 / 11 | 18 / 10 |
| Terminal grid | 12 | 11 |
| Theme Title / Subtitle | 28 / 22 | 20 / 17 |

Padding shrank with the type:

- Button: 10/16 → 7/12.
- Input: 8/12 → 6/10.
- TextArea: 12 → 8/10.
- Header: about 51dp tall → about 36dp.
- Grid scroll padding: 8 → 4.
- Pane facts strip and composer: tighter as well.

`TextGrid` never wraps; a row wider than the pane pans sideways. So the grid's
size is what decides how many columns fit: about 56 at 11pt on a cover
screen, against about 51 at 12. Android's font scale and iOS Dynamic Type
still apply on top.

## Tests

- **`app/layout_test.go` (new, 8 tests).** They use Fold 6 windows derived
  from the panel sizes at 420dpi: cover 369×905, inner 707×823 / 823×707, and
  book posture with the hinge at x=353.5.
  - The arrangement buckets.
  - The split's widths: flat, hinge, left inset, occluding seam, tabletop.
  - The roster beside the pane: tint, `aria-current="page"`, no back arrow.
  - Hide and show, including that it was stored.
  - Back with the sidebar hidden.
  - The stored mode with no pane open.
  - Fold → unfold → fold keeping the pane and its draft, then back.
  - A separate draft per pane.
  - Switching desks closes the pane.
- **`auditHooks(t)`.** It turns on grmob debug mode for the five journey
  tests and fails on any concern. A planted conditional hook in the shell was
  caught (7 cursor-drift concerns); the real code raises none.
- **Mutation check.** With every pane sharing one scope,
  `TestEachPaneKeepsItsOwnDraft` fails.
- **Snapshot.** `testdata/pane_unfolded.html` (new): the split at 707dp, with
  a 318.15px sidebar, a 1px rule and the tinted row.
- **Store.** `TestSidebarHiddenSurvivesARelaunch` (new).
- **Suite.** `go vet`, `gofmt`, `go test -race ./...` and the WASM build are
  clean.
- **Flake.** `TestFollowSurvivesASocketDrop` flakes on HEAD as well as here:
  4/40 at `b93e943`, 2/40 after this session's changes. It is N-030.

## On the emulator

`GrMob_Foldable` is the 7.6in foldable profile: 1768×2208 at 420dpi, ≈674×841dp
unfolded, with a vertical hinge at x=884px. It ran headless with
`-gpu swiftshader_indirect`. `scripts/build-android.sh --apk` built against
`.shell/grmob-v0.8.1`. The app paired with the live Cats.app desk through
`cats://pair?u=http%3A%2F%2F10.0.2.2%3A8422&t=auth-none` (N-026's app half),
then a tap on Pair.

| Step | Seen |
|---|---|
| Unfolded, nothing open | Roster sidebar ≈303dp (45% of 674), bottom nav under it, "Pick an agent…" on the right |
| Tap a row | Pane on the right, row tinted, `«` and `👁` in its header |
| `«` | Pane at full width, `»` at its leading edge, ~100 terminal columns |
| `adb emu fold` | Device state went to CLOSED, but the headless display did not resize (`wm size` unchanged) |
| `wm size 884x2208` (folded width, ≈337dp) | Phone layout, the same pane full screen with `‹` |
| `KEYCODE_BACK` | Pane closed onto the phone roster; the app stayed in front |
| `wm size reset`, `adb emu posture 2` (HALF_OPENED), open a row | Stored full-width mode applied |
| `»` | Sidebar docked exactly on the hinge (divider at ≈885px against 884) |

The emulator was then returned to OPENED, `wm size` reset, and killed. Its
viewer connection to the live desk went with it. Screenshots are in the
session scratchpad: unfolded `s3`–`s5`, folded `s7`–`s8`, book `s9`–`s10`.

Seen in passing: the desk's title (this session's name) wraps onto two lines
in the ~300dp sidebar header and in the pane header. Noted on N-024.

## Files

| File | Change |
|---|---|
| `app/layout.go` (new) | `layoutFor`, `splitFor`, `splitView`, `detailPlaceholder`, `paneRef`, `Services.OpenPane` / `ClosePane` / `OpenedPane` / `SetSidebarHidden` / `render` |
| `app/root.go` | `shell` reads `hooks.UseWindow` and picks the arrangement; `tabColumn`, `openPaneView`; nav bar on the scale |
| `app/pane.go` | `paneScreen(ctx, pane, pub, lead, back)` is a view, not a route; `paneLead`; `OnBack`; grid at `fontGrid`; tighter chrome and composer |
| `app/ui.go` | `headerBar` with a leading slot, `leadButton`, `selectableRow` (ListRow `Selected` + `Current`); sizes on the scale |
| `app/theme.go` | The type scale and `applyTypeScale` |
| `app/agents.go`, `app/alerts.go` | Rows open through `OpenPane`; roster rows tint the open pane |
| `app/attention.go` | Notification tap → `PopToRoot` + `OpenPane` |
| `app/services.go` | `paneMu` / `openPane`; `requestRender` set before the subscriptions that call it |
| `app/more.go` | Small-button size on the scale |
| `app/register.go` | Screen map: the pane is shell state |
| `internal/store/store.go` | `SidebarHidden` / `SetSidebarHidden` (`ui:sidebar_hidden`) |
| `app/layout_test.go`, `app/snapshot_test.go`, `app/app_test.go`, `internal/store/store_test.go`, `app/testdata/*` | As under Tests |
| `go.mod`, `go.sum` | grmob v0.8.1, go 1.26.8 |
| `README.md` | Layout map entries and a "Phones and foldables" section |

## Gotchas

- **Stale language-server diagnostics.** The LSP kept reporting `core.Window`
  as undefined for the whole session: it had indexed grmob v0.5.0. `go build`
  was the truth.
- **`.cats-todo/` was untracked** at the start of the session and was left
  out of the commits, as the previous `/sw` did.

## Next

Closed: None. Declined: None. Raised: N-027, N-028, N-029, N-030, N-031.
Deferred: None. Promoted: None. Moved: N-021 → Validate (the grmob
migration it waited for is done; the iOS check at v0.8.1 remains).
Updated: N-024 (the title wraps in the unfolded sidebar and pane header).
Full list: `ai_docs/todo/next-list.md`.
