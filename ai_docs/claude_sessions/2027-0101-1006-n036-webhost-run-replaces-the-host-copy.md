# Session: N-036, webhost.Run replaces the hand-copied browser host

- **Session ID:** `3d4b18c4-882e-4e81-9b64-a404b354e7ab`
- **Date:** 2027-01-01, morning
- **Branch:** `main`
- **Previous session:** `2026-1222-0010-n009-notifications-in-chrome-on-android.md`
- **Requests, in order:**
  1. The Next list item N-036, as written.
  2. Wrap up.

## What changed

| File | What |
|---|---|
| `wasm/main.go` | The hand-copied host wiring is gone. `main` is `webhost.Run(nil, catsapp.App)`. The notes on what the browser target can and cannot do stayed. |
| `wasm/index.html` | `go.run`'s promise goes to `GrMob.watchExit`, before the mount |
| `ai_docs/todo/next-list.md` | N-036 closed. Open is now empty. |

No dependency moved: `webhost` is in the grmob release already pinned
(`v0.9.1-0.20261222061132-1c7c9edc489d`).

## Results

| Item | Result |
|---|---|
| N-036 | Done and compared with the old build in headless Chrome 159. Closed. |

## Why the library and not a fuller copy

```
index.html ── grmob-runtime.js ── GrMobWASM.* ── webhost ── catsapp.App
 (ours)        (pinned grmob,                    (pinned     (ours)
                copied by wasm.sh)                grmob)
```

The runtime and the Go bindings are two halves of one contract. The runtime
already came from the pin (N-014), but the Go half was a copy that stayed
still. Both now come from the same pin. The exception is an explicit `GRMOB=`,
which moves only the runtime and warns when it is not at the pin.

What the library adds over the copy:

- **`Resync`**: a page whose tree no longer fits a patch gets the whole tree.
- **`PushGuard`**: a call back into Go from inside a pushed batch is deferred,
  where it used to be able to deadlock.
- **`Shutdown`**: stops the program on purpose.
- **`RenderIfDirty`** behind `RenderAgain`: no second full render after each
  event the pump has already drawn.
- Nil guards before the first mount, and a log line for a dropped host event.

Console lines now start `grmob:` instead of `cats wasm:`, and the ready line is
`GrMob WASM ready.` Nothing in the repo looked for the old text.

## The theme question

N-036 asked whether `webhost`'s default context draws what `core.NewContext()`
did. It does, for two reasons. `Context.Theme()` answers `core.DefaultTheme`
when no theme is set, and nothing else reads the field. `App` also wraps the
whole tree in `themeFor` (`app/root.go`). The pair screen's DOM was byte for
byte the same in both builds.

## Old build against new

Both builds ran in headless Chrome against one isolated desk.

| Check | Old | New |
|---|---|---|
| Pair screen DOM | baseline | identical |
| Roster, blocked agent, four tabs | baseline | same, apart from the port each was served from |
| Pane opens, desk output arrives, a sent reply runs | yes | yes |
| A subtree emptied by hand, then a push from Go | never comes back | redrawn |
| A panic planted in a goroutine | page looks alive | "The app stopped", with Reload |
| `GrMobWASM.Shutdown()` | no such binding | stops, no banner |

`go test -race ./...`, `go vet ./...`, `go mod tidy -diff`, gofmt and the wasm
build passed. The Go tests do not touch `wasm/`, so the browser run is what
covers this change.

Not done: `PushGuard` was not provoked here. grmob's own tests cover it.

Left alone on purpose: the page defines no `GrMobHost`, so grmob's
`serve -dev` would reload the page rather than hot-swap the module.
`scripts/wasm.sh` serves with Python and does not use it.

## Doing this again

- **Planting a crash without touching the tree:** `go build -overlay` with a
  JSON file mapping a `wasm/crash_planted.go` that does not exist to a file
  elsewhere, whose `init` starts a goroutine that sleeps and panics. Mapping
  `wasm/main.go` to `git show HEAD:wasm/main.go` builds the old host the same
  way.
- **Forcing drift:** `replaceChildren()` on a roster block in the page, then
  `scripts/hook.py idle w1:p1`. Go's next patches resolve to nothing and the
  runtime warns "the page's tree has drifted from Go's" on both builds. Only
  the new one has a `Resync` to ask.
- **The desk:** `../cats/bin/cathost` and `catway -auth none` on loopback, each
  with its own sockets, state dir and `-config`, plus a small reverse proxy per
  build so the page and catway share an origin. Pass `catctl --socket`
  explicitly: a shell inside Cats.app has `CATS_CONTROL_SOCKET` set to the
  real desk.
- `catctl run` takes the pane number (`1`). `scripts/hook.py` takes the handle
  (`w1:p1`).
- Two pages can share the desk, but an agent's state belongs to the desk, so
  move both pages in step around each hook call.

The desk, proxies and Chrome were stopped by pid. Cats.app's own catway and
cathost were left alone. `.dart_tool/`, `packages/` and `pubspec.lock` are
still untracked: leftovers of the retired Dart app, not part of this work.

## Next

Closed: N-036. Declined: None. Raised: None. Deferred: None. Promoted: None.
Moved: None. Updated: None. Full list: `ai_docs/todo/next-list.md`.
