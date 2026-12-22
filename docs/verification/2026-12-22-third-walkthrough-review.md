# Third walkthrough review verification

- **Scope:** the Gantry findings of the third walkthrough review.

| Finding | Now | Checked by |
| --- | --- | --- |
| A link to a record opened the Ledger after the project was read | Opening a project keeps the link that was followed | `arrival.test.ts` |
| Two motion traces compared as two empty pictures | One table of timings, with what changed and what each token asks for | `trace.test.ts`, `compare.spec.ts` |
| A trace's card said only that it was a trace | It lists each token's timing, what is off first | `frame.test.ts` |
| Closing a defect offered proof its class does not take | Only the accepted kinds are offered, and a test that does not exist is said | `defects.test.ts`, `defect-close.spec.ts` |
| A defect could not be marked won't fix in the app | **Won't fix…** asks why, and the reason stays on the defect | `internal/scaffold`, `core/edit_test.go`, `defects.spec.ts` |
| Assertions were typed as raw lines | Each is a kind, a platform and a test, chosen | `amend.spec.ts`, `answer.spec.ts` |
| Every preview warned of pages the save itself refreshes | The preview lints the project as the save leaves it | `defect-preflight.test.ts`, `defect-new.spec.ts` |
| Escape lost a half-written ruling or pass | It is kept until **Cancel** | `pass-new.spec.ts` |
| Dropped captures were a list of names, all given one platform | Each has its picture and its own platform and appearance, taken from its name | `ingest.test.ts`, `desktop-ingest.spec.ts` |
| Platforms were shown by ID | By their label, `platform_labels` or the usual spelling | `core/model_test.go`, `ledger.spec.ts` |
| Token colours worked out from others had no swatch | They are resolved, with what they are derived from | `internal/project/facts_test.go` |
| A gate run by hand answered in JSON | In a terminal its report is text; `--json`, or a pipe, still gives the report `gantry sweep` reads | `internal/cli/gatereport_test.go` |
| `gantry new defect` could not say what was wrong | `--body` | `internal/cli` tests |

Not verified: the packaged macOS and Windows windows, a screen reader, and
captures dragged from a real Finder or Explorer window.
