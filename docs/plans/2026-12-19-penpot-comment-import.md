# Penpot comment import plan

- **Related:** #108
- **Spec:** [Penpot comments as Gantry defects](../specs/2026-12-19-penpot-comment-import.md)

1. Share provider-neutral author redaction and comment data, preserving the existing Figma selection tests. Decode recorded thread summaries and replies, refuse malformed or changed selections, and retain stable canonical source and frame references.
2. Reuse the Figma defect writer and the Penpot provider's bounded authenticated RPC transport. Wire selection, preview and optional reply through the CLI and MCP.
3. Add previewed resolution synchronization for closed or wontfix defects. Verify the fake server selection, reply, resolution and failure handling, idempotent replay, strict project lint and redacted authors.
