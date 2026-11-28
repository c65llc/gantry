---
id: sibling-unchecked
rung: refs
kind: quality
default: info
---

# sibling-unchecked

## What it catches

@screen, @component or @token references that gantry cannot check, because the sibling tool's config is absent or unreadable.

## Why

A reference to a screen, component or token belongs to a sibling tool's records. When that tool's configuration is not in the project, Gantry cannot say whether the reference is right, and the honest report is "not checked". The finding says so by name and count, so a project cannot mistake references that were skipped for references that passed.

## Fix

Add the sibling tool's configuration to the project, or accept the notice. It is informational and never fails a run.

## Example

```text
info sibling-unchecked: 3 @screen refs unchecked (no starboard.yaml)
info sibling-unchecked: 2 @component/@token refs unchecked (no airframe.yaml)
```

With `airframe.yaml` present, `@token:<name>` resolves against the dotted names in `<content>/**/*.tokens.json` and `@component:<id>` against the file stems in `<content>/components/*.yaml` (`content` defaults to `design-system`). An unknown one is a `ref-unresolved` finding, as for `@screen`. Only an `airframe.yaml` that cannot be read leaves them unchecked (`airframe.yaml could not be read: <why>`).
