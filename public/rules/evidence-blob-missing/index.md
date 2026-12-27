---
title: "evidence-blob-missing"
description: "A manifest entry has no file, real or LFS pointer, at its blob path."
---

# evidence-blob-missing

Rung `evidence` · correctness · default `error`

## What it catches

A manifest entry has no file, real or LFS pointer, at its blob path.

## Why

A manifest entry is a claim that a frame exists with a given hash. If there is no file at the blob path, `<content>/evidence/blobs/<sha256[0:2]>/<sha256>.<ext>`, not even an unpulled LFS pointer, the claim has nothing behind it and every record that cites the frame is citing air. This is reported separately from an unpulled pointer, which is a known state, not a missing file. The finding is on the frame's manifest entry and names the frame and the path lint looked at; a blob that exists but cannot be read is reported here too. That is lint only: `gantry evidence verify`, `ls` and `pull` stop with exit 2 on a blob they cannot read, since they were asked to read it.

## Fix

Restore the blob, or run `gantry evidence add` again for the frame. Remove the manifest entry if the frame is gone for good.

## Example

```text
docs/design/evidence/manifest.yaml:7: error evidence-blob-missing: frame 037-ios-01 has no file, real or LFS pointer, at docs/design/evidence/blobs/ab/ab3f….png
```
