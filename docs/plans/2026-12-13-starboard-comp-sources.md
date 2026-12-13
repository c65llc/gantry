# Starboard comp-source consumer delivery

- **Status:** Active
- **Date:** 2026-12-13
- **Related:** c65llc/starboard#108

1. Write failing sibling-reader and real filesystem fidelity CLI regressions.
2. Normalize source-object file fields at the sibling boundary, retaining legacy
   string paths and existing invalid-source diagnostics.
3. Document offline fidelity behavior, run the full local gate, request Codex
   review and wait for every current CI check before squash merge.
