// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The web trace helper that `gantry motion-helper` prints
// (internal/motion/gantry-motion.mjs): run in each engine, it traces what an
// action starts, in the version 1 trace format `gantry evidence add --kind
// trace` reads. The page is set content, not the app: the helper is for the
// projects gantry checks.

import { expect, test } from "./test.ts";
import { traceMotion } from "../../../internal/motion/gantry-motion.mjs";

const page_ = `<!doctype html>
<style>
  #sheet { transform: translateY(100%); transition: transform 220ms cubic-bezier(0.2, 0, 0, 1) 30ms; }
  #sheet.open { transform: none; }
  @keyframes pop { from { opacity: 0 } to { opacity: 1 } }
  .badge.on { animation: pop 150ms ease-in 0s; }
  .spinner { animation: pop 1s linear infinite; }
</style>
<main data-region="checkout">
  <button id="open" onclick="document.getElementById('sheet').classList.add('open'); document.querySelector('.badge').classList.add('on')">open</button>
  <div class="spinner"></div>
  <div id="sheet" data-motion-token="sheet-enter">sheet</div>
  <span class="badge count">3</span>
</main>`;

test("traces the transitions and animations an action starts", async ({ page }) => {
  await page.setContent(page_);
  const trace = await traceMotion(page, () => page.click("#open"), {
    screen: "cart.main",
    state: "filled",
  });
  expect(trace).toMatchObject({
    version: 1,
    reducedMotion: false,
    screen: "cart.main",
    state: "filled",
  });
  // The spinner was running before the action, so it is not in the trace.
  expect(trace.animations).toHaveLength(2);
  const sheet = trace.animations.find((a) => a.target === "div#sheet");
  expect(sheet).toEqual({
    target: "div#sheet",
    region: "checkout",
    token: "sheet-enter",
    type: "transition",
    property: "transform",
    duration: 220,
    delay: 30,
    easing: "cubic-bezier(0.2, 0, 0, 1)",
  });
  const badge = trace.animations.find((a) => a.target === "span.badge.count");
  expect(badge).toEqual({
    target: "span.badge.count",
    region: "checkout",
    type: "animation",
    property: "pop",
    duration: 150,
    delay: 0,
    easing: "ease-in",
  });
});

test("marks a trace taken under reduced motion", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.setContent(page_);
  const trace = await traceMotion(page, () => page.click("#open"), {
    settle: 0,
  });
  expect(trace.reducedMotion).toBe(true);
  expect(trace).not.toHaveProperty("screen");
});

test("refuses a settle that is not a time", async ({ page }) => {
  await page.setContent(page_);
  await expect(traceMotion(page, () => undefined, { settle: -1 })).rejects.toThrow(/settle is -1/);
});

test("notes a transition that finished before its transitionrun", async ({ page }) => {
  await page.setContent(`<style>
    #flash { transition: opacity 400ms ease-in, color 1s, all 4ms steps(2) 2ms; }
  </style>
  <main data-region="banner"><p id="flash" data-motion-token="flash-out">flash</p></main>`);
  // A transition gone from the live list before its transitionrun: the
  // stubbed list never shows one, and the event is dispatched by hand, so
  // the test does not hang on when an engine runs its own.
  await page.evaluate(() => {
    document.getAnimations = () => [];
  });
  const trace = await traceMotion(page, () =>
    page.evaluate(() => {
      const event = new TransitionEvent("transitionrun", { propertyName: "opacity", bubbles: true });
      document.getElementById("flash")?.dispatchEvent(event);
    }),
  );
  expect(trace.animations).toEqual([
    {
      target: "p#flash",
      region: "banner",
      token: "flash-out",
      type: "transition",
      property: "opacity",
      duration: 4,
      delay: 2,
      easing: "steps(2)",
    },
  ]);
});

test("rejects a trace whose action navigated away", async ({ page }) => {
  await page.setContent(page_);
  await expect(traceMotion(page, () => page.goto("data:text/html,<p>elsewhere</p>"))).rejects.toThrow(
    /navigated during the action/,
  );
});

test("traces an animation that was paused until the action ran it", async ({ page }) => {
  await page.setContent(`<style>
    @keyframes pulse { from { opacity: 0.5 } to { opacity: 1 } }
    #dot { animation: pulse 180ms ease-out paused; }
    #dot.on { animation-play-state: running; }
  </style>
  <div id="dot">dot</div>`);
  const trace = await traceMotion(page, () => page.evaluate(() => document.getElementById("dot")?.classList.add("on")));
  expect(trace.animations).toEqual([
    { target: "div#dot", type: "animation", property: "pulse", duration: 180, delay: 0, easing: "ease-out" },
  ]);
});

