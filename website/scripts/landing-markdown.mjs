// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
//
// landing-markdown.mjs — the landing page's markdown copy for agents, from
// its content (content/site/landing/index.md), by @uijig/site-kit/landing.

import { landingMarkdown as kitLandingMarkdown, readLanding } from '@uijig/site-kit/landing';

export { readLanding };

/** Markdown for the landing page from its content. */
export const landingMarkdown = (landing) =>
  kitLandingMarkdown(landing, {
    tool: 'gantry',
    next: [
      'Getting started: /getting-started/install/',
      'Use with your agent: /agents/get-started/',
      'Download the desktop app: /#download',
      'Web app: /app/',
      'Every command and MCP tool: /llms.txt',
    ],
  });
