---
id: evidence-not-lfs
rung: evidence
kind: correctness
default: error
---

# evidence-not-lfs

## What it catches

An evidence blob is committed as a regular git object, not through Git LFS.

## Why

Screenshots are large, and a regular git object stays in history for every clone forever. Evidence is stored through Git LFS so that checking out the project is cheap and the frames are fetched when needed. A blob committed outside LFS defeats that, and once it is in history it cannot be taken back cheaply.

## Fix

Run `gantry doctor`, make sure `.gitattributes` has the LFS line for the blob directory, and re-add the file. Run `git lfs migrate` if it is already committed.

This rule arrives with the evidence release: until then `gantry lint` lists it as skipped, and `gantry evidence add` is not yet available.

## Example

```text
docs/design/evidence/blobs/** filter=lfs diff=lfs merge=lfs -text
```
