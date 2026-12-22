# Read-input delivery

- **Status:** Active
- **Related:** #207
- **Spec:** ../specs/2026-12-20-read-inputs.md

Deliver focused layers from this root-created worktree. Every layer builds and
passes the unchanged local gate; publish a linked stack if the implementation
crosses the review-size boundary.

1. Test first: bounded memoized filesystem observations and explicit refusal of
   changed files, discovery or optional absence. Cover full/prefix/directory/stat
   operations, error causes, copied values and file ownership. No completeness
   claim or MCP feature exposure in this foundation layer.
2. Integrate the actual model loader and base providers. Add the opt-in MCP schema
   and versioned response without altering legacy calls. Ensure evidence-head
   reads and virtual/physical base mappings use the same observed view. Project
   directly from the loaded value; preserve empty own directories in base-only
   projects without inventing marker files or reloading inferred sources. Refuse
   unavailable or unsupported providers; retain the original failure.
3. Execute the six real ruling/platform controls, missing/config/base/concurrent
   cases, both native target contexts and legacy compatibility. Record what was
   not verified. Run full local gates and required existing CI, obtain a clean
   exact-head automated review, squash-merge in dependency order and clean up.

Corten aggregate-reader adoption remains separate tracked work. No new
dependency, CI configuration, runner policy or cloud feature is part of this task.
