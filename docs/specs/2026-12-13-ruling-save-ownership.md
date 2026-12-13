# Ruling save ownership

- **Related:** #138
- **Status:** Implemented; review pending

A ruling save owns its submitted draft and form/project lifetime. Later edits to
Summary, the current answer and platform/app cells remain editable and survive
completion of an older save or download. Unchanged successful submissions still
close normally. A newer draft stays open with explicit guidance to review its
Preview and save it separately. Do not mark newer content saved.

A failed write retains the already-applied amendment for Retry save. Keep any
newer draft intact while retrying the earlier write; do not apply the amendment
twice. After a successful retry, keep the newer draft open for its own save.
Unmount and project/ruling/read changes prevent stale completions or errors
from altering the current form. Closing the same form cancels UI completion,
but its applied write stays outstanding: reopening allows draft edits while
Save waits. A failed write becomes Retry save even after cancellation. A
successful cancelled write clears only its unchanged submitted draft, without
closing or refocusing a reopened form. Preserve original causes and recovery.

The design keeps the existing native controls and focus rules. Successful current
saves return focus to the toggle; older saves never close or refocus a newer
form. There are no new dialogs, schema fields, platform axes or dependencies.

When the current save reloads a changed outside file instead of writing it, keep
the recovery notice for its still-current request/host/ruling even though that
read changed revision. Cancelled/replaced records still reject the notice.
