---
title: "extends-unavailable"
description: "The base gantry.yaml extends cannot be fetched or read at its pinned commit."
---

# extends-unavailable

Rung `schema` · correctness · default `error`

## What it catches

The base gantry.yaml extends cannot be fetched or read at its pinned commit: git is missing, the repository cannot be reached or has no such commit, the cache cannot be made, `GANTRY_OFFLINE=1` forbids the fetch the cache needs, or `GANTRY_EXTENDS_DIR` names a folder that cannot be read.

## Why

Lint cannot say whether the project follows rulings it cannot read, and a base that silently went missing would make every base ruling look followed. So the base not being there is an error with the repository, the commit and git's own reason.

## Fix

Run `gantry extends fetch` where the network is reachable, so the cache (under the user cache folder, or `GANTRY_CACHE`) holds the pin; after that, lint works offline. Check that the commit exists in the repository and that its credentials work for git on this machine. In CI with `repo: .`, check out with `fetch-depth: 0` so the pinned commit is in the clone.

## Example

```text
gantry.yaml:5: error extends-unavailable: base "suite" (https://github.com/example/suite.git at commit 254d15f0c1e2a9b8d7c6e5f4a3b2c1d0e9f8a7b6, path app-design) is unavailable: GANTRY_OFFLINE=1 forbids fetching, and the commit is not in the cache (extends)
```
