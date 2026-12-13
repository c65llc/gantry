# Ruling save ownership verification

- **Related:** #138; #141
- **Status:** Full local and real-project checks pass; current-head CI/review pending
- **Tested source:** 442b5dea628ef014f82f4e6d14ed47e790111e77

An earlier amendment's completion keeps later Summary, current Markdown, both
platform defaults and app overrides. Unchanged current saves close normally;
older saves neither close nor refocus a reopened form. A cancelled form keeps
its outstanding write locked while fields remain editable. Failed writes offer
Retry save even after close/reopen, preserving newer drafts and applying no op
twice. An unchanged cancelled success clears its already-saved draft without
closing the reopened form. Changed projects/rulings/reads and unmounted forms
reject obsolete UI completions and errors. Save-owned outside-file reload still
gives its original recovery notice.

## Full committed-source checks

| Check | Result |
|---|---|
| Full make ci | Passed: race tests, coverage floors, lint/vet, workflow/design/examples/drift |
| CLI/WASM/workspace/embed production builds and lint/types | Passed |
| Coordinator process controls | 10 passed |
| Full workspace units | 775 passed: 50 core, 551 app, 174 extension |
| Browser suite, including isolated performance | 215 passed; 12 existing capability skips unchanged |
| Native macOS editor suite | 63 passed across eight suites |
| Focused ownership/content controls | 32 passed |

The rendered controls wait for a fresh completed Preview before testing Save
readiness. The original 40523bd source fails six strengthened cancellation
controls. Retry is asserted to call retrySave once rather than applying the
amendment again. Other controls cover newer shared/platform/app fields, normal
saves/downloads, duplicate submit, current and obsolete errors, save-owned reload
and replacement lifetimes. Existing outside-file browser assertions and their
deadlines pass unchanged.

## Real Corten production authoring

The production build opened Corten's actual outline-row ruling and native
assertion files in a memory host. A test-only worker observer held one real edit
reply. Cancel/reopen kept fields editable and Save disabled until the outstanding
write completed. A simulated disk failure surfaced its original cause and Retry
save. Retry persisted the first amendment exactly once while keeping newer
Summary, Markdown and macOS/Android defaults. A separate second save, real page
reload and reopen preserved the newer values with exactly two amendments.
Unrelated files, cells, assertions and history remained unchanged; runtime errors
were empty. Both current-content captures were inspected. Corten workspace bytes
were checked unchanged: probe content was never written to the project.

Corten config has no app variants. App override coverage comes from rendered
unit and full browser/native fixtures, without inventing a Corten axis.

## Recorded failures and limits

The earlier 68c974d full browser run exposed a blank outside-file recovery notice;
the save-owned reload fix restores the original assertions unchanged. The first
cancel correction at 50435a8 built CLI/WASM, then type checking caught the test
helper returning dispatchEvent's boolean from act. Its callback now returns void;
the corrected full run above passes. Failed receipts are retained separately.
No unchanged failed test was retried, and no assertion, deadline, capability guard
or pixel baseline was relaxed.

The final evidence commit changes only docs; web, Go/module and design source
remains byte-identical to the tested commit. Fresh current-head platform CI,
clean automated review and resolved threads remain required. Native outliner
foreground/IME/VoiceOver/TalkBack and the full environment matrix are separate
acceptance work and are not claimed complete by these editor checks.
