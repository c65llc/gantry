// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A line diff for an edit's preview: the longest common subsequence of
// the two texts' lines, then the rest as removed and added. Record files
// are small, so the quadratic table is fine.

export interface DiffLine {
  op: "same" | "add" | "del";
  text: string;
}

/** lines splits text into lines; a final newline ends the last line rather than starting another. */
function lines(text: string): string[] {
  if (text === "") return [];
  const out = text.split("\n");
  if (out[out.length - 1] === "") out.pop();
  return out;
}

/** lineDiff turns a into b, line by line; at a change, removed lines come before added ones. */
export function lineDiff(a: string, b: string): DiffLine[] {
  const x = lines(a);
  const y = lines(b);
  const n = x.length;
  const m = y.length;
  // lcs[i][j] is the LCS length of x[i:] and y[j:].
  const lcs = Array.from({ length: n + 1 }, () => new Array<number>(m + 1).fill(0));
  for (let i = n - 1; i >= 0; i--) {
    const row = lcs[i] as number[];
    const below = lcs[i + 1] as number[];
    for (let j = m - 1; j >= 0; j--) {
      row[j] = x[i] === y[j] ? (below[j + 1] as number) + 1 : Math.max(below[j] as number, row[j + 1] as number);
    }
  }
  const out: DiffLine[] = [];
  let i = 0;
  let j = 0;
  while (i < n && j < m) {
    if (x[i] === y[j]) {
      out.push({ op: "same", text: x[i] as string });
      i++;
      j++;
    } else if ((lcs[i + 1]?.[j] as number) >= (lcs[i]?.[j + 1] as number)) {
      out.push({ op: "del", text: x[i++] as string });
    } else {
      out.push({ op: "add", text: y[j++] as string });
    }
  }
  while (i < n) out.push({ op: "del", text: x[i++] as string });
  while (j < m) out.push({ op: "add", text: y[j++] as string });
  return out;
}
