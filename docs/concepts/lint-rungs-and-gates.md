---
title: Lint rungs and gates
description: How gantry lint runs its rules in rungs and reports what each examined, and how gantry sweep runs a project's own checks and refuses a clean result that read nothing.
sidebar:
  order: 5
---

## Rules and rungs

Every rule a design loop states in prose and a machine can check is a lint
rule with a stable, kebab-case ID: [`ruling-cell-blank`](../rules/ruling-cell-blank.md),
[`defect-closed-owing`](../rules/defect-closed-owing.md). `gantry rules` lists them all with their rung, kind
and default severity; `gantry explain <rule-id>` says what one catches, why
and how to fix it. A **correctness** rule is always an error; a
**quality** rule's severity can be set in `gantry.yaml` (`lint.rules`).

The rules run in **rungs**, in order:

| Rung | Checks | Run by |
| --- | --- | --- |
| `schema` | files parse, fit their schema, are formatted, and generated pages are current | `lint` |
| `refs` | every reference resolves | `lint` |
| `assertions` | ruled rulings have assertions, and the tests they name exist in the platform's test files | `lint` |
| `owes` | closed defects owe what their class requires, and the owes exist | `lint` |
| `history` | IDs, rulings, the baseline, and that what shipped was seen, against the base branch | `lint --base <ref>` |
| `gates` | the project's own checks | `sweep` |
| `evidence` | every frame's blob is there and is the one the manifest names | `lint` |

## Nothing is silently clean

A clean result that read nothing is a failure. Every run ends with a tally,
by rule name, of what each rule examined and found; a rule that did not run
says why:

```console
history ruling-edited-without-amendment: examined 0, findings 0 (skipped: no --base)
gates gate-failed: examined 0, findings 0 (skipped: run by gantry sweep)
```

A rule that ran in an unusual way says how, as `(note: …)`: in a base
(`base: true`), `assertion-unresolved` checks assertions for shape only.

A clean result is believed by name, never by total. The same idea runs
through the rest: a sibling reference Gantry cannot check is counted as
[`sibling-unchecked`](../rules/sibling-unchecked.md), and an unpulled frame as [`evidence-not-pulled`](../rules/evidence-not-pulled.md).

`--strict` fails on warnings too. `--format github` writes annotations,
and `--json` the findings with a docs link each.

## Relative Markdown links

Write a relative link in a record's body or front matter relative to the
record file. When Gantry copies that text into generated Markdown, it
adjusts relative destinations for the new page. Absolute URLs, root paths,
and fragment-only links keep their original spelling. `gantry lint`
checks that relative destinations exist. See
[`link-unresolved`](../rules/link-unresolved.md).

## Checking citations

Use `ruling:<id>`, `defect:<id>`, and `primer:<platform>:<line-id>`
to cite Gantry records from code comments or docs. For example, a comment
can cite `ruling:mobile-tab-bar` or `primer:ios:pin-to-safe-area`.
The existing `@ruling:` and `@defect:` spellings also work.

To check those addresses, configure project-relative doublestar globs:

```yaml
lint:
  citations: ["src/**/*.swift", "docs/guide/**/*.md"]
```

Each glob must match at least one readable UTF-8 text file. Git metadata,
generated Gantry pages, and evidence blobs are excluded. Lint scans the
selected files as text, including comments, backticks, and examples, so
select files whose addresses should all resolve. The tally shows how many
addresses were checked. See
[`citation-unresolved`](../rules/citation-unresolved.md) and
[`citation-scan-failed`](../rules/citation-scan-failed.md).

## Checking retired paths

When a migration leaves pointer stubs in place, record their project-relative
old paths and replacements:

```yaml
lint:
  retiredPaths:
    docs/design/idioms/ios.md: docs/design/primers/ios.md
    docs/design/daylight-rulings-ledger.md: docs/design/generated/ledger.md
```

Lint searches repository text for the listed paths. The default scan skips
directories named `node_modules`, `vendor`, `dist`, `build`, `target`,
`.build`, `.next`, or `.venv`, and follows ignore patterns from repository
`.gitignore` files. It also excludes Git metadata, the stubs themselves,
Gantry records and generated pages, evidence blobs, and Gantry configuration.
To deliberately include a build directory or an ignored file, set
`lint.citations` to globs matching the source you want checked. A scoped
host can only select files its folder listing includes. The diagnostic gives the destination to use. A
[changelog link that intentionally mentions a retired path can be baselined](../getting-started/ci.md#adopting-with-a-backlog).
See [`retired-path-cited`](../rules/retired-path-cited.md).

## Gates

A **gate** is one of your project's own checks: any command, run from the
project root, that prints a JSON report. Gantry does not implement gates; it
runs them and refuses to believe one that cannot prove it looked.
`gantry.yaml` declares each gate and the check IDs it reports:

```yaml
gates:
  tab-bar:
    run: "sh scripts/check-tab-bar.sh"
    checks: [five-destinations]
```

The command prints what it scanned, what it found and a **selftest**, the
result of feeding itself known-bad input:

```json
{"gate": "tab-bar",
 "checks": [{"id": "five-destinations", "scanned": 3}],
 "selftest": {"flagged": 1, "ignored": 0, "ok": true},
 "scanned": {"files": 3, "items": 3},
 "findings": [],
 "exemptions": []}
```

`gantry sweep` runs every gate, or those named with `--gate`, and fails on:

- any finding ([`gate-failed`](../rules/gate-failed.md)), and an exemption without a reason, a
  timeout (300s unless the gate sets `timeout`), a report that is not
  JSON, or checks other than those declared;
- a gate or check that scanned nothing, or no gates configured at all
  ([`gate-empty-scan`](../rules/gate-empty-scan.md));
- a missing or failed selftest, or one that flagged nothing
  ([`gate-selftest-missing`](../rules/gate-selftest-missing.md)): a gate that cannot catch known-bad input
  cannot be trusted.

```console
$ gantry sweep
gantry.yaml: error gate-selftest-missing: gate tab-bar: selftest flagged nothing, so it proves nothing (gates.tab-bar)
gates tab-bar: examined 3, findings 1
1 error, 0 warnings, 0 infos
```

A defect owes a gate as `gate:tab-bar#five-destinations`, and an assertion
of kind `gate-check` names one the same way: always a declared check, never
just the gate.
