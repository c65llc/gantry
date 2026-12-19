# Imported Figma comment source verification

- **Related:** #105
- **Status:** Defect source model

The failing-first tests found that the optional source marker was rejected by
record loading and absent from the core report. The format regression also
initially sorted the marker after the existing issue field. The marker now
round-trips through canonical defect formatting, schema loading and the shared
Go model. Old records omit it and retain their existing formatting and reports.
Invalid prefixes, empty or oversized identities, traversal-shaped IDs and
email-like values are refused by the schema. A worker regression exercises the
same report through the real WASM bridge.

Focused record, format and core tests pass; Go vet and configured lint pass with
zero issues. This layer adds no network client, stores no author information and
writes no Figma data. Duplicate-source selection, ruling matching, offline plan,
native transport, reply, pinned frames and MCP remain subsequent layers.
