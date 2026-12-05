# Session: a QR scanner on the pair screen (grmob core.OnBarcode)

- **Session ID:** `df8c5295-198c-42d6-80b2-2d98cd930e85`
- **Date:** 2026-12-05
- **Branch:** main
- **Previous session:** `2026-1203-1859-foldable-layouts-and-type-scale.md`
- **Run from:** the cats checkout. grmob was changed and pushed in the same
  session: grmob `9ade5ad`, with its own session doc
  `2026-1205-1545-onbarcode-host-detectors`. cats itself was not changed.

## Requests, in order

1. "GrMob now has camera support. Can we add a Cats pairing barcode scanner
   directly to the cats-mobile pairing screen?"
2. Two answers to questions. **Scan style:** "Native detection in grmob". The
   other options were a live viewfinder that captures stills for a Go decoder,
   or a one-shot TakePhoto. **grmob pin:** "Pseudo-version pin", not a
   v0.9.0 tag.

## Results

| Piece | Result |
|---|---|
| grmob | New `core.OnBarcode(fn, formats…)` on `CameraView`. The host's own detector reads the preview. See grmob's session doc. Pushed as `9ade5ad`. |
| Pin | `go.mod`: grmob `v0.8.1` → `v0.8.2-0.20261205213208-9ade5adfc979`, with no tag. |
| `scripts/lib.sh` | Extracts the native shell from a pseudo-version's commit (its last 12 hex digits), as well as from a tag. It also stamps a cats camera prompt onto iOS's `NSCameraUsageDescription` (`patch_rev` 4). |
| Pair screen | **Scan QR code** / **Stop scanning** beside **Paste link**. The viewfinder reads QR codes only. A pairing link fills the field and closes the camera. Any other QR shows a note and scanning goes on. A camera error ends the scan with a way forward. A new "Pairs with https://host:port" line under the field names the desk for any parsed link (scanned, pasted or deep-linked). |
| Flaky test | `TestFollowSurvivesASocketDrop` raced: it read the redial's `init` straight after the dial. It failed 3 of 40 runs on the new pin and 0 of 40 on v0.8.1. It now polls, and passed 60 of 60. |

## Design

- **The scan fills the field; it does not pair.** This follows deeplink.go's
  reasoning: a QR code can name a desk the person did not mean. The scan
  stops where a paste stops, with the address spelled out and a Pair tap.
  `pairscan.go`'s header has the diagram and the argument.
- **No new hook.** `Scanning` and `ScanNote` live in `pairForm`, the screen's
  one slot. `CameraView` gets no ref because nothing takes a picture, so it
  claims no slot and can be shown conditionally.
- **ScanNote is separate from Err.** The scanner's verdict and the
  redemption's verdict never overwrite each other.
- **The guide is two rings, dark outside white.** A white ring alone vanished
  over the QR's white quiet zone in the first live screenshot.

## Checks

- `go test ./...`: the new `pairscan_test.go` (scan journey, four camera
  errors, toggle) and the regenerated `testdata/pair.html` golden.
- **Live, headless Chrome on macOS.** The real BarcodeDetector read
  Chrome's fake camera
  (`--use-file-for-fake-video-capture`), playing a Y4M of a version-8
  pairing QR made with a copy of cats' `internal/qr`. The scan took 1.5s
  cold and 0.3s warm. The field held the exact link, the screen read "Pairs
  with https://192.168.2.26:8443", and the camera was gone. A non-pairing QR
  showed the note and kept scanning. Screenshots were checked by eye.
- **APK.** `scripts/build-android.sh --apk` built from the pseudo-version
  shell. It contains `assets/mlkit_barcode_models/*`. Not installed: the Fold
  6 was not on adb.

## Left behind

- The APK at
  `.shell/grmob-v0.8.2-0.20261205213208-9ade5adfc979/android/app/build/outputs/apk/debug/app-debug.apk`,
  ready for `adb install -r`.
- `.shell/grmob-v0.5.0` and `.shell/grmob-v0.8.1` are stale shell copies
  (gitignored, and safe to delete).

## On the Fold 6 (after the first save)

Requests 3–4: "The ZFold 6 is connected, pls update cats on there", then "The
scan worked, check the grant". The APK was installed with `adb install -r`
at 15:48:50, which kept the data, and the phone reconnected on the old grant
`076b6637`. The user then did More → Forget, scanned a `catctl pair device
fold` QR with the new button, and tapped Pair. `catctl device-grants` now
lists only `cd433132` "fold", "cats app on Android", created and used at
15:51. The old grant was revoked by Forget. The phone holds two connections
to `:8443`, and the CAMERA permission is `granted=true, USER_SET`. This is
the Android half of N-001, and grmob N-184's OnBarcode-on-Android line.

## grmob v0.9.0, and the pin moved to it

Request 5: "Let's do a release of GrMob then use the new version tag". grmob
v0.9.0 was cut as an annotated tag on `c81bb65`, a minor release covering 130
commits since v0.8.1. Its notes are in the annotation. The Release workflow
passed its apidiff job (two incompatible changes, both `SetFacing`'s
`string` → `CameraFacing`) and published
https://github.com/rohanthewiz/grmob/releases/tag/v0.9.0. `go.mod` moved
from the pseudo-version to `v0.9.0`. Outside `ai_docs/` the tag is identical
to `9ade5ad`, so the app is unchanged. Tests pass, and `build-android.sh
--apk` extracted `.shell/grmob-v0.9.0` through lib.sh's tag path and built.
The phone still runs the 15:48 install, which has the same app code. lib.sh's
pseudo-version support stays, for the next time grmob work is needed before
a release.

## Next

Closed: None. Declined: None. Raised: None. Deferred: None. Promoted: None.
Moved: N-001 → Validate (built; the Fold 6 and iPhone scans remain).
Updated: N-001 (the Fold 6 scan passed; Android denial and iPhone remain). Full list: `ai_docs/todo/next-list.md`.
