// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A page whose front matter has `art` shares its own link card
// (public/art/docs/<id>/card.jpg) as og:image and twitter:image; every other
// page keeps the site's social card.
import { defineRouteMiddleware } from "@astrojs/starlight/route-data";
import { withArtHead } from "@uijig/site-kit/docs-art";

export const onRequest = defineRouteMiddleware((context) => {
  withArtHead(context.locals.starlightRoute, "https://gantry.uijig.com");
});
