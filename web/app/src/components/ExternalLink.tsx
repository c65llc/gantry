// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A link out of the app: the docs, the source, a rule's page. In a browser
// or VS Code it opens in a new tab. The desktop app's window may show only
// the app's own pages (web/desktop/src-tauri/src/navigate.rs refuses the
// rest), and it has no way to hand a URL to the browser, so there the link
// is text that names its URL, which can be selected and copied.

import type { ComponentChildren } from "preact";

import { inTauri } from "../host/tauri-messages.ts";

interface Props {
  href: string;
  class?: string;
  children: ComponentChildren;
}

export function ExternalLink({ href, class: cls, children }: Props) {
  if (inTauri()) {
    return (
      <span class={cls ? `${cls} external-link--text` : "external-link--text"}>
        {children} <span class="external-link__url">({href})</span>
      </span>
    );
  }
  return (
    <a class={cls} href={href} target="_blank" rel="noopener noreferrer">
      {children}
    </a>
  );
}

/**
 * textLinks turns every link in root that leaves the page (anything but an
 * in-app "#…" route) into text naming its URL, for the desktop app.
 */
export function textLinks(root: ParentNode): void {
  for (const a of [...root.querySelectorAll("a[href]")]) {
    const href = a.getAttribute("href") ?? "";
    if (href.startsWith("#")) continue;
    const doc = a.ownerDocument;
    const span = doc.createElement("span");
    span.className = "external-link--text";
    span.append(...a.childNodes, doc.createTextNode(" "));
    const url = doc.createElement("span");
    url.className = "external-link__url";
    url.textContent = `(${href})`;
    span.append(url);
    a.replaceWith(span);
  }
}
