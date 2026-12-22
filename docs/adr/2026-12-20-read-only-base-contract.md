# Read-only base observation contract

- **Status:** Accepted for implementation; public MCP opt-in pending
- **Date:** 2026-12-20
- **Related:** #207; ../specs/2026-12-20-read-inputs.md
- **Extends:** Existing project.BaseSource ownership contract

## Context

MCP also participates in the portable/WebAssembly build. Directly importing the
Git-backed host provider into its model reader pulls host process-control code
into that build; the unchanged WASM vet gate rejected that dependency. The
provenance reader also needs original provider errors, selection revalidation
and ownership of a returned filesystem until final validation completes.

## Decision

Define the optional `project.BaseReader` capability and `BaseRead` result in the
shared project layer. Host providers implement it inward, preserving their
actual selection and supplying a read-only filesystem, portable provider name,
original diagnostics and optional selection check. The coordinator observes the
returned filesystem, revalidates every scope/check and closes owned providers on
every success/error path before returning any metadata. Vendored aliases map
explicitly to project paths. Unsupported providers refuse the provenance request.

The host Git implementation never fetches through this entry point; uncached
pins return their original offline cause. Existing `BaseSource.Base` behavior
and legacy MCP reads stay unchanged. Providers adopting the capability promise
that their returned FS and selection check represent their authoritative inputs;
capability implementations are trusted library extensions, not untrusted plugins.

## Consequences

The portable reader gains no host-process dependency. New providers can opt in
without teaching MCP their concrete Go types or ambient configuration. This
gives up automatic support for providers that have not implemented the contract,
and cold-cache fetching during provenance reads. Stable-read validation remains
optimistic rather than a transaction over arbitrary mutable filesystems. This
contract does not implement Corten's aggregate reader or native code generation.
