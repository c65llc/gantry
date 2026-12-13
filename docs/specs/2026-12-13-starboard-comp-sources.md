# Offline Starboard comp-source paths

- **Status:** Proposed
- **Date:** 2026-12-13
- **Related:** c65llc/starboard#108

Starboard per-form-factor comp entries may contain provider metadata and a
committed file. Gantry's sibling reader extracts that file alongside existing
string paths. It does not fetch the provider or interpret source/version fields.
The fidelity comparison and evidence model keep their existing path semantics.
Malformed source objects receive the existing sibling-unreadable diagnostic.

A generated fixture PNG must pass through the on-disk fidelity CLI using a Figma
source object; changing the PNG must still produce drift. Neither comparison may
change the authored registry. Add an evidence-guide note explaining that the
committed file is all Gantry needs, then run the full gate and Codex/CI review.
