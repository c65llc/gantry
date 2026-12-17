// gantry-motion.d.mts, written by `gantry motion-helper --types`: the types
// of gantry-motion.mjs, for a TypeScript test suite. Keep it beside that
// file, with the same name.

/** The trace format version this helper writes. */
export declare const TRACE_VERSION: 1;

/** One animation the action started. Times are in milliseconds. */
export interface TraceAnimation {
  /** The element it played on, such as button.checkout or div#sheet::before. */
  target: string;
  /** The nearest data-region. */
  region?: string;
  /** The nearest data-motion-token: the transition token it should play. */
  token?: string;
  type: "transition" | "animation";
  /** A transition's property, or an animation's name. */
  property?: string;
  duration: number;
  delay: number;
  /** A CSS easing function, such as ease or cubic-bezier(0.2, 0, 0, 1). */
  easing: string;
}

/** A version 1 motion trace, for gantry evidence add --kind trace. */
export interface Trace {
  version: 1;
  reducedMotion: boolean;
  screen?: string;
  state?: string;
  animations: TraceAnimation[];
}

export interface TraceOptions {
  /** The Starboard screen on show. */
  screen?: string;
  /** The Starboard state of that screen. */
  state?: string;
  /** How long to wait after the action for animations to start, in milliseconds (default 100). */
  settle?: number;
}

/** What traceMotion needs of a Playwright Page. */
export interface TracePage {
  evaluate(pageFunction: () => unknown): Promise<unknown>;
  waitForTimeout(timeout: number): Promise<void>;
}

/** Run action in page and return a trace of the animations it starts. */
export declare function traceMotion(
  page: TracePage,
  action: () => unknown,
  options?: TraceOptions,
): Promise<Trace>;
