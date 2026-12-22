# Read-input observations

This internal package captures a bounded, memoized view of full-file reads,
bounded prefixes, portable stat fields, directory membership and optional
absence. `Seal` revalidates every captured
observation and returns copied records; a changed or unsupported input refuses
the read. It does not own or write the supplied `fs.FS`.

Use one `New(fsys)` view per synchronous request, call supported `fs.ReadFile`,
`fs.ReadDir`, `fs.Stat` and explicit `ReadPrefix` operations, then call `Seal`
before consuming the snapshot. Stat fields are recorded when their getters are
used; requesting timestamps or opaque native metadata refuses sealing.
Limits are 8 MiB per file, 64 MiB retained file bytes, 4096 observations,
16384 directory entries across the whole read and 1024-byte relative paths.
Caller mutations do not alter captured bytes, entries or returned snapshots.
Errors retain both primary and close causes through `Unwrap`; standard typed
filesystem path errors omit their provider host path from the formatted message.
The outer tool boundary remains responsible for safe public error text.

Generic streaming `Open` remains unsupported: returning an underlying handle
would produce a false read set. Regular directory-entry `Info` uses tracked `Stat`. Symbolic-link entry `Info`
refuses certification: returning target metadata would violate the directory-entry
contract. Consumers requiring entry metadata use a source snapshot without
symbolic links. Directory fallback handles are owned through their close; read
and close failures are joined, including optional absence and revalidation.
The actual project loader can consume the supported helper operations, and
consumer tests exercise its sibling configuration, discovery and optional
absence. MCP evidence-head routing, actual base coordination and the public
query opt-in are separate delivery layers; they are not exposed by this package.

Sealing is optimistic stable-read validation, not an atomic transaction across
an arbitrary mutable provider. Consumers requiring that guarantee must provide
an immutable owned source snapshot. No clock, filesystem timestamp, host path
or write API is part of the snapshot.

Run `go test -race ./internal/readinputs` from the repository root. The tests
cover source/membership/absence changes, copy isolation, limits, error causes,
unsupported operations and cleanup failures. The repository's unchanged
`make ci` and selected web/design/site checks are required before publication.
