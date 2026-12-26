---
title: Compare two captures
description: Put two frames side by side to see what differs between builds, appearances or form factors, then flag what you find.
sidebar:
  order: 5
art:
  image: /tutorials/compare/side-by-side.webp
  tools: [gantry]
  alt: The Compare view with the sudoku board in light and dark side by side.
---

**[Open Ninefold in Gantry](https://gantry.uijig.com/app/?demo=sudoku#/compare)** · Edits stay in this tab. [Download the project](https://uijig.com/sudoku-example.tar.gz) for local work.

Compare shows any two frames together, so a reviewer can see what changed between builds, between light and dark, or between a phone and a wide window.

## Pick two frames

For a pixel comparison, keep the platform, appearance and image dimensions the same. The example below changes both scenario and appearance, so use side by side to review it.

Choose **Compare**, then pick a frame on each side, from the list or with **Browse…**, which shows them as pictures.

<figure class="shot">
  <a href="/tutorials/compare/empty.webp"><img src="/tutorials/compare/empty.webp" width="1400" height="880" alt="The Compare view before any frames are chosen." loading="lazy" decoding="async"></a>
  <figcaption>Every frame in the project's evidence is listed, by pass, platform and appearance.</figcaption>
</figure>

Compare remembers the last two frames and how you were looking at them, so you can leave and come back.

Two motion traces compare as a table instead: each animation's timing in both, what changed between them, and what its token asks for.

Here the web board in light (pass 001, narrow) is on the left and the hint scenario in dark on the right. The bar says what differs (**Different appearance**) and offers **Side by side**, **Split wipe**, **Onion skin** and **Pixel diff** views, a backdrop colour and zoom.

<figure class="shot">
  <a href="/tutorials/compare/side-by-side.webp"><img src="/tutorials/compare/side-by-side.webp" width="1400" height="880" alt="The board in light and in dark side by side, with the view modes, backdrop and zoom in the bar." loading="lazy" decoding="async"></a>
  <figcaption>Same-size frames can also be wiped, overlaid or diffed pixel by pixel.</figcaption>
</figure>

**Flag Discrepancy → Defect** opens the New defect form with both frames ticked: see [File and close a defect](/tutorials/defects/).

## From the command line

```sh
gantry evidence ls --pass 001
gantry fidelity --pass 001   # score each capture against its Starboard comp
```
