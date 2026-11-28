// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The docs collection: Starlight's pages, synced from docs/ and the
// repository's community and licence files by scripts/sync-content.sh. The
// i18n collection is Starlight's own, for UI strings: src/content/i18n/en.json
// overrides none (it is {}), and exists so Starlight does not warn on every
// build that the collection is missing or empty.

import { defineCollection } from "astro:content";
import { docsLoader, i18nLoader } from "@astrojs/starlight/loaders";
import { docsSchema, i18nSchema } from "@astrojs/starlight/schema";

export const collections = {
  docs: defineCollection({ loader: docsLoader(), schema: docsSchema() }),
  i18n: defineCollection({ loader: i18nLoader(), schema: i18nSchema() }),
};
