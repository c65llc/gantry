import {
  markdownCandidatesForRequestPath
} from "./chunk-GPFV6EMO.js";

// src/agent-markdown/serve.ts
var DEFAULT_CONTENT_SIGNAL = "ai-train=yes, search=yes, ai-input=yes";
var MARKDOWN_CONTENT_TYPE = "text/markdown; charset=utf-8";
function qualityOf(accept, mediaType) {
  for (const part of accept.split(",")) {
    const [type, ...parameters] = part.split(";").map((piece) => piece.trim().toLowerCase());
    if (type !== mediaType) continue;
    const q = parameters.find((parameter) => parameter.startsWith("q="));
    const value = q ? Number(q.slice(2)) : 1;
    return Number.isNaN(value) ? 1 : value;
  }
  return void 0;
}
function prefersMarkdown(accept) {
  if (!accept) return false;
  const markdown = qualityOf(accept, "text/markdown");
  if (markdown === void 0 || markdown <= 0) return false;
  const html = qualityOf(accept, "text/html");
  return html === void 0 || markdown >= html;
}
function withVaryAccept(response) {
  const result = new Response(response.body, response);
  const vary = result.headers.get("vary");
  if (!vary) result.headers.set("vary", "Accept");
  else if (!vary.toLowerCase().split(",").some((value) => value.trim() === "accept")) {
    result.headers.set("vary", `${vary}, Accept`);
  }
  return result;
}
function asMarkdown(response, options) {
  const result = new Response(response.body, response);
  result.headers.set("content-type", MARKDOWN_CONTENT_TYPE);
  const signal = options.contentSignal ?? DEFAULT_CONTENT_SIGNAL;
  if (signal !== false) result.headers.set("content-signal", signal);
  return result;
}
async function serveAgentMarkdown(request, assets, options = {}) {
  if (request.method !== "GET" && request.method !== "HEAD") return assets.fetch(request);
  const url = new URL(request.url);
  if (url.pathname.endsWith(".md")) {
    const response = await assets.fetch(request);
    return response.ok ? asMarkdown(response, options) : response;
  }
  const candidates = markdownCandidatesForRequestPath(url.pathname);
  if (candidates.length === 0) return assets.fetch(request);
  if (prefersMarkdown(request.headers.get("accept"))) {
    for (const candidate of candidates) {
      const markdownUrl = new URL(candidate, url);
      const response = await assets.fetch(
        new Request(markdownUrl, { method: request.method, headers: request.headers })
      );
      if (response.ok) return withVaryAccept(asMarkdown(response, options));
    }
  }
  return withVaryAccept(await assets.fetch(request));
}
export {
  prefersMarkdown,
  serveAgentMarkdown
};
//# sourceMappingURL=worker.js.map