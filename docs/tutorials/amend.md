---
title: Amend a ruling
description: Change a ruling's answer with a record of why, who decided and what it replaces, and see the amendment on the ruling.
sidebar:
  order: 3
art:
  image: /tutorials/amend/amended.webp
  tools: [gantry]
  alt: The keypad ruling's amendments, newest first, after saving a design change.
---

A ruling's answer changes by amendment, never by a silent edit: each amendment records the date, a summary, what it replaces, the kind of change and who made it, so the ledger keeps its history.

## Open the form

Open the **keypad** ruling and choose **Amend this ruling**.

<figure class="shot">
  <a href="/tutorials/amend/ruling.webp"><img src="/tutorials/amend/ruling.webp" width="1400" height="880" alt="The keypad ruling page with its answer, cells and evidence." loading="lazy" decoding="async"></a>
  <figcaption>The amend form sits at the foot of the ruling page.</figcaption>
</figure>

## Say what changed

Write a **Summary**. Pick what it **Replaces** (an earlier section, or nothing for a new rule), the **Change** (here the rule itself) and **By** (who decided: design, engineering, a platform owner). Optionally name the **Pass** that prompted it and the **Assertions** that now hold it. Then edit the current answer or a platform's rule below.

<figure class="shot">
  <a href="/tutorials/amend/form.webp"><img src="/tutorials/amend/form.webp" width="1400" height="880" alt="The amend form: summary, Replaces nothing, Change answer, By design, and the current answer with a sentence added." loading="lazy" decoding="async"></a>
  <figcaption>The preview under the form shows the diff and lint's findings before you save.</figcaption>
</figure>

## Save it

**Save amendment** writes the ruling. The amendment heads the list on the ruling page, with the date and who made it.

<figure class="shot">
  <a href="/tutorials/amend/amended.webp"><img src="/tutorials/amend/amended.webp" width="1400" height="880" alt="The keypad ruling's amendments: today's by design above the one from pass 001." loading="lazy" decoding="async"></a>
  <figcaption>Older amendments stay, so a reader sees how the answer got here.</figcaption>
</figure>

## From the command line

```sh
gantry amend --summary "Dark keypad counts use the secondary text colour." \
  --replaces none --change answer --by design keypad
gantry lint
```
