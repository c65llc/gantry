---
id: sibling-unchecked
rung: refs
kind: quality
default: info
---

# sibling-unchecked

## What it catches

References Gantry cannot check because a sibling tool’s config is unavailable or the host cannot read binary Sketch documents.

## Why

A reference to a screen, component or token belongs to a sibling tool's records. When that tool's configuration is not in the project, Gantry cannot say whether the reference is right, and the honest report is "not checked". The finding says so by name and count, so a project cannot mistake references that were skipped for references that passed.

## Fix

Add the sibling tool's configuration to the project, or accept the notice. For a Sketch citation in a text-only host, run native `gantry lint` to resolve the committed binary document. It is informational and never fails a run.

## Example

```text
info sibling-unchecked: 3 @screen refs unchecked (no starboard.yaml)
info sibling-unchecked: 2 @component/@token refs unchecked (no airframe.yaml)
```

When any of the Starboard references is a `@widget`, the first line reads `@screen/@widget refs unchecked`, counting both.

With `airframe.yaml` present, both kinds resolve (`content` defaults to `design-system`):

- `@token:<name>` against the token names in `<content>/**/*.tokens.json`, as Airframe names them: the path of group keys joined with `-`. `{"tabbar": {"h": {"$value": …}}}` is `tabbar-h`, so the ref is `@token:tabbar-h`. A dotted `@token:tabbar.h` is a finding that suggests the hyphenated name. Names are case-sensitive.
- `@component:<id>` against the file stems in `<content>/components/*.yaml`.

An unknown one is a `ref-unresolved` finding, as for `@screen`; when some Airframe files could not be read, the finding says how many, since a name may be missing for that reason. Only an `airframe.yaml` that cannot be read leaves refs unchecked (`airframe.yaml could not be read: <why>`).

Gantry is lenient about names: it keeps a token name Airframe would reject (one that does not match `^[a-z0-9]+(-[a-z0-9]+)*$`). Airframe's own linter reports those.
