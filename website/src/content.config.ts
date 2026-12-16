// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The docs collection: Starlight's pages, synced from docs/, website/blog/
// and the repository's community and licence files by scripts/sync-content.sh. The
// i18n collection is Starlight's own, for UI strings: src/content/i18n/en.json
// overrides none (it is {}), and exists so Starlight does not warn on every
// build that the collection is missing or empty.

import { defineCollection } from "astro:content";
import { glob } from "astro/loaders";
import { z } from "astro/zod";
import { docsLoader, i18nLoader } from "@sagegrouse/docs/loaders";
import { docsSchema, i18nSchema } from "@sagegrouse/docs/schema";
import { blogSchema } from "starlight-blog/schema";
import { artSchema } from "@uijig/site-kit/docs-art";

import { landingLocation, landingSchema } from "../sagegrouse.config";

export const collections = {
  site: defineCollection({
    loader: glob({ base: landingLocation, pattern: "*/index.md" }),
    // Astro 7 uses Zod 4. Validate against Sagegrouse 0.1's Zod 3 schema
    // through a transform so both read paths share the same contract.
    schema: z.unknown().transform((data, context) => {
      const parsed = landingSchema.safeParse(data);
      if (parsed.success) return parsed.data;
      for (const issue of parsed.error.issues) {
        context.addIssue({ code: "custom", path: issue.path, message: issue.message });
      }
      return z.NEVER;
    }),
  }),
  // The blog's posts (website/blog/, synced to docs/blog/) add starlight-blog's front matter;
  // `art` names the screenshot a page's header, thumbnail and link card are drawn from
  // (@uijig/site-kit/docs-art; scripts/content-art.mjs draws them).
  docs: defineCollection({
    loader: docsLoader(),
    schema: docsSchema({ extend: (context) => blogSchema(context).extend({ art: artSchema(z).optional() }) }),
  }),
  i18n: defineCollection({ loader: i18nLoader(), schema: i18nSchema() }),
};
