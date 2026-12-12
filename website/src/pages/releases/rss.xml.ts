// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
//
// /releases/rss.xml: the release history (scripts/releases.mjs) as RSS, each
// item linking to its release on GitHub.

import rss from '@astrojs/rss';
import type { APIRoute } from 'astro';

import { releases } from '../../../scripts/releases.mjs';

export const GET: APIRoute = async ({ site }) =>
  rss({
    title: 'Gantry releases',
    description: 'Every Gantry release, with its notes, linking to its downloads on GitHub.',
    site: site!,
    trailingSlash: true,
    items: (await releases()).map((r) => ({
      title: `Gantry ${r.name}`,
      link: r.url,
      pubDate: r.date,
      content: r.notes || undefined,
      categories: r.prerelease ? ['pre-release'] : ['release'],
    })),
  });
