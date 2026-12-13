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
