# Actual model input coordination

- **Related:** #207
- **Scope:** Fourth focused layer; public query opt-in follows separately

The coordinator loads the real project through the memoized observation view,
tracks actual supported base providers and vendored aliases, revalidates provider
selection and every source scope, and releases owned filesystems exactly once.
It refuses incomplete or unsupported providers, mixed failures, changed roots,
changed source/config/discovery and original base-load diagnostics.

The shared MCP model loader now projects the original loaded project and its
findings through `ModelLoaded`, with matching evidence heads. It no longer
reconstructs a files-only project that can lose inherited rulings when own
record directories are empty. The consumer regression preserves that base-only
case without inventing input marker files. Head reads use explicit bounded
prefixes when supplied a view and retain read/close failures.

Tests exercise actual project loading, owned Git pins/local overrides, alias
mapping, root/provider changes, missing/configuration inputs and cleanup on
success and rejection. These tests were developed failing-first in the complete
unpublished feature checkpoints. The unchanged full local `make ci` must pass
on this layer; record its exact commit in the PR before publication.

Not established by this layer: public `includeInputs`, its context/output bound
and safe error/audit boundary, six compiled platform controls on the final
published feature, Corten aggregate source authority/generation, or native
macOS/Android outliner acceptance. Existing CI and a clean current-head bot
review remain mandatory. No dependencies or policy changes are included.
