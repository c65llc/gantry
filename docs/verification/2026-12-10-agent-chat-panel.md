# Verification: agent chat panel (web and desktop)

- **Date:** 2026-12-10
- **Change:** the Agent panel in the web and desktop apps, ported from Starboard's (`c65llc/starboard`, `docs/specs/2026-12-10-agent-chat-panel-design.md`)
- **Code:** `internal/mcp/agent.go`, `internal/wasmbridge/bridge.go`, `web/core/src/client.ts`, `web/app/src/agent/`, `web/app/src/components/AgentPanel.tsx`, `web/desktop/src-tauri/src/agent.rs`, `web/desktop/src-tauri/src/acp.rs`

## Verified

| Check | How | Result |
|-------|-----|--------|
| The panel's tools are the MCP server's, less gantry_evidence_add (no blobs or git in the page); a write returns its changes and the edit it made (ops) and leaves the caller's files alone; preview writes and records nothing; tool errors are results; unknown tools refused | `internal/mcp/agent_test.go`, `internal/wasmbridge` tests, `web/core/test/core.test.ts` on the real wasm | pass |
| New MCP tool gantry_ruling_new (as gantry new ruling), in the reference and skills; the MCP package no longer links hostexec, so the wasm core may import it | `internal/mcp` write tests, `skills` tests, `internal/archtest` | pass |
| Providers, keys, settings, diff, session (proposals, apply by replaying the edits through the app's own edit, discard, stop, step cap; no undo, since the desktop app writes only what its edit makes) | `web/app/test/unit/agent.test.ts` | pass |
| Local agents, page side | `web/app/test/unit/agent-local.test.ts` | pass |
| End to end in Chromium against a stand-in API: settings, chat, diff, apply; axe 0 and CSP 0 | `web/app/e2e/agent.spec.ts` | pass |
| Desktop: keychain keys by origin, request plan and refusals; ACP client against a shell-script agent; clippy with warnings as errors; new crates the same vetted versions as Starboard's lock | `cargo test agent`, `cargo test acp`, `cargo clippy --all-targets -- -D warnings` | pass |
| Deployed site: /app/* detaches the site CSP and allows only the providers in connect-src | `website/scripts/site-check.mjs` (CI site job) | CI |

## Not verified

- A real provider, a real keychain, or a real local agent (Claude Code, Codex, Gemini CLI): they need the user's keys and sign-ins. The container has no keychain or display.
- WebKit and Firefox locally (CI runs them).
- The VS Code panel, which does not offer the panel yet.
- gantry.wasm grows by about 350 kB raw and 65 kB with brotli (the MCP tools), to about 10.2 MB and 2.01 MB, so the size budget in `web/core/test/core.test.ts` and `docs/reference/core.md` rises to 10.5 MB raw and 2.1 MB brotli.
