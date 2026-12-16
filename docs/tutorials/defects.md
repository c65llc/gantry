---
title: File and close a defect
description: Track defects by platform, class and severity, file one against a ruling, and see it on the board.
sidebar:
  order: 6
art:
  image: /tutorials/defects/board.webp
  tools: [gantry]
  alt: The defects board with two open defects.
---

A defect is something a build got wrong against a ruling. Its class says why it was missed (`unruled`, `unseen` or `residue`), its severity how much it matters (`blocking`, `polish` or `future`), and it closes only with an owe: the assertion or gate check that stops it coming back.

## See the defects

Choose **Defects**. The sidebar filters by platform, class and severity; **List** and **Board** switch the layout.

<figure class="shot">
  <a href="/tutorials/defects/list.webp"><img src="/tutorials/defects/list.webp" width="1400" height="880" alt="The defects list: D-001 Hint cell reads as a mistake in dark mode, open, polish, residue, on the web." loading="lazy" decoding="async"></a>
  <figcaption>Each card shows its severity, class, platforms, rulings and frames.</figcaption>
</figure>

## File one

Choose **New defect**. Give it a title, a class and a severity, tick the rulings it breaks and the platforms it is on, and tick any frames that show it. The preview at the foot is the file it will write.

<figure class="shot">
  <a href="/tutorials/defects/new.webp"><img src="/tutorials/defects/new.webp" width="1400" height="880" alt="The New defect form: title, class residue, severity polish, the keypad ruling and the web platform ticked." loading="lazy" decoding="async"></a>
  <figcaption>From Compare, Flag Discrepancy opens this form with the frames already ticked.</figcaption>
</figure>

**File defect** writes it under the next ID. On the **Board** it joins the Open column.

<figure class="shot">
  <a href="/tutorials/defects/board.webp"><img src="/tutorials/defects/board.webp" width="1400" height="880" alt="The board: D-001 and the new D-002 in Open, none yet in Fixed, Closed or Wontfix." loading="lazy" decoding="async"></a>
  <figcaption>A defect closes once its owes are recorded: the gate check or assertion that keeps it fixed.</figcaption>
</figure>

## From the command line

```sh
gantry new defect --title "Keypad counts are hard to read in dark mode" \
  --class residue --severity polish --ruling keypad --platform web
gantry close --owes 'gate:ninefold#no-literal-colour' D-002
```
