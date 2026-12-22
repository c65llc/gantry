// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The card a reference opens: what the record is called and what its app
// says of it (a token's value, a screen's status), and the way to it there.
// For a reference that leads nowhere it says why, and the name it most
// likely meant. One card serves the page. It is a popover: Escape or a
// click elsewhere shuts it, and focus goes back to the reference.

import { useLayoutEffect, useRef } from "preact/hooks";

import { demoIn } from "../demo.ts";
import { inTauri } from "../host/tauri-messages.ts";
import { refCard, siblingOf } from "../ref-card.ts";
import type { OpenRefCard } from "../ref-card.ts";
import { suiteReference } from "../refs.ts";
import { hasSuiteRecord, jumpToSuiteRecord } from "../shell-adapter.ts";
import { app } from "../store.ts";
import { ExternalLink } from "./ExternalLink.tsx";
import "./ref-card.css";

/** The gap between the card and the reference, and the window's edge, in pixels. */
const GAP = 6;

/** place puts card under its opener, or above it when there is no room below, inside the window. */
function place(card: HTMLElement, opener: HTMLElement): void {
  const at = opener.getBoundingClientRect();
  const { width, height } = card.getBoundingClientRect();
  const below = at.bottom + GAP;
  const top = below + height + GAP <= innerHeight ? below : Math.max(GAP, at.top - height - GAP);
  card.style.top = `${top}px`;
  card.style.left = `${Math.max(GAP, Math.min(at.left, innerWidth - width - GAP))}px`;
}

/** Way is how to reach the record: its page in the app beside this one, on the web, or in words. */
function Way({ card }: { card: OpenRefCard }) {
  const { ref } = card;
  const sibling = siblingOf(ref, demoIn(app.host.value));
  if (!sibling) return null;
  const record = suiteReference(ref.kind, ref.id, ref.fragment);
  if (record && hasSuiteRecord(record.app, record.kind, record.id)) {
    return (
      <button type="button" class="button" onClick={() => {
        refCard.value = null;
        jumpToSuiteRecord(record.app, record.kind, record.id);
      }}>Open in {sibling.name}</button>
    );
  }
  if (inTauri() || app.host.value?.kind === "vscode") {
    return <p class="ref-card__note">Open this project in {sibling.name} to see it there.</p>;
  }
  return (
    <>
      <ExternalLink class="button" href={sibling.href}>Open in {sibling.name}</ExternalLink>
      {demoIn(app.host.value) ? null : <p class="ref-card__note">In a new tab, where you open this project’s folder.</p>}
    </>
  );
}

/** Swatch paints a colour; one this browser cannot paint is left to its value. */
function Swatch({ color }: { color: string }) {
  if (!CSS.supports("color", color)) return null;
  return <span class="ref-card__swatch" ref={(el) => el?.style.setProperty("--swatch", color)} />;
}

function Card({ card }: { card: OpenRefCard }) {
  const box = useRef<HTMLDivElement>(null);
  const { ref, reference, opener } = card;
  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return undefined;
    el.showPopover();
    place(el, opener);
    el.focus();
    // The page moves under a card that stays put.
    const close = () => { refCard.value = null; };
    addEventListener("resize", close);
    addEventListener("hashchange", close);
    return () => {
      removeEventListener("resize", close);
      removeEventListener("hashchange", close);
    };
  }, [opener]);
  return (
    <div
      ref={box}
      class="ref-card"
      popover="auto"
      role="dialog"
      aria-label={ref.text}
      tabIndex={-1}
      onToggle={(event) => {
        if (event.newState !== "closed" || refCard.peek() !== card) return;
        // Escape leaves focus in the card, or nowhere; a click elsewhere has moved it.
        const held = document.activeElement;
        refCard.value = null;
        if (held === null || held === document.body || box.current?.contains(held)) opener.focus();
      }}
    >
      {reference.title ? <p class="ref-card__title">{reference.title}</p> : null}
      <code class="ref-card__ref">{ref.text}</code>
      {reference.broken ? (
        <>
          <p class="ref-card__broken"><strong>Not found:</strong> {reference.broken}.</p>
          {reference.nearest ? <p>Nearest name: <code>{reference.nearest}</code></p> : null}
        </>
      ) : (
        <>
          {reference.facts.length > 0 ? (
            <dl class="ref-card__facts">
              {reference.facts.map((fact) => <div key={fact.label}><dt>{fact.label}</dt><dd>{fact.color ? <Swatch color={fact.color} /> : null}{fact.value}</dd></div>)}
            </dl>
          ) : null}
          <Way card={card} />
        </>
      )}
    </div>
  );
}

/** RefCard is the open reference's card, if one is open. */
export function RefCard() {
  const card = refCard.value;
  return card ? <Card key={card.ref.text} card={card} /> : null;
}
