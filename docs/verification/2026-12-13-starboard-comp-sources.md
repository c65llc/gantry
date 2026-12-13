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
