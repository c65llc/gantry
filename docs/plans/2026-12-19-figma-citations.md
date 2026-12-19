# Figma citations delivery plan

- **Related:** #103
- **Spec:** [Figma design citations](../specs/2026-12-19-figma-citations.md)

1. Implement and test one pure address parser and canonical HTTPS URL generator,
   align its URL validation with Starboard, and extend reference scanning without
   changing any existing kind's spelling or offsets.
2. Add the ruling `design` field and optional configured file list to their
   schema, loader, canonical format and lint paths. Validate design and other
   citations by shape. Register the new info rule and its self-test. Verify
   existing baselines and generated records without changing their expectations.
3. Expose validated web links through the shared model and page renderers.
   Connect the editor and native hosts to existing external navigation paths and
   verify the rendered links with browser and embedded tests. No network calls
   are added by parsing, linting, formatting or rendering.

Each mergeable layer needs its failing-first tests, complete local gate, current
head automated review and passing protected CI. Close #103 only after the
complete behavior is merged.
