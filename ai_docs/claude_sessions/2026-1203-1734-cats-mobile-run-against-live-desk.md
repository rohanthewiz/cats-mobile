# Session: the app against the live Cats.app desk, and the app half of N-026

- **Session ID:** `bad98b6b-1707-4de5-b0ce-44416bd7d257`
- **Date:** 2026-12-03
- **Branch:** main
- **Previous session:** `2026-1203-1630-cats-mobile-device-walk-n004-n017-n018-n019.md`
- **Run from:** the cats-mobile checkout. The cats repo was only read, at
  `e4000fc`.

## Requests, in order

1. "run the mobile app against the current instance of Cats, so I can check
   it out."
2. "Add the Next list item pairing auth" (N-026).
3. "do the app half of N-026".
4. `/sw`.

## Results

| Request | Result |
|---|---|
| Run against the live desk | iOS simulator app built from main, paired with the live Cats.app desk, first through a scratch shim and then directly. |
| N-026 raised | Open, value high. |
| App half of N-026 | Done and tested. The app pairs with an `--auth none` desk over plain HTTP. Seen on the simulator against the live desk. |

## The live desk

The "current instance" is the one Cats.app supervises. It was started at
12:39, and `ps` shows:

- `cathost -persistent -socket $TMPDIR/cats-th-72692.sock`
- `catway --addr 127.0.0.1:8422 --auth none …`

Cats.app's catapp starts its catway this way on every launch
(`cmd/catapp/supervise.go`, `startBackend`). The port is ephemeral, the bind is
loopback only, and there is no auth ("a login prompt would be pure
friction"). The cats skill forbids restarting the live catway, cathost or
Cats.app, and none of them was touched.

The blocker: an `--auth none` catway registers no `/login` route
(`cmd/catway/main.go`: `if guard != nil { … s.Post("/login", …) }`), so
`POST /login` answers 404. The app's pair step always redeems at `/login`,
so pairing failed. `catctl pair` refuses too, so there is no link to mint.

### The shim (scratch, not committed)

A small Go reverse proxy, `deskshim`, was built in the scratchpad. It listened
on 127.0.0.1 and ::1, port 8592, and forwarded to `127.0.0.1:8422`. It
answered `POST /login` itself with
`{"session":"auth-none-placeholder","expires_at":0}` and passed everything
else through `httputil.ReverseProxy`, which carries the WebSocket upgrade.
The placeholder became the app's bearer, and an auth-none catway ignores it.

The app was paired through it with
`simctl openurl 'cats://pair?u=http%3A%2F%2Flocalhost%3A8592&t=auth-none'`.
The user tapped Open and Pair, and it connected. Once the app half below
landed, the shim was stopped.

### Builds and device

- `scripts/build-ios.sh --sim`, then `simctl install` of
  `.shell/grmob-v0.5.0/ios/build/…/GrMobApp.app`.
- iPhone 17 Pro simulator (iOS 26.5), booted fresh. The previous install
  was paired with the device walk's scratch desk on :8590, now gone, so it
  was uninstalled first.

## N-026: the app half

### Design

- `catsclient.Login`: a `404` on a **plain-HTTP** endpoint returns
  `NoAuthSession` (the string `"auth-none"`) with a nil error. Over TLS a 404
  stays a failure. A pinned, certificate-checked endpoint with no login is a
  misconfigured or substituted server, and quietly pairing with it would give
  up what the pin guarantees. Plain HTTP has no such guarantee to lose. The
  cost is that some other plain-HTTP server that 404s `/login` also "pairs".
  It then fails at the WebSocket dial, which is how a mistyped address
  already behaves.
- `NoAuthSession` is a marker, not a credential. The store keeps it as the
  token, so `ReadToken`'s ok still means "paired" (an empty token would read
  as unpaired). `catsclient.BearerFor` maps it back to no bearer, and
  `app/connection.go` dials with `BearerFor(token)`. It is not sent as a
  bearer, because a desk that later turns auth on would log a garbage
  credential instead of seeing none. A desk that turns auth on then answers
  401 to the bearerless dial, which is the existing "session expired, pair
  again" path.
