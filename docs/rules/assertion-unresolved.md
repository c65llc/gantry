---
id: assertion-unresolved
rung: assertions
kind: correctness
default: error
---

# assertion-unresolved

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

## Example

```yaml
assertions:
  - {kind: ui-test, ref: TabBarTests.testFive, platform: ios}   # assertion-unresolved if no such test is found
```
