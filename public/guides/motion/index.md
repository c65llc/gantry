---
title: "Motion and interactions"
description: "Trace the animations a Playwright test starts, hold them to Airframe's transition tokens with the motion gate, rule every gesture Starboard lists, and show it all in review."
---

# Motion and interactions

Motion is checked the way the rest of a ruling is: Airframe names how
things move (`transition` tokens, with a `motion:reduced` value for people
who ask for less), Starboard says which states a screen has and what each
gesture does (`states`, `on:`), and Gantry holds the build to both. The
design is in [the motion evidence spec](https://github.com/c65llc/gantry/blob/main/docs/specs/2026-12-17-motion-evidence.md).

## Rule the motion

A ruling lists the tokens it rules under `motion:`, and cites a screen in
one of its states as `@screen:<id>~<state>`:

```yaml
---
id: sheet-motion
noun: Sheet motion
status: ruled
motion: [sheet-enter, sheet-exit]
---
The cart's sheet rises on @token:sheet-enter when @screen:cart.main~filled
opens checkout, and swiping @screen:cart.main#items left reveals Remove.
```

Each token must be one Airframe defines, and each state one the screen
lists ([`ref-unresolved`](/rules/ref-unresolved/)). A shipped region
whose `on:` lists a swipe, a key or a long press that no live ruling cites
is reported by [`interaction-unasserted`](/rules/interaction-unasserted/)
(info), so every gesture has a ruling that says how it behaves.

## Trace a web build

`gantry motion-helper > tests/gantry-motion.mjs` writes the helper a
Playwright test imports (`--types > tests/gantry-motion.d.mts` adds its
declarations, for TypeScript). `traceMotion` runs an action and returns a
trace of every animation it started:

```js
import { writeFile } from "node:fs/promises";
import { traceMotion } from "./gantry-motion.mjs";

test("the sheet opens on its token", async ({ page }) => {
  await page.goto("/cart");
  const trace = await traceMotion(page, () => page.click("#checkout"), {
    screen: "cart.main",
    state: "filled",
  });
  await writeFile("sheet.trace.json", JSON.stringify(trace, null, 2));
});
```

Mark the element with `data-motion-token="sheet-enter"` (on it or an
ancestor) to name the token it should play; without one the gate holds it
to the nearest. `page.emulateMedia({ reducedMotion: "reduce" })` before the
action takes the reduced-motion trace. Regenerate the file when you upgrade
gantry.

`traceMotion` rejects rather than hand back a trace that would mislead the
gate: when the action navigates to another page (keep the action on one
page), and when an animation is eased more than one way, by keyframes
that ease differently or by an eased effect over eased keyframes (give it
one easing). Animations already moving before the action are left out; a
paused one the action sets running is traced.


Record the trace in a pass, as evidence of kind `trace`, and a recording
of the transition as a `clip` for people to watch:

```console
$ gantry evidence add sheet.trace.json --kind trace --pass 014 --platform web --appearance light
$ gantry evidence add sheet.webm --kind clip --pass 014 --platform web --appearance light
```

## Gate on the tokens

`gantry motion` holds every animation a pass's traces measured to the
Airframe `transition` token it should play. Declare it as a gate:

```yaml
gates:
  motion:
    run: "gantry motion"
    checks: [duration, delay, curve]
```

It reads the token contract Airframe's build writes (`tokens.json`, from
the platform in each `airframe.yaml` whose `emit` holds `json`), or the file
`--tokens` names. An animation whose trace names a `token` is held to it;
one that names none is held to the nearest of the tokens the live rulings
list in `motion:` (or of every transition token, when none lists any). A
trace taken with `reducedMotion: true` is held to the token's
`motion:reduced` value.

On a terminal it prints its findings as text; in a pipe, as under `gantry
sweep`, or with `--json`, the gate report. Either way it exits 1 when there
is a finding.

An animation is within when its duration and delay are each within 16 ms
and every cubic-bezier control point within 0.02. CSS keywords (`ease`,
`ease-out`, …) are read as their curves; a `linear(…)` or `steps(…)` easing
has its curve left unchecked. Anything over is a finding, as is a trace
that is not pulled or not valid, an animation naming a token the contract
lacks, and a pass with no traces. When the build is right to differ, an
amendment accepts a token's drift:

```bash
gantry amend --summary "The sheet settles over 400 ms on tablets." \
  --replaces none --accepts-token sheet-enter --duration 100 sheet-motion
```

`--duration`, `--delay` (milliseconds) and `--curve` each raise that
tolerance for the token; one left out keeps the gate's own.
`--file-defects --class C --severity S --ruling R` files one open defect
per token that animations play off, citing `@token:<name>` and the traces.

## Defects

The shipped profiles have two classes for motion: `motion`, an animation
that plays off its token (closing it owes a gate check or an amendment),
and `interaction`, a gesture that does something other than Starboard
says (it owes a `ui-test` assertion). See
[Defects and owes](/concepts/defects-and-owes/).

## In review

`gantry pr-evidence` adds a Motion section to the pull request's evidence
table when the pass holds clips or traces: each clip (a GIF inline, so the
pull request plays it), and each traced animation beside its token with the
gate's verdict. The app plays WebM and MP4 clips in its frame view, from
their first frame, never by themselves.

## Try it

[Check motion against its tokens](/tutorials/motion/) walks through all of this in the app with Lull, a breathing timer on uijig.com whose first pass the motion gate caught off its token.
