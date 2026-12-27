---
title: Read the ledger and a ruling
description: See every design decision and its answer on each platform, find one by name, and read a ruling's cells, assertions and evidence.
sidebar:
  order: 1
art:
  image: /tutorials/ledger/ledger.webp
  tools: [gantry]
  alt: Ninefold's ledger of twelve rulings with their status on iOS, Android and the web.
---

**[Open Ninefold in Gantry](https://gantry.uijig.com/app/?demo=sudoku#/ledger)** · Edits stay in this tab. [Download the project](https://uijig.com/sudoku-example.tar.gz) for local work.

The ledger is every ruling in the project: one design decision each, with its answer per platform. It is the page `gantry generate` writes to `docs/design/generated/ledger.md`, live.

## Open the ledger

Open Ninefold and choose **Ledger**. Each row is a ruling: its ID and noun, its owner (`system`, `os` or `split`) and a cell per platform. A cell says **Ruled** or says how many defects are open against it there, which links to the first.

<figure class="shot">
  <a href="/tutorials/ledger/ledger.webp"><img src="/tutorials/ledger/ledger.webp" width="1400" height="880" alt="The ledger: twelve rulings, owner and iOS, Android and web columns, one web cell showing 1 Defect." loading="lazy" decoding="async"></a>
  <figcaption>The footer is obligation coverage: how many platform rules have an assertion or evidence.</figcaption>
</figure>

## Find a ruling

Type in **Search rulings**, or pick **Proposed**, **Ruled**, **Contested** or **Superseded** in the sidebar. Select a row to see the ruling in the Inspector.

<figure class="shot">
  <a href="/tutorials/ledger/search.webp"><img src="/tutorials/ledger/search.webp" width="1400" height="880" alt="The ledger filtered to keypad, the keypad ruling selected and shown in the Inspector." loading="lazy" decoding="async"></a>
  <figcaption>The Inspector shows the current answer and each platform's rule.</figcaption>
</figure>

## Read a ruling

Select a ruling's ID, or **Open ruling**, for its page: the current answer, one cell per platform, the assertions that hold it, the evidence from each pass, its amendments and the defects that cite it.

<figure class="shot">
  <a href="/tutorials/ledger/ruling.webp"><img src="/tutorials/ledger/ruling.webp" width="1400" height="880" alt="The conflict-is-red ruling: answer, cells for iOS, Android and web, unit-test and gate-check assertions, and evidence from pass 001." loading="lazy" decoding="async"></a>
  <figcaption>References such as @token:danger and @screen:play.board#mistakes are checked against Airframe and Starboard.</figcaption>
</figure>

Select a reference to see what it names without leaving the page: a token's value, a component's description or a screen's title. **Open in Airframe** or **Open in Starboard** goes to the record itself.

<figure class="shot">
  <a href="/tutorials/ledger/reference.webp"><img src="/tutorials/ledger/reference.webp" width="1400" height="880" alt="The conflict-is-red ruling with a card open under @token:danger: its value, its value in dark, and Open in Airframe." loading="lazy" decoding="async"></a>
  <figcaption>The card reads the files beside the rulings, so it works before either app is open.</figcaption>
</figure>

## From the command line

```sh
gantry query 'rulings status=ruled'
gantry show conflict-is-red
gantry explain conflict-is-red   # the ruling and every record that cites it
gantry generate                  # docs/design/generated/ledger.md
```
