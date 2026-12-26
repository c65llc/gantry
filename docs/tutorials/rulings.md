---
title: Propose and settle a ruling
description: Start a ruling in the app, check the file it will write, write its answer and platform rules, and mark it as ruled.
sidebar:
  order: 2
art:
  image: /tutorials/rulings/proposed.webp
  tools: [gantry]
  alt: The new hint-button ruling, proposed, with a cell per platform waiting for its rule.
---

**[Open Ninefold in Gantry](https://gantry.uijig.com/app/?demo=sudoku#/ledger)** · Edits stay in this tab. [Download the project](https://uijig.com/sudoku-example.tar.gz) for local work.

A ruling starts as `proposed`: a decision someone has to make. It becomes `ruled` once it has an answer, a rule for each platform, an owner and an assertion that holds it.

## Start it

Open the **Ledger** and choose **New ruling**, or press ⌘N in the desktop app. Type the noun people say, such as Hint button. The ID follows it (`hint-button`), and you can type another. The preview is the file it will write, with lint's findings in it.

<figure class="shot">
  <a href="/tutorials/rulings/dialog.webp"><img src="/tutorials/rulings/dialog.webp" width="1400" height="880" alt="The New ruling dialog with the noun Hint button and the ID hint-button made from it, and a preview of docs/design/rulings/hint-button.md." loading="lazy" decoding="async"></a>
  <figcaption>Nothing is written until you choose Propose ruling.</figcaption>
</figure>

## Write the answer

**Propose ruling** writes the ruling and opens it: proposed, with no answer yet and no rule for any platform. The page asks for them under **Write the answer**.

<figure class="shot">
  <a href="/tutorials/rulings/proposed.webp"><img src="/tutorials/rulings/proposed.webp" width="1400" height="880" alt="The proposed hint-button ruling, with Write the answer open and empty fields for the answer and each platform." loading="lazy" decoding="async"></a>
  <figcaption>A proposed ruling holds nobody to an answer, so it changes here without an amendment.</figcaption>
</figure>

Write the answer and a rule for each platform. Under **What holds it**, pick the kind of assertion and its platform, name the test or gate check, and choose **Add assertion**. The field suggests the tests the project has, and says so when no test goes by the name you typed. Then say who decides if the answer changes. **Save draft** keeps the ruling proposed, so you can stop here and come back.

<figure class="shot">
  <a href="/tutorials/rulings/answer.webp"><img src="/tutorials/rulings/answer.webp" width="1400" height="880" alt="The foot of the answer form: a rule per platform, a unit test on the web that holds it, the owner system, and the buttons Mark as ruled and Save draft." loading="lazy" decoding="async"></a>
  <figcaption>The form lists what the ruling still needs, then which platforms no test holds yet.</figcaption>
</figure>

## Mark it as ruled

**Mark as ruled** writes the answer and changes the status in one step. From then on the ruling changes by [amendment](/tutorials/amend/), so the ledger keeps its history.

<figure class="shot">
  <a href="/tutorials/rulings/ruled.webp"><img src="/tutorials/rulings/ruled.webp" width="1400" height="880" alt="The hint-button ruling, ruled, with its answer, a rule for iOS, Android and web, and its unit-test assertion." loading="lazy" decoding="async"></a>
  <figcaption>In the Ledger, the Proposed filter lists the rulings still waiting for an answer.</figcaption>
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
assertions:
  - {kind: unit-test, ref: "a wrong digit counts as a mistake and a hint fixes it", platform: web}
cells:
  ios: The hint button is a quiet action in the tool row; one tap shows the next forced cell.
  android: The hint button is a quiet action in the tool row; one tap shows the next forced cell.
  web: The hint button is a quiet action in the tool row; one tap shows the next forced cell.
---

@component:button. A hint shows one cell, never the answer.
```
