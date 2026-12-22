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
//      served as application/wasm;
//   6. the set of /rules/<id>/ pages is exactly the rules `gantry rules
//      --json` lists (the CLI's base-empty and base-unavailable among them),
//      no more and no fewer; each page is titled by its ID and described by
//      the rule's summary; every rule's docs URL is its page; and the base
//      URL the binary links (internal/diag's docsBase, and the one
//      docs/rules/pages.go names) is the site's /rules/;
//   7. /schema/v1/<kind>.json is byte for byte internal/schema/<kind>.schema.json
//      and what `gantry schema <kind>` prints, for every schema, and each
//      one's $id is its own URL;
//   8. the web app is at /app/ (index.html and its service worker), without
//      Vite's build metadata or source maps, and /app/* sends the app's own
//      CSP, only: the site's policy is detached, every directive of the CSP
//      meta tag in /app/index.html is in the header with the same sources,
//      and the header has no other directive but frame-ancestors, base-uri,
//      object-src and form-action, which a meta tag cannot carry;
//   9. every page `gantry generate` writes for an example project is
//      published at /examples/<name>/<page>/.
//
// /llms.txt, last, is held to the binary by @uijig/site-kit/checks/llms.mjs: its
// install command, every command and flag, every MCP tool and its links.
//
// Usage, from the repository root after `make build` and the site build:
//   node website/scripts/site-check.mjs [--dist <dir>] [--bin <gantry>]

import { execFileSync } from 'node:child_process';
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

import { checkLlms } from '@uijig/site-kit/checks/llms.mjs';
import { siteVersion } from './version.mjs';

const SITE = 'https://gantry.uijig.com';
const GITHUB = 'https://github.com/c65llc/gantry';
const websiteDir = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const repoRoot = resolve(websiteDir, '..');

