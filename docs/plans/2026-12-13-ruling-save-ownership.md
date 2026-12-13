# Ruling save ownership delivery

1. Reproduce the dropped newer answer with a rendered form and deferred apply.
2. Add failing controls for metadata/platform/app drafts, failed-write retry,
   unchanged saves, cancellation, same-batch duplicate submits and obsolete
   context/error responses.
3. Fence completion by request/context and compare the submitted draft revision.
   Keep newer drafts open and distinguish earlier saved content in status text.
4. Build the full workspace, run focused and full units, browser/native editor
   gates, verify real Corten authoring, then publish exact-head evidence and CI.

The first probe needed the core workspace build and an explicit wait for the
automatic Preview. Its meaningful red result confirms apply received the first
answer, then the form disappeared when that delayed save completed.

## Cancelled outstanding-write ownership

Automated review found that cancellation released the pending-write lock before
the write returned failed. Two new controls reproduced the missing Retry save;
a third reproduced an unchanged cancelled success leaving its already-applied
draft ready to submit again. Track durable write ownership independently of
the request allowed to close or refocus the form. Save waits for that write,
while fields stay editable. Preserve failed-write retry after close/reopen,
clear only an unchanged successful draft, and keep other-record guards.

The focus control explicitly focuses the reopened Summary before completing the
write; reopening itself naturally leaves focus on the toggle in jsdom. All 32
focused ownership/content controls now pass. Full production verification and a
real Corten cancelled/failed-write/retry probe remain required for this change.

## Final corrected-source proof

At 442b5dea628ef014f82f4e6d14ed47e790111e77, full make ci, all production
builds, 10 coordinator controls, 775 units, 215 browser and 63 native editor
cases pass, with 12 existing capability skips unchanged. Real Corten cancelled
write/failure/retry/newer draft/separate save/page reload/reopen passes with
exactly two amendments and no workspace writes. Both content captures were
inspected. Current-head CI and fresh automated review remain the merge gate.
