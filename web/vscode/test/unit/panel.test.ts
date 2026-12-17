// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The record panel's page: its Content-Security-Policy, and a record ID
// that cannot break out of the script or the title it rides in; and what
// it lets the page write: a core.edit result, exactly, under the content
// directory, inside the project once links are resolved.

import { mkdirSync, mkdtempSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { realpath } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import { EditRaceError, PendingEdits } from "../../../app/src/host/host.ts";
import { csp, outsideRecords, pageHtml, resolvesUnder } from "../../src/panel.ts";

const SOURCE = "https://example.vscode-cdn.net";

describe("the panel's page", () => {
  it("allows only the bundle's own scripts, styles, fonts and images, blob: images and clips, and no wasm", () => {
    expect(csp(SOURCE, "N0nce")).toBe(
      `default-src 'none'; script-src 'nonce-N0nce' ${SOURCE}; style-src ${SOURCE}; img-src ${SOURCE} blob:; media-src ${SOURCE} blob:; font-src ${SOURCE}`,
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

describe("what the panel writes", () => {
  it("PendingEdits takes only every edit not yet confirmed, together and exactly", () => {
    const A = "docs/design/rulings/a.md";
    const B = "docs/design/rulings/b.md";
    const edits = new PendingEdits();
    expect(edits.matches({})).toBe(false);
    edits.add({ [A]: "amended" }, edits.mark());
    expect(edits.matches({ [A]: "amended" })).toBe(true);
    expect(edits.matches({ [A]: "amended\n" })).toBe(false);
    expect(edits.matches({ [A]: "amended", [B]: "x" })).toBe(false);
    // Kept after a write until confirmed, for Save again.
    expect(edits.matches({ [A]: "amended" })).toBe(true);
    // A later edit is computed with the earlier laid over, and only both together are taken.
    expect(edits.over({ [A]: "read", [B]: "read" })).toEqual({ [A]: "amended", [B]: "read" });
    edits.add({ [A]: "amended twice", [B]: "x" }, edits.mark());
    expect(edits.matches({ [A]: "amended" })).toBe(false);
    expect(edits.matches({ [A]: "amended twice", [B]: "x" })).toBe(true);
    // Confirmed (or read afresh): nothing more is taken, and a result computed across it is refused.
    const mark = edits.mark();
    edits.clear();
    expect(() => edits.add({ [A]: "stale" }, mark)).toThrow(EditRaceError);
    expect(edits.empty).toBe(true);
    expect(edits.matches({ [A]: "amended twice", [B]: "x" })).toBe(false);
    expect(edits.matches({ [A]: "stale" })).toBe(false);
    // A deletion (the desktop app's generated pages) removes the file from what core is given.
    edits.add({ [B]: null }, edits.mark());
    expect(edits.over({ [A]: "a", [B]: "b" })).toEqual({ [A]: "a" });
  });

  it("PendingEdits refuses an edit computed while another was added, so nothing uncomputed is taken", () => {
    const A = "docs/design/rulings/a.md";
    const edits = new PendingEdits();
    const first = edits.mark();
    const second = edits.mark();
    edits.add({ [A]: "one" }, first);
    // The second was worked out without the first: laid over it, it would drop it.
    expect(() => edits.add({ [A]: "two, without one" }, second)).toThrow(EditRaceError);
    expect(edits.matches({ [A]: "two, without one" })).toBe(false);
    expect(edits.matches({ [A]: "one" })).toBe(true);
    // Marked after the first was added, it is taken.
    edits.add({ [A]: "one, two" }, edits.mark());
    expect(edits.matches({ [A]: "one, two" })).toBe(true);
  });

  it("PendingEdits holds a write's files to their text before or after it, and after alone once it landed", async () => {
    const A = "docs/design/rulings/a.md";
    const B = "docs/design/rulings/b.md";
    const edits = new PendingEdits();
    const disk = new Map<string, string>([[A, "a"]]);
    const read = (p: string) => Promise.resolve(disk.get(p) ?? null);
    // A write of A and B that fails after A: either may be either.
    expect(await edits.begin({ [A]: "a2", [B]: "b2" }, read)).toBe(true);
    disk.set(A, "a2");
    expect(await edits.begin({ [A]: "a2", [B]: "b2" }, read)).toBe(true);
    // The user edits A since: the retry is refused, whatever it would write.
    disk.set(A, "typed since");
    expect(await edits.begin({ [A]: "a2", [B]: "b2" }, read)).toBe(false);
    // Landed: only the text it gave is allowed.
    disk.set(A, "a2");
    expect(await edits.begin({ [A]: "a2", [B]: "b2" }, read)).toBe(true);
    disk.set(B, "b2");
    edits.landed({ [A]: "a2", [B]: "b2" });
    expect(await edits.begin({ [A]: "a2", [B]: "b2" }, read)).toBe(true);
    edits.landed({ [A]: "a2", [B]: "b2" });
    disk.set(B, "made since");
    expect(await edits.begin({ [A]: "a2", [B]: "b2" }, read)).toBe(false);
    // A save that changed the text (format on save): held to either.
    edits.landed({ [A]: "a2" }, { [A]: "a2\n" });
    disk.set(B, "b2");
    disk.set(A, "a2\n");
    expect(await edits.begin({ [A]: "a2", [B]: "b2" }, read)).toBe(true);
    edits.landed({ [A]: "a2" }, { [A]: "a2\n" });
    disk.set(A, "a2");
    expect(await edits.begin({ [A]: "a2", [B]: "b2" }, read)).toBe(true);
    edits.landed({ [A]: "a2" }, { [A]: "a2\n" });
    disk.set(A, "a2, typed");
    expect(await edits.begin({ [A]: "a2", [B]: "b2" }, read)).toBe(false);
    // A fresh read forgets every write.
    edits.clear();
    expect(await edits.begin({ [A]: "a3" }, read)).toBe(true);
  });

  it("outsideRecords keeps writes under the content directory, out of hidden and skipped folders", () => {
    expect(outsideRecords("docs/design/rulings/a.md", "docs/design")).toBeUndefined();
    expect(outsideRecords("gantry.yaml", "docs/design")).toBeUndefined();
    expect(outsideRecords(".git/config", "docs/design")).toMatch(/not under the content directory/);
    expect(outsideRecords(".vscode/tasks.json", "docs/design")).toMatch(/not under the content directory/);
    expect(outsideRecords("docs/designs/a.md", "docs/design")).toMatch(/not under/);
    expect(outsideRecords("docs/design/.git/config", "docs/design")).toMatch(/hidden or skipped/);
    expect(outsideRecords(".git/config", ".")).toMatch(/hidden or skipped/);
    expect(outsideRecords("node_modules/x/index.js", ".")).toMatch(/hidden or skipped/);
    expect(outsideRecords("rulings/a.md", ".")).toBeUndefined();
  });

  it.skipIf(process.platform === "win32")("resolvesUnder follows symbolic links, and a new file by its nearest folder", async () => {
    const base = await realpath(mkdtempSync(join(tmpdir(), "gantry-panel-")));
    try {
      const root = join(base, "proj");
      const outside = join(base, "outside");
      mkdirSync(join(root, "docs"), { recursive: true });
      mkdirSync(outside);
      writeFileSync(join(root, "docs", "a.md"), "");
      symlinkSync(outside, join(root, "docs", "out"));
      symlinkSync(join(root, "docs"), join(base, "proj-link"));
      expect(await resolvesUnder(root, join(root, "docs", "a.md"))).toBe(true);
      expect(await resolvesUnder(root, join(root, "docs", "new", "deep.md"))).toBe(true);
      expect(await resolvesUnder(root, join(root, "docs", "out", "x.md"))).toBe(false);
      expect(await resolvesUnder(join(base, "pro"), join(root, "docs", "a.md"))).toBe(false);
      expect(await resolvesUnder(root, join(base, "proj-link", "a.md"))).toBe(true);
    } finally {
      rmSync(base, { recursive: true, force: true });
    }
  });
});
