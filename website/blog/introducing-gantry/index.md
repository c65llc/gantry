---
title: Introducing Gantry
description: What Gantry is for, what the releases so far include, and how to try it on your own repository.
date: 2026-12-11
authors: c65
excerpt: Design rulings, defects and the loop that connects them, kept as plain text in your repository and checked in CI, so every platform follows one ruling per pattern.
art:
  image: /showcase/editor.webp
  tools: [gantry]
  alt: "The Gantry app."
  kind: Blog
---

Gantry keeps a product's design decisions and the defects found against
them as plain text in its repository, and checks in CI that the loop
connecting them is kept.

## Why it exists

Teams that ship one product on several platforms tend to run the same
loop: capture the UI, read it, file a defect, fix it, and make sure the
next one cannot happen. The records that loop produces, a ledger of
rulings, a defect log, platform primers and design passes, are usually
Markdown that people are meant to read before they touch the UI. They are
held together by discipline, and discipline drifts: a ruling is answered on
two platforms out of three, a defect is closed without anything that would
catch it again, an ID is reused.

Gantry puts that loop under enforcement. Everything stays files in Git, and
there is no server.

## What it does

- **Typed records.** Rulings (the current answer for a pattern, on each
  platform), defects, primers and design passes, with cross-references
  that must resolve.
- **A linter with stable rule IDs** for the rules the loop states in
  prose: a ruling has an answer on every platform and an assertion that
  holds it; a closed defect owes a gate, a primer line, an assertion or an
  amendment; a published ID is never renumbered. Every rule has a page
  of its own, such as [assertion-unresolved](/rules/assertion-unresolved/).
- **Gates.** `gantry sweep` runs the project's own checks and fails when
  one finds something, reads nothing, or cannot prove itself.
- **Generated pages.** The ledger index people open first, the defect
  index and a page per platform, rewritten by `gantry generate`.
- **Visual fidelity.** Captures are compared with their comps, a screen
  that shipped without being seen is flagged, and pull requests carry the
  evidence ([the evidence guide](/guides/evidence/)).

Gantry also reads its siblings' files: screens from
[Starboard](https://starboard.uijig.com/) and tokens and components from
[Airframe](https://airframe.uijig.com/), so a ruling can point at the exact
screen, token or component it governs.

## Try it

Install the binary from a [release](/releases/) or with Go, then, in your
repository:

```bash
gantry init --profile minimal
gantry lint --strict
gantry generate
```

[Getting started](/getting-started/install/) walks through it, and the
[web app](/app/) opens a project in the browser without installing
anything.

## Following along

Every release is listed in the [release history](/releases/), each linking
to its downloads on GitHub. This blog has the longer stories. Both have RSS
feeds: [the blog's](/blog/rss.xml) and [the releases'](/releases/rss.xml).
