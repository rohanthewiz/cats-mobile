# Session: N-008 again, a duplicate build discarded, the native routes roadmapped

- **Session ID:** `a95a8dec-5129-4dc5-9b8b-b370a5b91e93`
- **Date:** 2026-12-20, ~17:20 → 18:00
- **Branch:** main
- **Previous session:** `2026-1220-0830-n028-tabletop-pane-split.md`
  (pushed from another checkout; this one started from `bde1979`, three
  sessions behind)

## Requests, in order

> (N-008 pasted from the Next list: background alerts that survive the
> pocket; push from catway or an Android foreground service, "a product call")
> yes, move it to Validate, roadmap the rest, and /sess-wrap

## What happened

This checkout's `main` was at `bde1979`, and the session never fetched. The
remote already had seven newer commits, including N-008 built this morning
(`bd72e9f`, `2026-1220-0816-n008-ntfy-pane-link`). So this session
rediscovered the same thing and built it a second time:

- catway's push bridge (cats `internal/push`) POSTs to an ntfy topic with
  `Click: cats://pane/<handle>`. cats-mobile claimed the scheme but dropped
  the link.
- The local build was an independent take on the remote's `app/panelink.go`.
  It acted on a pane link at once and parked a handle the roster couldn't
  name until a newer agents rollup, with a time cap. It routed notification
  taps the same way and added a README section and tests.

The push was refused as non-fast-forward, which is how the overlap showed.
The two designs match: a lookup, a park keyed by the rollup count, a retry
on each rollup, and a time cap. The remote's is the one to keep. It honours
the stamped URL scheme (`catsclient.IsLinkScheme`, N-032) and refuses a query
or fragment, and two later sessions build on it (N-032, N-028). It also
used IDs N-032 and N-033, which the local list had assigned to other items.

So the local commits were set aside, not merged:

- `backup/n008-duplicate-2026-1220` (local only, not pushed) holds them:
  `3fa8687` (the app change) and `504956e` (its session doc and list edit).
  Nothing in them is needed. Delete the branch when convenient.
- `main` was reset to `origin/main` (`6a75c9e`), and this session's one new
  decision was redone on top.

## The decision

The remote's N-008 already said "decided: ntfy" and sat in Validate. It
called the two native routes "set aside", which reads as declined. The user
deferred them instead:

- **N-034**, an Android foreground service. It keeps the app's own banners
  alive, cancel-on-unblock included, with nothing else to install. Android
  only, it needs grmob shell work, and the socket would need a lighter
  subscription while backgrounded.
- **N-035**, native APNs/FCM from catway. The only native route on iOS.
  Developer accounts, keys at the desk, a token-registration wire message.
  It's contingent on store distribution, or on N-008's iOS check finding
  that ntfy-ios won't open a `cats://` click.

N-008's text now points at both, so "set aside" doesn't read as declined.

## Checks

- Docs only on top of `origin/main`; no code changed in what was pushed.
- The discarded local build had passed `go test -race ./...` and a mutation
  check, and its WASM build was clean. That's recorded here for the record
  only; none of it shipped.

## Left behind

- More → Notifications still says "a blocked agent notifies you while the
  app is in the background" (`app/attention.go`). The app's own banner only
  covers the first seconds. It's user-facing copy, so it was left for the
  user. It could point at catway's push.
- **Lesson:** fetch before starting on a list item. Another checkout had been
  working the same list all morning.

## Next

Closed: None. Declined: None. Raised: N-034, N-035. Deferred: N-034, N-035.
Promoted: None. Moved: None. Updated: N-008.
Full list: `ai_docs/todo/next-list.md`.
