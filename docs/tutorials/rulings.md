---
title: Propose a new ruling
description: Start a ruling from the app's File menu, check the file it will write, and fill in its answer and cells.
sidebar:
  order: 2
art:
  image: /tutorials/rulings/proposed.webp
  tools: [gantry]
  alt: The new hint-button ruling, proposed, with a cell per platform waiting for its rule.
---

A ruling starts as `proposed`: a decision someone has to make. It becomes `ruled` once it has an answer and a rule for each platform.

## Start it

Open the project menu (the project's name at the top left) and choose **New Ruling…**, or press ⌘N in the desktop app. Give it an ID, lower-case words joined by hyphens such as `hint-button`, and the noun people say. The preview is the file it will write, with lint's findings in it.

<figure class="shot">
  <a href="/tutorials/rulings/dialog.webp"><img src="/tutorials/rulings/dialog.webp" width="1400" height="880" alt="The New ruling dialog with the ID hint-button and the noun Hint button, and a preview of docs/design/rulings/hint-button.md." loading="lazy" decoding="async"></a>
  <figcaption>Nothing is written until you choose Propose ruling.</figcaption>
</figure>

## Fill it in

**Propose ruling** writes the stub and opens it: proposed, no answer yet and no rule for any platform. Lint counts what is missing in the toolbar.

<figure class="shot">
  <a href="/tutorials/rulings/proposed.webp"><img src="/tutorials/rulings/proposed.webp" width="1400" height="880" alt="The proposed hint-button ruling with empty cells for iOS, Android and web." loading="lazy" decoding="async"></a>
  <figcaption>Write the answer and the cells with Amend this ruling, or in the file.</figcaption>
</figure>

## From the command line

```sh
gantry new ruling --noun "Hint button" hint-button
```

```markdown title="docs/design/rulings/hint-button.md"
---
id: hint-button
noun: Hint button
status: ruled
owner: system
cells:
  ios: The hint button is a quiet action in the tool row; one tap shows the next forced cell.
  android: The hint button is a quiet action in the tool row; one tap shows the next forced cell.
  web: The hint button is a quiet action in the tool row; one tap shows the next forced cell.
---

@component:button. A hint shows one cell, never the answer.
```
