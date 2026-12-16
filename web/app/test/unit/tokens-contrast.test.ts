// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The chrome's contrast, from the token contract Airframe builds for the
// app (design-system/generated/tokens.json, web/app/airframe.yaml), in
// light and dark: text labels hold 4.5:1 on every chrome surface, a
// selected row's label too (its translucent fill composited over the
// sidebar, which Airframe's invariants cannot stack), and the status
// glyphs 3:1 (WCAG 1.4.11).
// Structural chrome is achromatic. The desktop ruling permits hue for
// app glyphs, status, and canvas focus (@ruling:chrome-no-accent).

import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

/** luminance is the WCAG relative luminance of a #rrggbb colour. */
function luminance(hex: string): number {
  const [r = 1, g = 1, b = 1] = [1, 3, 5].map((i) => {
    const c = parseInt(hex.slice(i, i + 2), 16) / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/** contrast is the WCAG contrast ratio of two #rrggbb colours, from 1 to 21. */
function contrast(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x) as [number, number];
  return (hi + 0.05) / (lo + 0.05);
}

/** cssHex is an oklch() colour (L in %) as #rrggbb, gamut-clamped. */
function cssHex(value: string): string {
  const m = /^oklch\(\s*([\d.]+)%\s+([\d.]+)\s+([\d.]+)\s*\)$/i.exec(value.trim());
  if (!m) throw new Error(`not oklch: ${value}`);
  const l = Number(m[1]) / 100;
  const c = Number(m[2]);
  const h = (Number(m[3]) * Math.PI) / 180;
  const a = c * Math.cos(h);
  const b = c * Math.sin(h);
  const l_ = (l + 0.3963377774 * a + 0.2158037573 * b) ** 3;
  const m_ = (l - 0.1055613458 * a - 0.0638541728 * b) ** 3;
  const s_ = (l - 0.0894841775 * a - 1.291485548 * b) ** 3;
  const linear = [
    4.0767416621 * l_ - 3.3077115913 * m_ + 0.2309699292 * s_,
    -1.2684380046 * l_ + 2.6097574011 * m_ - 0.3413193965 * s_,
    -0.0041960863 * l_ - 0.7034186147 * m_ + 1.707614701 * s_,
  ];
  return `#${linear
    .map((x) => {
      const v = Math.min(1, Math.max(0, x));
      const srgb = v <= 0.0031308 ? 12.92 * v : 1.055 * v ** (1 / 2.4) - 0.055;
      return Math.round(srgb * 255)
        .toString(16)
        .padStart(2, "0");
    })
    .join("")}`;
}

interface Colour {
  colorSpace: string;
  components: [number, number, number];
  alpha?: number;
}
interface Token {
  type: string;
  value: unknown;
  modes?: Record<string, unknown>;
}

const contract = JSON.parse(
  readFileSync(join(dirname(fileURLToPath(import.meta.url)), "../../design-system/generated/tokens.json"), "utf8"),
) as { tokens: Record<string, Token> };

type Appearance = "light" | "dark";

/** colour is a token's colour in an appearance. */
function colour(name: string, appearance: Appearance): Colour {
  const t = contract.tokens[name];
  if (!t || t.type !== "color") throw new Error(`${name} is not a colour token`);
  const v = (appearance === "dark" ? (t.modes?.["appearance:dark"] ?? t.value) : t.value) as Colour;
  if (v.colorSpace !== "oklch") throw new Error(`${name} is not OKLCH`);
  return v;
}

/** opaque is a colour as #rrggbb, composited over under (itself #rrggbb) when translucent. */
function opaque(c: Colour, under = "#ffffff"): string {
  const [l, ch, h] = c.components;
  const hex = cssHex(`oklch(${l * 100}% ${ch} ${h})`);
  const a = c.alpha ?? 1;
  if (a === 1) return hex;
  const mix = (i: number) =>
    Math.round(parseInt(hex.slice(i, i + 2), 16) * a + parseInt(under.slice(i, i + 2), 16) * (1 - a))
      .toString(16)
      .padStart(2, "0");
  return `#${mix(1)}${mix(3)}${mix(5)}`;
}

/** on is fg's contrast against the stack of backgrounds, bottom first, in an appearance. */
function on(fg: string, stack: string[], appearance: Appearance): number {
  let under = "#ffffff";
  for (const bg of stack) under = opaque(colour(bg, appearance), under);
  return contrast(opaque(colour(fg, appearance), under), under);
}

const APPEARANCES: Appearance[] = ["light", "dark"];
const APP_GLYPHS = ["starboard", "gantry", "airframe"];
const DESKTOP_HUE_ROLES = new Set([
  ...APP_GLYPHS.flatMap(name => [`${name}-glyph`, `suite-glyph-${name}`]),
  "canvas-focus",
  "focus-canvas",
]);
const STATUS_HUE_ROLES = /^(status-|suite-status-|red-|orange-|amber-|(?:pass|warning|failure)-(?:glyph|text)$)/;
const SURFACES = [["bg-window"], ["bg-sidebar"], ["bg-toolbar"], ["bg-control"], ["bg-sidebar", "fill-selected"], ["bg-window", "fill-selected"], ["bg-sidebar", "fill-hover"]];

describe("chrome contrast", () => {
  for (const appearance of APPEARANCES) {
    for (const stack of SURFACES) {
      for (const fg of ["label-primary", "label-secondary"]) {
        it(`${appearance}: ${fg} on ${stack.join(" + ")} is at least 4.5:1`, () => {
          expect(on(fg, stack, appearance)).toBeGreaterThanOrEqual(4.5);
        });
      }
    }
    it(`${appearance}: the primary button's label is at least 4.5:1 on the neutral accent`, () => {
      expect(on("on-accent", ["accent"], appearance)).toBeGreaterThanOrEqual(4.5);
    });
    for (const fg of ["status-error", "status-warn"]) {
      for (const bg of ["bg-window", "bg-canvas"]) {
        it(`${appearance}: ${fg} is at least 3:1 against ${bg}`, () => {
          expect(on(fg, [bg], appearance)).toBeGreaterThanOrEqual(3);
        });
      }
    }
  }

  it("reads OKLCH greys as the proposal's hex", () => {
    expect(opaque(colour("bg-sidebar", "light"))).toBe("#f4f4f4");
    expect(opaque(colour("bg-window", "dark"))).toBe("#1e1e1e");
  });

  for (const app of APP_GLYPHS) {
    it(`desktop: the ${app} glyph is at least 3:1 on the suite panel`, () => {
      expect(on(`suite-glyph-${app}`, ["suite-surface-panel"], "dark")).toBeGreaterThanOrEqual(3);
    });
  }

  it("keeps structural chrome achromatic", () => {
    for (const [name, t] of Object.entries(contract.tokens)) {
      if (t.type !== "color" || STATUS_HUE_ROLES.test(name) || DESKTOP_HUE_ROLES.has(name)) continue;
      for (const appearance of APPEARANCES) expect(colour(name, appearance).components[1], `${name} (${appearance})`).toBeLessThan(0.02);
    }
  });
});
