# Session: N-029, peeking at the hidden sidebar

- **Session ID:** `5a04ffcf-fa66-4b6e-bac5-14bef04e9c2f`
- **Date:** 2026-12-21, morning. The doc was saved at 09:59. The stem
  keeps 09:52, the time grmob N-189 and N-029's Validate note were
  written, because both cite the stem. N-012's doc did the same.
- **Branch:** `main` in cats-mobile, `master` in grmob
- **Previous session:** `2026-1221-0003-n012-autocapitalize-and-autocorrect.md`
- **Requests, in order:**
  1. The Next list item N-029, as written. It ended "*Decide whether the
     overlay replaces the docked toggle or sits beside it.*"
  2. The user was asked how someone gets the docked sidebar back. They
     picked "Replace; 📌 in grmob" (the recommended option): `»` opens the
     overlay, and a 📌 in the overlay's heading docks the sidebar. That
     needed a small grmob change, built, pushed and pinned.
  3. `/sw`: save the session doc, commit all, push.

## What changed

| Repo | Commit | What |
|---|---|---|
| grmob | `face88d` | `comps.Drawer.Actions`: controls in the panel's heading row, before the ✕. Tests, regenerated API docs, grmob N-189 (Closed). Pushed. |
| cats-mobile | `91c1d8e` | The peek (`app/layout.go`, `app/root.go`, `app/services.go`), the » focus ref (`app/pane.go`, `app/ui.go`), five layout tests, the `pane_peek` golden, `pane_unfolded` re-recorded, the pin bump, N-029 → Validate |
| cats-mobile | this doc's commit | This doc |

## Results

| Item | Result |
|---|---|
| N-029 | Built and tested in Go. The web layout was checked in Chrome on the exported goldens. Nothing has run on a device yet. Moved to Validate with the checks spelled out. |
| grmob N-189 | Raised and closed in grmob's list: Go only, so there is no host mapping to see. |

## The decision: the overlay replaces the docking »

There were three options. Only the first two were offered as "replace".

| Option | `»` with the sidebar hidden | Way back to docked | Cost |
|---|---|---|---|
| **Replace, 📌 in grmob** (picked) | opens the overlay | 📌 in the overlay's heading row, beside its ✕ | a grmob field |
| Replace, cats only | opens the overlay | a "dock" row at the top of the overlay's Body | two rows of chrome above the roster |
| Beside | docks, as before | `»` | a second leading control (☰) that also shows the roster |

The constraint that shaped them: `comps.Drawer` always draws a heading row
with its ✕ when it has an `OnDismiss`, and it needs one for the scrim tap,
back and Escape. The row had no slot for anything else. Hence a 📌 there
meant a grmob change.

Android back with the overlay shut still docks the sidebar, as before. The
reasoning, written into `layout.go`: hiding the sidebar is a stored
preference for reading full width, and switching panes is what someone in
that mode mostly does with the roster. That was three taps (», a row, «)
and is now two (», a row). Docking was one tap and is now two (», 📌), and
it is the rare action.

## Why it is a comps.Drawer, and why the Drawer is always there

- **No absolute positioning on the natives.** `GrMobStyle.kt` maps
  `Position` for `sticky` only, and SwiftUI has no analog either. A
  `core.ZStack` layer is the one overlay that works on all four hosts,
  and `comps.Drawer` is built on one. It brings the slide, the scrim,
  back and Escape, and screen-reader and keyboard confinement.
- **The pane must never move in the tree.** The Drawer puts its Content
  in a ZStack layer. Wrapping the pane only while the sidebar is hidden
  would move it on every «, and the hosts would rebuild it, losing the
  terminal's scroll and the keyboard mid-reply. That is the same reason
  the split is hand-rolled rather than `comps.TwoPane`. So the detail
  side is a Drawer in every split mode, shut while docked:

  ```
  Row ─┬─ "sidebar"  Column  Display none while hidden; the roster when docked
       ├─ "rule"     Box     Display none while hidden
       └─ "detail"   Column
                      └─ Drawer's ZStack
                          ├─ content layer ── the pane, at one path in every mode
                          └─ panel layer ──── shut while docked; the roster when hidden
  ```

- **The roster is drawn once per pass**: in the sidebar column while
  docked, in the Drawer's Body while hidden. Drawing it in both places
  would run each tab's scope (`ctx.Scope("tab:"+key)`) twice in one pass
  and shift its slots. Scopes are keyed by name, not by tree position, so
  moving the roster between the two places keeps its state. Display none
  already cost the natives the roster's scroll offset.
- **The shut panel holds the roster while hidden.** Without it, the panel
  would slide out empty after a pick. The cost is a few dozen rows
  composed off screen.
- **Panel width** is `splitGeometry.Sidebar`, so on a book hinge the
  panel covers the left page. `PanelStyle` zeroes the Drawer's padding
  and gap to match the docked sidebar, and names the landmark "Sidebar".
  No Title is drawn, because the tab screen's own header sits right under
  the heading row.
- The ZStack gets `FlexGrow 1`, `FlexBasis 0`, `MinHeight 0`, like
  `paneParts`' columns, so the browser's grid does not let the terminal
  size the stack.

