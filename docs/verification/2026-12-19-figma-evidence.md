# Figma evidence verification

- **Related:** #104
- **Status:** Provenance model

The legacy capture source remains optional in the manifest. New design frames
require a Figma file key, canonical node ID and exact version, with an optional
render scale. Red/green regressions exercise accepted and rejected manifests,
canonical formatting, citation lint, the shared model and evidence listing (both
text and JSON). The focused record, format, lint, CLI and core test packages
passed. The worker regression loads the same manifest through the WASM bridge.

The content-addressed design writer, native render transport, generated pages
and user-facing evidence displays are subsequent layers. No Figma account or
live render was exercised in this layer.

The review of the provenance layer exposed that a design render carrying
an optional platform could satisfy the historical shipped-unseen rule.
A failing-first lint regression now verifies both a ruling moving to ruled
and a screen moving to shipped still require actual runtime captures.
A design frame can still be cited in an amendment and explicit and legacy
capture sources still satisfy the existing requirements.
