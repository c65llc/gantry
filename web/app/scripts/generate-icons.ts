// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Renders the PWA's PNG icons from the site's brand SVGs (site/assets/)
// with Playwright's Chromium, and copies those SVGs into public/. The
// output is committed; run `pnpm icons` again only when the brand changes.

import { copyFileSync, mkdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { chromium } from "@playwright/test";

const brand = new URL("../../../site/assets/", import.meta.url);
const pub = new URL("../public/", import.meta.url);
const icons = new URL("icons/", pub);

for (const name of ["favicon.svg", "gantry-mark.svg", "gantry-icon.svg"]) {
  copyFileSync(new URL(name, brand), new URL(name, pub));
}
mkdirSync(icons, { recursive: true });

const tile = readFileSync(new URL("gantry-icon.svg", brand), "utf8");
const mark = readFileSync(new URL("gantry-mark.svg", brand), "utf8");
const midnight = "#101e30";

// Each icon: its size, the SVG drawn, and how much of it the SVG fills.
// The plain icons are the rounded tile; maskable and Apple icons are
// full-bleed Midnight with the mark inside the safe zone.
const targets: { file: string; size: number; svg: string; fill: number; bleed: boolean }[] = [
  { file: "icon-192.png", size: 192, svg: tile, fill: 1, bleed: false },
  { file: "icon-512.png", size: 512, svg: tile, fill: 1, bleed: false },
  { file: "icon-maskable-512.png", size: 512, svg: mark, fill: 0.62, bleed: true },
  { file: "apple-touch-icon.png", size: 180, svg: mark, fill: 0.76, bleed: true },
];

const browser = await chromium.launch();
try {
  for (const t of targets) {
    const page = await browser.newPage({ viewport: { width: t.size, height: t.size } });
    const inner = Math.round(t.size * t.fill);
    await page.setContent(
      `<html><body style="margin:0;display:grid;place-items:center;width:${t.size}px;height:${t.size}px;` +
        `background:${t.bleed ? midnight : "transparent"}">` +
        `<div style="width:${inner}px;height:${inner}px">${t.svg.replace("<svg ", `<svg width="${inner}" height="${inner}" `)}</div>` +
        `</body></html>`,
    );
    await page.screenshot({ path: fileURLToPath(new URL(t.file, icons)), omitBackground: !t.bleed });
    await page.close();
  }
} finally {
  await browser.close();
}
console.log("wrote", targets.map((t) => `public/icons/${t.file}`).join(", "));
