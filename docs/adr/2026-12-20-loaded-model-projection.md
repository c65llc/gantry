# Project the model from the loaded value

- **Status:** Accepted for implementation
- **Date:** 2026-12-20
- **Related:** #207; ../specs/2026-12-20-read-inputs.md
- **Extends:** 2026-12-20-read-only-base-contract.md

## Context

The compiled read-only MCP base-only fixture exposed lost inherited rulings.
The native loader correctly loads its empty own directories and its base, but
MCP then reconstructs `core.Files` from record bytes and reloads the project.
That map omits the empty own content directory. The second loader reports it
missing and stops before loading the inherited records. A synthetic marker file
would hide the mismatch and introduce an input the original read never consumed.

## Decision

Share the existing core model projection through `core.ModelLoaded`, a Go-only
entry point for in-module adapters. It takes the already loaded project and
original load findings, plus captured evidence-head bytes. It reads no project
filesystem or provider and returns the same serializable copied model values.
The existing public `Model(Files)` facade keeps its signature and delegates to
that same projector. MCP uses the original loaded project in both legacy and
provenance paths, then revalidates the observed inputs as before.

## Consequences

This gives up a wholly files-only Go helper surface: the adapter entry point
names the module's internal project/diagnostic types. It keeps the existing
coarse cross-platform facade and canonical result type identities unchanged,
avoids duplicating model conversion and does not expose a live handle through
FFI or WebAssembly. The synchronous in-module caller owns the loaded project;
the projector neither retains nor mutates it. Existing successful MCP payloads
stay equal; base-only reads now return the inherited records they previously lost.
