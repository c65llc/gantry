// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Renders the brand and PWA icons with Playwright's Chromium. Run
// `pnpm icons` after changing the SVGs in docs/brand/.

import { copyFileSync, mkdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { chromium } from "@playwright/test";

const brand = new URL("../../../docs/brand/", import.meta.url);
const pub = new URL("../public/", import.meta.url);
const icons = new URL("icons/", pub);

for (const name of ["favicon.svg", "gantry-mark.svg"]) {
  copyFileSync(new URL(name, brand), new URL(name, pub));
}
mkdirSync(icons, { recursive: true });

const tile = readFileSync(new URL("gantry-icon.svg", brand), "utf8");
const midnight = "#101e30";

// Maskable and Apple icons are full-bleed Midnight, which hides the tile's own
// corners; the maskable one shrinks the tile to keep the glyph in the safe zone.
const targets: { path: URL; size: number; fill: number; bleed: boolean }[] = [
  { path: new URL("icon-192.png", icons), size: 192, fill: 1, bleed: false },
  { path: new URL("icon-512.png", icons), size: 512, fill: 1, bleed: false },
  { path: new URL("icon-maskable-512.png", icons), size: 512, fill: 0.86, bleed: true },
  { path: new URL("apple-touch-icon.png", icons), size: 180, fill: 1, bleed: true },
  { path: new URL("gantry-icon-1024.png", brand), size: 1024, fill: 1, bleed: false },
];

copyFileSync(new URL("gantry-icon.svg", brand), new URL("gantry-icon.svg", pub));

const browser = await chromium.launch();
try {
  for (const { path, size, fill, bleed } of targets) {
    const inner = size * fill;
    const page = await browser.newPage({ viewport: { width: size, height: size } });
    await page.setContent(
      `<html><body style="margin:0;display:grid;place-items:center;width:${size}px;height:${size}px;background:${bleed ? midnight : "transparent"}">` +
        tile.replace("<svg ", `<svg width="${inner}" height="${inner}" `) +
        `</body></html>`,
    );
    await page.screenshot({ path: fileURLToPath(path), omitBackground: !bleed });
    await page.close();
  }
} finally {
  await browser.close();
}
copyFileSync(new URL("apple-touch-icon.png", icons), new URL("gantry-icon-180.png", brand));
console.log("Updated brand and web app icons.");
