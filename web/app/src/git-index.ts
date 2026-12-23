// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Whether git has a record as it is now, asked before Gantry undoes the
// edit that made it. Git's index (.git/index) lists every tracked file with
// the hash of the text git holds for it, staged or committed: when that is
// the hash of the text the file has, the record is git's, and is amended
// rather than taken back. Nothing here runs git. Starboard reads the index
// the same way before it deletes a file (its web/app/src/git-saved.ts).
//
// The format: https://git-scm.com/docs/index-format

import type { GitHeld } from "./host/history-port.ts";

/** Object types and modes an index entry may have: a plain file, an executable one, a link, a submodule, a sparse folder. */
const MODES: ReadonlySet<number> = new Set([0o100644, 0o100755, 0o120000, 0o160000, 0o040000]);

const HEADER = 12;
/** An entry's fixed part, in a repository of SHA-1 objects: ten 32-bit fields, the hash, the flags. */
const FIXED = 62;
const HASH_AT = 40;
const HASH = 20;

/** IndexFormatError is an index this reader does not know: a newer version, SHA-256 objects, a split index. */
class IndexFormatError extends Error {
  override name = "IndexFormatError";
}

interface Entry {
  hash: string;
  /** Not 0 while a merge is unresolved. */
  stage: number;
}

const hex = (bytes: Uint8Array): string => Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");

/** entryOf is the index's entry for path, or null when it lists none. It throws IndexFormatError. */
function entryOf(index: Uint8Array, path: string): Entry | null {
  const view = new DataView(index.buffer, index.byteOffset, index.byteLength);
  if (index.length < HEADER + HASH || view.getUint32(0) !== 0x44495243) throw new IndexFormatError("not a git index");
  const version = view.getUint32(4);
  if (version < 2 || version > 4) throw new IndexFormatError(`index version ${version}`);
  const decoder = new TextDecoder();
  let found: Entry | null = null;
  let name: Uint8Array = new Uint8Array();
  let at = HEADER;
  for (let left = view.getUint32(8); left > 0; left--) {
    if (at + FIXED > index.length || !MODES.has(view.getUint32(at + 24))) throw new IndexFormatError("an entry it does not know");
    const flags = view.getUint16(at + HASH_AT + HASH);
    const isExtended = version >= 3 && (flags & 0x4000) !== 0;
    let from = at + FIXED + (isExtended ? 2 : 0);
    let kept = 0;
    if (version === 4) {
      // A name is stored as how much to cut from the end of the one before it, then what to add.
      let byte = index[from++] ?? 0;
      let cut = byte & 0x7f;
      while (byte & 0x80) {
        byte = index[from++] ?? 0;
        cut = ((cut + 1) << 7) | (byte & 0x7f);
      }
      kept = name.length - cut;
      if (kept < 0) throw new IndexFormatError("a name it does not know");
    }
    const end = index.indexOf(0, from);
    if (end < 0) throw new IndexFormatError("a name with no end");
    const next = new Uint8Array(kept + end - from);
    next.set(name.subarray(0, kept));
    next.set(index.subarray(from, end), kept);
    name = next;
    if (decoder.decode(name) === path) found = { hash: hex(index.subarray(at + HASH_AT, at + HASH_AT + HASH)), stage: (flags >> 12) & 3 };
    // Before version 4, zeros pad an entry to a multiple of eight bytes.
    at = version === 4 ? end + 1 : at + ((end - at + 8) & ~7);
  }
  // A split index keeps most entries in another file, named by this extension.
  while (at + 8 <= index.length - HASH) {
    if (view.getUint32(at) === 0x6c696e6b) throw new IndexFormatError("a split index");
    at += 8 + view.getUint32(at + 4);
  }
  return found;
}

/** blobHash is the hash git gives a file of text. */
async function blobHash(text: string): Promise<string> {
  const body = new TextEncoder().encode(text);
  const head = new TextEncoder().encode(`blob ${body.length}\0`);
  const all = new Uint8Array(head.length + body.length);
  all.set(head);
  all.set(body, head.length);
  return hex(new Uint8Array(await crypto.subtle.digest("SHA-1", all)));
}

/** savedInIndex says what index, a git index's bytes, holds for the file at path (from the repository's top) whose text is text. */
export async function savedInIndex(index: Uint8Array, path: string, text: string): Promise<GitHeld> {
  let entry: Entry | null;
  try {
    entry = entryOf(index, path);
  } catch (error) {
    console.warn("Gantry could not read the project's git index.", error);
    return "unknown";
  }
  if (!entry) return "untracked";
  if (entry.stage !== 0) return "changed";
  // With core.autocrlf the file has CRLF where git holds LF.
  for (const form of new Set([text, text.replaceAll("\r\n", "\n")])) if ((await blobHash(form)) === entry.hash) return "saved";
  return "changed";
}
