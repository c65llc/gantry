---
id: primer-section-id-duplicate
rung: refs
kind: correctness
default: error
---

# primer-section-id-duplicate

## What it catches

Two headings in one primer declare the same section ID.

## Why

A section ID is a stable target for code citations and generated links.
Reusing it within one primer makes those references ambiguous.

## Fix

Give each section a different ID and update the citations that should
point to the renamed section.

## Example

```markdown
<!-- gantry:section floors -->
### Floors

<!-- gantry:section floors -->
### Width floors
```
