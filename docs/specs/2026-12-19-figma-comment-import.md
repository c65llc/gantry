# Figma tagged comment import

- **Related:** #105, #103, #104

Each imported root Figma comment becomes one Gantry defect with immutable
`source: figma-comment:<id>`. The provider's opaque comment ID is bounded and
restricted to letters, digits, underscores and hyphens; no user identity or
credential is part of the source marker. Existing records without `source`
remain valid, and formatting, model and query paths preserve a supplied marker.
The planner consults all defects (including closed and wontfix) before allocating
new IDs; an existing source is skipped. Duplicate source markers are reported as
ambiguous rather than filing another defect.

The native command selects tagged, unresolved top-level comments, with an
optional date/filter, and includes their replies in chronological order. Author
identity is reduced to the display handle; email and profile URLs are discarded
at the transport boundary. The first message line supplies the title; quoted
comment text remains inert Markdown. A valid node pin becomes a canonical
`@figma:` citation. Matching ruled design citations provide defect rulings;
otherwise scaffold the proposed stub needed by `unruled`. A requested frame
uses the version-pinned Figma evidence writer. An unpinned comment remains
importable with a recorded reason and an unruled stub if needed.

Dry-run displays a stable plan before any project write. The MCP write path
uses existing preview and approval/version checks. Native HTTP is explicit and
bounded; `FIGMA_TOKEN` never enters output or repository files. Posting a defect
ID reply is optional and happens only on the user's explicit `--reply`, after the
matching local defect commits. An inaccessible reply is reported without
undoing the committed defect. Resolution stays a design-side action until the
provider documents a supported API for it.

Sources: [Figma comments API](https://developers.figma.com/docs/rest-api/comments-endpoints/),
[comment properties](https://developers.figma.com/docs/rest-api/comments-types/),
[user fields](https://developers.figma.com/docs/rest-api/users-types/).
