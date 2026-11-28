# Gantry for VS Code

Gantry's design ledger in the editor. Open a folder that holds a
`gantry.yaml` and the extension lints the project as you type: the same
findings `gantry lint` reports, on the lines they name, in the Problems
panel. Each finding's code links to its rule's page.

It follows the editor, not the disk. An unsaved change is linted as soon as
you pause typing, and closing a file without saving puts the findings back
to what is on disk.

It also gives hover, go-to-definition and completion for `@ruling:`,
`@defect:`, `@pass:` and `@evidence:` references in any file, and a
Ruling and Pass panel. The [guide](https://github.com/c65llc/gantry/blob/main/docs/guides/vscode.md)
covers every feature.

## Install

The extension is not on the Marketplace yet. Download
`gantry-vscode-<version>.vsix` from the
[latest release](https://github.com/c65llc/gantry/releases/latest), check it
against `gantry-vscode.sha256`, and install it:

```bash
code --install-extension gantry-vscode-<version>.vsix
```

It needs VS Code 1.105 or newer, and activates in a workspace that holds a
`gantry.yaml`.

## Trust

In a workspace you have not trusted (Restricted Mode), lint, hovers and the
record commands work, but **Add Evidence**, which runs the `gantry` CLI, is
off, and `gantry.cliPath` is read only from your user settings.

## Projects

Every `gantry.yaml` in the workspace (outside `node_modules`) is a project,
with its own copy of Gantry's core. A file belongs to the nearest project
above it, so a workspace can hold several projects, in several roots or in
subfolders of one. A file under no project gets no findings.

The extension reads each project as the web app does: the files
`gantry.yaml` names (the content directory and the test globs), skipping
`.git` and `node_modules`. Lint runs without a base, so the history rules,
which compare against git, are reported as skipped; run `gantry lint --base`
for those.

## Tests that records name

A file that matches a platform's test globs in `gantry.yaml` gets a CodeLens
over each test that a record names: `guards @ruling:<id>` over a test a
ruling asserts, and `closes <D-id>` over a test a defect owes. Each is its
own lens, and clicking it opens that record. An assertion names a test by
its full scoped name or its bare name, on the file's platform. A bare ref
lenses every test of that name on the platform, as lint resolves it. The lenses
follow the buffer, so renaming a test removes its lens.

## Filing, amending and closing

Three commands, in the **Gantry** category of the Command Palette, change
records the way `gantry new defect`, `gantry amend` and `gantry close` do:

- **New Defect** asks for the title, class, severity, rulings, platforms,
  apps and evidence frames.
- **Amend Ruling** asks for the summary, what it replaces, the kind of
  change, who ruled, the pass, the assertions that now hold it and the
  evidence frames. It is dated today, by your clock.
- **Close Defect** starts from the owes the defect has and asks for more.
  It refuses while the owes do not pay what the defect's class owes, and
  says what is still owed.

Amend and Close are also on a record file's context menu, as a lens over
its first line, and in a reference's hover card. Before anything is
written, each command shows the change as a diff, with lint's findings in
the changed files, and asks to apply it. Applying edits the open buffers,
then saves them: an unsaved change of yours is kept, never overwritten,
and nothing is written behind it. A new file is written with LF line
ends, as the CLI writes it, whatever `files.eol` says.

A message that quotes a record, the CLI or an error shows that text as
text: a Markdown link in it is not made live. Each message is also written
whole to the Gantry output channel, and an error offers **Show output**.

## Opening a record

**Open in Gantry**, in a reference's hover card and on a test's lens, shows
a ruling or a pass in a panel of its own, titled with its ID: the web app's
own Ruling and Pass views, with the lint summary in the header. The panel
reads the project as the editor holds it, unsaved buffers included, and
asks the same core the rest of the extension uses, so it never disagrees
with the Problems panel. An amendment, a defect or a pass filed in it is
written as the commands write: a WorkspaceEdit, then a save. A buffer you
have typed in since the panel read it is never written over: the panel
reads the project again instead (it says "Reloaded: changed on disk"), and
it checks again whenever the project changes. A link to another ruling or
pass opens that record in a panel of its own; any other record opens its
file.

The panel runs only its own bundle and a nonce'd config script, the one
line that names the record to show; its Content Security Policy allows no
other script. No network, no WebAssembly (core runs in the extension), and
evidence images come to it as bytes, not as file URLs.

## Adding evidence

**Add Evidence**, on an image's context menu in the explorer or from the
Command Palette, records an image inside the project as an evidence frame,
by running `gantry evidence add` in the project's root. An image reached
through a symbolic link that leads outside the project is refused. It asks for the
platform, the appearance and, optionally, the pass. It needs the
[gantry CLI](https://gantry.c65llc.com/): set `gantry.cliPath` if it is
not on your `PATH`. The CLI is run directly, never through a shell.

In a workspace you have not trusted (Restricted Mode), Add Evidence is off,
and `gantry.cliPath` is read only from your user settings. Lint, hover and
the other commands still work.

## Settings

| Setting | Default | What it does |
| --- | --- | --- |
| `gantry.lint.debounceMs` | `300` | How long to wait after the last keystroke before linting again, and before the test lenses refresh. |
| `gantry.cliPath` | `gantry` | The gantry CLI that Add Evidence runs: a name on your `PATH`, or the program's full path. |

## Developing

The extension lives in the `web/` pnpm workspace and needs Node 24.

```bash
make wasm web-install            # gantry.wasm, and the workspace's packages
cd web/vscode && pnpm build      # bundle into dist/, and the panel's page into dist-embed/
pnpm test                        # the unit tests (Vitest)
make vscode-test                 # the integration tests, in VS Code 1.105.0
```

`pnpm build` also builds the record panel's page: web/app's embed build
(`web/app/vite.config.embed.ts`, run with web/app's own Vite), copied from
`web/app/dist-embed/` into `dist-embed/`, which the `.vsix` carries.

`GANTRY_SUITES=commands,evidence pnpm run test:integration` runs only the
suites named.

`make vscode-test` downloads VS Code 1.105.0 into `.vscode-test/` the first
time. On Linux without a display, run it under `xvfb-run -a`. The suites'
VS Code profiles and logs are left in `test-results/`.

`@types/vscode` is pinned to `1.105.0`, the same version as
`engines.vscode`'s floor (`^1.105.0`), on purpose. Newer types would let the
code call an API that VS Code 1.105 lacks, and `vsce package` refuses an
extension whose `@types/vscode` is newer than its `engines.vscode`. Raise
them together, with the version in `test/integration/runTest.ts` and the
CI cache key.

Licensed AGPL-3.0-only.
