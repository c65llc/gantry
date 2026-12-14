// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
//
// releases.mjs — the release history the site shows at /releases/ and in
// /releases/rss.xml, from @uijig/site-kit/releases: every published GitHub
// release of the repository, newest first, read once per build (with
// GITHUB_TOKEN when set; RELEASES_JSON names an offline fixture).

import { releaseHistory } from '@uijig/site-kit/releases';

export const { REPO, RELEASES_URL, releases, releasesMarkdown } = releaseHistory({
  repo: 'c65llc/gantry',
  title: 'Gantry',
});
