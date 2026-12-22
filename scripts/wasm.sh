#!/bin/sh
# Build the cats app for the browser and serve it.
#
#   scripts/wasm.sh                 # build + serve on :8080
#   scripts/wasm.sh --build-only    # just build
#   PORT=9000 scripts/wasm.sh       # serve elsewhere
#
# main.wasm needs three JS files beside it, and each has to match something
# exactly. So they are COPIED on every build from the thing they must match,
# never vendored by hand, because a stale copy fails in ways that look like
# app bugs (styles dropped, events ignored):
#
#   wasm/dist/main.wasm          ./wasm, compiled by the local Go toolchain
#   wasm/dist/wasm_exec.js       <- GOROOT of that same toolchain
#                                   (Go's JS shim; it matches the compiler)
#   wasm/dist/grmob-runtime.js   <- the grmob module that go.mod resolves
#                                   (the DOM renderer; it matches the patch
#                                   format of the grmob engine linked in)
#   wasm/dist/grmob-sw.js        <- the same grmob: the service worker the
#                                   runtime posts notifications through on
#                                   Chrome for Android, which refuses a page's
#                                   own (N-009). Only that browser fetches it
#
# These are the sources `grmob new`'s generated build.sh uses. The runtime
# used to come from ../grmob's working tree, which drifts from the go.mod pin
# whenever grmob moves on (N-014: a v0.6 runtime driving the v0.5.0 engine).
# `go list -m` points at the pinned release in the module cache instead, which
# needs no grmob checkout at all. It also follows a replace directive, so a
# grmob developer who points go.mod at a checkout gets that checkout's runtime
# with no extra step, and the Go side moves with it.
#
# An explicit GRMOB= still wins, as it does in scripts/lib.sh: the runtime and
# its worker are copied from that checkout as-is, with a warning when it is not
# at the pin. Only those two follow GRMOB; wasm_exec.js always comes from
# GOROOT, because it pairs with the compiler, not with grmob.
#
# Nothing under wasm/dist is edited by hand; see .gitignore.
#
# Pairing from the preview: the socket rides a cookie that POST /login sets,
# and that cookie is same-site strict. Serve this page and run catway on the
# same host (localhost), and trust catway's self-signed certificate in the
# browser first, or the pair step fails at the browser rather than the app.
#
# On an Android phone, localhost is also what makes notifications possible:
# they need a secure origin, and this machine's LAN address over plain http is
# not one. Forward both ports and open the page on the phone as localhost:
#
#   adb reverse tcp:8080 tcp:8080      # this page
#   adb reverse tcp:<port> tcp:<port>  # catway
set -e

cd "$(dirname "$0")/.."

# fresh_copy copies a file only when its content differs. It removes the old
# copy first because both sources are read-only: the module cache and a
# downloaded toolchain's GOROOT are 0444, cp keeps that mode, and a plain cp
# over the previous build's read-only copy fails with "Permission denied".
fresh_copy() {
  if ! cmp -s "$1" "$2"; then
    rm -f "$2"
    cp "$1" "$2"
    chmod u+w "$2"
  fi
}

mkdir -p wasm/dist

# Build first: it downloads the pinned grmob into the module cache if it is
# not there yet. Until then `go list -m -f {{.Dir}}` below prints nothing.
echo "==> building main.wasm"
GOOS=js GOARCH=wasm go build -o wasm/dist/main.wasm ./wasm

# What go.mod resolves grmob to: a tag such as v0.5.0, or a directory when a
# replace directive is in force. Used for the messages and the GRMOB check.
want="$(go list -m -f '{{if .Replace}}{{.Replace.Path}}{{else}}{{.Version}}{{end}}' github.com/rohanthewiz/grmob)"

if [ -n "$GRMOB" ]; then
  if [ ! -f "$GRMOB/wasm/grmob-runtime.js" ]; then
    echo "no grmob runtime at $GRMOB/wasm — set GRMOB to a grmob checkout, or unset it to use the pinned $want" >&2
    exit 1
  fi
  # The drift check runs only against a tag pin. Under a replace directive,
  # GRMOB and the replacement could be the same directory or different ones,
  # and either may be deliberate, so there is nothing to compare against.
  # The dirty check looks only at the two files copied.
  case "$want" in
    v*)
      have="$(git -C "$GRMOB" describe --tags --exact-match 2>/dev/null || true)"
      dirty="$(git -C "$GRMOB" status --porcelain -- wasm/grmob-runtime.js wasm/grmob-sw.js 2>/dev/null | head -1)"
      if [ "$have" != "$want" ] || [ -n "$dirty" ]; then
        echo "warning: go.mod builds against grmob $want but $GRMOB is at '${have:-no tag}'${dirty:+ (runtime edited)}." >&2
        echo "         Its runtime may not match the engine linked into main.wasm." >&2
        echo "         Unset GRMOB to copy the pinned $want runtime instead." >&2
      fi
      ;;
  esac
  runtime_dir="$GRMOB/wasm"
  echo "==> grmob runtime: $runtime_dir (explicit GRMOB)"
else
  runtime_dir="$(go list -m -f '{{.Dir}}' github.com/rohanthewiz/grmob)/wasm"
  if [ ! -f "$runtime_dir/grmob-runtime.js" ]; then
    echo "no grmob runtime at $runtime_dir — try: go mod download github.com/rohanthewiz/grmob" >&2
    exit 1
  fi
  echo "==> grmob runtime: $want ($runtime_dir)"
fi
fresh_copy "$runtime_dir/grmob-runtime.js" wasm/dist/grmob-runtime.js
fresh_copy "$runtime_dir/grmob-sw.js" wasm/dist/grmob-sw.js

# go.mod's `go 1.26.1` line means the toolchain is always >= 1.24, where the
# shim moved from misc/wasm to lib/wasm, so the old location is not tried.
goroot="$(go env GOROOT)"
if [ ! -f "$goroot/lib/wasm/wasm_exec.js" ]; then
  echo "no wasm_exec.js under $goroot/lib/wasm — this Go toolchain ships without its js/wasm support files" >&2
  exit 1
fi
fresh_copy "$goroot/lib/wasm/wasm_exec.js" wasm/dist/wasm_exec.js

cp wasm/index.html wasm/dist/

if [ "$1" = "--build-only" ]; then
  echo "==> built wasm/dist"
  exit 0
fi

PORT="${PORT:-8080}"
echo "==> serving http://localhost:$PORT"
cd wasm/dist && python3 -m http.server "$PORT"
