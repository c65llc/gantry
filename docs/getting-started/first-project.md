---
title: Your first project
description: Set up a Gantry project, rule a pattern with an assertion on each platform, generate the ledger, then file and close a defect.
---

This walks through a new project from `gantry init` to a closed defect. Run
it in a git repository; every command takes `--dir <path>` to work
somewhere else.

## Set up

```bash
gantry init --profile minimal
```

`init` writes `gantry.yaml` (three platforms, `web`, `ios` and `android`),
the content directories under `docs/design/`, a `.gitattributes` that keeps
evidence in Git LFS, and the generated pages. The `reference` profile is a
larger start: five platforms, a shared core and example apps and gates.

Lint it:

```console
$ gantry lint --strict
gantry.yaml:8: info test-globs-empty: web: no file matches "**/*.test.ts" (platforms.web.tests[0])
…
assertions test-globs-empty: examined 4, findings 4
…
0 errors, 0 warnings, 4 infos
```

Every run ends with a tally that names each rule, what it examined and what
it found (shortened here). The infos say that no test file matches a
platform's `tests` globs in `gantry.yaml` yet: point the globs at your
tests. `--strict` fails on warnings as well as errors.

## Rule a pattern

A ruling is the one current answer for a pattern, with a cell per platform.
Start a stub:

```bash
gantry new ruling --noun "Mobile tab bar" mobile-tab-bar
```

That writes `docs/design/rulings/mobile-tab-bar.md` with `status: proposed`.
Fill it in and rule it:

```markdown
---
id: mobile-tab-bar
noun: Mobile tab bar
status: ruled
owner: split
cells:
  web: "n/a: the web app has no tab bar"
  ios: "A bottom tab bar of five destinations."
  android: "A navigation bar of five destinations."
assertions:
  - {kind: ui-test, ref: TabBarUITests.testFiveDestinations, platform: ios}
  - {kind: ui-test, ref: TabBarTest.fiveDestinations, platform: android}
---
Five destinations fit one thumb's reach; a sixth goes under More.
```

Every platform has a cell: an answer, or `n/a: <reason>`. Each assertion
names a test that holds the ruling; lint finds the symbol in that platform's
test files (it searches, it does not run them). See
[rulings and cells](../concepts/rulings-and-cells.md).

## Generate and lint

```bash
gantry generate
gantry lint --strict
```

`generate` rewrites `docs/design/generated/`: `ledger.md`, the page to read
before changing a UI, with one row per pattern; `defects.md`; and a page per
platform. Lint fails with `generated-stale` whenever those pages are out of
date, so run `generate` after every change to the records.

## File and close a defect

```bash
gantry new defect --title "The tab bar clips under the home indicator" \
  --class mistranslated --severity blocking --ruling mobile-tab-bar --platform ios
```

That writes `docs/design/defects/D-0001.md`, open. A defect's class says what
went wrong, and what closing it owes: in the minimal profile, a
`mistranslated` defect (the ruling was right, the platform got it wrong)
owes a primer line. Closing it with nothing owed fails:

```console
$ gantry close D-0001
wrote docs/design/defects/D-0001.md
docs/design/defects/D-0001.md:8: error defect-closed-owing: a closed defect owes nothing: it closes by discharging a gate check, a primer line, an assertion or a ruling amendment (owes)
generated pages may be stale; run gantry generate
```

and exits 1. Add the line to `docs/design/primers/ios.md`, citing the
defect:

```markdown
---
platform: ios
lines:
  - id: pin-to-safe-area
    wrong: Pin a bar to the screen edge.
    right: Pin it to the safe area.
    defect: D-0001
---
What keeps going wrong on iOS.
```

then close the defect with that owe, regenerate and lint:

```bash
gantry close --owes primer:ios:pin-to-safe-area D-0001
gantry generate
gantry lint --strict
```

See [defects and owes](../concepts/defects-and-owes.md) and
[primers](../concepts/primers.md).

## Next

- Run the same checks on every pull request: [Gantry in CI](ci.md).
- `gantry rules` lists every lint rule; `gantry explain <rule-id>` says what
  one checks and how to fix it.
- Two complete projects to read are in the repository's
  [`examples/`](../../examples/).
