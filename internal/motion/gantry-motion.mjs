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
  let animations;
  try {
    await action();
    await page.waitForTimeout(settle);
  } finally {
    animations = await page.evaluate(stopTracing);
  }
  const trace = { version: TRACE_VERSION, reducedMotion: await page.evaluate(prefersReducedMotion) };
  if (options.screen) trace.screen = options.screen;
  if (options.state) trace.state = options.state;
  trace.animations = animations;
  return trace;
}

// The functions below run in the page, each passed whole to page.evaluate,
// so each one keeps everything it uses inside itself.

/** Start noting every animation that begins from now on. */
function startTracing() {
  const tracer = {
    seen: new WeakSet(document.getAnimations()),
    animations: [],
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
  // own easing stays linear; a transition's is on its effect.
  const easingOf = (effect) => {
    const easing = effect.getTiming().easing;
    if (easing !== "linear" || typeof effect.getKeyframes !== "function") return easing;
    const frames = effect.getKeyframes().slice(0, -1);
    const eases = new Set(frames.map((frame) => frame.easing ?? "linear"));
    return eases.size === 1 ? [...eases][0] : easing;
  };
  const round = (ms) => Math.round(Math.max(0, ms) * 1000) / 1000;
  tracer.take = () => {
    for (const animation of document.getAnimations()) {
      if (tracer.seen.has(animation)) continue;
      tracer.seen.add(animation);
      const effect = animation.effect;
      if (!effect || typeof effect.getComputedTiming !== "function") continue;
      const timing = effect.getComputedTiming();
      const element = effect.target ?? null;
      const record = { target: describe(element, effect.pseudoElement) };
      const region = element?.closest("[data-region]")?.getAttribute("data-region");
      if (region) record.region = region;
      const token = element?.closest("[data-motion-token]")?.getAttribute("data-motion-token");
      if (token) record.token = token;
      if (typeof CSSTransition !== "undefined" && animation instanceof CSSTransition) {
        record.type = "transition";
        record.property = animation.transitionProperty;
      } else {
        record.type = "animation";
        const name = typeof CSSAnimation !== "undefined" && animation instanceof CSSAnimation ? animation.animationName : animation.id;
        if (name) record.property = name;
      }
      record.duration = round(typeof timing.duration === "number" ? timing.duration : 0);
      record.delay = round(timing.delay ?? 0);
      record.easing = easingOf(effect);
      tracer.animations.push(record);
    }
  };
  // A transition fires transitionrun when it is made, even one too short
  // to outlive a frame; the frame loop catches what fires no event (Web
  // Animations, and CSS animations still in their delay).
  tracer.onEvent = () => tracer.take();
  for (const type of ["transitionrun", "animationstart"]) document.addEventListener(type, tracer.onEvent, true);
  const loop = () => {
    tracer.take();
    tracer.frame = requestAnimationFrame(loop);
  };
  loop();
  globalThis.__gantryMotionTracer = tracer;
}

/** Stop tracing and return the animations noted. */
function stopTracing() {
  const tracer = globalThis.__gantryMotionTracer;
  if (!tracer) return [];
  tracer.take();
  cancelAnimationFrame(tracer.frame);
  for (const type of ["transitionrun", "animationstart"]) document.removeEventListener(type, tracer.onEvent, true);
  delete globalThis.__gantryMotionTracer;
  return tracer.animations;
}

/** Whether the page asks for reduced motion. */
function prefersReducedMotion() {
  return (
    matchMedia("(prefers-reduced-motion: reduce)").matches || document.documentElement.dataset["motion"] === "reduced"
  );
}
