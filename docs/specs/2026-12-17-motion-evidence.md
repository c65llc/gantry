# Motion evidence and the motion gate

- **Status:** Live; delivery in progress ([#175](https://github.com/c65llc/gantry/issues/175))
- **Date:** 2026-12-17
- **Related:** c65llc/airframe#183 (shared spec and decisions D1–D8), c65llc/starboard#267

Gantry's part of the suite's motion work: it keeps clips of transitions for
people to watch, keeps measured timing traces for machines to check, and
gates a pull request on whether each observed animation matches the Airframe
`transition` token it should play. The shared spec, with its reasons and the
decisions taken on 2026-12-17, is airframe#183. This page records how Gantry
builds it and the calls made on the way.

## Delivery

One PR per layer, each merged before the next:

1. Evidence kinds: `clip` and `trace` beside `frame`, with `--kind` on
   `gantry evidence add`, the MCP tool and `core`; a trace is checked
   against the format below before it is recorded.
2. Rulings: optional `motion:` front matter, and `@screen:<id>~<state>`
   refs checked against Starboard's states.
3. The `gantry motion` gate, with amendments that accept drift per token,
   and `--file-defects`.
4. The web trace helper, printed by `gantry motion-helper`.
5. `interaction-unasserted`, and the `motion` and `interaction` defect
   classes in the shipped profiles.
6. Motion in the PR evidence comment, and clips played in the app.
7. Docs and a motion section on the site.

Native trace helpers (XCUITest, Compose, WinAppDriver) come later, opt-in.

## Evidence kinds

A manifest entry has an optional `kind`: `frame` (the default when absent),
`clip` or `trace`. The provenance fields, hashing, blob layout, LFS and
pointer checks are the same for every kind.

| Kind | Accepted media | Blob extension |
| --- | --- | --- |
| `frame` | anything, as today | by media type, as today |
| `clip` | `video/webm`, `video/mp4`, `image/gif` | `webm`, `mp4`, `gif` |
| `trace` | JSON in the trace format, recorded as `application/json` | `json` |

```bash
gantry evidence add sheet.webm --kind clip --pass 014 --platform web --appearance light --label 014-web-sheet-enter
gantry evidence add sheet.trace.json --kind trace --pass 014 --platform web --appearance light --label 014-web-sheet-enter-trace
```

Call: a `frame` that is a WebM video keeps its `.bin` blob path. Only a
`clip` stores WebM as `.webm`, so no manifest written before this change
moves its blobs. `application/json` had no extension before (a JSON file
sniffs as text), so `.json` is safe for every kind.

## Trace format, version 1

```json
{
  "version": 1,
  "reducedMotion": false,
  "screen": "cart.main",
  "state": "filled",
  "animations": [
    {
      "target": "button.checkout",
      "region": "checkout",
      "token": "checkout-push",
      "type": "transition",
      "property": "transform",
      "duration": 220,
      "delay": 0,
      "easing": "cubic-bezier(0.2, 0, 0, 1)"
    }
  ]
}
```

- `version` (1) and `animations` (a list, perhaps empty) are required;
  `reducedMotion` defaults to false.
- `screen` and `state` say what was on screen, as Starboard names them;
  both optional.
- Each animation needs `target` (what the helper saw, for people),
  `duration` and `delay` in milliseconds (numbers, at least 0) and `easing`
  (a CSS easing function). `region`, `token`, `type` (`transition` or
  `animation`) and `property` are optional.
- Unknown keys are refused, so a typo is caught when the trace is added.

## Resolving an animation to a token

1. An animation that names `token` is held to that token. The web helper
   reads it from the nearest `data-motion-token` attribute.
2. Otherwise it is held to the nearest `transition` token in the contract:
   the one with the least drift, ties broken by name. Its verdict says it
   was matched by nearness.
3. A trace with `reducedMotion: true` is held to the token's
   `motion:reduced` value, or its base value when it has none.

Within means duration and delay each within 16 ms, and every control point
within 0.02. CSS keywords (`ease`, `ease-in`, …, `linear`) are read as
their cubic-bezier curves. A `linear(…)` or `steps(…)` easing is reported
with its curve unchecked: the version 1 contract has no springs, so there
is nothing to compare stops with.

The token contract is the version 1 `tokens.json` Airframe writes, found
for each project in gantry.yaml's `airframe:` list the way Starboard finds
it (the first platform that emits json), or given with `--tokens`.

## The gate's report

`gantry motion` prints the gate report every gate prints. Its checks are
`duration`, `delay` and `curve`, each counting every animation (a
`linear(…)` or `steps(…)` easing is examined and reported as having no
curve to compare, so a pass of them is no empty scan). A reduced-motion
trace that records no animation counts once in every check: nothing moving
is what reduced motion asks. A finding's rule is the dimension that is
furthest over, or `token`, `traces`, `accepts` or `contract` (an Airframe
project in gantry.yaml whose contract could not be read while another's
could) for what it could not check. An
amendment's `accepts` is either `{screen, score}` (fidelity) or
`{token, duration, delay, curve}` (motion); each motion limit left out
keeps the gate's own, and a limit below it is read as the gate's own.

## The web trace helper

`gantry motion-helper` prints `gantry-motion.mjs`, a dependency-free ES
module (`--types` prints its `.d.mts` declarations). It ships in the binary
rather than as an npm package, so each release carries the helper that
writes the trace format it reads, and nothing new is published.

`traceMotion(page, action, {screen, state, settle})` takes a Playwright
page. It notes the animations already running (a spinner is not the
action's; a paused one the action sets running is), runs the action, waits `settle` ms (100 by default) and returns
a version 1 trace of every animation that began meanwhile. It catches them
from `transitionrun` and `animationstart` and from a frame loop over
`document.getAnimations()`, so a transition too short to outlive a frame
and a Web Animation that fires no event are both seen. A transition or CSS
animation whose `transitionrun` or `animationstart` arrives after it has
left the live list is recorded from its element's computed `transition-*`
or `animation-*` lists; one that was made before tracing began, or is
still paused, is not. The action must stay on one
page: a navigation drops what was noted, so `traceMotion` rejects rather
than hand back an empty trace that a reduced-motion check would pass. For each one it
records the element (`tag#id` or `tag.class.class`, plus any
pseudo-element), the nearest `data-region` and `data-motion-token`, the
type (a `CSSTransition` is `transition`, anything else `animation`), the
transition's property or the animation's name, the computed duration and
delay (a negative delay is written as 0) and the easing: the effect's own,
or for a CSS animation the one easing its keyframes share. Motion eased more
than one way (keyframes that ease differently, or an eased effect over
eased keyframes) has no one easing a token could hold, so `traceMotion`
rejects it by name rather than write one of them. A trace is
reduced-motion when the page matches `(prefers-reduced-motion: reduce)` or
`<html data-motion="reduced">`.

## Motion in the PR evidence comment

`gantry pr-evidence` adds a Motion section when the pass holds clips or
traces: the clips, then one row per traced animation with its token, its
times beside the token's, its curve drift and the gate's verdict. The
shared spec asked for a six-frame filmstrip beside the verdict. Gantry has
no video decoder (it is one Go binary, with no ffmpeg), so it does not cut
frames from a clip; a GIF clip is shown inline instead, which GitHub plays
in place, and WebM or MP4 clips are linked. A filmstrip can follow if a
capture tool writes the frames itself.

The app plays a WebM or MP4 clip in its frame view: the thumbnail is the
clip's first frame, and full size it plays with controls, never by itself.
A trace shows as a labelled placeholder.
