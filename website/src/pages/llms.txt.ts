// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
//
// /llms.txt: src/llms.txt, the site's plain-text summary for language models
// (https://llmstxt.org), with the release the site was built for filled in.
// @uijig/site-kit/checks/llms.mjs (run by site-check.mjs) holds it to the binary.

import type { APIRoute } from 'astro';

import built from '../generated/version.json';
import template from '../llms.txt?raw';

export const GET: APIRoute = () => {
  const version: string = built.version;
  const released = version !== 'dev';
  const body = template
    .replaceAll('{{goRef}}', released ? version : 'latest')
    .replaceAll('{{release}}', released ? version : 'as built from its main branch (a development build)');
  return new Response(body, { headers: { 'Content-Type': 'text/plain; charset=utf-8' } });
};
