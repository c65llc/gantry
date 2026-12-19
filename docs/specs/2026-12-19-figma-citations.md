# Figma design citations

- **Status:** Proposed
- **Related:** #103, #104, #107; c65llc/starboard#108; c65llc/airframe#149

Gantry records can identify a Figma design node with `@figma:<fileKey>/<nodeId>`.
A file key uses ASCII letters and digits, and a node ID is two decimal strings
separated by a colon. These are opaque identifiers; leading zeros are preserved.
A full Figma HTTPS design or file URL with exactly one `node-id` is the equivalent
address. Normalization follows Starboard's existing offline Figma source parser:
validate the exact Figma host, path and query before retaining only the key and
node ID. Credentials, ambiguous IDs, malformed escapes and other hosts are refused.
No part of this feature calls Figma or needs a credential.

The common citation scanner recognizes the Figma address in ruling, defect and
pass prose, retaining its full offset for editor links and its full spelling for
malformed citations. Code spans remain masked. An explicitly malformed address
produces `ref-unresolved`; successful shape validation does not establish remote
existence. When `figma.files` lists known keys, a reference to another file emits
the info-level `figma-file-unknown` finding. Existing baselines keep their keys
and messages. Ruling `design` entries use the same references, or `@screen:`
citations to committed Starboard comps. Full standalone Figma URLs in explicit
front-matter citation fields normalize to canonical `@figma:` addresses.

Generated ledger, defect and platform pages and the shared web editor render
validated node addresses as links to the fixed Figma HTTPS origin. Other reference
kinds keep their existing navigation. Malformed addresses never become links.
The web, VS Code and desktop clients do not fetch remote content; activating a
link delegates to their existing external-browser navigation boundary.

Rendering Figma evidence, fetching revisions and importing review comments remain
separate dependent issues.
