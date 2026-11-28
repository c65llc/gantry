#!/usr/bin/env node
// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
//
// site-check.mjs — fail when the built site (website/dist) has drifted from
// the repository it documents:
//
//   1. the release the site shows is the one scripts/version.mjs gives: the
//      landing page's quick start names it in its bar (data-site-version),
//      its install command ends in @<version> (@latest for a development
//      build), and its download link opens that release; and, for a
//      release, every pinned version in the docs that pin one (the
//      Action's `version:`, `cmd/gantry@`, `release download` and `v=`) is
//      that release;
//   2. the brand assets are published from docs/brand/ byte for byte: the
//      favicon, the Apple touch icon, the lockup and the diagram at the
//      site root, both fonts (self-hosted under /_astro/, where both
//      stylesheets point) with their OFL licences under /fonts/, and the
//      docs show the brand's dark and light lockups;
//   3. the docs sections are published (one page of each, at least) and
//      nothing else from docs/ is: no specs, plans or brand README;
//   4. the community pages, /contributing/, /security/ and
//      /code-of-conduct/, are published exactly when the repository has
//      CONTRIBUTING.md, SECURITY.md and CODE_OF_CONDUCT.md, each with an
//      "Edit page" link to its file; the licence page /agpl/ always is;
//   5. _headers is rendered (no placeholder left), /app/* allows what the
//      web app needs ('wasm-unsafe-eval', worker-src 'self'), and *.wasm is
//      served as application/wasm.
//
// Usage, from the repository root after the site build:
//   node website/scripts/site-check.mjs [--dist <dir>] [--bin <gantry>]

import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

import { siteVersion } from './version.mjs';

const GITHUB = 'https://github.com/c65llc/gantry';
const websiteDir = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const repoRoot = resolve(websiteDir, '..');

function parseArgs(argv) {
  let dist = join(websiteDir, 'dist');
  // The gantry binary to compare the site with. No check uses it yet (the
  // rule pages will), so it is optional: given, it must exist.
  let bin = process.env.GANTRY_BIN;
  for (let i = 0; i < argv.length; i += 1) {
    if (argv[i] === '--dist' && argv[i + 1]) dist = resolve(argv[++i]);
    else if (argv[i] === '--bin' && argv[i + 1]) bin = resolve(argv[++i]);
    else throw new Error(`unknown argument: ${argv[i]}`);
  }
  return { dist, bin };
}

const failures = [];
const fail = (msg) => failures.push(msg);
const isDir = (p) => existsSync(p) && statSync(p).isDirectory();
const isFile = (p) => existsSync(p) && statSync(p).isFile();

function walkFiles(dir, out = []) {
  for (const e of readdirSync(dir, { withFileTypes: true })) {
    const full = join(dir, e.name);
    if (e.isDirectory()) walkFiles(full, out);
    else out.push(full);
  }
  return out;
}

// The page's text: a block element (a code block's lines among them) starts
// a new line, an inline one (a token's span) joins its neighbours.
const decodeText = (html) =>
  html
    .replace(/<\/?(?:div|p|li|pre|br|tr|td|th|h[1-6])\b[^>]*>/gi, '\n')
    .replace(/<[^>]*>/g, '')
    .replace(/&lt;/g, '<')
    .replace(/&gt;/g, '>')
    .replace(/&quot;/g, '"')
    .replace(/&#39;/g, "'")
    .replace(/&amp;/g, '&');

/** The pages whose pins name the release: every version pin they carry, by kind. */
const PINS = [
  ['version:', /\bversion: (v\d+\.\d+\.\d+)\b/g, (v) => v],
  ['cmd/gantry@', /\bcmd\/gantry@(v\d+\.\d+\.\d+)\b/g, (v) => v],
  ['release download', /\brelease download (v\d+\.\d+\.\d+)\b/g, (v) => v],
  ['v=', /\bv=(\d+\.\d+\.\d+)\b/g, (v) => `v${v}`],
];
const PINNED_PAGES = ['getting-started/install', 'getting-started/ci', 'reference/github-action'];

function checkVersion(dist) {
  const { version } = siteVersion();
  const released = version !== 'dev';
  const home = readFileSync(join(dist, 'index.html'), 'utf8');

  const label = /<span data-site-version="([^"]*)"[^>]*>([^<]*)<\/span>/.exec(home);
  if (!label) fail('the landing page has no release label (data-site-version)');
  else {
    if (label[1] !== version) fail(`the landing page was built for ${label[1]}, but the version is ${version}`);
    if (decodeText(label[2]).trim() !== version) fail(`the landing page's release label reads "${label[2]}", not "${version}"`);
  }

  const goRef = released ? version : 'latest';
  const install = /<code[^>]*data-install[^>]*>([\s\S]*?)<\/code>/.exec(home);
  if (!install) fail('the landing page has no install command (data-install)');
  else if (decodeText(install[1]).trim() !== `go install github.com/c65llc/gantry/cmd/gantry@${goRef}`)
    fail(`the landing page's install command reads "${decodeText(install[1])}", not go install …/cmd/gantry@${goRef}`);

  const download = released ? `${GITHUB}/releases/tag/${version}` : `${GITHUB}/releases/latest`;
  if (!home.includes(`href="${download}"`)) fail(`the landing page's download link does not open ${download}`);

  for (const page of PINNED_PAGES) {
    const file = join(dist, page, 'index.html');
    if (!isFile(file)) {
      fail(`/${page}/ is missing: it carries the pinned release`);
      continue;
    }
    const text = decodeText(readFileSync(file, 'utf8'));
    const pins = PINS.flatMap(([kind, re, norm]) => [...text.matchAll(re)].map((m) => [kind, norm(m[1])]));
    if (pins.length === 0) fail(`/${page}/ pins no release`);
    if (!released) continue;
    for (const [kind, pin] of pins) if (pin !== version) fail(`/${page}/ pins ${kind} ${pin}, not ${version}`);
  }
}

