---
title: Check motion against its tokens
description: Rule how a screen moves, trace a web build's animations, record clips in a pass, and let the motion gate find an animation that plays off its token.
sidebar:
  order: 8
art:
  image: /tutorials/motion/pass.webp
  tools: [gantry]
  alt: "Pass 001 in Lull: seven motion rulings and the defect the motion gate found, D-001."
---

**[Open Lull in Gantry](https://gantry.uijig.com/app/?demo=lull#/ledger)** · Edits stay in this tab. [Download the project](https://uijig.com/lull-example.tar.gz) for local work.

Gantry checks motion the way it checks the rest of a ruling. Airframe names how things move (`transition` tokens, with reduced values for people who ask for less), Starboard says which states a screen has and what each gesture does, and Gantry holds the build to both: a ruling lists the tokens it rules, a Playwright test traces the animations an action starts, and the motion gate compares every trace with its token.

This tutorial uses **Lull**, a breathing timer built to show motion in all three tools. [Try the app itself](https://uijig.com/example/lull/) to see the motion it checks. The [motion guide](/guides/motion/) is the reference for everything below.

## See the motion rulings

The **Ledger** lists Lull's seven rulings, one for each kind of motion: the set-up sheet, the breathing orb, the welcome cards, page transitions, swipe to delete, the saved toast and reduced motion.

<figure class="shot">
  <a href="/tutorials/motion/ledger.webp"><img src="/tutorials/motion/ledger.webp" width="1400" height="880" alt="The ledger: seven ruled rulings from breath-pacing to swipe-to-delete, with breath-pacing open in the inspector." loading="lazy" decoding="async"></a>
  <figcaption>The inspector shows breath-pacing's answer, which cites the breathe screen in its inhale, hold and exhale states.</figcaption>
</figure>

Open **sheet-motion**. Its answer cites the tokens the sheet plays (`@token:sheet-enter`, `@token:sheet-exit`) and every region whose `on:` list gives it a gesture: the session cards that open it, Cancel, and the grabber you swipe down. Its assertions are two checks of the motion gate and the Playwright test that traces it.

<figure class="shot">
  <a href="/tutorials/motion/ruling.webp"><img src="/tutorials/motion/ruling.webp" width="1400" height="880" alt="The sheet-motion ruling: its answer citing sheet-enter and sheet-exit, the web cell, and assertions motion#duration, motion#curve and the ui-test sheet rises and sinks." loading="lazy" decoding="async"></a>
  <figcaption>Evidence at the foot comes from the latest pass; the slider steps back through earlier ones.</figcaption>
</figure>

The ruling's file names the tokens in `motion:`, and the gate holds an animation with no token of its own to the nearest of them:

```yaml
---
id: sheet-motion
noun: Sheet motion
status: ruled
cells:
  web: The set-up sheet rises on sheet-enter and sinks on sheet-exit; swiping its grabber down closes it like Cancel does.
assertions:
  - {kind: gate-check, ref: "motion#duration", platform: web}
  - {kind: gate-check, ref: "motion#curve", platform: web}
  - {kind: ui-test, ref: "sheet rises and sinks", platform: web}
motion: [sheet-enter, sheet-exit]
---
```

Lint checks each token against Airframe's contract and each `~state` against the screen's `states`. A swipe, key or long press that no ruling cites is reported by `interaction-unasserted`, so every gesture Starboard lists has a ruling that says how it behaves.

## Trace the animations

Lull's `checks/trace-motion.mjs` is a small Playwright script. `gantry motion-helper` wrote the helper it imports, and each test runs actions through `traceMotion`, which returns every animation an action started, and the script writes each trace to `.gantry/motion/<name>.trace.json`:

```js
import { traceMotion } from "./gantry-motion.mjs";

test("sheet rises and sinks", async (page) => {
  await page.goto(`${base}?seed=practised#/`);
  const enter = await traceMotion(page, () => page.click(".session-card--box .session-card__main"), {
    screen: "session.setup",
  });
  await page.waitForTimeout(400);
  const exit = await traceMotion(page, () => page.click(".sheet [data-act=dismiss]"), {
    screen: "session.setup",
  });
  return [["sheet-enter", enter], ["sheet-exit", exit]];
});
```

The sheet's panel carries `data-motion-token="sheet-enter"`, so the gate knows which token to hold it to. A second run with `page.emulateMedia({ reducedMotion: "reduce" })` takes the reduced traces, which the gate holds to the tokens' `motion:reduced` values. The test titles are the `ui-test` assertions the rulings cite.

## Record a pass

The download already includes the failing pass **001**, the corrected pass **002** and the closed defect **D-001**. Inspect the saved traces first.

```sh
gantry motion --pass 001
gantry motion --pass 002
```

For a fresh recording, use a local project with Playwright available. Run `gantry new pass --title "Check current motion" current-motion` and copy the number from the folder it prints. On a fresh download that number is **003**. Enter your number when prompted. The script attaches traces and clips to that pass. Clips require ffmpeg. Omit `--clips` to record only traces.

```sh
printf 'New pass number: '
read -r PASS
node checks/trace-motion.mjs --clips --pass "${PASS:?Enter the new pass number}" && gantry motion --pass "$PASS"
```

Choose **Passes**, then **001**. The pass lists the rulings it covers, the defect it found and its frames.

<figure class="shot">
  <a href="/tutorials/motion/pass.webp"><img src="/tutorials/motion/pass.webp" width="1400" height="880" alt="Pass 001, Motion, first pass: landed, web, light, its account, seven rulings and defect D-001." loading="lazy" decoding="async"></a>
  <figcaption>The account says what the pass did; the defects list links each defect it found.</figcaption>
</figure>

Under **Frames**, each trace is a card with its size, and each clip shows its first frame.

<figure class="shot">
  <a href="/tutorials/motion/frames.webp"><img src="/tutorials/motion/frames.webp" width="1400" height="880" alt="The pass's frames: a clip of the breathing orb, then trace cards for breath-in, breath-out, fade, menu, push-in and the reduced traces." loading="lazy" decoding="async"></a>
  <figcaption>Trace names say what they caught: 001-web-light-fade-trace is the fade back to Today.</figcaption>
</figure>

Choose a clip to open it. A GIF plays in place; the app plays WebM and MP4 clips from their first frame when you start them.

<figure class="shot">
  <a href="/tutorials/motion/clip.webp"><img src="/tutorials/motion/clip.webp" width="1400" height="880" alt="The frame view for 001-web-light-breath: the orb mid-breath, with its platform, pass, size and hash." loading="lazy" decoding="async"></a>
  <figcaption>Each frame records its platform, appearance, pass, size and SHA-256.</figcaption>
</figure>

## Run the motion gate

Lull declares the gate in `gantry.yaml`:

```yaml
gates:
  motion:
    run: "gantry motion"
    checks: [duration, delay, curve]
