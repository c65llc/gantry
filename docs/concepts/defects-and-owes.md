---
title: Defects and owes
description: A defect records what went wrong against a ruling; its class says what closing it owes, so every fix leaves something behind that stops the next one.
sidebar:
  order: 2
---

A **defect** is a UI that does not match its ruling, in `defects/<id>.md`.
Its front matter says where and how badly; its body says what the frame
shows, what the ruling says instead, and the root cause.

```yaml
---
id: D-0042
title: The tab bar clips under the home indicator on a small iPhone
platforms: [ios]
rulings: [mobile-tab-bar]
severity: blocking
class: unseen
status: closed
frames: ["037-ios-06-tab-bar"]
owes:
  - kind: assertion
    ref: {kind: ui-test, ref: TabBarIOSTests.testBarClearsTheHomeIndicator, platform: ios}
---
```

`gantry new defect` writes an open one under the next free ID. A defect
cites the ruling it breaks ([`defect-ruling-missing`](../rules/defect-ruling-missing.md)), except a defect of
class `unruled`, which must cite a `proposed` stub ruling made for it
([`unruled-without-stub`](../rules/unruled-without-stub.md)). Its frames must be in the evidence manifest
([`frame-unresolved`](../rules/frame-unresolved.md)).

## Status

`open`, then `fixed` (the code landed), then `closed` (its owes are
discharged). `wontfix` closes it without a fix and gives a `wontfixReason`.

## Classes and owes

A defect's **class** is its root cause, and `gantry.yaml` says what closing
each class **owes**: something that keeps the defect from coming back. The
shipped profiles use these nine:

| Class | What went wrong | Closing owes |
| --- | --- | --- |
| `unruled` | No ruling covers the pattern | an amendment |
| `unread` | It is built differently from the ruling: a ruling answers it, and the change did not follow it | an assertion |
| `mistranslated` | The ruling is right, and one platform's port got it wrong | a primer line |
| `contested` | The ruling itself is disputed | an amendment |
| `unwired` | The ruling holds, but nothing enforces it | an assertion |
| `unseen` | Nobody looked at the screen | a gate check, or a `ui-test` assertion |
| `residue` | Something an earlier ruling retired is still shipping | a gate check |
| `motion` | An animation plays off its Airframe `transition` token ([`gantry motion`](../guides/motion.md)) | a gate check, or an amendment that accepts the drift |
| `interaction` | An interaction does something other than Starboard's `on:` says | a `ui-test` assertion |

The class names and their owes are yours to change in `gantry.yaml`
(`defects.classes`); `anyOf` needs one of the kinds and `allOf` needs every
one.

An owe is one of four kinds, written on the command line as:

- `assertion:<kind>:<platform>:<symbol>`, a test that holds the ruling;
- `primer:<platform>:<line-id>`, a [primer](primers.md) line;
- `gate:<gate>#<check>`, a check a [gate](lint-rungs-and-gates.md)
  declares, never just the gate;
- `amendment:<ruling>@<date>`, an [amendment](rulings-and-cells.md#amendments).

`gantry close --owes <owe>... <defect>` closes a defect and exits 1 when the
owes do not satisfy its class ([`defect-closed-owing`](../rules/defect-closed-owing.md)). Every owe must exist
([`owes-unresolved`](../rules/owes-unresolved.md)).

## IDs are addresses

A defect ID is the configured prefix and a number, `D-0042`. Once published
it is never renumbered or deleted: with `lint --base`, an ID that existed at
the branch's fork point and is gone is [`defect-id-removed`](../rules/defect-id-removed.md). Two branches that
take the same new number are [`defect-id-collision`](../rules/defect-id-collision.md), and the finding names the
next free ID. A project adopting Gantry with older IDs that were published
twice keeps them with a letter suffix (`D-249b`, with `legacyDuplicateOf`);
a new defect never takes one ([`defect-id-suffix-new`](../rules/defect-id-suffix-new.md)).
