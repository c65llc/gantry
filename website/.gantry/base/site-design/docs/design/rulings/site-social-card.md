---
id: site-social-card
noun: Social card
status: ruled
owner: system
cells:
  web: "Every page names a 1200 by 630 social card (og:image, twitter:card summary_large_image) drawn from the @widget:social-card: the tool mark, its name, its tagline and its address, on midnight."
assertions:
  - {kind: ui-test, ref: "every page has a 1200 by 630 social card", platform: web}
---

The cards are marketing material: they live in ui-jig's site-design
marketing folder and each site copies its own at build.
