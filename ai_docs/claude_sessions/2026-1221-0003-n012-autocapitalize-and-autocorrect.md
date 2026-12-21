# Session: N-012, autocapitalize and autocorrect on the pairing fields

- **Session ID:** `4c4b5110-f92a-4ad4-96b4-ed76714167d4`
- **Date:** 2026-12-20 late evening into 2026-12-21. The stem's 00:03 is
  when the grmob side was committed. grmob N-188 and N-012's note name the
  stem, so the doc keeps it, as N-033's did.
- **Branch:** `main` in cats-mobile, `master` in grmob
- **Previous session:** `2026-1220-2335-n033-keyboard-up-on-the-window-record.md`
- **Requests, in order:**
  1. The Next list item N-012, as written. It ended "*What is left: raise an
     autocapitalize/autocorrect prop in grmob's list … then use it on these
     two fields once a grmob release carries it.*"
  2. Asked how far to take it, the user picked "Build it, push grmob" (the
     recommended option): the prop in grmob on every host with tests and
     docs, grmob committed and pushed, cats' pin moved, the prop set on the
     link and Host fields.
  3. `/sw`: save the session doc, commit all, push.

## What changed

| Repo | Commit | What |
|---|---|---|
| grmob | `1a671ad` | `core.Autocapitalize` and `core.Autocorrect` on Android, iOS, the web runtime and htmlout; tests, API docs, grmob N-188 (Validate). Pushed. |
| cats-mobile | `909feee` | The link and Host fields ask for no shift and no autocorrect (`app/pair.go`), `TestPairingFieldsAreTypedLiterally`, the pair golden, the pin bump |
| cats-mobile | this doc's commit | This doc and `next-list.md` (N-012 → Validate) |

## Results

| Item | Result |
|---|---|
| N-012 | Built and tested in Go. Nothing seen on iOS yet. Moved to Validate with the simulator check spelled out. |
| grmob N-188 | Raised in grmob's Validate: no host has been seen on a screen. |

## grmob: `core.Autocapitalize` and `core.Autocorrect`

`core/text_traits.go`, in the API docs' Controls topic beside
`keyboard_kind.go`. It is modeled on `core.Keyboard`: a behavior prop that
writes one string prop, and nothing when it asks for the default.

- **Two props, not one "literal" switch.** Capitalization has four useful
  values on every platform (none, sentences, words, characters), and names
  or a licence plate want the other three. Autocorrect is on or off.
  A URL field takes both:
  `core.Autocapitalize(core.CapitalizeNone), core.Autocorrect(false)`.
- **An absent prop is the platform's default.** The platforms disagree:
  iOS and a mobile browser capitalize sentences, Compose capitalizes
  nothing. The prop doesn't paper over that. A field that never asks
  renders exactly as before.
- **Wire spellings are HTML's.** `"autocapitalize"` is `none`,
  `sentences`, `words` or `characters`. `Autocorrect(false)` is
  `"autocorrect": "off"`, and `Autocorrect(true)` writes nothing. It is a
  string, not a bool, so a missing prop can never read as false on a host
  that uses a `boolProp`-style default.
- **`Autocorrect(false)` is four iOS settings.** Autocorrect, spell
  check, smart quotes and smart dashes are separate on iOS. Each one
  rewrites or flags a literal string, and `CodeEditor` already turns off
  the same set. On the web it is `autocorrect="off"` plus
  `spellcheck="false"`. Compose has only `autoCorrectEnabled`.
- **Every host assigns on every pass.** An update carries the whole props
  map, so a dropped prop must restore the default:
  - Android: `KeyboardOptions.capitalization` (`Unspecified` when absent)
    and `autoCorrectEnabled` (`null` when absent), in `Renderer.kt`.
  - iOS: one `applyGrMobTextTraits` for both the `UITextField` and the
    `UITextView`, through a small `GrMobTextTraitsTarget` protocol both
    already satisfy (`GrMobTextInput.swift`). Absent means `.sentences`
    and `.default`, UIKit's own values.
  - Web: `applyTextTraits` runs on both the create and the patch path,
    like `applyInputMode`, on `<input>` and `<textarea>` only, so the rich
    text editor's div keeps its own traits.
  - htmlout writes the same attributes.
- **NumericInput ignores both on the natives**, as it ignores
  `core.Keyboard`.

Tests:
- `core/text_traits_test.go`: the props are written only when asked, and
  they sit beside `Keyboard` on one field.
- `mobile/verify/text_traits_test.go`: both natives' mappings, read out of
  the source, against core's exported constants, and the call on both
  UIKit controls.
