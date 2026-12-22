// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A record's Markdown body (a ruling's answer, a defect's account) as
// HTML that cannot run anything. marked renders it with raw HTML turned
// into text, block and inline alike, and images into their alt text; then
// DOMPurify keeps only a short list of tags and attributes and links to
// http(s), mailto and in-app (#) targets, as in Starboard. References to
// records in the text are linked as RefText links them, except in code.

import { effect } from "@preact/signals";
import DOMPurify from "dompurify";
import type { DOMPurify as Purifier } from "dompurify";
import { Marked } from "marked";
import { useLayoutEffect, useRef } from "preact/hooks";
import { figmaNodeURL } from "@c65llc/gantry-core";
import type { Model } from "@c65llc/gantry-core";

import { inTauri } from "../host/tauri-messages.ts";
import { openRefCard, refButtonClass, referenceOf } from "../ref-card.ts";
import { refHref, splitRefs, suiteReference } from "../refs.ts";
import { hasSuiteRecord, jumpToSuiteRecord } from "../shell-adapter.ts";
import { openFigmaNode } from "../store.ts";
import { textLinks } from "./ExternalLink.tsx";

const ESCAPES: Record<string, string> = { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" };

function escapeHTML(s: string): string {
  return s.replace(/[&<>"']/g, (c) => ESCAPES[c] as string);
}

const marked = new Marked({
  gfm: true,
  async: false,
  renderer: {
    // Raw HTML is never HTML here: it shows as the text it is.
    html(token) {
      const text = escapeHTML(token.text);
      return "block" in token && token.block ? `<p>${text}</p>\n` : text;
    },
    // Nothing is fetched for a body: an image is its alt text.
    image(token) {
      return escapeHTML(token.text);
    },
    // GFM strikes through text between single tildes too, but a body cites
    // screen states as @screen:cart.main~empty, so two such references in
    // one paragraph would strike out the text between them. Only ~~double~~
    // tildes strike through; single ones stay the text they are.
    del(token) {
      const inner = this.parser.parseInline(token.tokens);
      return token.raw.startsWith("~~") ? `<del>${inner}</del>` : `~${inner}~`;
    },
  },
});

const TAGS = [
  "p", "br", "hr", "h1", "h2", "h3", "h4", "h5", "h6", "strong", "em", "del", "code", "pre",
  "blockquote", "ul", "ol", "li", "a", "table", "thead", "tbody", "tr", "th", "td",
];

let purifier: Purifier | undefined;

/** purify is this module's own DOMPurify, whose hook marks outside links. */
function purify(): Purifier {
  if (purifier) return purifier;
  purifier = DOMPurify(window);
  purifier.addHook("afterSanitizeAttributes", (node) => {
    if (node.nodeName === "A" && /^https?:/i.test(node.getAttribute("href") ?? "")) {
      node.setAttribute("rel", "noopener noreferrer");
      node.setAttribute("target", "_blank");
    }
  });
  return purifier;
}

/** linkRefs links the record references in fragment's text, leaving links and code alone. */
function linkRefs(fragment: DocumentFragment, model: Model | null): void {
  const doc = fragment.ownerDocument;
  const walker = doc.createTreeWalker(fragment, NodeFilter.SHOW_TEXT);
  const texts: Text[] = [];
  for (let n = walker.nextNode(); n; n = walker.nextNode()) {
    if (!n.parentElement?.closest("a, code, pre")) texts.push(n as Text);
  }
  const prefix = model?.config.defectPrefix ?? "";
  for (const t of texts) {
    const pieces = splitRefs(t.data, prefix);
    if (pieces.every((p) => !("ref" in p))) continue;
    t.replaceWith(
      ...pieces.map((p) => {
        if (!("ref" in p)) return doc.createTextNode(p.text);
        const figma = p.ref.kind === "figma" ? figmaNodeURL(p.ref.id) : null;
        if (figma && inTauri()) {
          const button = doc.createElement("button");
          button.type = "button";
          button.className = "ref-link ref-link--external";
          button.title = "Open Figma node in the browser";
          button.textContent = p.ref.text;
          button.addEventListener("click", () => {
            void openFigmaNode(p.ref.id);
          });
          return button;
        }
        const href = figma ?? refHref(p.ref.kind, p.ref.id, model);
        const reference = referenceOf(p.ref, model);
        if (reference) {
          const button = doc.createElement("button");
          button.type = "button";
          button.className = refButtonClass(reference);
          button.setAttribute("aria-haspopup", "dialog");
          button.textContent = p.ref.text;
          if (reference.broken) {
            const mark = doc.createElement("span");
            mark.className = "ref-link__broken";
            mark.textContent = " (not found)";
            button.append(mark);
          }
          button.addEventListener("click", () => openRefCard(p.ref, reference, button));
          return button;
        }
        const suite = suiteReference(p.ref.kind, p.ref.id, p.ref.fragment);
        if (suite && hasSuiteRecord(suite.app, suite.kind, suite.id)) {
          const button = doc.createElement("button");
          button.type = "button";
          button.className = "ref-link ref-link--suite";
          button.textContent = p.ref.text;
          button.addEventListener("click", () => jumpToSuiteRecord(suite.app, suite.kind, suite.id));
          return button;
        }
        const el = doc.createElement(href === null ? "code" : "a");
        el.className = href === null ? "ref-unknown" : "ref-link";
        if (href !== null) el.setAttribute("href", href);
        if (figma) {
          el.setAttribute("target", "_blank");
          el.setAttribute("rel", "noopener noreferrer");
        }
        el.textContent = p.ref.text;
        return el;
      }),
    );
  }
}

/** renderMarkdown is text as safe HTML, in a fragment of the page's document. */
export function renderMarkdown(text: string, model: Model | null): DocumentFragment {
  const html = marked.parse(text) as string;
  const fragment = purify().sanitize(html, {
    ALLOWED_TAGS: TAGS,
    ALLOWED_ATTR: ["href", "title", "start"],
    ALLOW_DATA_ATTR: false,
    ALLOWED_URI_REGEXP: /^(?:https?:|mailto:|#)/i,
    RETURN_DOM_FRAGMENT: true,
  });
  linkRefs(fragment, model);
  // The desktop window may not leave the app: outside links are text there.
  if (inTauri()) textLinks(fragment);
  return fragment;
}

interface Props {
  text: string;
  model: Model | null;
  class?: string;
}

export function Markdown({ text, model, class: cls }: Props) {
  const box = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => effect(() => {
    box.current?.replaceChildren(renderMarkdown(text, model));
  }), [text, model]);
  return <div ref={box} class={cls ? `markdown ${cls}` : "markdown"} />;
}