test("refuses an animation whose keyframes ease differently", async ({ page }) => {
  await page.setContent(`<style>
    @keyframes swing {
      0% { opacity: 0; animation-timing-function: ease-in; }
      50% { opacity: 0.5; animation-timing-function: ease-out; }
      100% { opacity: 1; }
    }
    #bell.on { animation: swing 300ms; }
  </style>
  <div id="bell">bell</div>`);
  await expect(
    traceMotion(page, () => page.evaluate(() => document.getElementById("bell")?.classList.add("on"))),
  ).rejects.toThrow(/div#bell's swing eases its keyframes differently \(ease-in, ease-out\)/);
});

test("leaves out a transition that began before tracing", async ({ page }) => {
  await page.setContent(`<style>
    #intro { opacity: 0; transition: opacity 400ms ease; }
    #intro.in { opacity: 1; }
  </style>
  <p id="intro">intro</p>`);
  // The transition is made just before tracing starts, and its transitionrun
  // arrives just after, as a queued event would.
  let first = true;
  const racing = {
    waitForTimeout: (timeout: number) => page.waitForTimeout(timeout),
    evaluate: (pageFunction: () => unknown) => {
      if (!first) return page.evaluate(pageFunction);
      first = false;
      return page.evaluate(`(() => {
        const intro = document.getElementById("intro");
        getComputedStyle(intro).opacity;
        intro.classList.add("in");
        getComputedStyle(intro).opacity;
        const result = (${pageFunction.toString()})();
        intro.dispatchEvent(new TransitionEvent("transitionrun", { propertyName: "opacity", bubbles: true }));
        return result;
      })()`);
    },
  };
  const trace = await traceMotion(racing, () => undefined);
  expect(trace.animations).toEqual([]);
});

test("refuses an animation eased on both its timing and its keyframes", async ({ page }) => {
  await page.setContent(`<div id="toast">toast</div>`);
  await expect(
    traceMotion(page, () =>
      page.evaluate(() => {
        document.getElementById("toast")?.animate([{ opacity: 0, easing: "ease-out" }, { opacity: 1 }], {
          duration: 200,
          easing: "ease-in",
        });
      }),
    ),
  ).rejects.toThrow(/div#toast eases both its timing \(ease-in\) and its keyframes \(ease-out\)/);
});

test("leaves out an animation the action made but left paused", async ({ page }) => {
  await page.setContent(`<style>
    @keyframes pulse { from { opacity: 0.5 } to { opacity: 1 } }
    #dot.on { animation: pulse 180ms ease-out paused; }
  </style>
  <div id="dot">dot</div>`);
  const trace = await traceMotion(page, () =>
    page.evaluate(() => {
      document.getElementById("dot")?.classList.add("on");
      document
        .getElementById("dot")
        ?.animate([{ opacity: 0 }, { opacity: 1 }], 200)
        .pause();
    }),
  );
  expect(trace.animations).toEqual([]);
});

test("notes a CSS animation that finished before its animationstart", async ({ page }) => {
  await page.setContent(`<style>
    #led { animation: spin 1s linear, blink 6ms steps(3) 4ms; }
  </style>
  <main data-region="status"><i id="led" data-motion-token="blink">led</i></main>`);
  // With no matching keyframes, the browser cannot race the simulated
  // start event. The declaration still supplies the computed timing for
  // an animation that disappeared from the live list before its event.
  await page.evaluate(() => {
    document.getAnimations = () => [];
  });
  const trace = await traceMotion(page, () =>
    page.evaluate(() => {
      const event = new AnimationEvent("animationstart", { animationName: "blink", bubbles: true });
      document.getElementById("led")?.dispatchEvent(event);
    }),
  );
  expect(trace.animations).toEqual([
    {
      target: "i#led",
      region: "status",
      token: "blink",
      type: "animation",
      property: "blink",
      duration: 6,
      delay: 4,
      easing: "steps(3)",
    },
  ]);
});

test("leaves out a CSS animation that began before tracing and starts after", async ({ page }) => {
  await page.setContent(`<style>
    @keyframes rise { from { opacity: 0 } to { opacity: 1 } }
    #hero.in { animation: rise 200ms ease 60ms; }
  </style>
  <h1 id="hero">hero</h1>`);
  await page.evaluate(() => document.getElementById("hero")?.classList.add("in"));
  const trace = await traceMotion(page, () => undefined, { settle: 150 });
  expect(trace.animations).toEqual([]);
});

test("records an animation's timing at its playback rate", async ({ page }) => {
  await page.setContent(`<div id="drawer">drawer</div>`);
  const trace = await traceMotion(page, () =>
    page.evaluate(() => {
      const drawer = document.getElementById("drawer");
      const animation = drawer?.animate([{ opacity: 0 }, { opacity: 1 }], { duration: 200, delay: 20, easing: "ease" });
      if (animation) animation.playbackRate = 0.5;
    }),
  );
  expect(trace.animations).toEqual([
    { target: "div#drawer", type: "animation", duration: 400, delay: 40, easing: "ease" },
  ]);
});

test("traces an animation held at rate 0 until the action sped it up", async ({ page }) => {
  await page.setContent(`<div id="meter">meter</div>`);
  await page.evaluate(() => {
    const meter = document.getElementById("meter");
    const animation = meter?.animate([{ opacity: 0 }, { opacity: 1 }], { duration: 300, easing: "linear" });
    if (animation) {
      animation.id = "fill";
      animation.playbackRate = 0;
    }
  });
  const trace = await traceMotion(page, () =>
    page.evaluate(() => {
      const fill = document.getAnimations().find((animation) => animation.id === "fill");
      if (fill) fill.playbackRate = 1;
    }),
  );
  expect(trace.animations).toEqual([
    { target: "div#meter", type: "animation", property: "fill", duration: 300, delay: 0, easing: "linear" },
  ]);
});
