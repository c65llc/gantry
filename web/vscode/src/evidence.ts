// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Add evidence: record an image as a frame of the project's manifest by
// running the gantry CLI (`gantry evidence add`), which hashes, stores and
// declares it; core cannot, since it writes no blobs. The image comes from
// the explorer's context menu or a file picker, and must be inside the
// project, symbolic links resolved. The CLI is run with execFile and an argument list, never a
// shell, in the project's root. A workspace that is not trusted cannot run
// it: the command is disabled there, and refuses if called anyway.

import { execFile } from "node:child_process";
import { realpath } from "node:fs/promises";
import { isAbsolute, join, relative, sep } from "node:path";

import * as vscode from "vscode";

import { toUri } from "./ui.ts";
import type { Ui } from "./ui.ts";
import type { Diagnostics } from "./diagnostics.ts";
import type { Project, Projects } from "./projects.ts";

export const ADD_EVIDENCE_COMMAND = "gantry.addEvidence";

/** The setting naming the gantry CLI to run. */
export const CLI_PATH_SETTING = "gantry.cliPath";

/** Where the CLI's install instructions are. */
export const INSTALL_URL = "https://gantry.c65llc.com/";

/** What a run of the CLI printed. */
export interface RunOutput {
  stdout: string;
  stderr: string;
}

/** A failed run: execFile's error, with what the CLI printed. */
export interface RunError extends Error {
  /** "ENOENT" when there is no such program; a number for an exit code. */
  code?: string | number;
  stdout?: string;
  stderr?: string;
}

/** Run runs a program with its arguments in cwd, with no shell between. */
export type Run = (file: string, args: readonly string[], opts: { cwd: string }) => Promise<RunOutput>;

/** execRun is Run by node's execFile. */
export const execRun: Run = (file, args, opts) =>
  new Promise((resolve, reject) => {
    execFile(file, [...args], { cwd: opts.cwd, windowsHide: true, shell: false }, (err, stdout, stderr) => {
      if (err) reject(Object.assign(err, { stdout, stderr }));
      else resolve({ stdout, stderr });
    });
  });

/** The choices `gantry evidence add` takes beyond the file. */
export interface EvidenceChoice {
  platform: string;
  appearance: string;
  /** "" for none. */
  pass: string;
}

/**
 * evidenceArgs is the CLI's arguments for adding the file at rel,
 * project-relative. A name that starts with "-" is written as ./name, so
 * the CLI never reads it as a flag.
 */
export function evidenceArgs(rel: string, c: EvidenceChoice): string[] {
  const file = rel.startsWith("-") ? `./${rel}` : rel;
  const args = ["evidence", "add", file, "--platform", c.platform, "--appearance", c.appearance];
  if (c.pass !== "") args.push("--pass", c.pass);
  return args;
}

/**
 * resolvesInside reports whether the file at file, once every symbolic
 * link on its path and on root's is resolved, is under root: compared
 * segment by segment, so /a/bc is not under /a/b. A file that does not
 * exist, or cannot be resolved, is not.
 */
export async function resolvesInside(file: string, root: string): Promise<boolean> {
  let realFile: string;
  let realRoot: string;
  try {
    [realFile, realRoot] = await Promise.all([realpath(file), realpath(root)]);
  } catch {
    return false;
  }
  const rel = relative(realRoot, realFile);
  return rel !== "" && !isAbsolute(rel) && rel.split(sep).every((s) => s !== "..");
}

/**
 * insideRoot reports whether rel, a slash path relative to a project's
 * root, names a file under it: not empty, and no segment empty, "." or
 * "..", which a URI need not have resolved.
 */
export function insideRoot(rel: string): boolean {
  return rel !== "" && rel.split("/").every((s) => s !== "" && s !== "." && s !== "..");
}

export class Evidence implements vscode.Disposable {
  /** The dialogs and the runner; the integration tests swap in their own. */
  ui: Ui;
  run: Run;
  private readonly projects: Projects;
  private readonly diagnostics: Diagnostics;
  private readonly registration: vscode.Disposable;

  constructor(projects: Projects, diagnostics: Diagnostics, ui: Ui, run: Run = execRun) {
    this.projects = projects;
    this.diagnostics = diagnostics;
    this.ui = ui;
    this.run = run;
    this.registration = vscode.commands.registerCommand(ADD_EVIDENCE_COMMAND, (arg: unknown) => this.add(arg));
  }

