// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Shared shell: byte-identical in Starboard, Gantry and Airframe, listed in
// web/app/shared-shell.sha256 and checked by test/unit/shared-shell.test.ts.
// Change it in all three with the same diff.
//
// The lines two versions of a file differ in, for History to show.

export interface DiffLine {
  /** "gone" is in the first text only, "new" in the second only; "skip" stands for equal lines left out. */
  kind: "same" | "gone" | "new" | "skip";
  text: string;
}

/** The most line pairs compared; past it the differing middles are given whole, one after the other. */
const MOST_PAIRS = 4_000_000;

const linesOf = (text: string): string[] => {
  if (text === "") return [];
  const lines = text.split("\n");
  if (lines.at(-1) === "") lines.pop();
  return lines;
};

/** middle is the differing part of two texts, by their longest common subsequence. */
function middle(a: readonly string[], b: readonly string[]): DiffLine[] {
  const gone = (text: string): DiffLine => ({ kind: "gone", text });
  const added = (text: string): DiffLine => ({ kind: "new", text });
  if (a.length * b.length > MOST_PAIRS) return [...a.map(gone), ...b.map(added)];
  const width = b.length + 1;
  // lengths[i * width + j] is the longest common subsequence of a from i and b from j.
  const lengths = new Uint32Array((a.length + 1) * width);
  const at = (i: number, j: number): number => lengths[i * width + j] ?? 0;
  for (let i = a.length - 1; i >= 0; i--) {
    for (let j = b.length - 1; j >= 0; j--) lengths[i * width + j] = a[i] === b[j] ? at(i + 1, j + 1) + 1 : Math.max(at(i + 1, j), at(i, j + 1));
  }
  const out: DiffLine[] = [];
  let i = 0;
  let j = 0;
  while (i < a.length || j < b.length) {
    const [x, y] = [a[i], b[j]];
    if (x !== undefined && x === y) {
      out.push({ kind: "same", text: x });
      i++;
      j++;
    } else if (x !== undefined && (y === undefined || at(i + 1, j) >= at(i, j + 1))) {
      out.push(gone(x));
      i++;
    } else {
      out.push(added(y ?? ""));
      j++;
    }
  }
  return out;
}

/** diffLines is what turns before into after, with context equal lines around each change; [] when nothing differs. */
export function diffLines(before: string, after: string, context = 2): DiffLine[] {
  if (before === after) return [];
  const a = linesOf(before);
  const b = linesOf(after);
  let head = 0;
  while (head < a.length && head < b.length && a[head] === b[head]) head++;
  let tail = 0;
  while (tail < a.length - head && tail < b.length - head && a[a.length - 1 - tail] === b[b.length - 1 - tail]) tail++;
  const same = (text: string): DiffLine => ({ kind: "same", text });
  const all = [...a.slice(0, head).map(same), ...middle(a.slice(head, a.length - tail), b.slice(head, b.length - tail)), ...a.slice(a.length - tail).map(same)];
  const isNear = new Uint8Array(all.length);
  all.forEach((line, i) => {
    if (line.kind !== "same") isNear.fill(1, Math.max(0, i - context), i + context + 1);
  });
  const out: DiffLine[] = [];
  let skipped = 0;
  const flush = () => {
    if (skipped > 0) out.push({ kind: "skip", text: `${skipped} unchanged ${skipped === 1 ? "line" : "lines"}` });
    skipped = 0;
  };
  all.forEach((line, i) => {
    if (!isNear[i]) {
      skipped++;
      return;
    }
    flush();
    out.push(line);
  });
  flush();
  // Only the end of the last line differs: a final newline.
  return out.some((line) => line.kind === "gone" || line.kind === "new") ? out : [{ kind: "skip", text: "Only the last line’s ending differs" }];
}
