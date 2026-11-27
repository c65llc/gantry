---
id: evidence-blob-missing
rung: evidence
kind: correctness
default: error
---

# evidence-blob-missing

## What it catches

A manifest entry has no file, real or LFS pointer, at its blob path.

## Why

A manifest entry is a claim that a frame exists with a given hash. If there is no file at the blob path, not even an unpulled LFS pointer, the claim has nothing behind it and every record that cites the frame is citing air. This is reported separately from an unpulled pointer, which is a known state, not a missing file.

## Fix

Restore the blob, or run `gantry evidence add` again for the frame. Remove the manifest entry if the frame is gone for good.

This rule arrives with the evidence release: until then `gantry lint` lists it as skipped, and `gantry evidence add` is not yet available.

## Example

```text
evidence/manifest.yaml lists ab3f...  # no file at evidence/blobs/ab/ab3f....png
```
