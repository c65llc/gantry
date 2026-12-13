# Native GitHub merge queue

Run CI Gate for pull_request and merge_group checks_requested. Original PR
heads require a completed clean automated review and resolved threads before
queue admission. Synthetic queue SHAs require all build/test lanes, not a
fabricated review. Route changes using the complete merge_group.base_sha to
HEAD diff. Queue entries remain individually reviewable and squash-merged.

After compatible workflows merge, add the queue requirement to the existing
default-branch ruleset, preserving all other restrictions. Let the queue replace
strict branch-up-to-date checks. Use ALLGREEN, three concurrent builds, minimum
and maximum merge batch one, and a 90-minute check timeout. Verify a real queue
build and merge before claiming rollout complete.
