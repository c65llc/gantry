// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
import { expect, test } from '@playwright/test';

test('the home visual replays once and the toolkit connects all three apps', async ({ page }) => {
  await page.goto('/');
  const visual = page.locator('[data-home-visual]');
  await expect(visual).toHaveClass(/is-playing/);
  await expect(visual).not.toHaveClass(/is-playing/, { timeout: 5000 });
  await page.mouse.move(0, 0);
  await visual.hover();
  await expect(visual).toHaveClass(/is-playing/);
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await expect(visual).not.toHaveClass(/is-playing/);
  const toolkit = page.getByRole('region', { name: /connect.*toolkit/ });
  for (const name of ['airframe', 'starboard', 'gantry']) {
    const link = toolkit.locator(`a[href="https://${name}.uijig.com/"]`);
    await expect(link).toBeVisible();
    await link.focus();
    await expect(link).toBeFocused();
  }
  await expect(toolkit.locator('.is-current')).toHaveCount(1);
  await expect(page.locator('[data-home-visual] img')).not.toHaveCount(0);
  expect(await page.locator('[data-home-visual] img').evaluateAll(images => images.every(image => (image as HTMLImageElement).naturalWidth > 0))).toBe(true);
});

test('the narrow-phone caption stays readable below the evidence', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 800 });
  await page.goto('/');
  const caption = await page.locator('[data-home-visual] .under-editor').boundingBox();
  const evidence = await page.locator('[data-home-visual] .evidence-card').boundingBox();
  expect(caption).not.toBeNull();
  expect(evidence).not.toBeNull();
  expect(caption!.width).toBeGreaterThanOrEqual(240);
  expect(caption!.y).toBeGreaterThan(evidence!.y + evidence!.height);
});
