---
title: Hold a build to a ruling with a gate
description: See which assertions hold a ruling, copy the gate check that proves it, and run the gates in CI.
sidebar:
  order: 7
art:
  image: /tutorials/gates/assertions.webp
  tools: [gantry]
  alt: "The primary-button ruling’s assertions, a gate check per platform."
---

**[Open Ninefold in Gantry](https://gantry.uijig.com/app/?demo=sudoku#/ruling/primary-button)** · Edits stay in this tab. [Download the project](https://uijig.com/sudoku-example.tar.gz) for local work.

An assertion says what proves a ruling holds on a platform: a UI test, a unit test or a gate check. A gate is a command in `gantry.yaml` that checks the build and reports findings; `gantry sweep` runs every gate and fails on any finding.

## See what holds a ruling

Open the **primary-button** ruling. Under **Assertions**, each line is one: its kind, platform and check, with **Copy** beside it. The ledger's Inspector lists the same assertions under the ruling. **Problems** ends with every gate in `gantry.yaml`, its checks, and the rulings and defects that rely on each.

<figure class="shot">
  <a href="/tutorials/gates/assertions.webp"><img src="/tutorials/gates/assertions.webp" width="1400" height="880" alt="The primary-button ruling with three gate-check assertions, ninefold#no-literal-colour on web, iOS and Android." loading="lazy" decoding="async"></a>
  <figcaption>A ruled cell with no assertion and no evidence counts against obligation coverage.</figcaption>
</figure>

## Declare and run the gate

The gate is declared once in `gantry.yaml`, with the checks it runs:

```yaml title="gantry.yaml"
gates:
  ninefold:
    run: node checks/ninefold.mjs
    checks: [key-target, paused-hides-board, no-literal-colour, key-count-contrast]
```

```sh
gantry sweep --gate ninefold      # fail on a finding, an empty read or an unproven check
gantry lint --strict              # every assertion names a gate and a check that exist
```

In CI, run `gantry sweep` beside `gantry lint` (see [CI](/getting-started/ci/)), so a pull request that breaks a ruling fails before review.
