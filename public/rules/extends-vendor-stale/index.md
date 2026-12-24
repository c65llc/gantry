---
title: "extends-vendor-stale"
description: "The vendored copy of the base in .gantry/base/<name>/ is not the base at the pin: it differs from the pinned commit, or from the digest gantry.lock.json records."
---

# extends-vendor-stale

Rung `schema` · correctness · default `error`

## What it catches

The vendored copy of the base in `.gantry/base/<name>/` is not the base at the pin. The CLI, which reads the pin with git, finds the copy's files differ from the pinned commit's. The apps, which read the copy, find `gantry.lock.json` missing, written for another pin, or recording a digest the copy no longer has: a file there was edited, added or removed.

## Why

The apps follow the base through the copy, so a stale copy means the apps and CI hold the project to different rulings. The lock's digest (SHA-256 over a `sha256sum`-style listing of the copy's files) makes any change to the copy visible to a reader with no git.

## Fix

Run `gantry extends vendor` and commit `.gantry/base/<name>/` and `gantry.lock.json`. `gantry extends update` refreshes the copy itself when it moves the pin. Never edit the copy: change the base in its own repository.

## Example

```text
gantry.yaml:5: error extends-vendor-stale: base "suite": the vendored copy in .gantry/base/suite/ (sha256:3eb1…) is not the base at the pinned commit ade1d3ac5dd58ed738c870bd67a28e10b3d22ad0 (sha256:8513…); run gantry extends vendor and commit .gantry/base/suite/ and gantry.lock.json (extends)
```
