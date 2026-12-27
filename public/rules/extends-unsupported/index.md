---
title: "extends-unsupported"
description: "This build of Gantry has no git, and the project has no vendored copy of its base to read instead."
---

# extends-unsupported

Rung `schema` · correctness · default `error`

## What it catches

This build of Gantry has no git (the WebAssembly core in the web app, the desktop app and the VS Code extension), and the project has no vendored copy of its base in `.gantry/base/<name>/` to read instead.

## Why

The apps read a project's files through the folder they open, and cannot fetch a repository at a commit. They read the base from the copy `gantry extends vendor` writes into the project, which lint checks against the pin. With no copy, the base's rulings would simply be missing, and the project would look as if it followed nothing.

## Fix

Run `gantry extends vendor` with the gantry CLI and commit `.gantry/base/<name>/` and `gantry.lock.json`.

## Example

```text
gantry.yaml:5: error extends-unsupported: base "suite" (path app-design) has no vendored copy in .gantry/base/suite/, and this build of Gantry has no git to read the pin; run gantry extends vendor and commit .gantry/base/suite/ and gantry.lock.json (extends)
```