  dispose(): void {
    this.registration.dispose();
  }

  async add(arg?: unknown): Promise<void> {
    if (!vscode.workspace.isTrusted) {
      void this.ui.error("Add evidence runs the gantry CLI, so it is off until you trust this workspace.");
      return;
    }
    let uri = toUri(arg);
    let project = uri ? this.projects.projectFor(uri) : undefined;
    if (!uri) {
      const active = vscode.window.activeTextEditor?.document.uri;
      const start = (active && this.projects.projectFor(active)) || this.projects.all()[0];
      if (!start) {
        this.ui.info("No Gantry project here: open a folder that holds a gantry.yaml.");
        return;
      }
      uri = await this.ui.chooseFile(start.root, "Gantry: Add evidence");
      if (!uri) return;
      project = this.projects.projectFor(uri);
    }
    const rel = project && uri.scheme === "file" ? this.projects.relativePath(project, uri) : "";
    // The path names a file under the root, and so does what it resolves to: a
    // symbolic link inside the project cannot lead the CLI outside it.
    if (!project || !insideRoot(rel) || !(await resolvesInside(uri.fsPath, project.root.fsPath))) {
      void this.ui.error(`${uri.scheme === "file" ? uri.fsPath : uri.toString()} is not inside a Gantry project, so it cannot be its evidence.`);
      return;
    }
    const choice = await this.ask(project);
    if (!choice) return;
    await this.addFile(project, rel, choice);
  }

  private async ask(project: Project): Promise<EvidenceChoice | undefined> {
    const title = "Gantry: Add evidence";
    let model;
    try {
      model = await this.projects.model(project);
    } catch (err) {
      void this.ui.error(`Gantry could not read the project: ${err instanceof Error ? err.message : String(err)}`);
      return undefined;
    }
    const c = model.config;
    const platform = await this.ui.pickOne(c.platforms.map((p) => ({ label: p, value: p })), { title, placeHolder: "Platform" });
    if (!platform) return undefined;
    const appearance = await this.ui.pickOne(c.appearances.map((a) => ({ label: a, value: a })), { title, placeHolder: "Appearance" });
    if (!appearance) return undefined;
    const pass = await this.ui.pickOne(
      [{ label: "No pass", value: "" }, ...model.passes.map((p) => ({ label: p.id, description: p.title, value: p.id }))],
      { title, placeHolder: "Pass (optional)" },
    );
    if (!pass) return undefined;
    return { platform: platform.value, appearance: appearance.value, pass: pass.value };
  }

  /**
   * addFile runs the CLI on rel, says how it went, and lints the project
   * again either way. rel is checked again just before the CLI runs: the
   * dialogs take as long as the user does, and a folder on its path could
   * have become a symbolic link out of the project meanwhile.
   */
  private async addFile(project: Project, rel: string, choice: EvidenceChoice): Promise<void> {
    const file = join(project.root.fsPath, ...rel.split("/"));
    if (!insideRoot(rel) || !(await resolvesInside(file, project.root.fsPath))) {
      void this.ui.error(`${file} no longer resolves inside the Gantry project, so it was not added as evidence.`);
      return;
    }
    const cli = vscode.workspace.getConfiguration("gantry").get<string>("cliPath", "gantry") || "gantry";
    try {
      const out = await this.run(cli, evidenceArgs(rel, choice), { cwd: project.root.fsPath });
      this.ui.info(out.stdout.trim() || `Added ${rel} as evidence.`);
    } catch (err) {
      const e = err as RunError;
      if (e.code === "ENOENT") {
        const install = "Install";
        const settings = "Open Settings";
        const picked = await this.ui.error(
          `Add evidence needs the gantry CLI, and there is none at "${cli}". Install it, or set ${CLI_PATH_SETTING} to where it is.`,
          install,
          settings,
        );
        if (picked === install) await vscode.env.openExternal(vscode.Uri.parse(INSTALL_URL));
        if (picked === settings) await vscode.commands.executeCommand("workbench.action.openSettings", CLI_PATH_SETTING);
        return;
      }
      const said = (e.stderr ?? "").trim() || e.message;
      void this.ui.error(`gantry evidence add failed: ${said}`);
    } finally {
      this.diagnostics.relint(project);
    }
  }
}
