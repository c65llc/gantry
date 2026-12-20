# Sketch frame citations and render receipts

- **Related:** #118, #107, c65llc/airframe#167

Identify a committed document with a project-relative `.sketch` path and a
case-sensitive frame name or case-normalized UUID. Encode embedded whitespace
and citation delimiters so a reference stays one token in prose. Resolve
frames by reading `document.json` and referenced pages in a bounded ZIP,
without extracting files or running Sketch. Version 146 uses `artboard` and
native-migrated 197 uses `group` with `groupBehavior: 1`. Nested frames count.
A regular group or a rectangle is never a frame. Duplicate IDs, ambiguous
names, missing files and invalid archives produce a named unresolved reference.

Preserve the exact archive SHA-256, resolved native frame ID and human frame
name for the later evidence operation. The free Sketch CLI is the rendering
adapter on macOS; Linux fake-tool tests prove command and output handling.
No account setup or editor-only operation is part of this layer.