// docs/brand/ files published at the site root, byte for byte.
const BRAND_AT_ROOT = ['favicon.svg', 'gantry-icon-180.png', 'gantry-logo.svg', 'gantry-diagram.svg'];
const FONTS = ['inter', 'jetbrains-mono'];

function checkBrand(dist) {
  const brand = join(repoRoot, 'docs', 'brand');
  for (const name of BRAND_AT_ROOT) {
    const served = join(dist, name);
    if (!isFile(served)) fail(`/${name} is missing: sync-content.sh copies it from docs/brand/`);
    else if (!readFileSync(served).equals(readFileSync(join(brand, name)))) fail(`/${name} differs from docs/brand/${name}`);
  }
  const astro = join(dist, '_astro');
  const bundled = isDir(astro) ? walkFiles(astro).filter((f) => f.endsWith('.woff2')).map((f) => readFileSync(f)) : [];
  const css = isDir(astro) ? walkFiles(astro).filter((f) => f.endsWith('.css')).map((f) => readFileSync(f, 'utf8')).join('\n') : '';
  for (const font of FONTS) {
    const want = readFileSync(join(brand, `${font}.woff2`));
    if (!bundled.some((b) => b.equals(want))) fail(`docs/brand/${font}.woff2 is not published under /_astro/: the site must self-host the brand's font`);
    const licence = join(dist, 'fonts', `${font}-OFL.txt`);
    if (!isFile(licence) || !readFileSync(licence).equals(readFileSync(join(brand, `${font}-OFL.txt`)))) fail(`/fonts/${font}-OFL.txt is missing or differs from docs/brand/`);
  }
  for (const family of ['Inter', 'JetBrains Mono']) {
    // The minifier may drop the quotes around a family name.
    if (!new RegExp(`@font-face\\s*\\{[^}]*font-family:\\s*["']?${family}["']?\\s*[;}]`).test(css)) fail(`no stylesheet declares an @font-face for ${family}`);
  }
  // The docs show the brand's lockups: the dark one and the light one.
  const page = join(dist, 'getting-started', 'install', 'index.html');
  if (isFile(page)) {
    const html = readFileSync(page, 'utf8');
    const logos = [...html.matchAll(/<img[^>]*class="[^"]*(light|dark):sl-hidden[^"]*"[^>]*src="([^"]+)"/g)];
    const lockups = new Map([
      ['gantry-logo.svg', false],
      ['gantry-logo-light.svg', false],
    ]);
    for (const [, , src] of logos) {
      const file = join(dist, src);
      if (!isFile(file)) continue;
      const bytes = readFileSync(file);
      for (const name of lockups.keys()) if (bytes.equals(readFileSync(join(brand, name)))) lockups.set(name, true);
    }
    for (const [name, shown] of lockups) if (!shown) fail(`the docs do not show docs/brand/${name} as their logo`);
  }
}

// One page from each section sync-content.sh publishes.
const SECTION_PAGES = ['getting-started/install', 'concepts/rulings-and-cells', 'reference/github-action', 'guides/agents'];

function checkDocs(dist) {
  for (const page of SECTION_PAGES) if (!isFile(join(dist, page, 'index.html'))) fail(`/${page}/ is missing`);
  for (const hidden of ['specs', 'superpowers', 'brand', 'rules', 'releasing']) {
    if (existsSync(join(dist, hidden))) fail(`/${hidden}/ is published: the site publishes only docs/{getting-started,concepts,reference,guides}`);
  }
}

// The community pages and the repository files sync-content.sh makes them from.
const COMMUNITY = { contributing: 'CONTRIBUTING.md', security: 'SECURITY.md', 'code-of-conduct': 'CODE_OF_CONDUCT.md' };

