# Observed filesystem contract verification

- **Related:** #207
- **Scope:** Third focused layer; actual MCP adoption follows separately

The synchronous view captures full files, explicit prefixes, directory discovery,
optional absence and consumed portable stat fields. It memoizes copied values,
revalidates observations before sealing, and refuses unsupported streaming,
changed inputs, incomplete reads, mixed absence/cleanup failures and declared
count/byte/path limits. It owns no underlying provider and exposes no write API.

The complete contract is kept in one test-heavy foundation: its full-file,
prefix and metadata implementations validate one another and directory entries
route through tracked stat. Splitting those files would create an incomplete or
unbuildable intermediate API. The actual project-loader consumer tests preserve
sibling configuration and discovery omitted by record-only source lists.

Tests were developed failing-first in the retained unpublished checkpoints.
The unchanged full local `make ci` and 100% observation-package statement
coverage must pass on this layer before publication. Record the exact tested
commit in the PR; required CI and a clean current-head automated review remain
merge conditions. Original failed attempts remain in the retained QA evidence.

This is optimistic stable-read validation, not an arbitrary-filesystem
transaction. Consumers needing an atomic source must supply an immutable owned
snapshot. Not established here: MCP routing/metadata, actual provider ownership,
six compiled platform controls, Corten source authority, generation or native
macOS/Android UI acceptance. No dependencies or policy changes are included.

Automated review found two additional contract defects at `ef890b3`. New
failing-first tests reproduced lost fallback directory-close errors on initial
reads and final revalidation, including mixed absence/close failures and a
file without directory-read capability. Portable and real Unix filesystem
regressions also reproduced entry `Info` following a valid or dangling symlink.
The observer now owns fallback close handling and explicitly refuses symbolic
entry metadata; the complete observation race suite passes with 100% statement
coverage after these fixes. Native symlink cases use the Unix SDK; portable
provider cases cover every CI OS. A new exact-head full gate and clean review
are still required; earlier passing gates do not qualify the appended fix.
