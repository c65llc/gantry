// src/agent-markdown/routes.ts
function normalizeRoute(path) {
  const withLeading = path.startsWith("/") ? path : `/${path}`;
  const trimmed = withLeading.replace(/\/+$/, "");
  return trimmed === "" ? "/" : trimmed;
}
function toPosix(path) {
  return path.replace(/\\/g, "/");
}
function routeForHtmlFile(relativePath) {
  const posix = toPosix(relativePath);
  if (posix === "index.html" || posix.endsWith("/index.html")) {
    return normalizeRoute(posix.slice(0, -"index.html".length));
  }
  return normalizeRoute(posix.replace(/\.html$/, ""));
}
function markdownFileForHtmlFile(relativePath) {
  return toPosix(relativePath).replace(/\.html$/, ".md");
}
function routeForHandwrittenFile(relativePath) {
  const posix = toPosix(relativePath).replace(/\.md$/, "");
  if (posix === "index" || posix.endsWith("/index")) {
    return normalizeRoute(posix.slice(0, -"index".length));
  }
  return normalizeRoute(posix);
}
function markdownCandidatesForRequestPath(pathname) {
  if (pathname.endsWith("/")) return [`${pathname}index.md`];
  if (pathname.endsWith(".html")) return [pathname.replace(/\.html$/, ".md")];
  const lastSegment = pathname.slice(pathname.lastIndexOf("/") + 1);
  if (lastSegment.includes(".")) return [];
  return [`${pathname}/index.md`, `${pathname}.md`];
}

export {
  normalizeRoute,
  routeForHtmlFile,
  markdownFileForHtmlFile,
  routeForHandwrittenFile,
  markdownCandidatesForRequestPath
};
//# sourceMappingURL=chunk-GPFV6EMO.js.map