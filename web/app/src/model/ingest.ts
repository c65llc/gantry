// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The Ingest prompt's model (components/Ingest.tsx): the files the desktop
// app brought in for a capture, dropped onto its window or settled in the
// project's watch folder, and what was refused of them (a folder, a file
// over the cap); the choices gantry.yaml and the passes give; and the
// core.capture call the form makes. A file that is not an image is
// recorded all the same, as a .bin blob, as `gantry evidence add` records it.

import type { CaptureInput, CaptureOptions, CaptureResult, Model } from "@c65llc/gantry-core";

import type { IncomingFile, RefusedFile } from "../host/tauri-messages.ts";

/** What the prompt holds: the files to record, and what was refused. */
export interface Intake {
  files: IncomingFile[];
  refused: RefusedFile[];
}

/** The most bytes of files the prompt holds at once, waiting to be recorded or cancelled. */
export const MAX_HELD_BYTES = 256 * 1024 * 1024;

/** The reason a file is not taken when MAX_HELD_BYTES are already waiting. */
export const TOO_MUCH_WAITING = "was not taken: too much is waiting already; record or cancel those first, then bring it in again";

/** The reason Rust refuses a dropped folder with (intake.rs's FOLDER_REASON). */
export const FOLDER_REASON = "is a folder; Gantry records files, so drop the files in it instead";

/**
 * addIntake is held with more brought in after it: the new files after the
 * old, a file already held (the same name and bytes) once, and every
 * refusal. A file that would take what is held past max bytes is refused
 * instead (TOO_MUCH_WAITING). It is null when that holds nothing at all.
 */
export function addIntake(held: Intake | null, more: Intake, max = MAX_HELD_BYTES): Intake | null {
  const files = [...(held?.files ?? [])];
  const refused = [...(held?.refused ?? []), ...more.refused];
  let total = files.reduce((n, f) => n + byteSize(f.base64), 0);
  for (const f of more.files) {
    if (files.some((g) => g.name === f.name && g.base64 === f.base64)) continue;
    const size = byteSize(f.base64);
    if (total + size > max) {
      refused.push({ name: f.name, reason: TOO_MUCH_WAITING });
      continue;
    }
    total += size;
    files.push(f);
  }
  return files.length + refused.length === 0 ? null : { files, refused };
}

/**
 * dropWithoutProject is what the Open screen says of a drop made before a
 * project is open: open one first; and of a dropped folder, that it may be
 * the project, to open with Open Folder…. Nothing dropped is kept.
 */
export function dropWithoutProject(dropped: Intake): string {
  const folders = dropped.refused.filter((r) => r.reason === FOLDER_REASON).map((r) => r.name);
  if (folders.length > 0) {
    const named = folders.length === 1 ? `${folders[0]} is a folder` : `${folders.join(", ")} are folders`;
    return `${named}: to open one as a project, choose Open Folder… and pick it. To record captures, open a project, then drop them.`;
  }
  return "Open a project, then drop captures.";
}

/** byteSize is how many bytes base64 data decodes to. */
export function byteSize(base64: string): number {
  const pad = base64.endsWith("==") ? 2 : base64.endsWith("=") ? 1 : 0;
  return (base64.length / 4) * 3 - pad;
}

/** formatSize is n bytes for a person: "512 bytes", "1.5 KB", "12.3 MB". */
export function formatSize(n: number): string {
  if (n < 1024) return `${n} byte${n === 1 ? "" : "s"}`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / (1024 * 1024)).toFixed(1)} MB`;
}

/** refusalText says why a file was not taken: Rust's reason follows its name. */
export function refusalText(r: RefusedFile): string {
  return `${r.name} ${r.reason}.`;
}

/** The prompt's fields: `gantry evidence add`'s flags, but for --label. */
export interface IngestForm {
  platform: string;
  appearance: string;
  /** A pass's ID, or "" for none. */
  pass: string;
  device: string;
  app: string;
  note: string;
}

/** The choices the selects offer: gantry.yaml's platforms and appearances, and the passes. */
export interface IngestChoices {
  platforms: string[];
  appearances: string[];
  passes: { id: string; title: string }[];
}

export function ingestChoices(model: Model | null): IngestChoices {
  return {
    platforms: model?.config.platforms ?? [],
    appearances: model?.config.appearances ?? [],
    passes: (model?.passes ?? []).map((p) => ({ id: p.id, title: p.title })),
  };
}

/** defaultForm starts on the active pass and asks the reviewer to confirm both metadata choices. */
export function defaultForm(pass: string): IngestForm {
  return { platform: "", appearance: "", pass, device: "", app: "", note: "" };
}

function fileAsBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onerror = () => reject(reader.error);
    reader.onabort = () => reject(new Error("The file read was cancelled."));
    reader.onload = () => {
      const value = typeof reader.result === "string" ? reader.result : "";
      const split = value.indexOf(",");
      if (split < 0) reject(new Error("The capture could not be encoded."));
      else resolve(value.slice(split + 1));
    };
    reader.readAsDataURL(file);
  });
}

/** readCaptureFiles reads explicitly selected files under the same limits as the native drop. */
export async function readCaptureFiles(picked: readonly File[], available: number): Promise<Intake> {
  const result: Intake = { files: [], refused: [] };
  for (const [index, file] of picked.entries()) {
    if (index >= 50) {
      result.refused.push({ name: file.name, reason: "was not taken: import up to 50 captures at a time" });
    } else if (file.size > 64 * 1024 * 1024) {
      result.refused.push({ name: file.name, reason: "is over 64 MiB, the most one capture takes" });
    } else if (file.size > available) {
      result.refused.push({ name: file.name, reason: TOO_MUCH_WAITING });
    } else {
      try {
        result.files.push({ name: file.name, base64: await fileAsBase64(file) });
        available -= file.size;
      } catch (error) {
        result.refused.push({ name: file.name, reason: `could not be read. Try opening the file again. ${String(error)}` });
      }
    }
  }
  return result;
}

/** captureInputs is the files as core.capture takes them. */
export function captureInputs(files: readonly IncomingFile[]): CaptureInput[] {
  return files.map((f) => ({ name: f.name, data: f.base64 }));
}

/** captureOptions is the form as core.capture takes it, each field trimmed; no label, so each frame is named by its file. */
export function captureOptions(form: IngestForm): CaptureOptions {
  return {
    platform: form.platform.trim(),
    appearance: form.appearance.trim(),
    pass: form.pass.trim(),
    device: form.device.trim(),
    app: form.app.trim(),
    label: "",
    note: form.note.trim(),
  };
}

/** problem says what stops Save, or null when nothing does. Core checks the values themselves. */
export function problem(intake: Intake, form: IngestForm): string | null {
  if (intake.files.length === 0) return "Nothing to record: no file was taken.";
  if (form.platform.trim() === "") return "Choose the platform the captures are of.";
  if (form.appearance.trim() === "") return "Choose the appearance the captures are in.";
  return null;
}

/** recordedText says what a capture recorded: the new frames' IDs, or that there were none. */
export function recordedText(result: CaptureResult): string {
  const ids = result.frames.map((f) => f.id);
  if (ids.length === 0) return "Nothing new was recorded: the project already holds these frames.";
  return `Recorded ${ids.length === 1 ? "frame" : `${ids.length} frames`}: ${ids.join(", ")}.`;
}
