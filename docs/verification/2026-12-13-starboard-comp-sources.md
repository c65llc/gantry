# Starboard comp-source fidelity verification

- **Status:** In progress
- **Date:** 2026-12-13
- **Related:** c65llc/starboard#108

The sibling-reader regression first failed with cannot unmarshal mapping into
string, and the on-disk fidelity CLI reported findings instead of comparing the
Figma-backed comp. After normalizing the committed file at the sibling boundary,
both pass. The CLI test uses real PNG bytes, real project files, actual argument
parsing, image decoding and fidelity comparison. Matched PNGs pass; changing the
comp produces a drift finding. The source registry remains byte-identical.

The complete affected project and CLI suites pass under the race detector at
98.2% and 95.1% statement coverage. Malformed/missing/numeric/duplicate file
fields retain sibling-unreadable diagnostics. Mixed string/source mappings work.
No provider request, credential, dependency, lockfile or fidelity-algorithm change
is introduced. Complete lint passes. Its initial G304 finding was resolved by a
confined directory filesystem read in the test, preserving all assertions.

Not verified here: Starboard pulling from Figma, image batching/scaling, caches,
remote version checks or authenticated workflows. This proves offline Gantry
compatibility only. Full local gate, current-head Codex review and every CI check
remain required before this companion change merges.

The first full run passed Go and 207 browser cases (12 existing capability
skips), then VS Code failed to start the refs suite with ENOTSOCK. The harness
reported an IPC socket path longer than macOS's 103-byte limit under this task's
long checkout name. The clean worktree was moved to g108/gantry; the longest
suite socket is now 102 bytes. Failed profiles are archived at
/private/tmp/starboard-108-gantry-native-long-path-a127bcc.tar.gz. This is an
environment-path correction; no test, assertion, deadline or guard changed.
The failed full run is not counted as a pass; all phases are being revalidated.
