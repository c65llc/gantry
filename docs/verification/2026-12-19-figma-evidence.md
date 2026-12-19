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
