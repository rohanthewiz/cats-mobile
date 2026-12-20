# Session: a dead socket drops without the close handshake; three stale items closed

- **Session ID:** `e25df86b-d099-4052-a8ab-82ae9e578b45`
- **Date:** 2026-12-19, from ~19:30
- **Branch:** main
- **Previous session:** `2026-1205-1609-cats-mobile.md`
- **Run:** `/work-next-list`, unattended. This doc is the first of the run's
  wraps. It covers N-020, N-025, N-026 and N-030 (closed) and N-022 (moved
  to Validate). Later wraps in the same run will cover the rest.

## Requests, in order

1. `/work-next-list`: work every Open and Validate item on
   `ai_docs/todo/next-list.md` that doesn't need the user, commit and push
   each one, and wrap every 2–3 items.

## What this machine can and can't check

- **Can:** Go 1.26.11, the module cache (grmob v0.9.0, cats `b97a40f`),
  `go test -race`, `go vet`, the js/wasm build, `gh` (CI runs on GitHub).
- **Can't:** no Android SDK (`adb` isn't on PATH, and there's no
  `~/Library/Android/sdk`). No Chrome or Chromium for a headless render.
  `xcode-select` points at the Command Line Tools, and the Xcode license
  hasn't been accepted, so `simctl` and XCUITest don't run. That rules out
  every iOS-simulator check this session (N-011, N-015, N-016, N-021,
  N-022's re-run, N-023, N-031's iPad half). To open them up:
  `sudo xcode-select -s /Applications/Xcode.app` and
  `sudo xcodebuild -license accept`.
- No grmob checkout at `~/projs/go/grmob`, so `scripts/lib.sh` can't
  extract a shell here.

## Triage (printed at the start of the run)

Doable: N-026, N-025, N-030 (closures to check), N-020, N-022 (to
Validate), N-012 (partial), N-024, N-010, N-006, N-028. Skipped as the
user's: N-008 (product call: push or a foreground service), N-009
(contingent), N-029 (product call: overlay instead of or beside the
docked toggle), N-001 and N-027 (real hardware), and the iOS-simulator
Validate items above.

## What changed

| Commit | Item | What |
|---|---|---|
| `3d18a80` | N-026 | Closed. The app half was `1c8912d`. The desk half was done in cats as N-081: catway's LAN listener (cats `c3a6047`, `--lan-addr`, TLS, `catctl pair` codes), closed in cats on 2026-12-04. The Fold 6 has paired over Wi-Fi since then. |
| `fe66827` | N-025 | Closed. Neither pid 47364 nor pid 43451 runs any more, and nothing runs from a scratchpad `catsbin/`. The only catway and cathost are Cats.app's own (pids 16016 and 16017, started 2026-12-11). |
| `b2186c9` | N-020 | **The dead-socket paths skip the close handshake.** `WSSocket.CloseNow` (the library's `CloseNow`, sharing `Close`'s once) is called by the keep-alive's failed ping. `Conn` gains an optional `Abandoner` interface and a private `abandon`, which a failed `Probe` uses, falling back to `Close`. A deliberate `Conn.Close` still sends a normal closure. A failed probe's `Err` is now the `<probe>` DisconnectedError with its cause, where it used to be `<close>`, so the More screen names the probe while the app reconnects. |
| `819b6c4` | N-022 | To Validate. grmob `21d203b` (grmob N-129, the `move-children` patch) is in v0.9.0, the pin. Only the iOS walk re-run remains. Also wrote this doc's stem into the closures already made. |
| `36b4d67` | N-030 | Closed. `c7d161d` had already made `TestFollowSurvivesASocketDrop` poll for the redial's `init`. The race was in the test reading too early, not in the reconnect path. |

### N-020 in detail

coder/websocket v1.8.14's `Close` writes a close frame (5s write timeout)
and then waits up to 5s for the peer's reply (`waitCloseHandshake`). A
peer that missed a ping misses that too, so `Done` fired 5s late:

```
probe ping ──5 s, no pong──▶ Close: close frame ──5 s, no reply──▶ Done   (before)
probe ping ──5 s, no pong──▶ CloseNow ─────────────────────────────▶ Done   (after)
```

`internal/catsclient/ws_test.go` (`//go:build !js`) runs the real
`WSSocket` against an `httptest` server that does `websocket.Accept` and
then never reads, so it answers neither pings nor close frames:

| Test | Before (old code, stash) | After |
|---|---|---|
| `TestAFailedProbeDropsTheSocketWithoutTheCloseHandshake` (200ms probe → Done) | 5.20s, FAIL | 0.20s |
| `TestAFailedKeepAlivePingDropsTheSocketWithoutTheCloseHandshake` (150ms interval, dial → Done) | 5.30s, FAIL | 0.30s |
| `TestCloseStillSendsANormalClosureToALiveDesk` | — | the desk reads `StatusNormalClosure` |
| `TestConnAbandonsADeadSocketAndClosesALiveOne` (fake socket) | `[Close]`, FAIL | `[CloseNow]` / `[Close]` |

They passed 30 of 30 runs under `-race`. On WASM, coder/websocket's
`Ping` is a no-op returning nil and its `CloseNow` is
`Close(StatusGoingAway)`, so the browser build behaves as it did, and it
compiles.

## Checks

- `go build ./...`, `go vet ./...`, `gofmt -l .` (clean),
  `go test -race ./...` and `GOOS=js GOARCH=wasm go build ./wasm` all pass
  at `b2186c9`.
- N-030: `go test -race -run TestFollowSurvivesASocketDrop -count=100`
  passed 100 of 100. `-count=200 -cpu=1,4` without race passed 400 of 400
  (240s).
- The iOS resume walk (`CatsResumeUITests/testResumeProbeFindsASilentSocket`)
  wasn't re-run, since there's no simulator here. It should read about 5.5s
  from foregrounding to the redial, down from 10.9s. That's noted in N-020's
  closure.

## Left behind

- The N-024 change (one-line, ellipsized header titles) is stashed as
  `n024-wip` so this wrap doesn't commit it half-done. The next batch picks
  it up.
- `.shell/` and `.cats-todo/` are as the last session left them (both
  ignored).

## Next

Closed: N-020, N-025, N-026, N-030. Declined: None. Raised: None.
Deferred: None. Promoted: None. Moved: N-022 → Validate. Updated: None.
Full list: `ai_docs/todo/next-list.md`.
