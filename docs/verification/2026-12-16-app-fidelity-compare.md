# App fidelity scoring in Compare verification

Part of #128 (`fidelity` scoring in Compare). Adds `core.Fidelity` and the bridge's
`fidelity`, and a line under each capture in Compare with its drift from its Starboard comp.

## Verified

- `core.Fidelity` returns the same gate report as `gantry fidelity --pass 037` on a
  project with a matching capture, a drifted capture of an HTML board with a rendered
  PNG, a screen whose comp is missing and a screen with a tablet comp only
  (`core/fidelity_test.go`; the file system's own wording after "cannot be read:" is
  cut, since disk and memory word it differently). Blob heads the host holds are not
  scored: a needed file left out of `images` is absent. Options and every refusal are
  covered; `core` coverage 99.0%.
- The bridge's `fidelity` equals `core.Fidelity` for both calls
  (`internal/wasmbridge`), and the real wasm worker runs it (`web/core/test/core.test.ts`).
- `internal/gate` no longer imports `internal/hostexec` (which does not build for
  `js/wasm`): `ErrTimeout` moved to `gate`, and `hostexec.ErrTimeout` is the same value.
- App unit tests (`test/unit/fidelity.test.ts`): the two-step read, a failed read,
  one run per files and pass, the words shown, and a real-core run on blobs the app
  holds only the heads of. All 620 app unit tests pass; `pnpm lint` clean.
- Chromium e2e (`e2e/compare.spec.ts`, 13 passed): a capture matching its comp shows
  "Comp drift 0.000, within the threshold 0.15" with the two scores in its title, a
  capture whose comp is missing says why, a frame of no comp shows nothing, axe clean.
- `golangci-lint run ./...` 0 issues; `go test ./...` passes.

## Not verified

- WebKit and Firefox e2e were not run locally; CI runs them.
- The desktop app was not run by hand. It reads comps and blobs through the same
  `read_blob` command the evidence strip uses, which the Tauri host tests cover.
- Large comps (full-resolution screenshots) were not timed in the browser; the
  score runs in the core's worker, off the main thread.
- `gantry.wasm` grows about 106 KB raw and 20 KB with brotli (the image decoders);
  the raw size budget in `web/core/test/core.test.ts` moved from 10.5 MB to 10.7 MB,
  the brotli budget (2.1 MB) is unchanged.