- Two runtime tests in `wasm/verify/runtime_test.mjs`. The drop test was
  checked to fail with the patch-path call removed.
- `TestTextTraitsExportAsAttributes` in htmlout.

One unrelated-looking edit: `wasm/verify`'s shared-parse test pins the
tracked Go file count in five sentences of prose. Three new files moved it
from 811 to 814, and the test names the lines to change.

## cats-mobile: the two fields

`app/pair.go`: the link and Host fields add
`core.Autocapitalize(core.CapitalizeNone)` and `core.Autocorrect(false)`
to the `KeyboardURL` they had. Port (digits) and Password (a secure field,
which no platform corrects) are left alone.

**A premise corrected.** N-012 said a capitalized first letter broke the
link. It doesn't any more: `ParsePairURI` compares the scheme and host
case-insensitively (`internal/catsclient/endpoint.go`), so
"Cats://pair…" parses. What autocorrect can damage is the token and the
fingerprint, which are exact, and a host name like "tailnet". The field
comments say so. A first draft of the comment repeated the old premise and
was rewritten before the commit.

`TestPairingFieldsAreTypedLiterally` finds both fields by placeholder and
checks `keyboard`, `autocapitalize` and `autocorrect`. `TestSnapshotPair`
failed as expected and was re-recorded: the only change is the three
attributes on the two inputs.

## A wrong claim, corrected

The scope question said iOS "can only be type-checked here, not run". That
was wrong. This Mac has the iOS 26.5 simulator runtime, and
`scripts/ios-walk.sh` drives XCUITests against it (used for the 2026-12-03
walks). It wasn't run this session:
- It needs an unpaired app on the simulator, which `CatsPairUITests`
  can't undo yet (N-016).
- It needs a new XCUITest that types into the link field.
- `typeText` may drive the shift key itself, which would hide the
  difference, so that is the first thing such a test has to establish.

N-012's Validate text lists these.

## Checks

- grmob: `go test ./...` passes, after the 811 → 814 prose edit.
  `wasm/verify/run.sh` passes, including the headless Chrome pass.
  `android/verify/sources.sh` compiles the Kotlin. `ios/verify/run.sh`
  reports "app layer type-checks", with 18 warnings before and after and
  none in `GrMobTextInput.swift`. The API docs were regenerated with
  `go run ./internal/apidoc/gen`.
- cats-mobile: first against a temporary `replace ../grmob`, then against
  the pushed pin `v0.9.1-0.20261221060340-1a671adf4625`. `gofmt` and
  `go vet ./...` are clean, `go test -race ./...` passes, and the WASM
  build (`./wasm`) is clean. `go mod tidy` swapped the two go.sum lines
  and changed nothing else.

## Files

- grmob: `core/text_traits.go`, `core/text_traits_test.go`,
  `mobile/verify/text_traits_test.go`,
  `android/app/src/main/java/com/grmob/runtime/Renderer.kt`,
  `ios/GrMob/Runtime/GrMobTextInput.swift`, `wasm/grmob-runtime.js`,
  `wasm/verify/runtime_test.mjs`, `wasm/verify/repowalks_test.go`,
  `wasm/verify/timings_test.go`, `htmlout/export.go`,
  `htmlout/export_test.go`, `internal/apidoc/packages.go`,
  `docs/api/{core-controls,core,htmlout,index}.md` (generated),
  `ai_docs/todo/next-list.md`.
- cats-mobile: `app/pair.go`, `app/pair_test.go`,
  `app/testdata/pair.html`, `go.mod`, `go.sum`,
  `ai_docs/todo/next-list.md`.

## The wrap

- **Nothing moved underneath.** At wrap time `origin/main` was still
  `a4a8dc2`, where this session started, so `main` was ahead with nothing
  to merge. grmob's `master` already matched `origin/master` at
  `1a671ad`. It was pushed before the pin bump, because the
  pseudo-version has to be fetchable.
- **Memory.** A feedback memory records that a cats item blocked on grmob
  has twice been built upstream and pushed after asking (N-033, N-012).

## Left behind

- Scratchpad only: the Compose `KeyboardOptions` class dump used to check
  `autoCorrectEnabled`, the verify logs, and a runtime backup from the
  mutation check. Nothing else uses them.
- `.shell/` still holds older grmob shells; it is disposable and
  git-ignored.

## Next

Closed: None. Declined: None. Raised: None (in grmob: N-188, the text
traits on every host's screen, in its Validate). Deferred: None.
Promoted: None. Moved: N-012 → Validate. Updated: None. Full list:
`ai_docs/todo/next-list.md`.
