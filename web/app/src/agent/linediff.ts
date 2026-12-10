// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A line diff for the agent's proposed changes: the lines kept, added and
// removed, with unchanged runs longer than the context folded.

export interface DiffLine {
  kind: "same" | "add" | "del" | "fold";
  text: string;
}

/** MAX_CELLS caps the LCS table; past it the diff is shown as all removed, then all added. */
const MAX_CELLS = 4_000_000;

/** diffLines compares before and after line by line (null: no file). */
export function diffLines(before: string | null, after: string | null, context = 3): DiffLine[] {
  const a = before === null || before === "" ? [] : before.replace(/\n$/, "").split("\n");
  const b = after === null || after === "" ? [] : after.replace(/\n$/, "").split("\n");
  // Trim the common head and tail, which is most of a small edit.
  let head = 0;
  while (head < a.length && head < b.length && a[head] === b[head]) head++;
  let tail = 0;
  while (tail < a.length - head && tail < b.length - head && a[a.length - 1 - tail] === b[b.length - 1 - tail]) tail++;
  const am = a.slice(head, a.length - tail);
  const bm = b.slice(head, b.length - tail);
  const middle: DiffLine[] = [];
  if (am.length * bm.length > MAX_CELLS) {
    for (const t of am) middle.push({ kind: "del", text: t });
    for (const t of bm) middle.push({ kind: "add", text: t });
  } else {
    const w = bm.length + 1;
    const lcs = new Uint32Array((am.length + 1) * w);
    for (let i = am.length - 1; i >= 0; i--) {
      for (let j = bm.length - 1; j >= 0; j--) {
        lcs[i * w + j] = am[i] === bm[j] ? (lcs[(i + 1) * w + j + 1] as number) + 1 : Math.max(lcs[(i + 1) * w + j] as number, lcs[i * w + j + 1] as number);
      }
    }
    let i = 0;
    let j = 0;
    while (i < am.length || j < bm.length) {
      if (i < am.length && j < bm.length && am[i] === bm[j]) {
        middle.push({ kind: "same", text: am[i] as string });
        i++;
        j++;
      } else if (i < am.length && (j >= bm.length || (lcs[(i + 1) * w + j] as number) >= (lcs[i * w + j + 1] as number))) {
        // Removals before additions, as a reader expects a replaced line.
        middle.push({ kind: "del", text: am[i] as string });
        i++;
      } else {
        middle.push({ kind: "add", text: bm[j] as string });
        j++;
      }
    }
  }
  const all: DiffLine[] = [
    ...a.slice(0, head).map((text) => ({ kind: "same" as const, text })),
    ...middle,
    ...a.slice(a.length - tail).map((text) => ({ kind: "same" as const, text })),
  ];
  return fold(all, context);
}

/** fold replaces each run of unchanged lines farther than context from a change with one fold line. */
function fold(lines: DiffLine[], context: number): DiffLine[] {
  const near = lines.map(() => false);
  lines.forEach((l, i) => {
    if (l.kind === "same") return;
    for (let k = Math.max(0, i - context); k <= Math.min(lines.length - 1, i + context); k++) near[k] = true;
  });
  const out: DiffLine[] = [];
  let hidden = 0;
  lines.forEach((l, i) => {
    if (near[i]) {
      if (hidden > 0)
        out.push({
          kind: "fold",
          text: `${hidden} unchanged line${hidden === 1 ? "" : "s"}`,
        });
      hidden = 0;
      out.push(l);
    } else hidden++;
  });
  if (hidden > 0)
    out.push({
      kind: "fold",
      text: `${hidden} unchanged line${hidden === 1 ? "" : "s"}`,
    });
  return out;
}
