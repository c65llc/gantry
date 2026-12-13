# Agent instructions


## Solo engineer merge policy

This repository uses the organization's solo engineer approval profile. Require
zero human approvals and no last-push approval from another person. A completed,
clean automated review for the current PR head, resolved review threads, and all
required CI checks passing remain mandatory. Squash merge and delete the branch.
This project-specific policy overrides generic instructions requiring one human
approval. Never bypass CI or substitute a stale automated review.

## Known traps

| Trap | Why it bites | Issue | Date |
|---|---|---|---|
| Keep VS Code suite IPC paths below 104 bytes | Profiles live under the checkout; long worktree names can fail native startup with ENOTSOCK. Use a short worktree name and retain failed profiles. | c65llc/starboard#108 | 2026-12-13 |
