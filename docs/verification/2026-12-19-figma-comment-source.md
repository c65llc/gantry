# Imported Figma comment source verification

- **Related:** #105
- **Status:** Defect source model

The failing-first tests found that the optional source marker was rejected by
record loading and absent from the core report. The format regression also
initially sorted the marker after the existing issue field. The marker now
round-trips through canonical defect formatting, schema loading and the shared
Go model. Old records omit it and retain their existing formatting and reports.
Invalid prefixes, empty or oversized identities, traversal-shaped IDs and
email-like values are refused by the schema. A worker regression exercises the
same report through the real WASM bridge.

Focused record, format and core tests pass; Go vet and configured lint pass with
zero issues. This layer adds no network client, stores no author information and
writes no Figma data. Duplicate-source selection, ruling matching, offline plan,
native transport, reply, pinned frames and MCP remain subsequent layers.

## Tagged thread selection

The second layer's failing-first tests exercise a recorded Figma comments
response. Selection uses unresolved top-level comments, a standalone configured
tag (default `#gantry`), an inclusive date and optional literal root-text
filter. All replies are retained in timestamp and ID order once their root is
selected. Canonical node-relative pins produce Figma citations, and absolute or
unsupported pins carry a review reason.

Malformed envelopes, conflicting file/identity data, orphan replies, and
response, comment-count and text-size limits refuse the whole selection before
any project write. The selected result contains display names and message text.
Profile URL fields are ignored; known author emails are removed even when
present in message text. The tests also preserve unrelated contact text.

The package's race tests have 100% statement coverage, and vet and
golangci-lint pass. Ruling matching, idempotent local allocation and writes,
evidence, MCP, real API transport and clean project lint remain subsequent
layers.

The review regression also verifies Markdown-emphasized and punctuation-prefixed
known author emails in titles and replies, including an address whose local
part starts with an underscore. Unrelated embedded contact addresses remain
unchanged. The focused race tests retain 100% statement coverage, vet and lint
pass.

## Import planning

The failing-first planner tests use selected threads from the recorded response
and existing defects in multiple lifecycle states. The dry-run plan keeps the
existing IDs, reserves numbers from unreadable defect files, matches exact
canonical file and node pairs against ruled local and inherited design citations,
and allocates distinct proposed ruling IDs for unmatched threads. A reviewer
will classify matched defects after import; the planner assigns `unruled` only
when it allocates a proposed ruling. Duplicate source markers, repeated input,
invalid pins and exhausted defect numbers are refused before any write.

The focused package race tests, 100% statement coverage, vet and lint pass.
Rendering and applying the planned files, real provider transport, evidence and
MCP remain subsequent layers.

## Canonical record preparation

Failing-first record tests now render the selected source into canonical
Gantry defects and proposed ruling stubs through the existing scaffold
formatter. The known ruled node receives its matching ruling, unmatched
threads receive an `unruled` defect and a proposed stub, and the previously
imported closed/open source identities are skipped. Reply order and redacted
author display names survive. A quotation containing Markdown fences, native
Gantry references and HTML remains literal within a fence longer than the
quoted backtick runs. The actual reloaded fixture has zero lint errors and a
second preparation produces no files.

The scaffold renders batch-reserved canonical IDs directly, avoiding repeated
allocation scans. Existing single-defect scaffolding remains covered by its
regression tests. Focused race tests passed at 99.1% comment-package and 95.2%
scaffold statement coverage; vet and configured lint passed. No provider
credentials or network were required. Durable application, requested frame
capture, native HTTP selection and explicit replies remain to be wired and
verified through the CLI and MCP entry points.

## Revalidated application

The application reloads the current project, refuses load errors, regenerates
the canonical record plan, and compares it with the reviewed selection and
bytes before any create. The rooted filesystem stages the complete file and
installs it atomically with a no-replace link. Existing records, symbolic
links and concurrent creations are preserved; no application capture or
provider reply is performed here. A partial failure reports precisely the
files already created and retains the underlying storage error; the caller
must preview again using the resulting project.

Failing-first tests cover both successful and repeated imports, altered/stale
plans, a malformed project, unknown source, partial creation, existing records,
symlinks and concurrent attempts. Race coverage passed (comment import 98.8%,
rooted filesystem 96.2%), as did scoped lint and vet. CLI preview/selection,
provider replies, optional frame integration and the MCP write tool remain
subsequent layers.

## Fixed-origin comment transport

The existing authenticated Figma client now supports the documented
[comments endpoints](https://developers.figma.com/docs/rest-api/comments-endpoints/).
A GET reads a single bounded response (16 MiB) for selection and redaction.
A separately invoked POST sends one structured reply to a selected root
comment and requires the returned ID. Transport tests use a recorded synthetic
server, assert fixed origin, exact method, path and authentication header,
refuse invalid sources and oversized responses, and verify 429 Retry-After
and sanitized errors without retrying a potentially accepted reply. Race
coverage is 99.2%. No real external comment was sent.
