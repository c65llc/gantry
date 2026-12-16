---
title: "evidence-not-pulled"
description: "Frames whose blob is still an LFS pointer, so their content is unchecked until they are pulled."
---

# evidence-not-pulled

Rung `evidence` · quality · default `info`

## What it catches

Frames whose blob is still an LFS pointer, so their content is unchecked until they are pulled.

## Why

Lint reads no more than the first 1024 bytes of each blob, so CI needs no LFS checkout. That is enough to tell a Git LFS pointer from the real file and to compare the pointer's oid and size with the manifest, but not to see the image. A frame that is still a pointer is a known state, neither clean nor corrupt, so lint says so by name rather than passing over it: one finding lists up to ten of the frames and counts the rest.

## Fix

Run `gantry evidence pull` to fetch the blobs, then `gantry evidence verify` to hash them. Nothing needs fixing when the pointers are expected, as in a CI job without LFS; set the rule to `off` in `lint.rules` to silence it. `gantry evidence verify` honours the same setting: `off` drops the finding there too, and `warn` raises it, while the `verified N pulled, M not pulled` line still counts the pointers. With `off`, the json and github forms of verify carry no record of unpulled frames; only the text summary line counts them.

## Example

```text
docs/design/evidence/manifest.yaml: info evidence-not-pulled: 12 frames not pulled: 037-ios-01, 037-ios-02, …, 037-ios-10, …and 2 more; run gantry evidence pull
```
