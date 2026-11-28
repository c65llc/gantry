// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The record panel's page: its Content-Security-Policy, and a record ID
// that cannot break out of the script or the title it rides in.

import { describe, expect, it } from "vitest";

import { csp, pageHtml } from "../../src/panel.ts";

const SOURCE = "https://example.vscode-cdn.net";

describe("the panel's page", () => {
  it("allows only the bundle's own scripts, styles, fonts and images, blob: images, and no wasm", () => {
    expect(csp(SOURCE, "N0nce")).toBe(
      `default-src 'none'; script-src 'nonce-N0nce' ${SOURCE}; style-src ${SOURCE}; img-src ${SOURCE} blob:; font-src ${SOURCE}`,
    );
    expect(csp(SOURCE, "N0nce")).not.toMatch(/unsafe|wasm/);
  });

  it("sets the record in a nonce'd script before the bundle, with no way out of the script or the title", () => {
    const id = `</script><script>alert(1)</script>"&'`;
    const html = pageHtml({
      cspSource: SOURCE,
      nonce: "N0nce",
      script: `${SOURCE}/embed.js`,
      style: `${SOURCE}/embed.css`,
      config: { view: "ruling", id, name: "proj" },
    });
    expect(html).not.toContain("</script><script>");
    expect(html).toContain("<title>&#60;/script&#62;&#60;script&#62;alert(1)&#60;/script&#62;&#34;&#38;&#39;</title>");
    const scripts = [...html.matchAll(/<script([^>]*)>([\s\S]*?)<\/script>/g)];
    expect(scripts.map((m) => m[1])).toEqual([` nonce="N0nce"`, ` type="module" nonce="N0nce" src="${SOURCE}/embed.js"`]);
    const set = scripts[0]?.[2] ?? "";
    const json = set.replace(/^window\.__GANTRY_EMBED__ = /, "").replace(/;$/, "");
    expect(JSON.parse(json)).toEqual({ view: "ruling", id, name: "proj" });
    expect(html.indexOf("__GANTRY_EMBED__")).toBeLessThan(html.indexOf("embed.js"));
  });
});
