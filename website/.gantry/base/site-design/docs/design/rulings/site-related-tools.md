---
id: site-related-tools
noun: Related tools
status: ruled
owner: system
cells:
  web: "The landing page's related-tools block names all three tools: the current one is marked (aria-current page), the other two link to their sites. Each tool's own accent appears only on its own card."
assertions:
  - {kind: ui-test, ref: "the related tools mark this tool and link the other two", platform: web}
---

The @widget:related-tools block and the @widget:site-footer are the only
places a site shows another tool's colour.
