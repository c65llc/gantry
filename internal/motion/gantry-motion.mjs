// gantry-motion.mjs, written by `gantry motion-helper`. Regenerate it with
// that command rather than editing it, so that it keeps to the trace format
// the gantry that checks it reads.
//
// traceMotion(page, action) runs an action in a Playwright page and returns
// a version 1 motion trace of every animation the action started: CSS
// transitions, CSS animations and Web Animations. Write it to a file and
// record it with `gantry evidence add <file> --kind trace`, and `gantry
// motion` holds it to the Airframe transition tokens.
//
//   import { writeFile } from "node:fs/promises";
//   import { traceMotion } from "./gantry-motion.mjs";
//
//   const trace = await traceMotion(page, () => page.click("#open-sheet"), {
//     screen: "cart.main",
//     state: "filled",
//   });
//   await writeFile("sheet.trace.json", JSON.stringify(trace, null, 2));
//
// An animation names its token with the nearest data-motion-token attribute
// on its element or an ancestor, and its region with the nearest
// data-region. The trace is reduced-motion when the page matches
// (prefers-reduced-motion: reduce), as page.emulateMedia({ reducedMotion:
// "reduce" }) makes it, or when <html data-motion="reduced">.
//
// The action must stay on one page: a navigation loses what was noted, so
// traceMotion rejects rather than return an empty trace.

/** The trace format version this helper writes. */
export const TRACE_VERSION = 1;

/**
 * Run action in page and trace the animations it starts.
 *
 * @param {{ evaluate: Function, waitForTimeout: (ms: number) => Promise<void> }} page
 *   a Playwright Page
 * @param {() => unknown} action what starts the animations, such as a click
 * @param {{ screen?: string, state?: string, settle?: number }} [options]
 *   screen and state name what was on screen, as Starboard names them;
 *   settle is how long to wait after the action for animations to start,
 *   in milliseconds (default 100)
 * @returns {Promise<object>} the trace
 */
export async function traceMotion(page, action, options = {}) {
  const settle = options.settle ?? 100;
  if (!Number.isFinite(settle) || settle < 0) {
    throw new RangeError(`traceMotion: settle is ${settle}, and it must be a number of milliseconds, at least 0`);
  }
  await page.evaluate(startTracing);
  let noted;
  try {
    await action();
    await page.waitForTimeout(settle);
  } finally {
    noted = await page.evaluate(stopTracing);
  }
  if (noted === null) {
    throw new Error(
      "traceMotion: the page navigated during the action, so the animations it started were lost; " +
        "trace an action that stays on one page, or start tracing on the page it lands on",
    );
  }
  if (noted.problems.length > 0) {
    throw new Error(`traceMotion: ${noted.problems.join("; ")}`);
  }
  const trace = {
    version: TRACE_VERSION,
    reducedMotion: await page.evaluate(prefersReducedMotion),
  };
  if (options.screen) trace.screen = options.screen;
  if (options.state) trace.state = options.state;
  trace.animations = noted.animations;
  return trace;
}

// The functions below run in the page, each passed whole to page.evaluate,
// so each one keeps everything it uses inside itself.

