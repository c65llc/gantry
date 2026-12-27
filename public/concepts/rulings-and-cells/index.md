---
title: "Rulings and cells"
description: "A ruling is the one current answer for a UI pattern, with a cell for every platform, the assertions that hold it, and its amendments."
---

# Rulings and cells

A **ruling** is the current answer for one pattern: the tab bar, the save
indicator, how deletion works. There is one ruling per pattern
([`ruling-duplicate-noun`](/rules/ruling-duplicate-noun/)), in `rulings/<id>.md` under the content directory.
Its front matter is the answer; its body is the argument, briefly.

```yaml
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

## Status

- `proposed`: a stub that work may proceed behind. It owes nothing yet.
  `gantry new ruling` writes one.
- `ruled`: the answer. Every rule below applies.
- `superseded`: a *different* pattern replaced this one, named in
  `supersededBy`. A change to the same pattern is an amendment, never a
  supersession.
- `retired`: no longer an answer. A live record that still cites it is
  [`ruling-retired-referenced`](/rules/ruling-retired-referenced/).

## Cells

A ruling has one **cell** per platform that `gantry.yaml` configures. "n/a
is legitimate; blank is not": a cell is an answer or `n/a: <reason>`, and a
blank one is [`ruling-cell-blank`](/rules/ruling-cell-blank/). A cell that varies by app is
`{default: "…", apps: {tasks: "…"}}`, naming apps from `gantry.yaml`.

`gantry generate` turns the cells into the ledger, one row per pattern, and
a page per platform with that platform's answer to every ruling.

## Assertions

A ruled ruling names at least one **assertion**, a check that holds it
([`ruling-assertion-missing`](/rules/ruling-assertion-missing/)), and each ruled cell that is not n/a needs one
on its own platform ([`cell-unasserted`](/rules/cell-unasserted/)). The kinds are `ui-test`,
`unit-test`, `gate-check` (a check a [gate](/concepts/lint-rungs-and-gates/)
declares) and `geometry-fn`. A manual checklist is not an assertion.

Lint resolves each assertion by searching that platform's `tests` globs for
the symbol ([`assertion-unresolved`](/rules/assertion-unresolved/)). It never runs the tests: that is your
CI's job. A TypeScript test titled with a template literal, as a test written
in a loop over light and dark is, is named with each `${…}` filled in:
`` test(`the bar is clear in ${scheme}`, …) `` is `the bar is clear in dark`.

## Amendments

The answer changes by **amendment**, never by editing the front matter in
place. `gantry amend` appends one, dated today:

```bash
gantry amend --summary "New is a prominent control to the right of the bar." \
  --replaces "mobile-tab-bar:034:Rule 4" --change answer --by design --pass 037 mobile-tab-bar
```

Each amendment says what it replaces, as `<ruling>:<pass>:<section>`, or
`none` ([`amendment-replaces-missing`](/rules/amendment-replaces-missing/)), and whether the answer changed
(`change: answer`), was reviewed and upheld (`none`) or changed scope
(`scope`). The pass and section are free text, since a project's older
passes may predate Gantry. With `lint --base`, a ruling whose front matter
changed with no new amendment is [`ruling-edited-without-amendment`](/rules/ruling-edited-without-amendment/).

The command above appends an amendment to the ruling's front matter; you
change the cell it is about in the same edit. Written by hand, it has the
same fields, with `--replaces ruling:pass:section` as a mapping:

```yaml
cells:
  ios: "A bottom tab bar of five destinations; New is a prominent control to its right."
amendments:
  - date: 2026-09-15          # the day it was ruled, YYYY-MM-DD
    pass: "037"               # the pass that ruled it (quoted: it is text)
    by: design                # who ruled it
    summary: New is a prominent control to the right of the bar.
    change: answer            # answer, scope, or none (reviewed and upheld)
    replaces: {ruling: mobile-tab-bar, pass: "034", section: Rule 4}   # or none
    assertions:               # optional: what holds the new answer
      - {kind: ui-test, ref: TabBarUITests.testNewBesideTheBar, platform: ios}
```

Amendments are appended, oldest first, and never edited: a later change is
another amendment. The edit to the cell and the new entry land in the same
commit, so a branch compared with its base (`gantry lint --base
origin/main`, as this repository's `make design-check` and CI run it) sees
both.

An amendment may also accept a screen's drift from its design comp:
`accepts: {screen: trip.timeline, score: 0.22}` (`gantry amend --accepts
trip.timeline --score 0.22`). The fidelity gate passes the screen while
its score is at most 0.22, and fails it again beyond that; the latest
amendment that accepts a screen is the one that counts. See
[Compare captures with their comps](/guides/evidence/#compare-captures-with-their-comps).

## References

Any record can cite another as `@<kind>:<id>`: `@ruling:mobile-tab-bar`,
`@defect:D-0042` (or a bare `D-0042` in prose), `@pass:037`,
`@evidence:<id>`. Every reference must resolve ([`ref-unresolved`](/rules/ref-unresolved/)).
References into [Starboard and Airframe](/concepts/siblings/) work the same way.

A ruling about motion lists the Airframe `transition` tokens it holds in
`motion:`, by the name a `@token` ref uses:

```yaml
motion: [sheet-enter, sheet-exit]
```

Each must be a token Airframe has, as a `@token` ref must. The motion gate
holds the animations a trace measures to these tokens (see
[the motion evidence spec](https://github.com/c65llc/gantry/blob/main/docs/specs/2026-12-17-motion-evidence.md)).
