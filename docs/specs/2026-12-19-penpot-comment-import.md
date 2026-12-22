# Penpot comments as Gantry defects

- **Related:** #108, #105, #107, c65llc/starboard#112

Use the recorded [Penpot 2.20.0 RPC contract](https://github.com/c65llc/starboard/blob/main/docs/specs/2026-12-12-penpot.md#rpc-contract). `get-comment-threads` returns the thread summary, including its file, page and frame UUIDs and `isResolved` status. Select unresolved tagged root messages; fetch selected replies with `get-comments`. The decoder requires consistent thread, file, count and initial message identity before returning a chronological thread. An incomplete or changed snapshot is refused for a fresh read. Source identity is `penpot-comment:<thread UUID>`, and a frame citation is `@penpot:<file>/<frame>#<page>`. Root-only comments carry an explicit missing-pin reason.

Share the existing provider author-redaction rules and comment record representation with Figma. The transport may inspect author emails to remove known occurrences from messages, but passes only display names and redacted text to record preparation. Other profile fields and credentials never enter the result. Limit response bytes, thread and reply counts and message sizes before decoding large inventories.

A later writer layer reuses Figma's canonical defect and stub preparation, source identity deduplication and no-clobber persistence. Optional replies and resolution are explicit, previewed operations. Resolution uses the verified `update-comment-thread` command with `is-resolved`, and only after the corresponding committed Gantry defect is closed or wontfix. No cookie or access token is included in records, results, or logs. Fake server tests and local permission evidence establish the accepted local behavior before any hosted support is claimed.
