---
title: "sibling-unreadable"
description: "A sibling's file cannot be read: starboard.yaml or screens.yaml (so @screen references go unchecked), airframe.yaml (so @component and @token references go unchecked; for a folder gantry.yaml's airframe list names, also when it is missing), or one Airframe token or component file, or airframe.lock.json (its names are left out)."
---

# sibling-unreadable

Rung `refs` · quality · default `info`

## What it catches

A sibling's file cannot be read: starboard.yaml or screens.yaml (so @screen references go unchecked), airframe.yaml (so @component and @token references go unchecked; for a folder gantry.yaml's airframe list names, also when it is missing), or one Airframe token or component file, or airframe.lock.json (its names are left out).

## Why

This is the same honesty as `sibling-unchecked`, for a configuration that exists but cannot be read. A broken file must not make references look checked. The finding names the file so that it can be repaired. An Airframe token file (`<content>/**/*.tokens.json`) or component file (`<content>/components/*.yaml`) that is malformed, nested deeper than 64 levels or larger than 8 MiB is skipped on its own: its names are left out, so refs to them fail as unknown until it is repaired, and the rest of Airframe still resolves. So is an `airframe.lock.json` that is malformed, larger than 8 MiB or of a `version` this Gantry does not read: the base tokens it lists are left out until it is regenerated with `airframe build` (or Gantry is upgraded).

## Fix

Repair the sibling configuration file the finding names.

## Example

```text
info sibling-unreadable: ignoring the Starboard registry: yaml: line 1: did not find expected node content
info sibling-unreadable: ignoring the Airframe file: unexpected EOF
info sibling-unreadable: ignoring the Airframe lock: version 2 is not supported; this Gantry reads version 1
```
