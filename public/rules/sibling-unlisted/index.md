---
title: "sibling-unlisted"
description: "@component or @token references go unchecked because the root has no airframe.yaml, while a folder of the project holds an Airframe project that gantry.yaml's airframe list does not name."
---

# sibling-unlisted

Rung `refs` · quality · default `warn`

## What it catches

@component or @token references go unchecked because the root has no airframe.yaml, while a folder of the project holds an Airframe project that gantry.yaml's airframe list does not name.

## Why

`sibling-unchecked` is an info: it counts references Gantry could not check and never fails a run. That is right when the project has no Airframe project at all. When the repository's `airframe.yaml` moves into a folder (a `website/`, say), the references were checked yesterday and are unchecked today, and an info is too easy to miss. This finding names the folder and the line that fixes it.

## Fix

Name the folder in gantry.yaml's `airframe` list, so the references resolve against it:

```yaml
airframe: [website]
```

Folders up to three levels deep are looked at; dot folders (`.git`, a vendored `.gantry/base` or `.airframe/base`) and `node_modules` are skipped. If the folder's Airframe project is not the one the references mean, turn the rule off in `lint.rules`.

## Example

```text
warn sibling-unlisted: 2 @component/@token refs go unchecked, but website/airframe.yaml is an Airframe project: add `airframe: [website]` to gantry.yaml
```
