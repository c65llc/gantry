# Figma render transport

This CLI-only package reuses the suite's Starboard Figma client design for
authenticated, bounded file metadata and version-pinned PNG export requests.
Its citation boundary is Gantry's canonical `refs.ParseFigmaAddress`, which
also accepts `@figma:` citations. No dependency or runtime provider is required
by the WASM/UI packages.

An API client is constructed from the caller's runtime environment credential.
The CLI groups frames by file, reads metadata once per file, and sends one
deduplicated render request per group. The transport returns a typed rate-limit
delay instead of silently retrying and never follows authenticated redirects.
Render references are opaque, including under JSON and debug formatting.

The anonymous downloader consumes these references without the API credential,
validates public-network destinations and the complete bounded PNG, and returns
the original bytes for the content-addressed evidence writer.
