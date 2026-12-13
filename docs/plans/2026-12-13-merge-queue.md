# Merge queue rollout

1. Reproduce missing merge_group CI and review/routing failures with tests.
2. Add the queue event, synthetic-SHA review boundary and merge-base routing.
3. Run workflow regression tests and actionlint; use normal PR CI/review.
4. Merge compatibility changes under existing protections.
5. Save the original ruleset, enable the squash queue, verify the persisted
   settings and an actual queued merge. Roll back only the queue settings if
   checks cannot report; retain all PR review, status and history protections.
