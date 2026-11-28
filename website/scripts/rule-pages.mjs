#!/usr/bin/env node
// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
//
// rule-pages.mjs — write the site's rule pages, src/content/docs/rules/<id>.md,
// from the repository's docs/rules/<id>.md (the pages `gantry explain`
// prints) and the rule list of the built binary (`gantry rules --json`).
// sync-content.sh runs it on every build.
//
// Each page gets:
//   - the title <id>, so the sidebar and the browser tab name the rule as
//     every finding does;
//   - the description: the rule's summary from `gantry rules --json`. The
//     pages of CLI_FINDINGS (below), which `gantry rules` does not list,
//     take the first paragraph of their "What it catches";
//   - an "Edit page" link to its source under docs/rules/;
//   - in place of the page's own "# <id>" heading (Starlight shows the
//     title as the H1), one line with its rung, kind and default severity,
//     as `gantry explain` heads the page.
//
// A rule the binary lists (or a CLI finding) with no page fails the build,
// as does a page that is neither (a stray), and a page whose front matter
// does not name its own file.
//
// Usage: node scripts/rule-pages.mjs [--bin <gantry>] [--out <dir>]
//   --bin defaults to $GANTRY_BIN, else bin/gantry at the repository root.

import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const websiteDir = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const repoRoot = resolve(websiteDir, '..');
const GITHUB = 'https://github.com/c65llc/gantry';

// Findings the CLI reports itself while reading --base, with no lint rule
// behind them (internal/lint's CLIFindings): `gantry rules` does not list
// them, but each finding links its page, so the site publishes one. The one
// list of them: site-check.mjs imports it. A docs/rules page that is neither
// a rule nor one of these fails the build.
export const CLI_FINDINGS = ['base-empty', 'base-unavailable'];

function parseArgs(argv) {
  let bin = process.env.GANTRY_BIN ?? join(repoRoot, 'bin', 'gantry');
  let out = join(websiteDir, 'src', 'content', 'docs', 'rules');
  for (let i = 0; i < argv.length; i += 1) {
    if (argv[i] === '--bin' && argv[i + 1]) bin = resolve(argv[++i]);
    else if (argv[i] === '--out' && argv[i + 1]) out = resolve(argv[++i]);
    else throw new Error(`unknown argument: ${argv[i]}`);
  }
  return { bin, out };
}

/** The YAML double-quoted form of s. */
const quote = (s) => `"${s.replace(/\\/g, '\\\\').replace(/"/g, '\\"')}"`;

/** A docs/rules page's front matter fields and its body. */
export function splitPage(text, file) {
  const m = /^---\n([\s\S]*?)\n---\n([\s\S]*)$/.exec(text.replace(/\r\n/g, '\n'));
  if (!m) throw new Error(`${file}: a rule page opens with front matter`);
  const fields = Object.fromEntries(
    m[1].split('\n').map((line) => {
      const at = line.indexOf(':');
      return [line.slice(0, at).trim(), line.slice(at + 1).trim()];
    }),
  );
  return { fields, body: m[2] };
}

/** The first paragraph under "## What it catches", on one line. */
export function catches(body) {
  const at = body.search(/^## What it catches$/m);
  if (at < 0) return '';
  const rest = body.slice(at).replace(/^## What it catches\n+/, '');
  return rest.split(/\n\s*\n|\n##/)[0].replace(/\s+/g, ' ').trim();
}

/** The site's page for one rule. */
export function rulePage(id, text, summary) {
  const { fields, body } = splitPage(text, `${id}.md`);
  if (fields.id !== id) throw new Error(`docs/rules/${id}.md: its front matter names ${fields.id}, not ${id}`);
  const description = summary ?? catches(body);
  if (!description) throw new Error(`docs/rules/${id}.md: no summary from gantry rules, and no "What it catches" paragraph`);
  const rest = body.replace(/^\s*# [^\n]*\n+/, '');
  return [
    '---',
    `title: ${id}`,
    `description: ${quote(description)}`,
    `editUrl: ${GITHUB}/edit/main/docs/rules/${id}.md`,
    '---',
    '',
    `Rung \`${fields.rung}\` · ${fields.kind} · default \`${fields.default}\``,
    '',
    rest,
  ].join('\n');
}

/** Writes the rule pages for src (docs/rules) into out, from bin's rule list. */
export function writeRulePages({ bin, out, src = join(repoRoot, 'docs', 'rules') }) {
  if (!existsSync(bin)) throw new Error(`${bin} does not exist: run make build first (the rule pages take their summaries from it)`);
  const listed = JSON.parse(execFileSync(bin, ['rules', '--json'], { encoding: 'utf8' })).rules;
  const summaries = new Map(listed.map((r) => [r.id, r.summary]));
  const pages = readdirSync(src)
    .filter((f) => f.endsWith('.md'))
    .map((f) => f.slice(0, -3))
    .sort();
  const missing = [...summaries.keys(), ...CLI_FINDINGS].filter((id) => !pages.includes(id));
  if (missing.length > 0) throw new Error(`${missing.join(', ')}: no page under docs/rules/ (gantry rules lists it, or it is a CLI finding)`);
  const stray = pages.filter((id) => !summaries.has(id) && !CLI_FINDINGS.includes(id));
  if (stray.length > 0) {
    throw new Error(
      `docs/rules/${stray.join('.md, docs/rules/')}.md: not a rule \`gantry rules\` lists, nor a CLI finding (CLI_FINDINGS); ` +
        'remove the page, or add the finding to CLI_FINDINGS in website/scripts/rule-pages.mjs',
    );
  }
  rmSync(out, { recursive: true, force: true });
  mkdirSync(out, { recursive: true });
  for (const id of pages) {
    writeFileSync(join(out, `${id}.md`), rulePage(id, readFileSync(join(src, `${id}.md`), 'utf8'), summaries.get(id)));
  }
  return { pages: pages.length, listed: summaries.size };
}

function main() {
  const { pages, listed } = writeRulePages(parseArgs(process.argv.slice(2)));
  console.log(`[rule-pages] ${pages} rule page(s), ${listed} with the summary gantry rules gives`);
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    main();
  } catch (error) {
    console.error(`[rule-pages] ${error.message}`);
    process.exit(1);
  }
}
