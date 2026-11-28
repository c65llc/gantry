# Gantry for VS Code

Gantry's design ledger in the editor. Open a folder that holds a
`gantry.yaml` and the extension lints the project as you type: the same
findings `gantry lint` reports, on the lines they name, in the Problems
panel. Each finding's code links to its rule's page.

It follows the editor, not the disk. An unsaved change is linted as soon as
you pause typing, and closing a file without saving puts the findings back
to what is on disk.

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

## Settings

| Setting | Default | What it does |
| --- | --- | --- |
| `gantry.lint.debounceMs` | `300` | How long to wait after the last keystroke before linting again, and before the test lenses refresh. |

## Developing

The extension lives in the `web/` pnpm workspace and needs Node 24.

```bash
make wasm web-install            # gantry.wasm, and the workspace's packages
cd web/vscode && pnpm build      # bundle into dist/
pnpm test                        # the unit tests (Vitest)
make vscode-test                 # the integration tests, in VS Code 1.105.0
```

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
