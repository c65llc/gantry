// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
//
// llms-check.mjs — the site-check step for /llms.txt (src/llms.txt, served
// by src/pages/llms.txt.ts), the plain-text summary for language models
// (https://llmstxt.org). It fails when the built file has drifted from the
// binary it describes:
//
//   - it is there, titled "# <Title>", with no {{placeholder}} left;
//   - its go install command pins the release the site was built for
//     (@latest for a development build);
//   - every command `<tool> --help` lists has its own list item, starting
//     "- `<tool> <usage>`: " with the usage exactly as the help prints it,
//     so a new command or flag shows up here;
//   - every tool `<tool> mcp` serves is there as `<name>(…)`, the read-only
//     ones before the "Write tools" heading and the others after it, and it
//     names no tool the server does not serve;
//   - every link into this site opens a page or file the build wrote (a
//     pattern such as /rules/<id>/ is not a link);
//   - it links the other three sites' llms.txt.

import { execFileSync } from 'node:child_process';
import { existsSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';

const SITES = {
  uijig: 'https://uijig.com',
  starboard: 'https://starboard.uijig.com',
  gantry: 'https://gantry.uijig.com',
  airframe: 'https://airframe.uijig.com',
};
const WRITE_HEADING = 'Write tools (left out by `--read-only`):';

const isFile = (p) => existsSync(p) && statSync(p).isFile();
const escape = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

/** The usage of each command, as `<tool> --help` prints it under "Commands:". */
export function helpCommands(help) {
  const block = help.split(/^Commands:\n/m)[1];
  if (!block) throw new Error('the --help output has no "Commands:" section');
  return block
    .split(/\n\s*\n/)[0]
    .split('\n')
    .map((line) => line.trim().split(/\s{2,}/)[0])
    .filter(Boolean);
}

/** The tools `<tool> mcp` serves, from a tools/list call. */
function mcpTools(bin, rootFlag, repoRoot, readOnly) {
  const input = [
    { jsonrpc: '2.0', id: 1, method: 'initialize', params: { protocolVersion: '2025-06-18', capabilities: {}, clientInfo: { name: 'site-check', version: '1' } } },
    { jsonrpc: '2.0', method: 'notifications/initialized' },
    { jsonrpc: '2.0', id: 2, method: 'tools/list' },
  ].map((m) => JSON.stringify(m)).join('\n') + '\n';
  const args = [rootFlag, repoRoot, 'mcp', ...(readOnly ? ['--read-only'] : [])];
  const out = execFileSync(bin, args, { input, encoding: 'utf8', stdio: ['pipe', 'pipe', 'ignore'] });
  const answer = out.split('\n').filter(Boolean).map((l) => JSON.parse(l)).find((m) => m.id === 2);
  if (!answer?.result?.tools) throw new Error(`${args.join(' ')} answered tools/list with no tools`);
  return answer.result.tools.map((t) => t.name);
}

/** The file a link into the site opens in dist, or undefined when it opens none. */
function distFile(dist, path) {
  const clean = decodeURI(path.replace(/[#?].*$/, ''));
  return clean.endsWith('/') ? join(dist, clean, 'index.html') : join(dist, clean);
}

/**
 * Check dist/llms.txt; call fail(message) for each problem.
 * tool: starboard, gantry or airframe; title: its name; rootFlag: --dir or --root.
 */
export function checkLlms({ dist, bin, tool, title, rootFlag, repoRoot, version, fail }) {
  const file = join(dist, 'llms.txt');
  if (!isFile(file)) {
    fail('/llms.txt is missing: src/pages/llms.txt.ts serves it from src/llms.txt');
    return;
  }
  const text = readFileSync(file, 'utf8');
  if (!text.startsWith(`# ${title}\n`)) fail(`/llms.txt does not start with "# ${title}"`);
  if (/\{\{\w+\}\}/.test(text)) fail(`/llms.txt still has a placeholder: ${/\{\{\w+\}\}/.exec(text)[0]}`);

  const goRef = version === 'dev' ? 'latest' : version;
  const install = `go install github.com/c65llc/${tool}/cmd/${tool}@${goRef}`;
  if (!text.includes(install)) fail(`/llms.txt does not give the install command ${install}`);

  for (const usage of helpCommands(execFileSync(bin, ['--help'], { encoding: 'utf8' }))) {
    if (!text.includes(`\n- \`${tool} ${usage}\`: `)) fail(`/llms.txt does not list \`${tool} ${usage}\` as \`${tool} --help\` prints it`);
  }

  const all = mcpTools(bin, rootFlag, repoRoot, false);
  const reads = new Set(mcpTools(bin, rootFlag, repoRoot, true));
  const at = text.indexOf(WRITE_HEADING);
  if (at < 0) fail(`/llms.txt has no "${WRITE_HEADING}" heading`);
  for (const name of all) {
    const i = text.indexOf(`\`${name}(`);
    if (i < 0) fail(`/llms.txt does not list the MCP tool ${name}`);
    else if (at >= 0 && reads.has(name) !== i < at) fail(`/llms.txt lists the MCP tool ${name} as a ${reads.has(name) ? 'write' : 'read'} tool`);
  }
  for (const [, name] of text.matchAll(new RegExp(`\`(${tool}_\\w+)\\(`, 'g'))) {
    if (!all.includes(name)) fail(`/llms.txt lists ${name}, which \`${tool} mcp\` does not serve`);
  }

  for (const [, path] of text.matchAll(new RegExp(`${escape(SITES[tool])}(/[^\\s)\`]*)`, 'g'))) {
    if (path.includes('<')) continue; // a pattern such as /rules/<id>/, not a page
    if (!isFile(distFile(dist, path))) fail(`/llms.txt links ${SITES[tool]}${path}, which the build did not write`);
  }
  for (const [name, site] of Object.entries(SITES)) {
    if (name !== tool && !text.includes(`${site}/llms.txt`)) fail(`/llms.txt does not link ${site}/llms.txt`);
  }
}
