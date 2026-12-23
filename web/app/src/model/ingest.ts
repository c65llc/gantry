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
  /** The one pass that is open, when just one is: the pass captures most likely belong to. */
  openPass: string;
}

export function ingestChoices(model: Model | null): IngestChoices {
  const open = (model?.passes ?? []).filter((p) => p.status === "open");
  return {
    openPass: open.length === 1 ? (open[0]?.id ?? "") : "",
    platforms: model?.config.platforms ?? [],
    appearances: model?.config.appearances ?? [],
    passes: (model?.passes ?? []).map((p) => ({ id: p.id, title: p.title })),
  };
}

/** What one file is of, where that is not what the form says for them all. */
export interface FileDetails {
  platform?: string;
  appearance?: string;
}

/** fileKey tells one held file from another: addIntake holds a name and its bytes once, and two of one name may be as long. */
export function fileKey(f: IncomingFile): string {
  return `${f.name}:${f.base64}`;
}

/** namedIn is the one value the words of a file's name say, or undefined for none, or more than one. */
function namedIn(name: string, values: readonly string[], labels: Readonly<Record<string, string>> = {}): string | undefined {
  const words = ` ${name.toLowerCase().replace(/\.[a-z0-9]+$/, "").replace(/[^a-z0-9]+/g, " ")} `;
  const found = values.filter((v) => [v, labels[v] ?? v].some((word) => words.includes(` ${word.toLowerCase().replace(/[^a-z0-9]+/g, " ")} `)));
  return found.length === 1 ? found[0] : undefined;
}

/** detailsFromName is what a file's name says it is of: "Board light.png" is in light. */
export function detailsFromName(
  name: string,
  choices: Pick<IngestChoices, "platforms" | "appearances">,
  labels?: Readonly<Record<string, string>>,
): FileDetails {
  const platform = namedIn(name, choices.platforms, labels);
  const appearance = namedIn(name, choices.appearances);
  return { ...(platform === undefined ? {} : { platform }), ...(appearance === undefined ? {} : { appearance }) };
}

/** A file and what it is recorded as. */
export interface DescribedFile {
  file: IncomingFile;
  platform: string;
  appearance: string;
}

/** describe is each file with what it is of: what was picked for it, else what its name says, else what the form says for all. */
export function describe(
  files: readonly IncomingFile[],
  form: IngestForm,
  picked: ReadonlyMap<string, FileDetails>,
  choices: Pick<IngestChoices, "platforms" | "appearances">,
  labels?: Readonly<Record<string, string>>,
): DescribedFile[] {
  return files.map((file) => {
    const own = { ...detailsFromName(file.name, choices, labels), ...picked.get(fileKey(file)) };
    return { file, platform: own.platform ?? form.platform, appearance: own.appearance ?? form.appearance };
  });
}

/** batches is the files in the groups one core.capture call takes: those of one platform and appearance, in order. */
export function batches(files: readonly DescribedFile[]): DescribedFile[][] {
  const groups = new Map<string, DescribedFile[]>();
  for (const f of files) {
    const key = JSON.stringify([f.platform, f.appearance]);
    groups.set(key, [...(groups.get(key) ?? []), f]);
  }
  return [...groups.values()];
}

/** Why recordBatches ended: all recorded, the project was read again, another project was opened, or the files were cancelled. */
export type RecordingEnd = "saved" | "reloaded" | "discarded" | "cancelled";

/**
 * recordBatches records files a batch at a time. record always writes to the
 * project that is open when it is called, so each batch first asks whether
 * that is still the one the files came in to (isSameProject) and whether they
 * are still wanted (isHeld): another project can be opened, or the prompt
 * cancelled, while the batch before is written.
 */
export async function recordBatches(
  files: readonly DescribedFile[],
  { isSameProject, isHeld, record }: {
    isSameProject(): boolean;
    isHeld(file: IncomingFile): boolean;
    record(batch: readonly DescribedFile[]): Promise<Exclude<RecordingEnd, "cancelled">>;
  },
): Promise<RecordingEnd> {
  for (const batch of batches(files)) {
    if (!isSameProject()) return "discarded";
    if (!batch.every((f) => isHeld(f.file))) return "cancelled";
    const end = await record(batch);
    if (end !== "saved") return end;
  }
  return "saved";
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
export function problem(files: readonly DescribedFile[]): string | null {
  if (files.length === 0) return "Nothing to record: no file was taken.";
  if (files.some((f) => f.platform.trim() === "")) return "Choose the platform the captures are of.";
  if (files.some((f) => f.appearance.trim() === "")) return "Choose the appearance the captures are in.";
  return null;
}

/** recordedText says what a capture recorded: the new frames' IDs, or that there were none. */
export function recordedText(result: CaptureResult): string {
  const ids = result.frames.map((f) => f.id);
  if (ids.length === 0) return "Nothing new was recorded: the project already holds these frames.";
  return `Recorded ${ids.length === 1 ? "frame" : `${ids.length} frames`}: ${ids.join(", ")}.`;
}
