// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The extension's entry point. It activates in a workspace holding a
// gantry.yaml, finds every project, and lints each as you type,
// answers its references in any file, marks the tests that rulings
// and defects name, files, amends and closes records from the editor,
// and shows a ruling or a pass in a panel.

import * as vscode from "vscode";

import { Commands } from "./commands.ts";
import { createCore } from "./core.ts";
import { Diagnostics } from "./diagnostics.ts";
import { Evidence } from "./evidence.ts";
import { CONFIG_GLOB, Projects } from "./projects.ts";
import { registerLens } from "./lens.ts";
import { Panels } from "./panel.ts";
import { registerRefs } from "./refs.ts";
import { windowUi } from "./ui.ts";

/** What activate returns, so the integration tests can see inside. */
export interface GantryApi {
  projects: Projects;
  diagnostics: Diagnostics;
  commands: Commands;
  evidence: Evidence;
  panels: Panels;
}

export async function activate(context: vscode.ExtensionContext): Promise<GantryApi> {
  const dist = vscode.Uri.joinPath(context.extensionUri, "dist").fsPath;
  const output = vscode.window.createOutputChannel("Gantry");
  const projects = new Projects(() => createCore(dist));
  const diagnostics = new Diagnostics(projects, {
    debounceMs: () => vscode.workspace.getConfiguration("gantry").get<number>("lint.debounceMs", 300),
    log: (message) => output.appendLine(message),
  });

  const ui = windowUi(output);
  const commands = new Commands(projects, ui);
  const evidence = new Evidence(projects, diagnostics, ui);
  const panels = new Panels(projects, context.extensionUri, (message) => output.appendLine(message));

  // A gantry.yaml created or deleted, or a folder added to the workspace,
  // can add or remove a project.
  const configs = vscode.workspace.createFileSystemWatcher(CONFIG_GLOB);
  const refresh = () => void projects.refresh();
  context.subscriptions.push(
    output,
    diagnostics,
    projects,
    registerRefs(projects),
    registerLens(projects, () => vscode.workspace.getConfiguration("gantry").get<number>("lint.debounceMs", 300)),
    commands,
    evidence,
    panels,
    configs,
    configs.onDidCreate(refresh),
    configs.onDidDelete(refresh),
    vscode.workspace.onDidChangeWorkspaceFolders(refresh),
  );
  await projects.refresh();
  return { projects, diagnostics, commands, evidence, panels };
}

export function deactivate(): void {
  // context.subscriptions disposes everything.
}
