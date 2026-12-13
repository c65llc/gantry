# Existing ruling answer and cell authoring

- **Status:** Active
- **Related:** #132; c65llc/corten#35

The existing amendment UI records history without changing the current answer or
platform cells. Extend the existing `amend` operation additively with optional
`body` and `cells` fields. Omission preserves current content; an explicit body
string replaces the displayed Markdown body. Each named cell update may set its
`default` and named `apps` values. A null app value removes that override, restoring
inheritance; omitted platform/app/default values remain unchanged. The existing
ruling source grammar stays string or `{default, apps}`. Empty/unknown target
platforms, unknown app assignments and blank answers in a cell are refused with a
named input and next step. A missing platform needs a nonblank default before it
can receive an override. Empty Markdown bodies remain valid.

The pure core receives files and the date. It returns the normative edit and
amendment as one file result or nothing on failure; no host I/O or ambient clock.
Preserve comments, profile metadata, unrelated cells/apps and body sections that
are not explicitly edited. Existing inherited/vendor read-only guards apply.
Existing metadata-only amend requests and CLI output stay compatible.

The UI design extends Amend this ruling with the full current Markdown answer and
native labelled textareas for configured platform defaults and app overrides.
Show inherited default values and a named reset control for existing app overrides.
Send only changed values. Preview shows the combined diff; save/reopen, stale reads
and failed writes use the existing atomic/retained-save path. Inherited rulings
remain read-only. No new dependencies or private project vocabulary are needed.

Delivery is two focused layers: consumer-tested core/typed boundary first, then UI
and actual WASM/host round trips. The first layer does not claim the UI gap closed.

Content controls must compose updates from the latest draft. Batched metadata,
body, platform and app edits must not replace one another with a rendered
snapshot. Creating an app override in the same batch as a platform-default edit
uses the updated default. Capture native event values before queued updates.
