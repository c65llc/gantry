# Ruling read-input provenance

- **Status:** Implemented locally; full qualification and publication pending
- **Related:** #207; c65llc/corten#178

`gantry_ruling_for_platform` gains an optional boolean `includeInputs`. Omission
or false preserves the existing response and write precondition exactly. True
returns an additional versioned `readInputs` record bound to the same model used
for the ruling/platform/app answer. `recordVersion` remains the ruling file's
edit precondition. It is never a dependency fingerprint.

## Required behavior

Capture actual loader operations rather than infer dependencies from
`Project.Sources`. Configs, directory discovery, optional absence, records,
sibling configs/registries, evidence-head reads and base-provider inputs can all
affect the model. Include conservatively observed inputs even when an unrelated
record ultimately does not affect the selected answer. This gives up minimal
invalidation in exchange for a complete, auditable read set.

The Git-backed provider exposes a read-only base operation for this opt-in.
It preserves explicit local overrides, repository-relative pins and the existing
same-repository shallow-clone fallback. A missing external cached pin refuses
with its original offline cause; it never creates a cache or fetches during a
provenance request. Legacy reads keep their existing fetch behavior. This gives
up cold-cache convenience in exchange for the read-only contract.

Version 1 binds an explicit `context: {ruling, platform, app}` to portable
source identities and sorted observations. An omitted app is the empty string.
The standalone encoded `readInputs` record has an 8 MiB limit, independent of
fenced transport framing and the selected answer. The loader observes at most
two bounded filesystems (project and one base). These response limits give up
very large metadata payloads in exchange for explicit bounded results; refusals
require maintainers to qualify a larger limit rather than silently omit inputs.

Version 1 observations:

- Full-file reads identify their relative path, byte count and SHA-256.
- Prefix reads identify the consumed byte range and digest; they never claim to
  hash the whole evidence blob.
- Directory observations retain sorted names and entry kinds, including an
  empty directory. A newly discovered file must invalidate the read.
- Missing observations distinguish optional absence from unrecorded input.
- Stat observations retain the portable metadata actually used by this reader.
  Directory-entry metadata supports regular entries; symbolic-link entry `Info`
  explicitly refuses certification. This gives up link-entry metadata in favor
  of an honest portable contract; Corten owned snapshots already reject links.
  Generic `Stat` retains its provider semantics. Fallback directory handles are
  closed by the observer, and close errors survive reads and revalidation.

The project source has a logical project-relative root. Base identities identify
the configured base name/pin/subdirectory and actual provider, with explicit
logical `extends/<name>/` and vendored `.gantry/base/<name>/` mapping when present.
Each source has an `id`, `provider`, relative `root` and `observations`.
`project` is the app filesystem. `extends/<name>` is the base role: its `root`
maps a logical ruling to the observed base repository, or `projectRoot` maps a
vendored alias into the project's observations. `configuredCommit` is the
configured pin, not a claim that a local override is that commit. A
`repositoryDigest` binds the configured repository without echoing credentials.
Consumers supply the owned filesystem for each source role; this metadata alone
is not a capability to reopen an arbitrary provider in another environment.

Never emit absolute host paths, repository credentials, timestamps or opaque
native metadata. Refuse a provider whose actual inputs cannot be represented;
do not silently replace it with another provider or return partial provenance.

Project the answer from the originally loaded project, not a reconstructed
files-only reload that can discard empty directories or loader context. The
Go in-module projection adapter is shared with the existing coarse facade.

Observe a memoized read view: subsequent reads of the same file/discovery use
the captured value. Build the answer from that view, then revalidate every
observation against the actual providers before returning it. Changed bytes,
new/removed members, changed optional absence, unreadable input, unclosed reads
or an unsupported operation refuse the provenance request with the original
cause and a corrective next step. This is optimistic stable-read validation,
not an atomic transaction across arbitrary mutable filesystems. Consumers needing
a filesystem transaction must supply an immutable owned snapshot.

Count/byte/path limits apply before retaining inputs or encoding metadata.
Exceeding a limit is an explicit refusal, never a truncated success. The
response is read-only and uses the existing fenced JSON/audit behavior. No
filesystem writes, downloads, new dependencies, runner jobs or cloud features.

## Acceptance

1. Legacy clients and record edit versions remain unchanged.
2. Actual macOS/Android reads cover baseline, newly discovered defects, linked
   primers, one-platform primer edits, defect edits and exact restoration.
3. Config/discovery/absence/base controls cover every actual source provider;
   unsupported or unavailable inputs refuse with recovery guidance.
4. Concurrent-change controls prove that the result cannot silently describe a
   newer or partial read than its model. Immutable snapshot results are stable.
5. Counts, bytes, paths, prefix/full semantics and ownership/cleanup are tested.
6. Full local gates, all required CI and a clean current-head automated review
   pass on existing approved runners before merging.

The internal observation layer alone does not implement the MCP feature. The
producer feature alone does not implement Corten's aggregate reader, source
authority, assembly, Rust/TSX emitters, CLI or native application adoption.

## Alternatives

Hashing `Project.Sources` misses configs, discovery and optional absence. Walking
the whole checkout reads unrelated builds/dependencies and still misses external
providers. Changing `recordVersion` breaks its edit semantics. An opt-in loader
observation contract preserves existing clients and makes unsupported providers
explicit, at the cost of additional bounded reads and conservative invalidation.
