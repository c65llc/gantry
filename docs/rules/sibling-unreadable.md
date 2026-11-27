---
id: sibling-unreadable
rung: refs
kind: quality
default: info
---

# sibling-unreadable

## What it catches

starboard.yaml or Starboard's screens.yaml cannot be read, so @screen references go unchecked.

## Why

This is the same honesty as `sibling-unchecked`, for a configuration that exists but cannot be read. A broken file must not make references look checked. The finding names the file so that it can be repaired.

## Fix

Repair the sibling configuration file the finding names.

## Example

```text
info sibling-unreadable: starboard.yaml cannot be read, so @screen references go unchecked
```
