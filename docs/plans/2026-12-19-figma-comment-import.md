# Figma comments implementation plan

- **Related:** #105
- **Spec:** [Figma tagged comment import](../specs/2026-12-19-figma-comment-import.md)

1. Introduce the optional defect source identity with schema, canonical format
   and shared report regressions, preserving older records.
2. Plan tagged root and reply selection from redacted provider records, resolve
   design citations or proposed ruling stubs, and check the existing source
   index before allocation. Test idempotence and error/partial-input behavior.
3. Reuse the native Figma provider transport and capture writer; add CLI flags,
   dry-run, optional replies and revision-checked MCP integration. Verify with a
   recorded fake server, strict lint and no author-email persistence.
