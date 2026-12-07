---
title: Gantry in CI
description: Lint the records on every pull request with the GitHub Action, history rules included, and run the project's gates.
---

The [GitHub Action](../reference/github-action.md) downloads one Gantry
release, checks its SHA-256 against the release's `checksums.txt`, and runs
it. The recommended pull-request job:

```yaml
- uses: actions/checkout@v7
  with: { fetch-depth: 0 }      # --base needs history; LFS is not needed for lint
- uses: c65llc/gantry@v0
  with: { version: v0.10.0, args: "lint --format github --base origin/${{ github.base_ref }}" }
```

- `--format github` turns the findings into annotations on the pull
  request, and the Action appends the output, with its tally, to the job's
  step summary.
- `--base` turns on the history rules, which compare the branch with the
  point it forked from: a ruling edited without an amendment, a defect ID
  removed or taken twice, a baseline that grew. Without `--base` they are
  listed as skipped. A base that cannot be read fails with
  [`base-unavailable`](../rules/base-unavailable.md), which usually means a shallow checkout.
- `version` pins the release. The Action's `@v0` tag moves with each 0.x
  release, but the binary changes only when you change `version`.

Lint checks the generated pages too ([`generated-stale`](../rules/generated-stale.md)), so a pull request
that changes a record without running `gantry generate` fails.

## Gates

If `gantry.yaml` configures gates, run them in a job of their own:

```yaml
- uses: c65llc/gantry@v0
  with:
    version: v0.10.0
    args: sweep --format github
```

`sweep` fails when a gate finds something, scans nothing, or cannot prove
itself with a selftest; and with no gates configured it fails too. See
[lint rungs and gates](../concepts/lint-rungs-and-gates.md).

## Adopting with a backlog

A project that adopts Gantry with existing findings can record them once:

```bash
gantry lint --update-baseline
```

That writes `.gantry/lint.baseline.json`. CI then fails only on new
findings, and the baseline may only shrink ([`baseline-grew`](../rules/baseline-grew.md)). History
findings, `generated-stale` and files that do not parse are never
baselined.

Entries match by rule, file and field path. When several findings can share
a path, the rule adds a subject such as the cited record. Line numbers and
message wording do not affect the match. Existing baselines still work.
Run `gantry lint --update-baseline` with the upgraded CLI to refresh the
messages and write subjects explicitly. Rewording existing findings does
not count as growth.

## Before you push

`gantry skills hooks pre-commit` prints a git pre-commit hook that refuses
a commit whose records are not formatted (`gantry fmt --check`) or not
lint-clean; it edits nothing, and says where to save it. See
[working with coding agents](../guides/agents.md) for the agent hooks.
