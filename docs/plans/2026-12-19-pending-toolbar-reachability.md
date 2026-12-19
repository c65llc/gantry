# Pending toolbar rollout

Related: c65llc/airframe#363; design: ../specs/2026-12-19-pending-toolbar-reachability.md.

1. Retain the failing real WebKit trace and unchanged pointer/download regression.
2. Apply the same shared AppShell change and matching narrow-panel styles to all
   three apps, preserving source baselines and existing toolbar semantics.
3. Add native keyboard reopen/focus checks after the original narrow pointer check.
4. Verify every shared file in all three apps before updating the identical source
   manifest. No rendered baselines, assertions or deadlines are weakened.
5. Run each complete local gate, browser matrix, required CI and exact-head clean
   automated review; merge matching PRs and delete only owned feature branches.
