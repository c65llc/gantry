# Penpot citation and evidence provider

- Related: #107, #108, c65llc/starboard#112.
- Recorded protocol: [Penpot 2.20.0](https://github.com/c65llc/starboard/blob/main/docs/specs/2026-12-12-penpot.md).

Preserve existing Figma citations and evidence manifests while providing a
shared offline design reference identity. The new `@penpot:<file>/<shape>`
citation names two UUIDs in the configured Penpot instance. A copied workspace
board URL also identifies its page, retained in an optional
`@penpot:<file>/<shape>#<page>` suffix so formatting does not lose the page
needed to navigate to a board outside the default page. Accept the current
2.20 query route and the older workspace fragment route. A canonical browser
link uses the current route with its page ID when known. Resolve unknown pages
from the source file during a subsequent rendering operation.

The instance is a validated HTTPS origin (explicit loopback HTTP supports the
tested local installation), with no user information, query or fragment.
Canonical identifiers are lower-case UUIDs. Parse and compare origins
before any provider call; reject ambiguous routes, repeated query keys and
unknown parameters, and use corrective errors without printing private values.
The offline reference model never reads credentials or performs a request.

The subsequent provider layers configure `penpot.baseUrl` and known file IDs,
normalize complete design URLs in format and lint, generate links to the
configured instance, and store real PNG evidence with provider provenance.
Use the verified PAT RPC and separate session render boundaries from the
Starboard protocol specification; offline lint remains offline.
