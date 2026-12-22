// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Which reference's card is open (components/RefCard.tsx), and what a
// reference leads to. A reference to a Starboard or Airframe record, and
// one that leads nowhere, is a button that opens its card.

import { signal } from "@preact/signals";
import type { Model, Reference } from "@c65llc/gantry-core";

import type { Ref } from "./refs.ts";

export interface OpenRefCard {
  ref: Ref;
  reference: Reference;
  /** The button that opened it: the card sits by it, and focus goes back to it. */
  opener: HTMLElement;
}

export const refCard = signal<OpenRefCard | null>(null);

/** referenceOf is what core says ref leads to, or null for one of the ledger's own records and one it could not check. */
export function referenceOf(ref: Ref, model: Model | null): Reference | null {
  // A bare defect ID is the reference @defect:<id>.
  const written = ref.kind === "defect" ? `@defect:${ref.id}` : ref.text;
  return model && Object.hasOwn(model.references, written) ? (model.references[written] ?? null) : null;
}

/** The class of the button that stands for a reference to reference. */
export function refButtonClass(reference: Reference): string {
  return reference.broken ? "ref-link ref-link--card ref-link--broken" : "ref-link ref-link--card";
}

/** openRefCard opens ref's card by the button opener. */
export function openRefCard(ref: Ref, reference: Reference, opener: HTMLElement): void {
  refCard.value = { ref, reference, opener };
}

/** The apps' own pages on the web: each opens a project folder, or a demo by name, at the route after the #. */
const HOSTED = { starboard: "https://starboard.uijig.com/app/", airframe: "https://airframe.uijig.com/app/" } as const;

type Sibling = keyof typeof HOSTED;

/** Which app holds each kind of record, and the route of its page there. */
const SIBLINGS: Partial<Record<Ref["kind"], { app: Sibling; name: string; view: string }>> = {
  screen: { app: "starboard", name: "Starboard", view: "screens" },
  widget: { app: "starboard", name: "Starboard", view: "widgets" },
  token: { app: "airframe", name: "Airframe", view: "tokens" },
  component: { app: "airframe", name: "Airframe", view: "components" },
};

/** siblingOf is the app that holds ref's record, and its address there on the web (in the demo open here, if one is); null for the ledger's own. */
export function siblingOf(ref: Ref, demo: string | null): { name: string; href: string } | null {
  const sibling = SIBLINGS[ref.kind];
  if (!sibling) return null;
  const query = demo ? `?demo=${encodeURIComponent(demo)}` : "";
  return { name: sibling.name, href: `${HOSTED[sibling.app]}${query}#/${sibling.view}/${encodeURIComponent(ref.id)}` };
}
