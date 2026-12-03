# Session: status check, cats wire bump, and N-014 (wasm.sh's grmob runtime)

- **Session ID:** `f49bb9c4-52dc-45f4-9b9e-b15d3825afbb`
- **Date:** 2026-12-03
- **Branch:** main
- **Previous session:** `2026-1014-1610-next-list-seed-and-n005-windowless-view.md`
- **Run from:** the cats checkout (`~/projs/go/cats`). Every change is in
  cats-mobile, except one memory note in the cats project's memory.

## Requests, in order

1. "where are we with cats-mobile (../cats-mobile)?"
2. "yes, do step 1". Step 1 of the suggested order was to fix N-014 and bump
   the cats pin.
3. `/sw`.

## Status check (2026-12-03)

- Last touched 2026-10-14. The tree was clean and in sync with origin, and
  the tests passed at the pins.
- **cats** had moved from the v0.4.0 pin to v0.5.0 plus 103 commits, 12 of
  them in `wire/`. All were additions; nothing existing changed.
- **grmob** had moved from the v0.5.0 pin to v0.8.1-126. I didn't try that
  upgrade. It still has no `Camera.kt` or `Camera.swift` (N-001). Its only
  autocapitalization or autocorrect control is still in `CodeEditor` (N-012).
- **The cats Next list** has no open item that waits on mobile.
- The suggested order was:
  1. N-014 plus a pin bump.
  2. Decide N-008. It's a product call, so it's the user's.
  3. One device walk for N-004, N-017, N-018 and N-019.
  4. A grmob v0.5 → v0.8 migration session.

## Wire bump (`7dfee2e`)

`go get github.com/rohanthewiz/cats@e4000fc` gives the pseudo-version
`v0.5.1-0.20261203212214-e4000fc9e702`. I pinned main rather than v0.5.0,
because the tag would still have missed the 12 wire commits after it. What
the bump pulls in: `pane.send_keys`, `tab.pin`, `workspace.settings`,
`pane.prompts`, worktree and new-workspace params, workspace cwd,
`PaneMeta.AgentBlank`, and the sleep countdown. The phone uses none of them
yet.

**`TestEveryDownTypeHasAnArm` caught `ui_prefs`** (cats N-033, `08e882a`).
It carries the desktop page's terminal font px, sidebar width, sidebar and
chat zooms, and `show_untitled_panes`. That last one filters the desktop
sidebar's pane list (`08-panelist.js`). The phone has no such list: its rows
come from the roster and the census. So `ui_prefs` went on `ignoredDownTypes`
with that reason, and `Apply` got no arm for it. The `Apply` switch's
closing comment now names it too.

### Gotcha: a `-modfile` preview gives a false pass

Before the bump, I previewed it with a scratch `go.mod` plus a replace
directive pointing at `../cats`, built and tested with `-modfile`. It said
green, and I reported that to the user. That was wrong. `coverage_test.go`'s
`wireDir` runs plain `go list -f {{.Dir}} …/cats/wire`, which ignores
`-modfile`. So the test parsed v0.4.0's `proto.go` while the code compiled
against the new wire. The real `go get` then failed on `ui_prefs`. I told the
user and recorded it in the cats project's `cats-wire-is-the-shared-contract`
memory: preview a bump with a real `go get`, in the tree or a scratch clone.

## N-014: `scripts/wasm.sh` copies the pinned runtime (`6c2ba5b`)

**The defect.** `wasm.sh` copied `grmob-runtime.js` and `wasm_exec.js` from
whatever `../grmob` had checked out. By now that checkout is v0.8.1-126,
while the pin is v0.5.0. So a web build ran a newer runtime JS against the
older Go engine.

**The item proposed `.shell/`. Not taken.** `.shell/grmob-<tag>` only exists
after a native build has extracted it, and that path needs gomobile
(`lib.sh` exits without it) and a grmob git checkout for `git archive`.
Neither has anything to do with a web build.

**What it does now.** It follows grmob's own `cmd/grmob/templates/build.sh.tmpl`:

```
wasm/dist/main.wasm          ./wasm, compiled by the local Go toolchain
wasm/dist/wasm_exec.js       <- $(go env GOROOT)/lib/wasm   (matches the compiler)
wasm/dist/grmob-runtime.js   <- go list -m -f {{.Dir}} grmob (matches the engine)
```

- `go list -m` returns the pinned release in the module cache. Under a
  replace directive it returns the replacement, so a grmob developer gets
  their checkout's runtime and Go side together.
- `wasm_exec.js` now comes from GOROOT rather than grmob, because it pairs
  with the compiler. At v0.5.0 the two copies were identical anyway (Go
  1.26.1).
- An explicit `GRMOB=` still takes the runtime from that checkout, with a
  drift warning modelled on `lib.sh`'s. It is scoped to the one file copied.
  `wasm_exec.js` always comes from GOROOT.
- `fresh_copy` does a cmp, then rm, cp and `chmod u+w`. Both sources are
  0444, and cp keeps the mode, so a plain cp over the previous build's copy
  fails with "Permission denied".
- The lookup runs after `go build`, which downloads the module if it's
  missing. Until then `.Dir` is empty, and the script stops with a
  `go mod download` hint.
- Only Go 1.24 and later are handled (`lib/wasm`), because `go.mod` says
  `go 1.26.1`.
- The README's Develop section says the build needs no grmob checkout.

**Checks:**

- `sh -n` passes.
- Two `--build-only` runs.
- A read-only stale `dist/grmob-runtime.js` was replaced.
- `dist/` is byte-equal to the v0.5.0 module and to GOROOT, and differs from
  `../grmob`'s tree.
- `GRMOB=../grmob` warns "at 'no tag'". `GRMOB=/nonexistent` exits 1.
- Served on :8597, headless Chrome loaded `grmob-runtime.js`,
  `wasm_exec.js` and `main.wasm`, all 200, and rendered the pair screen.
- `gofmt`, `go vet` and `go test -race ./...` pass. `wasm/dist` was left at
  the pinned build.

## Elsewhere

- **Memory updated:** `cats-wire-is-the-shared-contract` (the `-modfile`
  gotcha).
- **gopls diagnostics** said `PaneGrid` was undefined in `session.go`. That
  is only because cats' `go.work` doesn't include cats-mobile. The real
  build is fine.
- **Untracked `.cats-todo/`, `.dart_tool/`, `packages/` and
  `pubspec.lock`** still predate these sessions and were left alone.

## Next

Closed: N-014. Declined: None. Raised: None. Deferred: None. Promoted: None.
Moved: None. Updated: N-001, N-012 (re-checked at grmob v0.8.1-126: still
blocked). Full list: `ai_docs/todo/next-list.md`.