function checkCommunity(dist) {
  for (const [slug, file] of Object.entries(COMMUNITY)) {
    const page = join(dist, slug, 'index.html');
    const source = isFile(join(repoRoot, file));
    if (!source) {
      if (isFile(page)) fail(`/${slug}/ is published, but the repository has no ${file}`);
      continue;
    }
    if (!isFile(page)) {
      fail(`/${slug}/ is missing: sync-content.sh publishes ${file} there`);
      continue;
    }
    const edit = `${GITHUB}/edit/main/${file}`;
    if (!readFileSync(page, 'utf8').includes(`href="${edit}"`)) fail(`/${slug}/ has no "Edit page" link to ${file}`);
  }
  const agpl = join(dist, 'agpl', 'index.html');
  if (!isFile(agpl)) fail('/agpl/ is missing: sync-content.sh publishes the licence there');
  else if (!readFileSync(agpl, 'utf8').includes('GNU AFFERO GENERAL PUBLIC LICENSE')) fail('/agpl/ does not carry the LICENSE text');
}

function checkHeaders(dist) {
  const path = join(dist, '_headers');
  if (!isFile(path)) {
    fail('dist/_headers is missing');
    return;
  }
  const text = readFileSync(path, 'utf8');
  const rules = new Map();
  let current;
  for (const line of text.split('\n')) {
    if (line.startsWith('#') || line.trim() === '') continue;
    if (!/^\s/.test(line)) {
      current = line.trim();
      rules.set(current, []);
    } else if (current) {
      rules.get(current).push(line.trim());
    }
  }
  for (const [pattern, lines] of rules) {
    for (const l of lines) if (l.includes('__CSP_')) fail(`_headers ${pattern}: placeholder left unrendered`);
  }
  const csp = (pattern) => (rules.get(pattern) ?? []).find((l) => l.startsWith('Content-Security-Policy:'));
  const site = csp('/*');
  const app = csp('/app/*');
  if (!site) fail('_headers has no Content-Security-Policy for /*');
  if (!app) fail('_headers has no Content-Security-Policy for /app/*');
  if (app && !/script-src [^;]*'wasm-unsafe-eval'/.test(app)) fail("/app/* CSP lacks 'wasm-unsafe-eval' in script-src");
  if (app && !/worker-src 'self'/.test(app)) fail("/app/* CSP lacks worker-src 'self'");
  if (site && /worker-src/.test(site)) fail('the /* CSP must not carry worker-src: only /app/* runs workers');
  // Cloudflare Web Analytics: the site's pages allow its beacon; the app
  // allows nothing third-party and asks Cloudflare not to add the beacon.
  if (site && !/script-src [^;]*https:\/\/static\.cloudflareinsights\.com/.test(site)) fail("/* CSP does not allow Cloudflare's beacon (https://static.cloudflareinsights.com) in script-src");
  if (site && !/connect-src [^;]*https:\/\/cloudflareinsights\.com/.test(site)) fail("/* CSP does not allow Cloudflare's reports (https://cloudflareinsights.com) in connect-src");
  for (const l of [site, app].filter(Boolean)) {
    const extra = l.match(/https?:\/\/[^\s;]+/g) ?? [];
    for (const origin of extra) if (l === app || !/^https:\/\/(static\.)?cloudflareinsights\.com$/.test(origin)) fail(`CSP allows ${origin}: ${l === app ? 'the app allows no third-party origin' : 'the site allows only Cloudflare Web Analytics'}`);
  }
  if (!(rules.get('/app/*') ?? []).some((l) => /^Cache-Control:.*\bno-transform\b/.test(l))) fail('/app/* lacks Cache-Control: no-transform, which keeps Cloudflare from adding its beacon to the app');
  for (const l of [site, app].filter(Boolean)) {
    const scriptSrc = /script-src[^;]*/.exec(l)?.[0] ?? '';
    const styleSrc = /style-src [^;]*/.exec(l)?.[0] ?? '';
    if (/'unsafe-inline'|'unsafe-eval'/.test(scriptSrc + styleSrc)) fail(`CSP relaxed with unsafe-inline/unsafe-eval: ${l}`);
  }
  const wasm = rules.get('/*.wasm') ?? [];
  if (!wasm.includes('Content-Type: application/wasm')) fail('_headers does not serve *.wasm as application/wasm');
}

function main() {
  const { dist, bin } = parseArgs(process.argv.slice(2));
  if (!isDir(dist)) throw new Error(`${dist} does not exist: build the site first (cd website && pnpm build)`);
  if (bin !== undefined && !isFile(bin)) throw new Error(`${bin} does not exist: run make build first`);
  checkVersion(dist);
  checkBrand(dist);
  checkDocs(dist);
  checkCommunity(dist);
  checkHeaders(dist);
  if (failures.length > 0) {
    console.error(`site-check: ${failures.length} problem(s):\n  ${failures.join('\n  ')}`);
    process.exit(1);
  }
  console.log(`site-check: the version (${siteVersion().version}), the brand assets, the docs sections, the community and licence pages and _headers all match.`);
}

try {
  main();
} catch (error) {
  console.error(`site-check: ${error.message}`);
  process.exit(1);
}
