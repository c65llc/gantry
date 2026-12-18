// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { globSync } from 'node:fs';
import { dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

import { defineConfig, z } from '@sagegrouse/core';

export const landingLocation = 'content/site';
export const landingSchema = z.object({
  title: z.string().min(1),
  description: z.string().min(1),
  hero: z.object({
    firstLine: z.string().min(1),
    secondLine: z.string().min(1),
    emphasis: z.string().min(1),
    summary: z.string().min(1),
    diagramAlt: z.string().min(1),
  }),
  features: z.object({
    title: z.string().min(1),
    records: z.object({ title: z.string().min(1), summary: z.string().min(1) }),
    defects: z.object({ title: z.string().min(1), summary: z.string().min(1) }),
    checks: z.object({ title: z.string().min(1), beforeCommand: z.string().min(1) }),
  }),
  fidelity: z.object({
    title: z.string().min(1),
    emphasis: z.string().min(1),
    summary: z.string().min(1),
    gate: z.object({ title: z.string().min(1), beforeCommand: z.string().min(1) }),
    seen: z.object({ title: z.string().min(1), summary: z.string().min(1) }),
    evidence: z.object({ title: z.string().min(1), beforeCommand: z.string().min(1) }),
    scheduled: z.object({ title: z.string().min(1), summary: z.string().min(1) }),
  }),
  motion: z.object({
    title: z.string().min(1),
    emphasis: z.string().min(1),
    summary: z.string().min(1),
    tokens: z.object({ title: z.string().min(1), beforeCommand: z.string().min(1) }),
    traces: z.object({ title: z.string().min(1), beforeCommand: z.string().min(1) }),
    gestures: z.object({ title: z.string().min(1), summary: z.string().min(1) }),
    review: z.object({ title: z.string().min(1), summary: z.string().min(1) }),
  }),
  app: z.object({
    title: z.string().min(1),
    emphasis: z.string().min(1),
    summary: z.string().min(1),
    shotAlt: z.string().min(1),
    views: z.object({ title: z.string().min(1), summary: z.string().min(1) }),
    agent: z.object({ title: z.string().min(1), summary: z.string().min(1) }),
    desktop: z.object({ title: z.string().min(1), summary: z.string().min(1) }),
    cli: z.object({ title: z.string().min(1), summary: z.string().min(1) }),
  }),
  workflow: z.object({
    title: z.string().min(1),
    emphasis: z.string().min(1),
    summary: z.string().min(1),
  }),
  agents: z.object({
    heading: z.string().min(1),
    lede: z.string().min(1),
    prompts: z.array(z.string().min(1)).min(1),
  }),
});

const docSchema = z.object({
  title: z.string().min(1),
  description: z.string().optional(),
});

const docsRoot = 'src/content/docs';
// Sagegrouse checks one level of entries per location. Register each parent
// of a published entry so nested generated pages are also validated.
const docsDirectory = fileURLToPath(new URL(`${docsRoot}/`, import.meta.url));
const docLocations = new Set(globSync('**/index.md', { cwd: docsDirectory }).map((file) => dirname(dirname(file))));
const docs = Object.fromEntries(
  [...docLocations].map((location) => [
    `docs:${location}`,
    { stages: [], location: location === '.' ? docsRoot : `${docsRoot}/${location}`, schema: docSchema },
  ]),
);

export default defineConfig({
  contentRoot: 'content',
  contentTypes: {
    site: { stages: [], location: landingLocation, schema: landingSchema },
    ...docs,
  },
  adapters: [],
});
