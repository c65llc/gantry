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

**[Open Ninefold in Gantry](https://gantry.uijig.com/app/?demo=sudoku#/passes)** · Edits stay in this tab. [Download the project](https://uijig.com/sudoku-example.tar.gz) for local work.

A design pass is one review of a build: which rulings were checked, what was found, and the screenshots (frames) that show it. Evidence and defects cite the pass, so a ruling can say which build proved it.

## Read a pass

Choose **Passes**. Each row is a pass, with its date, status and how many frames, rulings and defects it holds. Open **001 First playable build**.

<figure class="shot">
  <a href="/tutorials/passes/passes.webp"><img src="/tutorials/passes/passes.webp" width="1400" height="880" alt="The Passes view with pass 001 First playable build." loading="lazy" decoding="async"></a>
  <figcaption>Passes are numbered in order; each is a folder under docs/design/passes.</figcaption>
</figure>

The pass page shows its status and date, the apps, platforms and appearances it covers (those it lists and those its frames show), an account of the review, the rulings it checked or that were amended in it, the defects it found and its frames by platform and appearance.

<figure class="shot">
  <a href="/tutorials/passes/pass.webp"><img src="/tutorials/passes/pass.webp" width="1400" height="880" alt="Pass 001: open, the account, five rulings, defect D-001 and the web frames in light." loading="lazy" decoding="async"></a>
  <figcaption>Select a frame to see it full size, or Select it to compare.</figcaption>
</figure>

## Write down what it found

Choose **Edit pass** for the pass's own record: its account, what it looked at (platforms, appearances and apps), the rulings it touched and the defects it found. Set **Status** to `landed` when the review is over. The preview is the change to its `pass.md`.

<figure class="shot">
  <a href="/tutorials/passes/edit.webp"><img src="/tutorials/passes/edit.webp" width="1400" height="880" alt="The Edit pass 001 dialog with the status set to landed." loading="lazy" decoding="async"></a>
  <figcaption>Escape keeps what you typed for the next time you edit the pass.</figcaption>
</figure>

## Start the next pass

Choose **New pass**. Give it a title. The slug, which names its folder, follows the title, and you can type a shorter one. The preview is the `pass.md` it will write, numbered after the last pass. A pass you have just started offers **Fill in this pass** at the top.

<figure class="shot">
  <a href="/tutorials/passes/new.webp"><img src="/tutorials/passes/new.webp" width="1400" height="880" alt="The New pass dialog with the title Hints and dark mode and the slug hints-dark, and a preview of docs/design/passes/002-hints-dark/pass.md." loading="lazy" decoding="async"></a>
  <figcaption>Start pass writes it open; record frames into it as you capture the build.</figcaption>
</figure>

## From the command line

```sh
gantry new pass --title "Hints and dark mode" hints-dark
gantry evidence add --pass 002 --platform web --appearance dark board.png
gantry show 002
```

See [Evidence](/guides/evidence/) for how frames are stored and verified.