```

`gantry motion --pass 001` read 35 animations from the pass's traces and found one off its token:

```text
trace 001-web-light-fade-trace animation 1 (main#page), held to token fade, drifts:
duration 27.46ms against 160ms; delay 0ms against 0ms; easing cubic-bezier(0.2, 0, 0, 1)
against cubic-bezier(0.2, 0, 0, 1), 0.000 apart, over the tolerance (16ms, 0.02 on the
curve); fix the animation, or accept the drift with gantry amend <ruling> --summary "<why>"
--replaces none --accepts-token fade --duration 133
```

Going back to Today, the page's cross-fade ran for 27 ms instead of `fade`'s 160 ms. Nobody would have caught that by eye. The cause was two CSS rules of equal specificity in the wrong order, so the entering page started fading before it was held still.

## File and close the defect

Inspect the recorded issue with `gantry show D-001`. Only file a new defect if your own pass shows a new regression. For a page transition, use the pass number you just recorded.

```sh
gantry motion --pass "${PASS:?Enter the new pass number}" --file-defects --class motion --severity polish --ruling page-transitions
```

The defect cites `@token:fade` and the trace. Its class, `motion`, says closing it owes a gate check or an amendment.

<figure class="shot">
  <a href="/tutorials/motion/defect.webp"><img src="/tutorials/motion/defect.webp" width="1400" height="880" alt="The defects list: D-001, @token:fade plays off its token in pass 001, closed, polish, class motion, owes gate:motion#duration." loading="lazy" decoding="async"></a>
  <figcaption>The sidebar counts defects by class: motion for an animation off its token, interaction for a gesture that does the wrong thing.</figcaption>
</figure>

In the example, pass 002 passed all 34 animations. For your own issue, fix the build, record another pass and check its results. Only after the duration finding clears, run `gantry close --owes 'gate:motion#duration' <defect-id>` with the ID of your open duration defect.

When the build is right to differ, amend the ruling instead, as the gate's message suggests. `--duration` raises that token's tolerance, in milliseconds, and the gate reads the amendment from then on:

```console
$ gantry amend --summary "The fade back to Today is shorter on purpose." \
  --replaces none --accepts-token fade --duration 140 page-transitions
```
