---
title: Primers
description: A primer is a platform's list of what keeps going wrong there, and a line is admitted only from a real defect.
sidebar:
  order: 4
---

A **primer** is one platform's short list of what keeps going wrong there,
in `primers/<platform>.md`: what people read before they touch that
platform's UI, next to the ledger. Its body is free prose; its front matter
holds the structured **lines**.

```yaml
---
platform: ios
lines:
  - id: pin-to-safe-area
    wrong: Pin a bar to the screen edge.
    right: Pin it to the safe area.
    defect: D-0001
---
What keeps going wrong on iOS.
```

A line can also carry a `reference` and a `why`. `gantry generate` puts
each platform's lines on its generated page, beside that platform's answer
to every ruling. Link directly to a line with `#primer-<platform>-<line-id>`
on that page, for example `generated/platforms/ios.md#primer-ios-pin-to-safe-area`.

Use a short, stable ID when adding a line so citations remain readable.
`gantry new primer-line` can suggest an ID from the wrong text, or use
the one you choose:

```bash
gantry new primer-line ios --id pin-to-safe-area --defect D-0001 \
  --wrong "Pin a bar to the screen edge." --right "Pin it to the safe area."
```

IDs must be unique within a primer. Lint also warns about likely
truncation and IDs shared by platforms with different guidance.
See [`primer-line-id-duplicate`](../rules/primer-line-id-duplicate.md)
and [`primer-line-id-unclear`](../rules/primer-line-id-unclear.md).

When migrating a hand-kept primer, put each ❌/✅ rule in the structured
lines and leave the context in the body. If a legacy bullet still
duplicates a line, lint checks that the answer and reason agree.
See [`primer-line-drift`](../rules/primer-line-drift.md).

## Citing a prose section

Place a section marker immediately above a Markdown heading:

```markdown
<!-- gantry:section floors -->
### Floors
```

This makes the primer body appear on its generated platform page. On iOS,
cite the section as `primer:ios#floors` or link to
`generated/platforms/ios.md#section-ios-floors`. Keep the marker ID when
renaming a heading. IDs are unique within the primer and
[`lint.citations`](lint-rungs-and-gates.md#checking-citations) checks
section citations in its configured files.

## The admission rule

A line must cite a defect whose `owes` names that line
([`primer-line-without-defect`](../rules/primer-line-without-defect.md)). So a primer grows only from a real failure,
never from a guess about what might go wrong, and every line can be traced
to the frame that showed it.

It works the other way too: closing a `mistranslated` defect (the ruling is
right, one platform's port got it wrong) owes a primer line, so the fix
leaves the lesson where the next person on that platform will read it:

```bash
gantry close --owes primer:ios:pin-to-safe-area D-0001
```

The platform must be one `gantry.yaml` configures ([`unknown-platform`](../rules/unknown-platform.md)).
