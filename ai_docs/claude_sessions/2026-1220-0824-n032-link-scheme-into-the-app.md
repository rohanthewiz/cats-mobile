# Session: N-032: the stamped URL scheme reaches the app's link parsers

- **Session ID:** `c652f449-9a25-4128-a9fd-9f317188d137` (the same
  conversation as the previous doc)
- **Date:** 2026-12-20, ~08:17 → 08:24
- **Branch:** main
- **Previous session:** `2026-1220-0816-n008-ntfy-pane-link.md`, which
  raised N-032 while writing the README's "Alerts in a pocket"
- **Started from:** N-032 pasted from the Next list

## The problem

`scripts/lib.sh` stamps `CATS_URL_SCHEME` (default `cats`) onto the Android
manifest's intent filter and the iOS `CFBundleURLSchemes`, and the README
documents it as an override. The Go parsers hard-coded `cats`:
`catsclient.ParsePairURI` and `parsePaneLink` (`app/panelink.go`). A
`CATS_URL_SCHEME=catsdev` build therefore claims `catsdev://` with the OS
and drops every link the OS hands it. Nobody builds that way today. That
made the value low, but the failure would be silent.

## The choice

The item offered two fixes: carry the scheme into the app, or drop the
override. I carried it in:

- The README documents the override as supported. The user's standing rule
  is not to remove code without being sure.
- Both build scripts already pass `LDFLAGS` through to `gomobile bind`, so a
  `-X` is a small addition.

## What changed

| File | What |
|---|---|
| `internal/catsclient/endpoint.go` | `var LinkScheme = "cats"` (exported so app tests can set it; set by the linker), and `IsLinkScheme(s)`: `cats` or `LinkScheme`, case-folded. `ParsePairURI` uses it. |
| `app/panelink.go` | `parsePaneLink` uses `catsclient.IsLinkScheme`. |
| `scripts/lib.sh` | Validates `CATS_URL_SCHEME` against `^[a-z][a-z0-9+.-]*$` up front. `cats_link_scheme` is the stamped scheme, or `grmob` in the explicit-`GRMOB` branch, whose shell is unpatched. `CATS_LINK_LDFLAGS="-X github.com/rohanthewiz/cats-mobile/internal/catsclient.LinkScheme=$cats_link_scheme"`. |
| `scripts/build-android.sh`, `scripts/build-ios.sh` | `LDFLAGS="$CATS_LINK_LDFLAGS${LDFLAGS:+ $LDFLAGS}"`. The caller's flags come second, so they win. |
| `internal/catsclient/linkscheme_test.go` (new) | `ParsePairURI` under `catsdev` (accepts `catsdev` and `cats`, refuses `grmob` and `catsdevx`), the default being `cats` only, and `TestLibShLinksLinkScheme`. |
| `app/panelink_test.go`, `app/deeplink_test.go` | `parsePaneLink` under `catsdev`, and a `catsdev://pair…` OS deep link filling the pair field. |
| `README.md` | A paragraph under the identity table: the scheme reaches Go, `cats://` is still read, `GRMOB` means `grmob://`, and `push.click_url` should match a renamed build. |

### Why `cats` is always accepted

`catctl pair` prints `cats://pair?…`, and catway's documented `click_url` is
`cats://pane/`. Pasted, or scanned with the in-app QR reader, that text
reaches `ParsePairURI` without the OS routing it, so a `catsdev` build must
still read it. On a phone with both builds installed, the OS sends `cats://`
links to the other app, and accepting the name costs nothing.

## Verification

- `go test -race -count=1 ./...` passes all three packages. `go vet ./...`
  and `GOOS=js GOARCH=wasm go build ./wasm/` are clean.
- **The real linker** (wasm builds, then counting the string in the binary):
  - A valid `-X` embeds the value twice: once in the build info's recorded
    `-ldflags`, and once as the variable's data.
  - A `-X` naming a nonexistent variable embeds it once (build info only),
    and the linker raises no error. That silent case is why
    `TestLibShLinksLinkScheme` exists. It reads `lib.sh` and compares the
    `-X` target with `reflect.TypeOf(Endpoint{}).PkgPath() + ".LinkScheme"`.
  - With two `-X` for the same variable, the later one is in the data, which
    confirms "the caller's flags win".
- **`lib.sh`:** `CATS_URL_SCHEME=Cats` exits 1 with the message before
  touching anything. Sourced with defaults, it yields
  `CATS_LINK_LDFLAGS=-X …LinkScheme=cats`. The `GRMOB` branch yields
  `…=grmob`.
- **Not done:** an actual `CATS_URL_SCHEME=catsdev` app build. It would
  re-extract and re-stamp the local `.shell/` copy, and the Go-side path is
  covered above. CI's iOS job runs `build-ios.sh --sim`, so it exercises
  the new `LDFLAGS` line with the default scheme. CI's Android job binds
  directly without `lib.sh`, which gives the default `cats` and matches the
  default stamp.

## Gotchas

- **Sourcing `lib.sh` by hand:** it does `cd "$(dirname "$0")/.."`, so
  `sh -c '. scripts/lib.sh'` resolves the root from `sh` and cds to the
  parent directory. Pass a fake `$0`:
  `sh -c '. scripts/lib.sh; …' scripts/probe`.
- **macOS `grep -c` on a binary file printed nothing.** Use
  `LC_ALL=C grep -a -o <s> file | wc -l`.

## Next

Closed: N-032. Declined: None. Raised: None. Deferred: None. Promoted: None.
Moved: None. Updated: None. Full list: `ai_docs/todo/next-list.md`.
