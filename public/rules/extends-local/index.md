---
title: "extends-local"
description: "The base is read from a working tree, not from its pinned commit."
---

# extends-local

Rung `schema` · quality · default `warn`

## What it catches

The base is read from a working tree, not from its pinned commit: `GANTRY_EXTENDS_DIR` names a checkout of the base's repository, or, with `repo: .`, this clone does not have the pinned commit (a shallow CI checkout), so the repository's working tree is read instead.

## Why

Reading a working tree is how a base and a project are developed together, but what is read is not what the pin names, and the result says nothing about the pin. The warning keeps that visible, so a clean lint against a working tree is never mistaken for one against the pin. `gantry extends vendor` refuses to vendor a working tree.

## Fix

Unset `GANTRY_EXTENDS_DIR` when you are done developing the two together. In CI with `repo: .`, check out with `fetch-depth: 0` (or `git fetch origin <commit>`) so the pinned commit is in the clone.

## Example

```text
gantry.yaml:2: warn extends-local: base "suite" (path app-design) is read from the working tree at /src/suite (GANTRY_EXTENDS_DIR), not from the pinned commit 254d15f0c1e2a9b8d7c6e5f4a3b2c1d0e9f8a7b6 of https://github.com/example/suite.git (extends)
```
