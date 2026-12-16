---
title: Run a design pass
description: Read a pass's rulings, defects and frames, and start a new pass for the next build you review.
sidebar:
  order: 4
art:
  image: /tutorials/passes/pass.webp
  tools: [gantry]
  alt: Design pass 001 with the rulings it checked, the defect it found and its frames.
---

A design pass is one review of a build: which rulings were checked, what was found, and the screenshots (frames) that show it. Evidence and defects cite the pass, so a ruling can say which build proved it.

## Read a pass

Choose **Passes** and open **001 First playable build**.

<figure class="shot">
  <a href="/tutorials/passes/passes.webp"><img src="/tutorials/passes/passes.webp" width="1400" height="880" alt="The Passes view with pass 001 First playable build." loading="lazy" decoding="async"></a>
  <figcaption>Passes are numbered in order; each is a folder under docs/design/passes.</figcaption>
</figure>

The pass page shows its status, date, apps, platforms and appearances, an account of the review, the rulings it checked, the defects it found and its frames by platform and appearance.

<figure class="shot">
  <a href="/tutorials/passes/pass.webp"><img src="/tutorials/passes/pass.webp" width="1400" height="880" alt="Pass 001: open, the account, five rulings, defect D-001 and the web frames in light." loading="lazy" decoding="async"></a>
  <figcaption>Select a frame to see it full size, or Select it to compare.</figcaption>
</figure>

## Start the next pass

Choose **New pass**. Give it a slug (lower-case words joined by hyphens, the folder's name) and a title. The preview is the `pass.md` it will write, numbered after the last pass.

<figure class="shot">
  <a href="/tutorials/passes/new.webp"><img src="/tutorials/passes/new.webp" width="1400" height="880" alt="The New pass dialog with the slug hints-dark and the title Hints and dark mode, and a preview of docs/design/passes/002-hints-dark/pass.md." loading="lazy" decoding="async"></a>
  <figcaption>Start pass writes it open; record frames into it as you capture the build.</figcaption>
</figure>

## From the command line

```sh
gantry new pass --title "Hints and dark mode" hints-dark
gantry evidence add --pass 002 --platform web --appearance dark board.png
gantry show 002
```

See [Evidence](/guides/evidence/) for how frames are stored and verified.
