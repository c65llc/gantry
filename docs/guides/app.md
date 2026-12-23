---
title: "The Gantry app"
art:
  image: /tutorials/ledger/ledger.webp
  tools: [gantry]
  alt: "The Gantry app showing the ledger of a sudoku game, twelve rulings across iOS, Android and the web."
---

The Gantry app is a local-first web app (a PWA) for reading and editing a
project's design ledger: its rulings, defects, design passes and evidence.
It runs the same core as the CLI, compiled to WebAssembly, so it lints and
writes a project exactly as `gantry` does. Nothing leaves your machine: there
is no account, no server and no telemetry, and after the first visit it works
offline. Only if you set up the [Agent panel](agent-panel.md) does the app send anything: the project's files go to the AI provider or coding agent you chose, as the agent reads them.

## Opening a project

The start screen (the app's icon, name and tagline, then **Open a project**)
offers three ways in:

- **Open Folder…** (Chromium browsers: Chrome, Edge, Brave, Arc) asks for
  the project folder, the one that holds `gantry.yaml`, and opens it to
  edit in place. The folder is remembered under **Recent**. After a reload
  the browser asks for permission again, so a remembered folder shows
  **Reconnect folder** in the sidebar's Recent. Click it and allow access.
- **Open Folder (View Only)…** (Safari and Firefox, which cannot write to a
  folder) reads a snapshot of the folder. You can also drop the folder on
  the page. See [Editing, and view-only browsers](#editing-and-view-only-browsers).
- **Open Example Project** opens `examples/reference-slice`, which is bundled
  with the app, in memory. Changes to it are kept only until you leave.

The app picks between these by feature detection, never by browser name.

To start a project instead, choose **New Project…** in the File menu (or the
start screen's sidebar). Pick a profile, **Minimal** or **Reference**, as
`gantry init --profile` takes them, then **Choose Empty Folder…**. The app
writes the files `gantry init` writes (`gantry.yaml`, a `.gitkeep` for each
kind of record, `.gitattributes` and the generated pages) and opens the new
project. The folder must be empty, hidden files included. New Project needs a
browser that edits folders in place (Chromium) or the desktop app; it is not
offered where folders open view only, or in VS Code.

The app reads what `gantry` would read: `gantry.yaml`, the content directory
(`docs/design` by default) and the files your platforms' test globs match. It
never reads `.git` or `node_modules`, so **a test glob that reaches into
`node_modules` finds nothing in the app**, though the CLI would find those
tests. If you need such tests counted, run `gantry lint`.

For default retired-path scans, the app uses the `.gitignore` files the
browser lists. Browser folder APIs give Gantry file entries without symlink
metadata. If a browser lists a symlinked `.gitignore` as a file, the app uses
its rules. The CLI skips symlinked `.gitignore` files. Use a regular
`.gitignore` or set explicit `lint.citations` globs for consistent selection.

## Review a project

Use the toolbar to switch between **Ledger**, **Defects**, **Passes**, and
**Compare**. The Navigator holds filters and lists for the current view. The
Inspector shows the current selection, and the problems indicator opens Lint.
The project menu includes **Close Project** and **About Gantry**.


<figure class="shot">
  <a href="/tutorials/ledger/ledger.webp"><img src="/tutorials/ledger/ledger.webp" width="1400" height="880" alt="The ledger: twelve rulings with their status on iOS, Android and the web, and the Inspector." loading="lazy" decoding="async"></a>
  <figcaption>The Ledger view. Step-by-step tutorials for each view are under <a href="/tutorials/">Tutorials</a>.</figcaption>
</figure>

- **Ledger** shows the current ruling for each platform. The cells report
  whether the ruling applies, has a supporting assertion, or has an open
  defect. **Test not found** marks a rule whose assertions name no test that
  exists, so it does not count as covered. Select a row to see its answer, platform rules, assertions, and
  evidence in the Inspector. **New ruling** starts one; its row says
  **Proposed** until it is answered. Choose **Amend ruling** to review the proposed
  Markdown change side by side before saving. Back and Forward restore the
  Ledger's filters and selected ruling.
- **Ruling** shows a single ruling, its amendment history, and the evidence
  grid by platform and appearance. Choose a pass to review earlier frames.
- **Defects** groups findings by status. Choose **List** or **Board** and
  filter by platform, class, or severity. **New defect** previews the record
  and its validation findings. Escape keeps what you typed for the next time
  the form opens; **Cancel** drops it, here and in New ruling and New pass. Select a defect to read its whole account and
  see its frames in the Inspector, where you can edit it, mark it as fixed, say it won't be
  fixed and why, or open it again. **Close** offers the kinds of proof the defect's class
  accepts: a test, a primer line, a gate check, or a ruling amendment.
- **Passes** lists review passes and starts a new one. **Edit pass** fills in
  its account, what it looked at and what it found, and marks it as landed. A pass shows its
  frames by platform, appearance, and app. Pick a frame and choose
  **Disagrees with…** to start a defect with that frame attached. See [importing captures in the desktop app](desktop.md#add-captures).
- **Compare** opens an edge-to-edge canvas for two frames. Pick **Side by
  side** for synchronized pan and zoom, **Split wipe** to drag a divider,
  **Onion skin** to adjust opacity, or **Pixel diff** to inspect changes
  between matching frames. Compare reports differences in platform,
  appearance, or dimensions, and comes back to the last two frames when you
  return to it. Two motion traces show as one table of timings, with what
  changed between them and what each token asks for. **Flag Discrepancy → Defect** opens a defect
  prefilled with both frames and their review details. Under a capture of a
  Starboard screen that has a comp, Compare shows its drift from the comp and
  whether it is within the threshold, as `gantry fidelity` scores it (0.15, or
  accepted by an amendment). It says why when a capture can't be scored, such as
  a comp that is missing or an HTML board with no PNG rendered beside it.

While the work area is focused, press **A** in Ledger to amend the selected
ruling, or **N** to open a new pass. In Compare, **W**, **O**, **S**, and **X**
switch modes, **B** cycles the canvas backdrop, and **D** drafts a defect.

The **Lint** panel lists every finding as `gantry lint` reports it. The
history rules (`ruling-edited-without-amendment`, `defect-id-collision` and
their kin) compare against a git base, and the app has no git. **They show as
skipped**, by name, under *Skipped (needs git)*, as the CLI shows them without
`--base`. Run `gantry lint --base <ref>` in CI for them.

## Editing, and view-only browsers

Every change goes through the core's edit and format, so each file the app
writes is the file the matching CLI command writes. Before each write the app
checks the file on disk. If the file changed since it was read (by an editor,
by an agent, or by `git pull`), the app reloads the project instead of
overwriting the file.

The project menu (the File menu in the desktop app) has **New Primer Line…**,
which is `gantry new primer-line`: a platform, what went wrong, the right
way, the defect that taught it, and an optional ID, reference and reason.
**Rename Primer Line…** is
`gantry rename-id primer:<platform>:<id> <new-id> --apply`: it renames the
line and rewrites the defects that owe it, the citations that name it and the
generated pages. Each shows its preview first. The desktop app and the editor
panel write only inside the content folder, so when a rename also rewrites a
citation in a source file outside it, they say so and give the command to run
in a terminal instead.

In **Chromium**, the folder opens read-write and a change is saved to disk
straight away.

**Undo** in the project menu, or Cmd/Ctrl+Z outside a text field, takes back
the last change you saved, and the menu names it (**Undo Amend Ruling**);
**Redo** makes it again. It writes nothing over a file another program
changed since, and it does not take back a decision git already has, staged
or committed: it offers to amend it instead. (The browser reads that from
the folder's own `.git`; in a folder inside a larger repository it cannot
tell, and undoes.) The steps last while the project is open. The desktop app
also keeps a [History](desktop.md#undo-and-history).

In **Safari and Firefox**, the folder opens **view only**: the browser
handed over a copy it cannot write back. Changes still work, and the app
shows them, but it queues them as a download. The toolbar shows
**Not saved to disk (N)**, and its panel lists the files changed and the
files to delete. **Download N changed files** gives the changes:

- one changed file comes alone, named by its base name, and the panel
  tells you the project path to save it at;
- several, or any deletion, come as `<project>-changes.zip`, a zip of
  project-relative paths. Unzip it into the project folder. If it holds
  `.gantry-deleted.txt`, delete the files that list names, then the list
  itself.

Until your next edit the toolbar offers **Downloaded — download again**, in
case the browser blocked or lost the download.

## Evidence: states and pulling

Frames are screenshots stored in Git LFS (see *Evidence* in the
[README](../../README.md#evidence)). In the app each frame is in one of three
states, as `gantry evidence ls` reports them:

- **pulled**: the image is in the folder, and the app shows it;
- **pointer**: the folder holds the LFS pointer, not the image. The app
  shows a placeholder and the command that fetches it, such as
  `gantry evidence pull --pass 037`;
- **missing**: no file at all, which is `evidence-blob-missing` in lint.

To see pointer frames, run the pull command in your checkout and reopen the
folder (or reconnect it).

## What the app does not do

- **It cannot add evidence.** Capturing a frame means hashing the image,
  storing the blob through LFS and recording its metadata. A pass shows the
  command to run instead, such as `gantry evidence add --pass 037`, with a
  **Copy** button.
- **It does not run the history rules**, which need git. They show as
  skipped (see the lint panel above).
- **It does not run gates in the browser.** `gantry sweep` runs the
  project's own checks; the desktop app runs it (and `gantry doctor`,
  `gantry evidence pull`, `gantry evidence verify`, `gantry extends status`,
  `gantry extends vendor` and `gantry extends update`)
  from the Project menu once you confirm ([Desktop app](desktop.md)).
- **It does not commit or push.** The app writes files; what you commit is
  up to you and git.

## Offline

After the first visit the service worker holds the app, the WebAssembly
core and the example. With the network gone the app still loads. The
example opens, and on Chromium a project under **Recent** reconnects as
usual: the folder is on your disk, so it needs no network.

## Deploying the app

Run `pnpm build` from `web/` or `make web-test` from the repository root to write the app to `web/app/dist/`.
It is built with the base `/app/`, so serve the directory's contents at
`/app/` on any static host. It needs no server code. Two things to get right:

- serve `.wasm` as `application/wasm`;
- send the Content-Security-Policy that `web/app/vite.config.ts` names as a
  header. The built page carries it as a meta tag too, but a meta tag does
  not reach the core's worker.
