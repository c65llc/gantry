// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
//
// releases.mjs — the release history the site shows at /releases/ and in
// /releases/rss.xml: every published GitHub release of the repository
// (drafts left out), newest first, each linking to its release on GitHub.
//
// It is read from the GitHub REST API once per build, with GITHUB_TOKEN (or
// GH_TOKEN) when set: site.yml passes the workflow's read-only token, so the
// list is current whenever publish.yml builds the site for a new release.
// The notes are GitHub's own rendering of the release body (body_html),
// trimmed to plain markup by cleanNotes: no class, id, style or data-*
// attributes, and headings moved down one level (h2 to h3) so they sit under the
// release's own heading.
//
// RELEASES_JSON names a file of API-shaped releases to use instead of the
// network (scripts/releases.test.mjs, offline builds). When the API cannot be
// reached the build fails under CI; elsewhere it warns and shows an empty
// history, so a local build works offline.

import { readFileSync } from 'node:fs';

export const REPO = 'c65llc/gantry';
export const RELEASES_URL = `https://github.com/${REPO}/releases`;

const KEEP = new Set(['href', 'src', 'alt', 'title', 'colspan', 'rowspan']);

/** GitHub's rendered release notes as plain markup, headings demoted one level. */
export function cleanNotes(html) {
  if (!html) return '';
  return html
    .replace(/<(\/?)h([1-6])\b/gi, (_, slash, level) => `<${slash}h${Math.min(Number(level) + 1, 6)}`)
    .replace(/<([a-z][a-z0-9]*)\b([^>]*)>/gi, (_, tag, attrs) => {
      const kept = [];
      for (const m of attrs.matchAll(/([a-zA-Z_:][-a-zA-Z0-9_:.]*)\s*=\s*("[^"]*"|'[^']*')/g)) {
        if (KEEP.has(m[1].toLowerCase())) kept.push(`${m[1].toLowerCase()}=${m[2]}`);
      }
      const selfClosing = /\/\s*$/.test(attrs) ? ' /' : '';
      return `<${tag.toLowerCase()}${kept.length ? ' ' + kept.join(' ') : ''}${selfClosing}>`;
    })
    .trim();
}

/** One API release as the site uses it. */
export function toRelease(r) {
  return {
    tag: r.tag_name,
    name: r.name?.trim() || r.tag_name,
    url: r.html_url,
    date: new Date(r.published_at ?? r.created_at),
    prerelease: r.prerelease === true,
    notes: cleanNotes(r.body_html ?? ''),
    body: (r.body ?? '').trim(),
  };
}

/** Published releases, newest first. */
export function normalize(list) {
  return list
    .filter((r) => !r.draft && (r.published_at || r.created_at))
    .map(toRelease)
    .sort((a, b) => b.date.getTime() - a.date.getTime() || b.tag.localeCompare(a.tag));
}

async function fetchAll(env) {
  const token = env.GITHUB_TOKEN || env.GH_TOKEN;
  const headers = {
    // full: body (the notes' markdown, for the agents' copy) and body_html.
    Accept: 'application/vnd.github.full+json',
    'User-Agent': 'uijig-site-build',
    'X-GitHub-Api-Version': '2022-11-28',
    ...(token ? { Authorization: `Bearer ${token}` } : {}),
  };
  const all = [];
  for (let page = 1; page <= 10; page += 1) {
    const res = await fetch(`https://api.github.com/repos/${REPO}/releases?per_page=100&page=${page}`, { headers });
    if (!res.ok) throw new Error(`GitHub releases API: HTTP ${res.status} ${res.statusText}`);
    const batch = await res.json();
    all.push(...batch);
    if (batch.length < 100) break;
  }
  return all;
}

/**
 * /releases/ as markdown for agents (astro.config.mjs, agentMarkdown's
 * generate): each release's heading, date and link, then its notes as
 * written on GitHub.
 */
export function releasesMarkdown(list) {
  const day = new Intl.DateTimeFormat('en', { dateStyle: 'long', timeZone: 'UTC' });
  const head = [
    '---',
    'title: "Release history"',
    'description: "Every Gantry release, newest first, with its notes and a link to its downloads on GitHub."',
    '---',
    '',
    '# Release history',
    '',
    `Every published release of Gantry, newest first. Downloads, checksums and installers are on each release's GitHub page. Feed: /releases/rss.xml.`,
  ];
  if (list.length === 0) head.push('', `The release list could not be loaded for this build. See ${RELEASES_URL}.`);
  const items = list.map((r) =>
    [`## ${r.name}`, '', `${day.format(r.date)}${r.prerelease ? ' (pre-release)' : ''}: ${r.url}`, ...(r.body ? ['', r.body] : [])].join('\n'),
  );
  return [head.join('\n'), ...items].join('\n\n') + '\n';
}

let cached;

/** The release history, fetched once per build. */
export function releases(env = process.env) {
  cached ??= (async () => {
    if (env.RELEASES_JSON) return normalize(JSON.parse(readFileSync(env.RELEASES_JSON, 'utf8')));
    try {
      return normalize(await fetchAll(env));
    } catch (error) {
      if (env.CI) throw error;
      console.warn(`[releases] ${error.message}: the release history is empty in this build`);
      return [];
    }
  })();
  return cached;
}
