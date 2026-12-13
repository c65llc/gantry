---
id: site-agent-markdown
noun: Markdown for agents
status: ruled
owner: system
cells:
  web: "Every page has a markdown copy beside it (page/index.md), served at the page's own URL to requests that prefer text/markdown. The build fails when a page has no markdown. /llms.txt is the site's own curated index and may stay hand-written."
assertions:
  - {kind: ui-test, ref: "every page has its markdown copy", platform: web}
---

The markdown comes from Sagegrouse (@sagegrouse/astro agentMarkdown and
serveAgentMarkdown), from the page's own source, never converted back from
HTML. Cloudflare's Markdown for Agents is not needed.
