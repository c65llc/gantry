---
title: "assertion-unresolved"
description: "An assertion names a test that is not in its platform's test globs, a gate check the gate does not declare, or core when gantry.yaml configures no core tests."
---

# assertion-unresolved

Rung `assertions` · correctness · default `error`

## What it catches

An assertion names a test that is not in its platform's test globs, a gate check the gate does not declare, or core when gantry.yaml configures no core tests.

## Why

An assertion is the test, check or function that keeps a ruling true. A ruling that names a test which no longer exists is protected by nothing, yet it looks protected. Gantry searches the platform's test globs for the symbol and does not run it: the question is whether the guard is still there, not whether it passes today.

## Fix

Correct the symbol, move the test back into the platform's `tests` globs, or point the assertion at the test that replaced it. A `gate-check` must name a check its gate declares in gantry.yaml.

A TypeScript test written in a loop has a template literal for its title,
such as `` test(`the toolbar is clear in ${scheme}`, …) ``. Each `${…}`
stands for any text, so the assertion can name the test as it runs,
`the toolbar is clear in dark`, or by its title as written. Gantry does not
know the loop's values: `the toolbar is clear in sepia` resolves too.

In a base, a project other projects extend whose assertions name their
tests, `base: true` in gantry.yaml says so: there an assertion is checked
for its shape only (a `ui-test`, `unit-test` or `geometry-fn` names a
configured platform or `core`; a `gate-check` ref is `<gate>#<check>`), and
the tally row reads `(note: base: true; checked for shape only, resolved by
the apps that extend this base)`. Each app that extends the base resolves
the base's assertions against its own tests. A project with `base: true`
may not set test globs, `core` or `gates`, so the flag cannot quiet a
project that has tests to resolve against. See
[A base with no tests of its own](/guides/extends/#a-base-with-no-tests-of-its-own).

## Example

```yaml
assertions:
  - {kind: ui-test, ref: TabBarTests.testFive, platform: ios}   # assertion-unresolved if no such test is found
```
