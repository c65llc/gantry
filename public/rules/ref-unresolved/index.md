---
title: "ref-unresolved"
description: "An @ruling, @defect (or bare defect ID), @pass, @evidence, @screen or @widget reference (in a body, or in front-matter prose: ruling cells, profile fields, amendment summaries, primer lines, defect and pass titles), or a rulings, refs, motion or supersededBy entry, names a record that does not exist, a @screen or @widget region its screen or widget lacks, or a @screen state (~state) its screen does not list. A malformed design provider node address or a design entry without a Figma or Penpot node or a Starboard screen comp is also a finding."
---

# ref-unresolved

Rung `refs` · correctness · default `error`

## What it catches

An @ruling, @defect (or bare defect ID), @pass, @evidence, @screen or @widget reference (in a body, or in front-matter prose: ruling cells, profile fields, amendment summaries, primer lines, defect and pass titles), or a rulings, refs, motion or supersededBy entry, names a record that does not exist, a @screen or @widget region its screen or widget lacks, or a @screen state (~state) its screen does not list. A malformed Figma or Penpot node address or a design entry without a Figma node, Penpot shape or a Starboard screen comp is also a finding.

## Why

References such as `@ruling:mobile-tab-bar` are how one record points at another. A reference that does not resolve is a broken promise: the reader is told the answer is elsewhere and the elsewhere is gone. Checking every reference on every run keeps the web of records from rotting as records are renamed.

## Fix

Correct the reference, or create the record it names. For a Figma design node use `@figma:ExampleKey/1:2`, or a Figma HTTPS design URL in a front-matter citation. Gantry checks the address shape without connecting to Figma. A reference to a sibling tool's record is checked only when that tool's configuration is present.

## Example

```yaml
refs: ["@ruling:tab-bar"]     # ref-unresolved: the ruling is mobile-tab-bar
```