- `ParsePairURI` accepts a plain-HTTP link without `t`, because a desk with
  no auth has no grant to mint, so its link is written by hand:
  `cats://pair?u=http%3A%2F%2Flocalhost%3A8422`. A TLS link without a grant
  is still rejected, since every TLS link comes from `catctl pair`. With an
  empty credential, a desk that does have auth answers 401, and the pair
  screen tells the user to run `catctl pair`.
- WASM: the shared `Login` switch runs before `sessionFromLogin`, so the
  browser build gets the same marker, and `dial_js.go` ignores tokens
  anyway.
- The typed host/port/password form is unchanged. It still forces TLS and
  requires a password, so the link is the only way in to a desk without
  auth.

### Files

| File | Change |
|---|---|
| `internal/catsclient/login.go` | The 404 arm, `NoAuthSession`, `BearerFor`, and a "A desk without auth" doc section |
| `internal/catsclient/endpoint.go` | Grantless plain-HTTP links; `PairGrant.Token` doc |
| `app/connection.go` | Dial with `catsclient.BearerFor(token)` |
| `app/pair.go` | Comment on the stored marker |
| `internal/catsclient/login_test.go` | No `/login` on HTTP pairs; a TLS 404 is refused and reported as the 404 (so the handshake is known to have succeeded); a 500 is still an error; `BearerFor` |
| `internal/catsclient/endpoint_test.go` | Grantless HTTP link parses; grantless `https`/`wss` added to the reject list |
| `app/pair_test.go` (new) | Journey: unpaired app, grantless link typed into the field (found by its placeholder), Pair, a real HTTP round trip to an httptest desk that 404s everything, then a dial with no bearer, a non-TLS active endpoint and the stored marker |
| `scripts/ios-walk.sh` | `LINK=` pairs with a supplied link; catctl and the control socket are needed only when minting |

The journey was checked against the fix: with the 404 arm disabled it fails
with "dial 0 never happened", and with it restored it passes.

`go vet ./...`, `go test -race ./...` (app, catsclient and store all ok), and
`GOOS=js GOARCH=wasm go vet ./internal/catsclient/ ./wasm/` were all clean.

### On the simulator

The framework was rebuilt with `build-ios.sh`, the app uninstalled, and then
`LINK='cats://pair?u=http%3A%2F%2Flocalhost%3A8422' scripts/ios-walk.sh`
was run.

| Run | What happened |
|---|---|
| 1 | iOS showed an "Allow Paste" prompt, and the test's SpringBoard query (for "Allow Paste", "Paste" and "Allow") did not find it. The user tapped Allow Paste and then Pair. The test failed with "no pairing-link field" because the app had already left the pair screen. `lsof` showed GrMobApp connected `127.0.0.1:49946 → 127.0.0.1:8422`, straight to the desk, and the shim saw no traffic after the earlier pairing through it. The live roster rendered: one working agent, two idle, and three plugin panes. |
| 2 (clean install, unattended) | The same prompt went unanswered, the field stayed empty ("Paste did not fill the field within 10s"), and the test tapped Pair on an empty field. The app was left unpaired. |

After run 2 the app was relaunched and handed the direct link with
`simctl openurl`, for the user to tap Open and Pair.

## Other findings

- **The pairing breaks on the next Cats.app launch.** catapp picks an
  ephemeral port, today 8422. This is part of N-026's cats half.
- **N-023 may have a different cause.** The unanswered iOS "Allow Paste"
  prompt explains run 2's empty field. It may also be behind the "reads
  empty" symptom N-023 records, rather than the read itself. Noted on N-023.
- Scratch daemons from older sessions are still running on :8498, :8499,
  :8520 and :8421 (N-025). They were left alone.

## Next

Closed: None. Declined: None. Raised: N-026. Deferred: None.
Promoted: None. Moved: None. Updated: N-026 (its app half is done; the
item stays Open for the cats half), N-023 (the Allow Paste prompt).
Full list: `ai_docs/todo/next-list.md`.
