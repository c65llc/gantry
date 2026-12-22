# Figma evidence implementation

- **Related:** #104
- **Spec:** [Figma render evidence](../specs/2026-12-19-figma-evidence.md)

1. Add failing schema, formatting, lint and shared-model tests for capture and
   Figma provenance. Keep older capture manifests compatible.
2. Extend the existing content-addressed capture writer for validated design
   inputs with version/scale metadata, while preserving its normal capture
   path and error handling. Test batch validation before writing.
3. Reuse the established Figma reference parser and version-pinned render
   approach. Add the native CLI, recorded HTTP test fixtures, documentation and
   display of source identity. Verify generated pages and browser evidence views.
