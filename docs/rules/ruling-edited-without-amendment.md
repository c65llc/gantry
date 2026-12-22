---
id: ruling-edited-without-amendment
rung: history
kind: correctness
default: error
---

# ruling-edited-without-amendment

## What it catches

A ruling's front matter, apart from its amendments and refs, differs from where this branch forked from the base (the merge-base), and no amendment was added. A ruling amended on the base after the fork is not this branch's edit. Neither is drafting a ruling that was `proposed` and still is: it has no settled answer yet.

## Why

A ruling's current answer is what implementers build to. If it can change without a record of the change, the ledger loses its memory: nobody can say when the answer moved, why, or what it replaced, and a test written against the old answer fails with no explanation. Every change to the answer therefore arrives with a dated amendment.

## Fix

Add an amendment that says what changed and what it replaces. Edits to `amendments` and `refs` alone do not need one.

## Example

```yaml
cells:
  ios: "Five items."   # was "Four items."; no new amendment -> ruling-edited-without-amendment
```
