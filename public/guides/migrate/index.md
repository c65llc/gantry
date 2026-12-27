---
title: "Migrating a hand-kept ledger"
description: "Convert an existing ledger with a project-specific parser, reviewed overrides, and a coverage report."
---

# Migrating a hand-kept ledger

Initialize Gantry and set up the project vocabulary before converting.
Keep the IDs the legacy project has already published.

1. Write a deterministic parser for the old format. Have it emit a JSON
   plan with source coverage, structured records, and a question for every
   decision the source does not answer mechanically.
2. Answer each question in a separate overrides file. Supply a literal
   quote from the source and explain why it supports the value. Have a
   second reviewer check the entries against the source and record that
   review separately alongside the plan and overrides.
3. Preview the migration and save its report. Inspect coverage and any
   existing lint debt. Fix a converter defect at the source. When a
   rule asks for information the old ledger never recorded, document
   the reason and count for that rule in the adoption PR.
4. Apply the migration. Add retired stub paths to `lint.retiredPaths`
   and update their citations. Commit the records, generated pages,
   reviewed baseline, and pointer stubs together.

```console
gantry import migration/plan.json --overrides migration/overrides.json
gantry import migration/plan.json --overrides migration/overrides.json --apply
gantry generate --check
gantry lint --strict
```

The preview writes nothing. Apply checks that the source still has the
recorded SHA-256 and refuses to overwrite a different record or baseline.
It writes the stubs last. Once a source is a Gantry stub, a second import
refuses it. Keep the source and the review in Git history so changes can
be traced back to the original wording.

## Plan and overrides

All file names are project-relative slash paths. Each source needs a
replacement page or record and ordered, adjacent, half-open
`coverage` spans from byte zero to the UTF-8 byte length. Start and end
are byte offsets on character boundaries. Each span has a `reason`
explaining where the literal source content went or why it was
intentionally excluded. The scaffold checks the full partition, and a
reviewer checks that the reasons and converted content agree.

A plan is an object with `version: 1`, `sources`, `records`, and
`questions`. Here is the shape for a source whose wording needs review.
Fill in the source hash and byte length from your parser.

```json
{
  "version": 1,
  "sources": [
    {
      "file": "docs/old-ledger.md",
      "sha256": "<SHA-256 of the file bytes>",
      "destination": "docs/design/generated/ledger.md",
      "coverage": [
        {"start": 0, "end": 42, "reason": "Converted to the tab-bar ruling"}
      ]
    }
  ],
  "records": [
    {
      "file": "docs/design/rulings/tab-bar.md",
      "source": "docs/old-ledger.md",
      "fields": {"id": "tab-bar", "noun": "Tab bar"},
      "body": "Design context.\n"
    }
  ],
  "questions": [
    {"file": "docs/design/rulings/tab-bar.md", "field": "/status"}
  ]
}
```

The overrides file is a JSON array with one entry per question. The
`field` is a JSON Pointer into the record's front matter. Existing
objects and array elements can be edited. A new key can be added to
an existing object.

```json
[
  {
    "file": "docs/design/rulings/tab-bar.md",
    "field": "/status",
    "value": "proposed",
    "quote": "Still under review",
    "reason": "The source marks the ruling as still under review."
  }
]
```

The report lists each source and its accounted byte count, emitted
records, applied overrides, load failures, and the baseline grouped by
rule. The importer stops if a record cannot load or lint finds an
issue that cannot be baselined.

## Links and evidence

Rebase a relative link from its legacy location to its new record path
when you move prose. Gantry uses the record as the link base when
generating pages. Avoid copying extracted ❌/✅ rules into both the
primer body and its `lines`. Move the rule into `lines` and keep its
surrounding context in the body.

Use [the evidence workflow](/guides/evidence/) to move screenshots into Git
LFS. Install Git LFS on CI runners and contributor machines before
checking out a branch with committed evidence blobs.
