# Sketch citation and generated-page verification

- **Related:** #118

The provider parser preserves encoded document segments, frame names and
normalized UUIDs while retaining malformed citations for lint. Native lint
resolved the actual CLI-migrated Probe Frame by both name and UUID and
reported the missing frame, missing document and escaping document separately
as `ref-unresolved`. A text-only scoped host reports valid Sketch refs as
unchecked while still rejecting invalid syntax. The archive read is confined
to regular project-relative files with no symlink components and is cached per
native lint run. Generated pages display human frame and document names in
safe Markdown code spans, preserving existing Figma and Penpot link behavior.

All six affected package race suites passed. Statement coverage is 98.7%
Sketch archive, 99.0% refs, 97.9% lint, 96.9% generate, 95.9% link helpers and
96.0% format. Go vet, lint and the complete `make wasm-vet` package parity
check passed. Rendering and evidence record integration remain subsequent work.
