# Native fixture reader verification

- **Status:** Reader regressions and complete corrected native gate passed
- **Related:** #133; #132

The old command fixture teardown truncated the ruling while VS Code Local History
held it open for copying. The native commands tests completed, but the owned IDE
process remained at 100% CPU in Node cleanup. A stack sample showed pread/sendfile
work and open descriptors named the ruling and its Local History destination.
The owned process did not stop on SIGTERM and was force-stopped after evidence
capture. The run remains a failed native gate; evidence/panel suites did not run.

A real-filesystem regression holds a reader across a shorter replacement. It
failed with the existing truncating write. Fixture edits/restores now stage a
sibling file and rename it, retaining old reader bytes while pathname readers see
the new text. Another case checks the filesystem error and staging cleanup on
refusal. Native Local History, the pinned IDE, assertions, deadlines and all eight
suites remain enabled. This is fixture infrastructure; production code is unchanged.

The core layer already passed its Go gate (scaffold 97.0%), 50 core/172 extension/
514 app unit cases and 207 browser cases before native cleanup stalled. The
corrected native and complete workspace verification remains required. No Corten
or normal user document was opened or changed by this diagnostic run.

At 8f6ac2c both reader/refusal regressions, workspace lint/build/type checks,
50 core + 174 extension + 514 app cases and all eight native suites (62 cases)
passed. Local History stayed enabled; the command process exited normally and
the evidence/panel suites completed. Production core/app sources are unchanged
from the already-passing Go and 207-browser-case gate at 4761f53.