## The peek's state

A `peeking` flag on Services, under `paneMu`. It is not a hook, for
`openPane`'s reason: the roster row that closes it calls `OpenPane`, which
has no context.

- Cleared by `OpenPane` (a pick), `ClosePane`, `SetSidebarHidden` (either
  way), and by `peekOpen(hidden)` on any pass with no hidden sidebar.
- `peekOpen` is asked **on every pass, before the arrangement switch.**
  The first draft asked it inside the split case only. Then a folded pass
  never cleared the flag, and an unfold brought the old peek back open.
  `TestAFoldForgetsThePeek` failed on that draft, and the call moved up.
- While the peek is open the pane makes no `OnBack` claim, so the
  Drawer's is the only one. Compose would rank the Drawer's first anyway,
  since the later-composed handler wins, but a single claim needs no
  ranking. The test helper `backClaim` takes the first claim depth-first,
  which would otherwise have been the pane's.
- Focus, as the Drawer doc recommends: `»` focuses the ✕ (`peekClose`),
  and `OnDismiss` hands focus back to the » (`peekLead`, through a new
  `paneLead.FocusRef` and a `ref` parameter on `leadButton`). A pick does
  not restore focus, because the pane it opens is a different node.

Labels: » "Show the sidebar", 📌 "Keep the sidebar open", ✕ "Close the
sidebar". "Keep … open" was preferred to "Dock", which is jargon read
aloud.

## grmob: `comps.Drawer.Actions`

- `Actions []core.View` is drawn in the heading row between the Title and
  the ✕. The ✕ keeps the trailing corner. Nil entries are skipped, as in
  `AppBar.Actions`.
- A heading with only Actions (no Title, no OnDismiss) is still drawn,
  and a slice of only nil entries draws no row (`hasActions`).
- An action does not dismiss.
- The type-doc diagram's heading line shows `[Actions][✕]`. The first
  edit pushed the box's right border one column out of line, and it was
  realigned before the commit.
- Tests: `TestDrawerActionsSitBeforeTheClose` and
  `TestDrawerActionsAloneDrawTheHeading`. `go run ./internal/apidoc/gen`
  regenerated `docs/api/comps-structure.md`. `go test ./...` in grmob is
  green.
- Validated in cats with a temporary `replace ../grmob` first. Then grmob
  was committed and pushed, the replace dropped, the pin moved to
  `v0.9.1-0.20261221155311-face88de613f`, and `go mod tidy` run.

## Tests (cats)

- `TestUnfoldedShowsTheRosterBesideThePane`: it used to tap "Show the
  sidebar" and expect a dock. Now it expects the peek, then taps the 📌.
- `TestThePeekSwitchesPanesAndKeepsFullWidth`: », the panel holds the
  roster and the 📌, and the pane is hidden from assistive tech. Picking
  codex opens `w1:p5`, shuts the peek, and leaves the sidebar hidden and
  the stored mode unchanged. The ✕ shuts it.
- `TestThePaneStaysPutThroughEverySidebarMode`: `pathTo` (type, key and
  index from the root) to the pane's key is identical when docked, hidden
  and peeking. `countTappable` finds the codex row exactly once in each
  mode.
- `TestBackSlidesThePeekAwayBeforeDocking`: the first back shuts the
  peek, the second docks.
- `TestAFoldForgetsThePeek`: see above.
- `TestSnapshotPanePeek` and `testdata/pane_peek.html` are new.
  `pane_unfolded.html` was re-recorded. The pane is the same markup one
  ZStack layer deeper, with the same callback ids.
- Helpers in `layout_test.go`: `peekState`, `peekLayers`, `pathTo`,
  `countTappable`.
- All of them run under `auditHooks`, so debug mode raised no concerns.
  `go vet`, the full `go test ./...` and a `GOOS=js` build of `./wasm`
  pass on the pinned grmob.

## The web layout, checked in Chrome

The goldens and copies with a 300-row terminal were served from the
scratchpad on `127.0.0.1:8765`. Chrome refuses `file://` URLs, so a
local server was needed. The window resize didn't take (the viewport
stayed 1920×1119), so the shell's root was pinned to 707×823, the Fold 6
inner screen in portrait, with JS:

- **Old golden vs new:** the composer at y=729 and the terminal box
  (319,82,388,…) are identical. The ZStack fills the detail column
  exactly (388×823). The shut panel sits its own width to the left,
  clipped by the layer.
- In both, the static export's terminal box grows to its content
  (overflow visible, 3993px). That is htmlout's static export (no scroll
  container there), not this change.
- **The peek:** the panel is 318 wide at x=0, the stack 707×823, the
  content layer `aria-hidden` and `inert`, and 📌 and ✕ sit at the
  heading's trailing edge. The screenshot showed the roster with its nav
  bar at the bottom and the pane dimmed behind.

The tab was closed and the server stopped afterwards.

## Next

Closed: None. Declined: None. Raised: None. Deferred: None. Promoted: None.
Moved: N-029 → Validate. Updated: None. Full list: `ai_docs/todo/next-list.md`.
(grmob: N-189 raised and closed in grmob's own list.)
