// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// What an edit op would write, before anything is saved: core.edit on the
// files as they are, each changed file as a line diff against its current
// text (unchanged runs folded), the lint findings in the changed files, or
// why core refused the op. The defect forms share it; it follows
// AmendForm's preview, which is that form's own.

import { useEffect, useId, useState } from "preact/hooks";
import type { Diagnostic, EditOp, Files } from "@c65llc/gantry-core";

import { getCore } from "../core.ts";
import { lineDiff } from "../model/linediff.ts";
import type { DiffLine } from "../model/linediff.ts";
import { refusal } from "../model/refusal.ts";
import { app } from "../store.ts";

const CONTEXT = 3;

/** A preview of op on the files as of one read of the project: what it writes, or why core refused it. */
export type Preview =
  | {
      key: string;
      op: EditOp;
      files: { path: string; diff: DiffLine[] }[];
      /** The generated pages the save writes again with them. */
      refreshed: string[];
      created: string[];
      diagnostics: Diagnostic[];
    }
  | { key: string; op: EditOp; error: string };

/**
 * usePreview runs op (null: nothing to preview) through core.edit on files
 * whenever either changes, and gives the preview of exactly this op on this
 * read (reads), or null while it is being worked out. A late answer for an
 * older op is dropped.
 *
 * With projectPaths the whole project is linted as the save leaves it:
 * app.edit writes the generated pages an edit makes stale, so without them
 * here every preview would warn of pages the save itself puts right.
 */
export function usePreview(op: EditOp | null, files: Files, reads: number, projectPaths?: readonly string[]): Preview | null {
  const key = JSON.stringify([reads, op]);
  const content = app.model.value?.config.content;
  const [preview, setPreview] = useState<Preview | null>(null);
  useEffect(() => {
    if (op === null) {
      setPreview(null);
      return;
    }
    let live = true;
    getCore()
      .edit(files, projectPaths === undefined ? [op] : [op, { op: "generate" }])
      .then(async (res) => {
        const diagnostics = projectPaths === undefined ? res.diagnostics : (await getCore().lint(
          { ...files, ...res.files },
          { paths: [...new Set([...projectPaths, ...Object.keys(res.files)])] },
        )).diagnostics;
        if (!live) return;
        const paths = Object.keys(res.files).sort();
        const isGenerated = (path: string) => content !== undefined && path.startsWith(`${content}/generated/`);
        setPreview({
          key,
          op,
          files: paths.filter((path) => !isGenerated(path)).map((path) => ({ path, diff: lineDiff(files[path] ?? "", res.files[path] ?? "") })),
          refreshed: paths.filter(isGenerated),
          created: res.created,
          diagnostics,
        });
      })
      .catch((err: unknown) => {
        if (live) setPreview({ key, op, error: refusal(err) });
      });
    return () => {
      live = false;
    };
  }, [key, files, projectPaths, content]);
  return preview !== null && preview.key === key ? preview : null;
}

/** hunks is diff with runs of unchanged lines beyond CONTEXT of a change folded to null. */
function hunks(diff: DiffLine[]): (DiffLine | null)[] {
  const near = diff.map((_, i) => diff.slice(Math.max(0, i - CONTEXT), i + CONTEXT + 1).some((l) => l.op !== "same"));
  const out: (DiffLine | null)[] = [];
  diff.forEach((l, i) => {
    if (near[i]) out.push(l);
    else if (out[out.length - 1] !== null) out.push(null);
  });
  return out;
}

const MARK: Record<DiffLine["op"], string> = { same: " ", add: "+", del: "-" };

interface Props {
  preview: Preview | null;
  /** Whether the form holds enough to preview: without it the pane asks for more. */
  asked: boolean;
  projectScope?: boolean;
}

export function EditPreview({ preview, asked, projectScope = false }: Props) {
  const heading = useId();
  const scope = projectScope ? "the project" : "the changed files";
  if (preview !== null && "error" in preview) {
    return (
      <p class="edit-preview__error" role="alert">
        {preview.error}
      </p>
    );
  }
  return (
    <section class="edit-preview" aria-labelledby={heading}>
      <h3 id={heading}>Preview</h3>
      {preview === null ? (
        <p class="edit-preview__hint">{asked ? "Working out the change…" : "Fill in the form to see what it writes."}</p>
      ) : (
        <>
          {preview.files.map((f) => (
            <div key={f.path} class="edit-preview__file">
              <code class="edit-preview__path">{f.path}</code>
              <div class="edit-preview__diff" role="region" aria-label={`Changes to ${f.path}`} tabIndex={0}>
                <pre>
                  {hunks(f.diff).map((l, i) =>
                    l === null ? (
                      <span key={i} class="edit-preview__fold">
                        {"…\n"}
                      </span>
                    ) : (
                      <span key={i} class={`edit-preview__line edit-preview__line--${l.op}`}>
                        {MARK[l.op]}
                        {l.text}
                        {"\n"}
                      </span>
                    ),
                  )}
                </pre>
              </div>
            </div>
          ))}
          {preview.refreshed.length > 0 ? (
            <p class="edit-preview__hint">
              Also refreshes {preview.refreshed.length === 1 ? "a generated page" : `${preview.refreshed.length} generated pages`}:{" "}
              {preview.refreshed.map((path) => path.slice(path.lastIndexOf("/generated/") + "/generated/".length)).join(", ")}.
            </p>
          ) : null}
          {preview.diagnostics.length === 0 ? (
            <p class="edit-preview__hint">Lint finds nothing in {scope}.</p>
          ) : (
            <ul class="edit-preview__findings" aria-label={`Lint findings in ${scope}`}>
              {preview.diagnostics.map((d, i) => (
                <li key={i}>
                  <span class={`finding__severity finding__severity--${d.severity}`}>{d.severity}</span> <code>{d.rule}</code>{" "}
                  {d.message}
                </li>
              ))}
            </ul>
          )}
          {projectScope ? <p class="edit-preview__hint">Checks that read git history run only from the command line.</p> : null}
        </>
      )}
    </section>
  );
}
