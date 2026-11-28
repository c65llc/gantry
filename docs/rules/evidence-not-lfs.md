---
id: evidence-not-lfs
rung: evidence
kind: correctness
default: error
---

# evidence-not-lfs

## What it catches

The project has frames, and .gitattributes does not store the evidence blob directory through Git LFS.

## Why

Screenshots are large, and a regular git object stays in history for every clone forever. Evidence is stored through Git LFS so that checking out the project is cheap and the frames are fetched when needed. A blob committed outside LFS defeats that, and once it is in history it cannot be taken back cheaply. Once the manifest has a frame, lint reads the project-root `.gitattributes` and asks whether a blob path under `<content>/evidence/blobs/` gets `filter=lfs`, as git would: a pattern without a slash matches the file name at any depth, and the last matching line wins. It reports once per project, on `.gitattributes`, or on the manifest when there is no `.gitattributes`.

## Fix

Add the LFS line for the blob directory to `.gitattributes` (`gantry init` writes it, and so does `git lfs track`), and re-add the frames with `gantry evidence add`. Run `git lfs migrate` if a blob is already committed as a regular object.

## Example

```text
docs/design/evidence/blobs/** filter=lfs diff=lfs merge=lfs -text
```
