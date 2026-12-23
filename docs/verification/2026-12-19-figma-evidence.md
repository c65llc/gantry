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

## Content-addressed design writer

The writer now stages all PNGs and validates the final canonical manifest
before storing any blobs. Design inputs require a pass and an explicit label
per node, with optional appearance and note. Their pinned provenance is
independent of capture metadata. A captured frame and a render with identical
bytes point to the same blob; existing capture records and comments are
preserved. New design records omit Git commit and dirty fields.

Failing-first tests covered the new write path and batch refusal. The complete
capture package race suite subsequently passed at 96.9% statement coverage.
Tests cover duplicate labels, invalid context and provenance, missing/truncated
PNGs, 32 MiB and 32-megapixel bounds, write failures, and canonical ordering.
Go vet and package lint also passed. The remote render transport and end-user
workflow remain to be verified.

## Pinned Figma API transport

The suite's existing Starboard Figma metadata and render request implementation
was reused with Gantry's canonical citation parser. Failing-first regressions
exercise version lookup, deduplicated file batches, scale and pinned version,
missing render refusals, typed 429 waits, canceled or malformed requests, and
opaque credential-free render references. A Gantry-specific test mixes a design
URL and canonical citations in the same batch. Race tests have 100% statement
coverage and vet and lint pass.

The anonymous image downloader and actual CLI evidence command remain
subsequent layers. No live Figma API credentials or design files were used.

## Anonymous PNG download

The suite's existing PNG downloader retains the signed reference only inside
its opaque transport object. It validates the destination before connecting,
uses a separate anonymous client without redirects, bounds the response and
image dimensions, and validates the complete PNG before returning its original
bytes. Controlled transport tests prove those restrictions, malformed-image
refusals, exact bytes, and secret-free failure formatting. Race tests retain
100% statement coverage across the Figma client package, with vet and lint
passing.

CLI grouping, provider transport integration with the writer, and user-facing
evidence presentation still require end-to-end verification.

## Native evidence command

The `evidence add-figma` command groups selected nodes by file, resolves one
version per file, downloads each distinct node once and preserves the caller's
label order. The recorded HTTP fixtures cover a mixed URL and canonical
citation batch, version pinning, rate limits, missing nodes and credential-free
errors. Tests also exercise bad options, configuration, download and storage
failures, and the aggregate render size limit. Invalid batches leave existing
project bytes untouched. The full CLI race suite passed at 95.3% statement
coverage, and Go vet and lint passed. The command is documented in the evidence
guide and CLI summary. No live Figma API request was made.

## Evidence presentation

The design frame has a visible Figma source and appearance, with its exact
node, revision and optional scale in the full-size dialog. Passes group design
frames separately from runtime platforms, and ruling evidence still reports
missing runtime captures. The defect card links both frame sources into the
existing comparison view. Design-based defect drafts carry the frame ID without
inventing a runtime platform, and prior-pass matching requires the same design
node. Failing-first tests reproduced the missing source label, empty platform
prefill and design/capture matching errors. The 29 focused UI unit tests, complete Go/WASM build, web lint, workspace TypeScript checks and production web build passed with Node 24. A browser regression covers viewing, citation and comparison of
both sources, pending the full browser gate.

After the accepted compare changes were integrated into this branch, all 34
focused UI tests, workspace lint/typecheck, full Go/WASM build and production
web build passed. The local full web test run passed all unit suites (54 core,
767 app and 174 VS Code tests) and the new pinned-design browser regression
on Chromium and WebKit. The full Playwright run reported 354 passing tests,
one preexisting WebKit reference-card focus failure, 16 skipped and one test
not run. The reference-card fix is tracked separately. Protected full CI
remains required before merging.
