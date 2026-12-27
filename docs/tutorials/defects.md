---
title: File and close a defect
description: Track defects by platform, class and severity, file one against a ruling, see it on the board, and close it with proof.
sidebar:
  order: 6
art:
  image: /tutorials/defects/board.webp
  tools: [gantry]
  alt: The defects board with two open defects.
---

**[Open Ninefold in Gantry](https://gantry.uijig.com/app/?demo=sudoku#/defects)** · Edits stay in this tab. [Download the project](https://uijig.com/sudoku-example.tar.gz) for local work.

A defect is something a build got wrong against a ruling. Its class says why it was missed (`unruled`, `unseen` or `residue` here; the form says what each means), its severity how much it matters (`blocking`, `polish` or `future`), and it closes only with an owe: the assertion or gate check that stops it coming back.

## See the defects

Choose **Defects**. The sidebar filters by platform, class and severity; **List** and **Board** switch the layout.

<figure class="shot">
  <a href="/tutorials/defects/list.webp"><img src="/tutorials/defects/list.webp" width="1400" height="880" alt="The defects list: D-001 Hint cell reads as a mistake in dark mode, open, polish, unseen, on the web." loading="lazy" decoding="async"></a>
  <figcaption>Each card shows its severity, class, platforms, rulings and frames.</figcaption>
</figure>

## File one

Choose **New defect**. Say what is wrong, pick a class and a severity, tick the rulings it breaks and the platforms it is on, and tick any frames that show it. The preview at the foot is the file it will write. Escape keeps what you typed for later; **Cancel** drops it.

<figure class="shot">
  <a href="/tutorials/defects/new.webp"><img src="/tutorials/defects/new.webp" width="1400" height="880" alt="The New defect form: title, class unseen, severity polish, the keypad ruling and the web platform ticked." loading="lazy" decoding="async"></a>
  <figcaption>From Compare, Flag Discrepancy opens this form with the frames already ticked.</figcaption>
</figure>

**File defect** writes it under the next ID. On the **Board** it joins the Open column.

<figure class="shot">
  <a href="/tutorials/defects/board.webp"><img src="/tutorials/defects/board.webp" width="1400" height="880" alt="The board: D-001 and the new D-002 in Open, none yet in Fixed, Closed or Won't fix." loading="lazy" decoding="async"></a>
  <figcaption>The board has a column for each status.</figcaption>
</figure>

## Read and change it

Select a defect's ID to read its whole account in the Inspector, with its frames and the rulings it breaks. **Edit defect** changes the record, and **Mark as fixed** moves it to Fixed once the build is right. **Won't fix…** asks for the reason and keeps it on the defect.

<figure class="shot">
  <a href="/tutorials/defects/read.webp"><img src="/tutorials/defects/read.webp" width="1400" height="880" alt="D-001 in the Inspector: what is wrong, its class and severity in plain words, its rulings and frames, and the buttons Close with proof, Mark as fixed and Edit defect." loading="lazy" decoding="async"></a>
  <figcaption>Fixed means the build is right; closed means something stops it coming back.</figcaption>
</figure>

## Close it

Choose **Close** on the defect's card, or **Close with proof** in the Inspector. The dialog offers only the proof the defect's class accepts: a gate and its check, a test, a primer line, or the amendment that settled it. **Add proof** records it, and **Close defect** is ready when nothing is missing.

<figure class="shot">
  <a href="/tutorials/defects/close.webp"><img src="/tutorials/defects/close.webp" width="1400" height="880" alt="The Close D-001 dialog: a gate and a check to pick, and under Missing proof, the gate check it still needs." loading="lazy" decoding="async"></a>
  <figcaption>What a defect owes depends on its class, set in gantry.yaml.</figcaption>
</figure>

## From the command line

```sh
gantry new defect --title "Keypad counts are hard to read in dark mode" \
  --class unseen --severity polish --ruling keypad --platform web
```

Use the ID printed above. In a fresh copy this is D-002. The example already uses a readable pair. To check your own fix, rebuild the tokens and run the gate with Airframe on your path. The `key-count` rule measures the count against the key background in both appearances. A check for literal colours alone cannot establish readability.

```sh
airframe build && gantry sweep --gate ninefold
```

Only after the gate passes, link its check to the defect. Closing records the reference without running it.

```sh
gantry close --owes 'gate:ninefold#key-count-contrast' D-002
```