function parseArgs(argv) {
  let dist = join(websiteDir, 'dist');
  // The gantry binary the site documents: its rules and its schemas.
  let bin = process.env.GANTRY_BIN ?? join(repoRoot, 'bin', 'gantry');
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
const BRAND_AT_ROOT = ['favicon.svg', 'gantry-icon.svg', 'gantry-icon-180.png', 'gantry-logo.svg', 'gantry-diagram.svg'];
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
  for (const hidden of ['specs', 'superpowers', 'brand', 'releasing']) {
    if (existsSync(join(dist, hidden))) fail(`/${hidden}/ is published: the site publishes only docs/{getting-started,concepts,reference,guides,rules}`);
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
  const rules = headerRules(dist);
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
  // The app allows no third-party origin but, in connect-src only, the AI
  // providers its Agent panel calls with the user's own key.
  const agentOrigins = new Set(['https://api.anthropic.com', 'https://api.openai.com', 'https://openrouter.ai', 'http://localhost:*', 'http://127.0.0.1:*']);
  const appConnect = app ? (/connect-src [^;]*/.exec(app)?.[0] ?? '') : '';
  for (const origin of agentOrigins) if (app && !appConnect.includes(origin)) fail(`/app/* CSP lacks ${origin} in connect-src, which the Agent panel calls`);
  // Live demos: uijig.com frames the app and the app reads its example
  // projects from there (web/app/src/demo.ts); nothing else may frame it.
  const demoOrigin = 'https://uijig.com';
  const appFrame = app ? (/frame-ancestors [^;]*/.exec(app)?.[0] ?? '') : '';
  if (app && !appConnect.includes(demoOrigin)) fail(`/app/* CSP lacks ${demoOrigin} in connect-src, where ?demo= reads its example`);
  if (app && appFrame !== `frame-ancestors 'self' ${demoOrigin}`) fail(`/app/* CSP must have frame-ancestors 'self' ${demoOrigin}, so only the walkthroughs embed it; has: ${appFrame}`);
  if (!(rules.get('/app/*') ?? []).includes('! X-Frame-Options')) fail('/app/* does not detach X-Frame-Options, which stops uijig.com embedding the app');
  for (const l of [site, app].filter(Boolean)) {
    const extra = l.match(/https?:\/\/[^\s;]+/g) ?? [];
    for (const origin of extra) {
      if (l === app ? !((agentOrigins.has(origin) && appConnect.includes(origin)) || origin === demoOrigin) : !/^https:\/\/(static\.)?cloudflareinsights\.com$/.test(origin)) {
        fail(`CSP allows ${origin}: ${l === app ? "the app allows only the Agent panel's providers, in connect-src, and uijig.com for live demos" : 'the site allows only Cloudflare Web Analytics'}`);
      }
    }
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


/** A page's <title> less " | Gantry", and its meta description, decoded. */
function pageMeta(file) {
  const html = readFileSync(file, 'utf8');
  const title = /<title>([^<]*)<\/title>/.exec(html)?.[1] ?? '';
  const description = /<meta name="description" content="([^"]*)"/.exec(html)?.[1] ?? '';
  // Attribute and title text: entities decoded, nothing stripped (a summary
  // may hold "<id>", which Astro writes unescaped there).
  const decode = (t) => t.replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&quot;/g, '"').replace(/&#39;/g, "'").replace(/&amp;/g, '&');
  return { title: decode(title).replace(/ \| Gantry$/, ''), description: decode(description) };
}

function checkRules(dist, bin) {
  const out = JSON.parse(execFileSync(bin, ['rules', '--json'], { encoding: 'utf8' }));
  const ids = new Set(out.rules.map((r) => r.id));
  if (ids.size === 0) fail('`gantry rules --json` listed no rules');
  for (const r of out.rules) {
    if (r.docs !== `${SITE}/rules/${r.id}/`) fail(`rule ${r.id}: docs URL ${r.docs} is not ${SITE}/rules/${r.id}/`);
  }
  const want = ids;
  const rulesDir = join(dist, 'rules');
  const pages = new Set(isDir(rulesDir) ? readdirSync(rulesDir).filter((d) => isFile(join(rulesDir, d, 'index.html'))) : []);
  for (const id of want) if (!pages.has(id)) fail(`rule ${id} has no page at /rules/${id}/`);
  for (const page of pages) if (!want.has(page)) fail(`/rules/${page}/ is not a rule \`gantry rules\` lists`);
  for (const r of out.rules) {
    const file = join(rulesDir, r.id, 'index.html');
    if (!isFile(file)) continue;
    const { title, description } = pageMeta(file);
    if (title !== r.id) fail(`/rules/${r.id}/ is titled "${title}", not its ID`);
    if (description !== r.summary) fail(`/rules/${r.id}/'s description is not the summary \`gantry rules\` gives: "${description}"`);
  }
  // The base URL the binary links every finding to, and the one the rule
  // pages' package documents, is the site's /rules/.
  const diag = readFileSync(join(repoRoot, 'internal', 'diag', 'diag.go'), 'utf8');
  const docsBase = /docsBase\s*=\s*"([^"]+)"/.exec(diag)?.[1];
  if (docsBase !== `${SITE}/rules/`) fail(`internal/diag's docsBase is ${docsBase}, not ${SITE}/rules/`);
  const pagesGo = readFileSync(join(repoRoot, 'docs', 'rules', 'pages.go'), 'utf8');
  const named = [...pagesGo.matchAll(/(?:https:\/\/)?([a-z0-9.-]+\.[a-z]+)(\/rules\/)<id>\//g)].map((m) => `https://${m[1]}${m[2]}`);
  if (named.length === 0) fail('docs/rules/pages.go names no <host>/rules/<id>/ URL');
  for (const url of named) if (url !== `${SITE}/rules/`) fail(`docs/rules/pages.go names ${url}<id>/, not ${SITE}/rules/<id>/`);
}

function checkSchemas(dist, bin) {
  const src = join(repoRoot, 'internal', 'schema');
  const kinds = readdirSync(src).filter((f) => f.endsWith('.schema.json')).map((f) => f.slice(0, -'.schema.json'.length));
  if (kinds.length === 0) fail('no schema under internal/schema/');
  for (const kind of kinds) {
    const served = join(dist, 'schema', 'v1', `${kind}.json`);
    if (!isFile(served)) {
      fail(`missing /schema/v1/${kind}.json: the schema's $id URL would not resolve`);
      continue;
    }
    const got = readFileSync(served);
    if (!got.equals(readFileSync(join(src, `${kind}.schema.json`)))) fail(`/schema/v1/${kind}.json differs from internal/schema/${kind}.schema.json`);
    if (!execFileSync(bin, ['schema', kind]).equals(got)) fail(`/schema/v1/${kind}.json differs from \`gantry schema ${kind}\``);
    let id;
    try {
      id = JSON.parse(got.toString('utf8')).$id;
    } catch (error) {
      fail(`/schema/v1/${kind}.json is not JSON: ${error.message}`);
      continue;
    }
    if (id !== `${SITE}/schema/v1/${kind}.json`) fail(`/schema/v1/${kind}.json has $id ${id}, not its own URL`);
  }
  const published = isDir(join(dist, 'schema', 'v1')) ? readdirSync(join(dist, 'schema', 'v1')) : [];
  for (const f of published) if (!kinds.includes(f.replace(/\.json$/, ''))) fail(`/schema/v1/${f} is published, with no internal/schema/ source`);
}

// The directives a CSP meta tag cannot carry, so /app/*'s header adds them
// to the app's own policy; any other directive must be the app's.
const HEADER_ONLY = ['frame-ancestors', 'base-uri', 'object-src', 'form-action'];

/** A CSP as a map of directive to its sources, hashes left out. */
function directives(policy) {
  const out = new Map();
  for (const part of policy.split(';')) {
    const [name, ...sources] = part.trim().split(/\s+/);
    if (name) out.set(name, sources.filter((s) => !/^'sha(256|384|512)-/.test(s)).sort().join(' '));
  }
  return out;
}

function checkApp(dist, rules) {
  const app = join(dist, 'app');
  if (!isFile(join(app, 'index.html'))) {
    fail('the web app is missing: no /app/index.html');
    return;
  }
  if (!isFile(join(app, 'sw.js'))) fail('the web app has no service worker at /app/sw.js');
  if (existsSync(join(app, '.vite'))) fail('/app/.vite is published: sync-content must leave out web/app/dist/.vite');
  for (const f of walkFiles(app)) if (f.endsWith('.map')) fail(`source map published: ${f.slice(dist.length)}`);
  const meta = /<meta http-equiv="Content-Security-Policy" content="([^"]*)"/.exec(readFileSync(join(app, 'index.html'), 'utf8'))?.[1];
  if (!meta) {
    fail("/app/index.html carries no CSP meta tag: the app's build writes one");
    return;
  }
  const appRule = rules.get('/app/*') ?? [];
  if (!appRule.includes('! Content-Security-Policy')) fail("/app/* does not detach the site's Content-Security-Policy: /app/ would be under both policies");
  const header = appRule.find((l) => l.startsWith('Content-Security-Policy:'));
  if (!header) return;
  // Both ways: every directive of the app's meta is in the header with the
  // same sources (a widened one fails), and the header adds only what a
  // meta tag cannot carry (HEADER_ONLY).
  const have = directives(header.slice('Content-Security-Policy:'.length));
  const want = directives(meta);
  for (const [name, sources] of want) {
    if (have.get(name) !== sources) fail(`/app/* CSP ${name} is "${have.get(name) ?? '(absent)'}", not the app's "${sources}"`);
  }
  for (const name of have.keys()) {
    if (!want.has(name) && !HEADER_ONLY.includes(name)) fail(`/app/* CSP has ${name}, which the app's own CSP (its meta tag) does not`);
  }
  const site = (rules.get('/*') ?? []).find((l) => l.startsWith('Content-Security-Policy:')) ?? '';
  if (/blob:/.test(site)) fail('the /* CSP allows blob:, which only the app needs');
}

function checkExamples(dist) {
  let count = 0;
  for (const name of readdirSync(join(repoRoot, 'examples'))) {
    const config = join(repoRoot, 'examples', name, 'gantry.yaml');
    if (!isFile(config)) continue;
    const content = /^content:\s*["']?([^"'\s]+)/m.exec(readFileSync(config, 'utf8'))?.[1] ?? 'docs/design';
    const generated = join(repoRoot, 'examples', name, content, 'generated');
    if (!isDir(generated)) continue;
    for (const f of walkFiles(generated).filter((x) => x.endsWith('.md'))) {
      const page = f.slice(generated.length + 1, -'.md'.length);
      count += 1;
      if (!isFile(join(dist, 'examples', name, page, 'index.html'))) fail(`example ${name}: its generated ${page}.md has no page at /examples/${name}/${page}/`);
    }
  }
  if (count === 0) fail('no example project has generated pages to publish');
}

/** dist/_headers as a map of URL pattern to its header lines. */
function headerRules(dist) {
  const rules = new Map();
  const path = join(dist, '_headers');
  if (!isFile(path)) return rules;
  let current;
  for (const line of readFileSync(path, 'utf8').split('\n')) {
    if (line.startsWith('#') || line.trim() === '') continue;
    if (!/^\s/.test(line)) {
      current = line.trim();
      rules.set(current, []);
    } else if (current) {
      rules.get(current).push(line.trim());
    }
  }
  return rules;
}

function main() {
  const { dist, bin } = parseArgs(process.argv.slice(2));
  if (!isDir(dist)) throw new Error(`${dist} does not exist: build the site first (cd website && pnpm build)`);
  if (!isFile(bin)) throw new Error(`${bin} does not exist: run make build first`);
  checkVersion(dist);
  checkBrand(dist);
  checkDocs(dist);
  checkCommunity(dist);
  checkHeaders(dist);
  checkLlms({ dist, bin, tool: 'gantry', title: 'Gantry', rootFlag: '--dir', repoRoot, version: siteVersion().version, fail });
  checkRules(dist, bin);
  checkSchemas(dist, bin);
  checkApp(dist, headerRules(dist));
  checkExamples(dist);
  if (failures.length > 0) {
    console.error(`site-check: ${failures.length} problem(s):\n  ${failures.join('\n  ')}`);
    process.exit(1);
  }
  console.log(`site-check: the version (${siteVersion().version}), the brand assets, the docs sections, the rule pages, the schemas, /app/ and its CSP, the examples, the community and licence pages and _headers all match.`);
}

try {
  main();
} catch (error) {
  console.error(`site-check: ${error.message}`);
  process.exit(1);
}
