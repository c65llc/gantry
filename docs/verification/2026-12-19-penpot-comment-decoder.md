# Penpot comment decoder verification

- **Related:** #108
- **Status:** Selection and shared redaction layer

Synthetic Penpot 2.20.0 RPC recordings exercise unresolved tagged roots, exact
source and frame identities, chronological replies, resolved and untagged
exclusions, redaction of known author emails, and changed-thread rejection.
The failing-first tests also cover malformed, oversized, duplicate and foreign
records and a missing board pin. The existing Figma comment tests remain green.

Focused race coverage is 100% for `internal/reviewcomments` and
`internal/figmacomments`, and 98.9% for `internal/penpotcomments`.
Go vet and lint passed for all three packages. The full local gate is recorded
against the submitted commit in the PR.

Authenticated transport, durable defect writes, CLI/MCP previews, remote
resolution and live end-to-end verification remain subsequent work for #108.
