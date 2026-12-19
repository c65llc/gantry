// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
//
// gantry.uijig.com: the landing page (src/pages/index.astro), the docs
// (Starlight, from the repository's docs/ by scripts/sync-content.sh), a page
// per lint rule, the example projects' generated pages, the JSON Schemas,
// the blog (website/blog/, at /blog/ with its feed), the release history
// (/releases/ and its feed), the community and licence pages and, under
// /app/, the web app.

import { existsSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { defineConfig } from 'astro/config';
import starlight from '@sagegrouse/docs';
import { agentHead, socialCardHead } from '@uijig/site-kit/head';
import { discovery } from '@uijig/site-kit/integration';
import { agentMarkdown } from '@sagegrouse/astro/agent-markdown';
import starlightBlog from 'starlight-blog';

import { blogSidebar } from './scripts/blog-sidebar.mjs';
import { landingMarkdown, readLanding } from './scripts/landing-markdown.mjs';
import { releases, releasesMarkdown } from './scripts/releases.mjs';

const site = 'https://gantry.uijig.com';
const github = 'https://github.com/c65llc/gantry';
const repoRoot = fileURLToPath(new URL('..', import.meta.url));

// The community pages sync-content.sh makes from the repository's own files,
// in this order; a file the repository does not have has no page.
const community = [
  ['contributing', 'CONTRIBUTING.md'],
  ['security', 'SECURITY.md'],
  ['code-of-conduct', 'CODE_OF_CONDUCT.md'],
]
  .filter(([, file]) => existsSync(`${repoRoot}${file}`))
  .map(([slug]) => slug);

export default defineConfig({
  site,
  trailingSlash: 'always',
  build: {
    // Never inline CSS into <style> tags: every stylesheet ships as a file
    // served from 'self', so the CSP style-src needs no per-build hashes.
    inlineStylesheets: 'never',
  },
  // No asset becomes a data: URL (Vite inlines small ones by default): the
  // CSP's font-src 'self' would refuse a font inlined that way.
  vite: { build: { assetsInlineLimit: 0 } },
  integrations: [
    // The sitemap (with /llms.txt), robots.txt and the discovery check, which
    // fails the build if the /llms.txt links or the JSON-LD graph drift
    // (ui-jig packages/site-kit). Before the docs theme, which then keeps
    // this sitemap instead of adding its own.
    discovery('gantry'),
    starlight({
      plugins: [
        starlightBlog({
          title: 'Gantry blog',
          navigation: 'none',
          authors: {
            c65: { name: 'C65 LLC', url: 'https://github.com/c65llc' },
          },
        }),
      ],
      title: 'Gantry',
      description:
        'Keep design rulings and defects in Git and enforce your cross-platform design process in CI with Gantry.',
      // The brand's lockups (docs/brand/), copied into src/assets/ by sync-content.sh.
      logo: {
        dark: './src/assets/gantry-logo.svg',
        light: './src/assets/gantry-logo-light.svg',
        alt: 'Gantry',
        replacesTitle: true,
      },
      favicon: '/favicon.svg',
      // The not-found page is src/pages/404.astro, a StarlightPage. Starlight's
      // own 404 route looks up a docs entry with the id 404 and warns on every
      // build that there is none; a docs/404.md instead collides with the
      // /[...slug] route and warns too.
      disable404Route: true,
      // The shared uijig docs footer: the default footer, the sibling tools and the C65 credit;
      // the page title with the page's header art above it (@uijig/site-kit docs-art).
      components: { Footer: './src/components/Footer.astro', PageTitle: '@uijig/site-kit/components/ArtPageTitle.astro' },
      // A page with art gets its own link card as og:image (src/route-middleware.ts).
      routeMiddleware: './src/route-middleware.ts',
      social: [
        { icon: 'github', label: 'GitHub', href: github },
        { icon: 'rss', label: 'RSS feed', href: `${site}/blog/rss.xml` },
      ],
      // Pages that live in website/ edit in place; sync-content.sh gives every
      // page synced from the repository an editUrl of its own.
      editLink: { baseUrl: `${github}/edit/main/website/` },
      lastUpdated: false,
      defaultLocale: 'root',
      locales: { root: { label: 'English', lang: 'en' } },
      customCss: [
        // The shared uijig docs theme reads the site tokens, which
        // website/airframe.yaml builds with Gantry's signal-blue accent.
        './src/styles/generated/tokens.css',
        '@uijig/site-kit/styles/docs-theme.css',
        './src/styles/starlight.css',
      ],
      sidebar: [
        {
          label: 'Getting Started',
          items: ['getting-started/install', 'getting-started/first-project', 'getting-started/ci'],
        },
        {
          label: 'Use with agents',
          items: ['get-started', 'command-line', 'skills', 'mcp', 'walkthrough'].map((slug) => `agents/${slug}`),
        },
        // One tutorial per feature of the app (docs/tutorials/), each with
        // screenshots replayed by scripts/tutorial-tours.mjs. Listed by slug:
        // sync-content.sh publishes each page as <slug>/index.md, which
        // autogenerate would show as a group per page.
        {
          label: 'Tutorials',
          items: [
            { label: 'Overview', link: '/tutorials/' },
            ...['ledger', 'rulings', 'amend', 'passes', 'compare', 'defects', 'gates', 'motion'].map((slug) => `tutorials/${slug}`),
          ],
        },
        { label: 'Concepts', items: [{ autogenerate: { directory: 'concepts' } }] },
        { label: 'Reference', items: [{ autogenerate: { directory: 'reference' } }] },
        // One page per lint rule, /rules/<id>/, where every finding's docs link points.
        { label: 'Rules', collapsed: true, items: [{ autogenerate: { directory: 'rules' } }] },
        { label: 'Guides', items: [{ autogenerate: { directory: 'guides' } }] },
        // The pages `gantry generate` writes for each project under examples/.
        { label: 'Examples', collapsed: true, items: [{ autogenerate: { directory: 'examples', collapsed: true } }] },
        // Every post under website/blog/, newest first.
        { label: 'Blog', items: blogSidebar(fileURLToPath(new URL('./blog/', import.meta.url))) },
        ...(community.length > 0 ? [{ label: 'Community', items: community }] : []),
        // The release history (src/pages/releases/), from GitHub at build time.
        { label: 'More', items: [{ label: 'Release history', link: '/releases/' }, { label: 'Web app', link: '/app/' }, 'agpl'] },
      ],
      head: [
        // The social card (ruling site-social-card); sync-content.sh copies it from the site kit.
        ...socialCardHead(site, 'Gantry'),
        // The /llms.txt link, so crawlers and agents find it from every page.
        ...agentHead(),
        { tag: 'link', attrs: { rel: 'apple-touch-icon', href: '/gantry-icon-180.png' } },
        { tag: 'link', attrs: { rel: 'alternate', type: 'application/rss+xml', title: 'Gantry releases', href: `${site}/releases/rss.xml` } },
      ],
    }),
    // Every page is also written as markdown for agents, beside its HTML
    // (page/index.md). The docs come from their markdown source; the
    // landing page and the release history are generated from the data
    // they render. The build fails if a page has none (ruling
    // site-agent-markdown, from ui-jig's site-design). The Worker serves
    // assets only, so an agent reads page/index.md directly.
    agentMarkdown({
      collections: [{ base: 'src/content/docs', layout: 'files', route: (slug) => (slug ? `/${slug}/` : '/') }],
      generate: async () => [
        { route: '/', markdown: landingMarkdown(readLanding(fileURLToPath(new URL('./content/site/landing/index.md', import.meta.url)))) },
        { route: '/releases/', markdown: releasesMarkdown(await releases()) },
      ],
      // The not-found page, the PWA, and the blog's listing pages, which
      // only list posts that each have their own markdown.
      exclude: ['/404', /^\/app(\/|$)/, /^\/blog(\/(tags|authors)\/.*|\/\d+)?$/],
    }),
  ],
});
