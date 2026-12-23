# Sketch citations implementation plan

- **Related:** #118
- **Spec:** [Sketch frame citations and render receipts](../specs/2026-12-19-sketch-citations.md)

1. Decode bounded portable and native CLI-migrated archive fixtures and resolve
   exact frame names or IDs with archive provenance.
2. Add a Sketch provider to the shared design citation model, offline lint,
   formatter and generated locations. Retain explicit unavailable notices for
   text-only hosts.
3. Add a bounded native Sketch renderer to evidence preparation and receipt
   persistence. Exercise fake-tool errors and actual free CLI smoke.
