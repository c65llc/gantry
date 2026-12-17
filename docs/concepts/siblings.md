---
title: "Siblings: Starboard and Airframe"
description: Gantry is one of three tools that keep a product's design in its repository; it holds what was decided, and checks references into the other two.
sidebar:
  order: 6
  label: Siblings
---

Gantry has two siblings from C65 LLC, each holding one part of a product's
design as plain text in its repository:

| Tool | Holds | Answers |
| --- | --- | --- |
| [Starboard](https://starboard.uijig.com/) | the screen registry, flows and wireframes | *where* things appear |
| [Airframe](https://airframe.uijig.com/) | tokens, components and their gates | *what* things are built from |
| **Gantry** | rulings, defects, primers, passes and evidence | *what was decided, and the proof it held* |

**Gantry holds the current ruling.** An Airframe component or token links to
the ruling for its pattern; it does not restate it.

## References across the family

A record can cite a sibling's records the way it cites Gantry's own:

- `@screen:trip.timeline`, or `@screen:trip.timeline#add` for a region,
  names a Starboard screen, `@screen:cart.main~empty` one of its states
  (and `@screen:cart.main~empty#items` a region in it), and `@widget:price-card`, or
  `@widget:price-card#choose` for one of its regions, a Starboard widget;
- `@component:tab-bar` and `@token:tabbar-h` name Airframe's.

Gantry checks a sibling's references only when that sibling's config is in
the repository:

- With `starboard.yaml`, `@screen` and `@widget` references resolve against
  Starboard's `screens.yaml`, regions and states included (a state is one
  the screen's `states:` list names; only a `@screen` names one): a widget is a key under its
  `widgets:`, and its regions are the ones its layout names.
- With `airframe.yaml`, `@token` and `@component` references resolve against
  Airframe's files under its `content` directory (`design-system` by
  default). A token is named as Airframe names it, its group keys joined
  with `-`: `{"tabbar": {"h": {"$value": …}}}` in any `*.tokens.json` is
  `@token:tabbar-h`. A component is the stem of a file in `components/`:
  `components/tab-bar.yaml` is `@component:tab-bar`. Names are
  case-sensitive. When `airframe.yaml` extends a base design system,
  Airframe's `build` writes `airframe.lock.json` at the repository root,
  listing the base's token names; each is a known token too, a retired one
  as much as a retired app token. When the base has components, the lock
  lists their IDs as well, and each is a known component.

A repository can hold more than one Airframe project, such as the
website's tokens at the root and an app's chrome tokens in `web/app`.
`gantry.yaml` names each folder that holds an `airframe.yaml`, relative to
the project root; the default is the root's alone:

```yaml
airframe: [., web/app]
```

`@token` and `@component` references then resolve against all of them,
each read as above from its own `content` directory and its own
`airframe.lock.json`, and an unresolved one names every content directory
it was looked for in (`design-system or web/app/design-system`). A folder
listed there with no `airframe.yaml` is
[`sibling-unreadable`](../rules/sibling-unreadable.md), and the others still resolve.

A reference that does not resolve is [`ref-unresolved`](../rules/ref-unresolved.md), the same as for a
Gantry record, and a dotted token name gets the hyphenated suggestion. From
`examples/reference-slice`, with two refs broken:

```console
$ gantry lint
docs/design/rulings/mobile-tab-bar.md:33: error ref-unresolved: @token:tabbar.gap does not resolve: there is no token tabbar.gap in Airframe's design-system; did you mean @token:tabbar-gap?
docs/design/rulings/mobile-tab-bar.md:34: error ref-unresolved: @component:nav-rail does not resolve: there is no component nav-rail in Airframe's design-system
…
```

A reference Gantry cannot check is never silently clean. Without the
sibling's config, lint counts the unchecked references and says why, once
per sibling, as an info:

```console
$ gantry lint
info sibling-unchecked: 1 @component/@token refs unchecked (no airframe.yaml)
info sibling-unchecked: 1 @screen refs unchecked (no starboard.yaml)
…
```

When the root has no `airframe.yaml` but a folder does (a `website/`
holding the site's own Airframe project, say) and gantry.yaml's `airframe`
list does not name it, the unchecked references are also a warning,
[`sibling-unlisted`](../rules/sibling-unlisted.md), which names the folder
to add.

A sibling config that is present but cannot be read is
[`sibling-unreadable`](../rules/sibling-unreadable.md), and its references stay unchecked. One Airframe
token or component file that cannot be read is skipped on its own, also as
`sibling-unreadable`: its names are left out, and the rest of Airframe still
resolves. The same holds for an `airframe.lock.json` that cannot be read or
has a `version` this Gantry does not read.

## Shared conventions

The three tools share their conventions, so moving between them is cheap:
`version: 1` file formats, kebab-case lint rule IDs with a docs page each,
the same lint JSON shape, a byte-stable `fmt`, a composite GitHub Action
that runs a checksummed release, and `skills install` for coding agents.