/** Start noting every animation that begins from now on. */
function startTracing() {
  // Running at a rate other than 0 is moving; paused, idle, finished or at
  // rate 0 is not.
  const moving = (animation) => animation.playState === "running" && animation.playbackRate !== 0;
  const tracer = {
    // Animations already moving are not the action's. One that is not
    // moving yet is, once the action sets it moving.
    seen: new WeakSet(document.getAnimations().filter(moving)),
    waiting: new WeakSet(document.getAnimations().filter((animation) => !moving(animation))),
    animations: [],
    problems: [],
    frame: 0,
  };
  const describe = (element, pseudo) => {
    if (!element) return "(no target)";
    let text = element.localName;
    if (element.id) text += `#${element.id}`;
    else for (const name of Array.from(element.classList).slice(0, 2)) text += `.${name}`;
    return text + (pseudo ?? "");
  };
  // A CSS animation's timing function is on its keyframes, and its effect's
  // own easing stays linear; a transition's is on its effect. Motion eased
  // more than one way (keyframes that differ, or an eased effect over eased
  // keyframes) has no one easing a token could hold, so it comes back as a
  // reason, which traceMotion refuses.
  const easingOf = (effect) => {
    const easing = effect.getTiming().easing;
    const frames = typeof effect.getKeyframes === "function" ? effect.getKeyframes().slice(0, -1) : [];
    const eases = [...new Set(frames.map((frame) => frame.easing ?? "linear"))];
    const keyed = eases.filter((ease) => ease !== "linear");
    if (eases.length > 1) return { problem: `eases its keyframes differently (${eases.join(", ")})` };
    if (keyed.length === 0) return easing;
    if (easing === "linear") return keyed[0];
    return { problem: `eases both its timing (${easing}) and its keyframes (${keyed[0]})` };
  };
  const round = (ms) => Math.round(Math.max(0, ms) * 1000) / 1000;
  const start = (element, pseudo) => {
    const record = { target: describe(element, pseudo) };
    const region = element?.closest("[data-region]")?.getAttribute("data-region");
    if (region) record.region = region;
    const token = element?.closest("[data-motion-token]")?.getAttribute("data-motion-token");
    if (token) record.token = token;
    return record;
  };
  // Transitions noted from the live list whose transitionrun has not come
  // yet, by element, pseudo-element and property.
  const unmatched = new Map();
  const ids = new WeakMap();
  let nextId = 1;
  const keyOf = (kind, element, pseudo, name) => {
    if (element && !ids.has(element)) ids.set(element, nextId++);
    return `${kind}|${element ? ids.get(element) : 0}|${pseudo || ""}|${name}`;
  };
  // A transition that finished before its transitionrun was dispatched is
  // gone from the live list, so it is noted from its element's computed
  // transition lists instead.
  const splitList = (text) => {
    const items = [];
    let depth = 0;
    let item = "";
    for (const character of text) {
      if (character === "(") depth++;
      if (character === ")") depth--;
      if (character === "," && depth === 0) {
        items.push(item.trim());
        item = "";
      } else item += character;
    }
    items.push(item.trim());
    return items;
  };
  const milliseconds = (text) => (text.endsWith("ms") ? parseFloat(text) : parseFloat(text) * 1000) || 0;
  const fromStyle = (event) => {
    const element = event.target instanceof Element ? event.target : null;
    const pseudo = event.pseudoElement || undefined;
    const record = start(element, pseudo);
    const style = element ? getComputedStyle(element, pseudo ?? null) : null;
    const transition = event.type === "transitionrun";
    record.type = transition ? "transition" : "animation";
    record.property = transition ? event.propertyName : event.animationName;
    const names = splitList((transition ? style?.transitionProperty : style?.animationName) ?? "");
    // The last entry that names the property wins, as in CSS, and for a
    // transition `all` names every property.
    let index = names.findLastIndex((name) => name === record.property || (transition && name === "all"));
    if (index < 0) index = 0;
    const at = (text) => {
      const list = splitList(text ?? "");
      return list[index % list.length];
    };
    record.duration = round(
      milliseconds(at(transition ? style?.transitionDuration : style?.animationDuration) ?? "0s"),
    );
    record.delay = round(milliseconds(at(transition ? style?.transitionDelay : style?.animationDelay) ?? "0s"));
    record.easing = at(transition ? style?.transitionTimingFunction : style?.animationTimingFunction) || "ease";
    return record;
  };
  tracer.take = () => {
    for (const animation of document.getAnimations()) {
      if (tracer.seen.has(animation)) continue;
      // A paused or idle animation, or one at rate 0, is not moving; it is
      // noted once it runs.
      if (animation.playState === "paused" || animation.playState === "idle") continue;
      if (animation.playbackRate === 0) continue;
      if (tracer.waiting.has(animation) && !moving(animation)) continue;
      tracer.seen.add(animation);
      const effect = animation.effect;
      if (!effect || typeof effect.getComputedTiming !== "function") continue;
      const timing = effect.getComputedTiming();
      const element = effect.target ?? null;
      const record = start(element, effect.pseudoElement);
      if (typeof CSSTransition !== "undefined" && animation instanceof CSSTransition) {
        record.type = "transition";
        record.property = animation.transitionProperty;
        const key = keyOf("transition", element, effect.pseudoElement, record.property);
        unmatched.set(key, (unmatched.get(key) ?? 0) + 1);
      } else {
        record.type = "animation";
        const name =
          typeof CSSAnimation !== "undefined" && animation instanceof CSSAnimation
            ? animation.animationName
            : animation.id;
        if (name) record.property = name;
        if (typeof CSSAnimation !== "undefined" && animation instanceof CSSAnimation) {
          const key = keyOf("animation", element, effect.pseudoElement, name);
          unmatched.set(key, (unmatched.get(key) ?? 0) + 1);
        }
      }
      // The effect's timing is in its own time; at another playback rate it
      // takes longer or shorter on screen, which is what a token describes.
      const rate = Math.abs(animation.playbackRate);
      record.duration = round((typeof timing.duration === "number" ? timing.duration : 0) / rate);
      record.delay = round((timing.delay ?? 0) / rate);
      const easing = easingOf(effect);
      if (typeof easing !== "string") {
        const what = record.property ? `${record.target}'s ${record.property}` : record.target;
        tracer.problems.push(
          `${what} ${easing.problem}, which no one transition token can hold; give it one easing, or leave it out of the traced action`,
        );
        continue;
      }
      record.easing = easing;
      tracer.animations.push(record);
    }
  };
  // A transition fires transitionrun when it is made, even one too short
  // to outlive a frame; the frame loop catches what fires no event (Web
  // Animations, and CSS animations still in their delay). Each transition
  // fires one transitionrun, so one the live list never showed is noted
  // from the event.
  tracer.onEvent = (event) => {
    tracer.take();
    const element = event.target instanceof Element ? event.target : null;
    const transition = event.type === "transitionrun";
    const kind = transition ? "transition" : "animation";
    const key = keyOf(kind, element, event.pseudoElement, transition ? event.propertyName : event.animationName);
    const before = baseline.get(key) ?? 0;
    if (before > 0) {
      baseline.set(key, before - 1);
      return;
    }
    const count = unmatched.get(key) ?? 0;
    if (count > 0) {
      unmatched.set(key, count - 1);
      return;
    }
    // Still live but not noted means paused or idle: the frame loop notes
    // it once it runs. Only one that is gone is noted from the event.
    const live = document.getAnimations().some((animation) => {
      const effect = animation.effect;
      const name = transition ? animation.transitionProperty : animation.animationName;
      return (
        effect?.target === element &&
        (effect.pseudoElement || "") === (event.pseudoElement || "") &&
        name === (transition ? event.propertyName : event.animationName)
      );
    });
    if (!live) tracer.animations.push(fromStyle(event));
  };
  // Transitions and CSS animations made before tracing began may still
  // have their transitionrun or animationstart to come: a transition's by
  // the next frame, an animation's when its delay ends. Until then such an
  // event is theirs, not the action's.
  const baseline = new Map();
  const transitionsBefore = new Set();
  for (const animation of document.getAnimations()) {
    const effect = animation.effect;
    let key;
    if (typeof CSSTransition !== "undefined" && animation instanceof CSSTransition) {
      key = keyOf("transition", effect?.target ?? null, effect?.pseudoElement, animation.transitionProperty);
      transitionsBefore.add(key);
    } else if (typeof CSSAnimation !== "undefined" && animation instanceof CSSAnimation) {
      const time = animation.currentTime;
      const delay = effect?.getComputedTiming().delay ?? 0;
      if (time !== null && time > delay) continue;
      key = keyOf("animation", effect?.target ?? null, effect?.pseudoElement, animation.animationName);
    } else continue;
    baseline.set(key, (baseline.get(key) ?? 0) + 1);
  }
  for (const type of ["transitionrun", "animationstart"]) document.addEventListener(type, tracer.onEvent, true);
  const loop = () => {
    tracer.take();
    tracer.frame = requestAnimationFrame(frame);
  };
  const frame = () => {
    for (const key of transitionsBefore) baseline.delete(key);
    transitionsBefore.clear();
    loop();
  };
  loop();
  globalThis.__gantryMotionTracer = tracer;
}

/**
 * Stop tracing and return the animations noted and the problems found, or
 * null when the tracer is gone because the page navigated.
 */
function stopTracing() {
  const tracer = globalThis.__gantryMotionTracer;
  if (!tracer) return null;
  tracer.take();
  cancelAnimationFrame(tracer.frame);
  for (const type of ["transitionrun", "animationstart"]) document.removeEventListener(type, tracer.onEvent, true);
  delete globalThis.__gantryMotionTracer;
  return { animations: tracer.animations, problems: tracer.problems };
}

/** Whether the page asks for reduced motion. */
function prefersReducedMotion() {
  return (
    matchMedia("(prefers-reduced-motion: reduce)").matches || document.documentElement.dataset["motion"] === "reduced"
  );
}
