# Protected merge queue

Pull requests targeting `main` merge through GitHub's native queue. The queue
uses squash merges, tests every entry, builds up to three entries concurrently,
and merges one PR at a time. Required checks have a 90-minute timeout.

After reviewing a PR and resolving its findings, request a queued merge:

```sh
gh pr merge NUMBER --auto --match-head-commit HEAD_SHA
```

GitHub controls the merge method. The original PR's `CI Gate` requires a clean
automated review of its current head. The queue then tests a combined commit
containing the latest `main` and earlier queued changes. It does not request an
invented review of that synthetic commit.

A behind branch can enter the queue once its admission checks pass. Update a
branch when conflicts or a failed combined build need a code repair. Changing
a queued PR requires fresh checks and review. Fix failed checks before requesting
entry again; never bypass the queue or its checks.

Watch entries at <https://github.com/c65llc/gantry/queue/main>. The rollout and
its first real queued merge are tracked in #139.
