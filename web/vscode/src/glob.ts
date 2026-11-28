// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// A glob matcher with the semantics of Go's doublestar, which core reads a
// platform's test globs with: `**` as a whole path component (any number of
// directories, none included), `*` and `?` that stop at "/", `{a,b}`
// alternation, `[a-c]` / `[!a]` / `[^a]` classes, and `\` to escape. A
// malformed glob matches nothing, as core has it. test/fixtures/glob-golden.json,
// which Go generates from doublestar itself, holds this to its answers.

// Any number of directories, none included: what a "**" followed by "/" matches.
const DIRS = "(?:[^/]*/)*";

const cache = new Map<string, RegExp | null>();

/** globMatch reports whether the slash path name matches glob. */
export function globMatch(glob: string, name: string): boolean {
  let re = cache.get(glob);
  if (re === undefined) {
    re = compile(glob);
    cache.set(glob, re);
  }
  return re !== null && re.test(name);
}

/** matchesAny reports whether name matches one of globs. */
export function matchesAny(globs: readonly string[], name: string): boolean {
  return globs.some((g) => globMatch(g, name));
}

/** literal is c as itself in a regular expression: only the syntax characters are escaped, the one escape the `u` flag allows. */
function literal(c: string): string {
  return c.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

/** classLiteral is c as itself inside a regular-expression class. */
function classLiteral(c: string): string {
  return c.replace(/[\\\]^-]/g, "\\$&");
}

/** compile is glob as a regular expression, or null when it is malformed. */
function compile(glob: string): RegExp | null {
  let out = "";
  let depth = 0;
  const n = glob.length;
  for (let i = 0; i < n; i++) {
    const c = glob.charAt(i);
    switch (c) {
      case "\\":
        if (i + 1 >= n) return null;
        out += literal(glob.charAt(++i));
        break;
      case "*": {
        let j = i;
        while (glob.charAt(j + 1) === "*") j++;
        const starts = i === 0 || glob.charAt(i - 1) === "/";
        const ends = j + 1 === n || glob.charAt(j + 1) === "/";
        if (j === i + 1 && starts && ends) {
          if (j + 1 === n) {
            if (i === 0 || out.endsWith(DIRS)) {
              // "**" alone, or after another "**/": anything.
              out += ".*";
            } else {
              // "/**" at the end: everything below, and the directory itself.
              out = `${out.slice(0, -1)}(?:/.*)?`;
            }
          } else {
            // "**/": any number of directories, none included.
            out += DIRS;
            j++;
          }
        } else {
          // Three or more stars, ending the glob, need a character (doublestar's own reading).
          out += j >= i + 2 && j + 1 === n ? "[^/]+" : "[^/]*";
        }
        i = j;
        break;
      }
      case "?":
        out += "[^/]";
        break;
      case "{":
        depth++;
        out += "(?:";
        break;
      case "}":
        // A "}" outside braces is itself.
        if (depth > 0) {
          depth--;
          out += ")";
        } else {
          out += "\\}";
        }
        break;
      case ",":
        out += depth > 0 ? "|" : ",";
        break;
      case "[": {
        const end = classEnd(glob, i);
        if (end < 0) return null;
        out += classOf(glob.slice(i + 1, end));
        i = end;
        break;
      }
      default:
        out += literal(c);
    }
  }
  if (depth !== 0) return null;
  try {
    return new RegExp(`^(?:${out})$`, "su");
  } catch {
    return null;
  }
}

/** classEnd is the index of the "]" that closes the class opened at start, or -1. */
function classEnd(glob: string, start: number): number {
  let i = start + 1;
  if (glob.charAt(i) === "!" || glob.charAt(i) === "^") i++;
  const first = i;
  for (; i < glob.length; i++) {
    const c = glob.charAt(i);
    if (c === "\\") i++;
    else if (c === "]" && i > first) return i;
  }
  return -1;
}

/** classOf is the body of a [..] class, between the brackets, as a regular-expression class. */
function classOf(body: string): string {
  let negate = false;
  let i = 0;
  if (body.startsWith("!") || body.startsWith("^")) {
    negate = true;
    i = 1;
  }
  let out = "";
  for (; i < body.length; i++) {
    const c = body.charAt(i);
    if (c === "\\" && i + 1 < body.length) out += classLiteral(body.charAt(++i));
    else if (c === "-" && out !== "" && i + 1 < body.length) out += "-";
    else out += classLiteral(c);
  }
  return `[${negate ? "^" : ""}${out}]`;
}

/** The part of a model's config that says which platform a test file belongs to. */
export interface TestGlobs {
  platforms: readonly string[];
  testGlobs: Readonly<Record<string, readonly string[]>>;
}

/**
 * platformsFor is every platform whose test globs match rel, the
 * project-relative slash path of a file: the config's platforms in its
 * order, then "core". A file under no platform's globs gives [].
 */
export function platformsFor(config: TestGlobs, rel: string): string[] {
  return [...config.platforms, "core"].filter((p) => matchesAny(config.testGlobs[p] ?? [], rel));
}
