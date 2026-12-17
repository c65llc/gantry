---
title: Working with evidence
description: Add screenshots as evidence with their provenance, cite them from records, and pull and verify them through Git LFS.
art:
  image: /showcase/evidence-light.webp
  tools: [gantry]
  alt: "Evidence frames for a ruling in the Gantry app."
---

Evidence is the screenshots behind your rulings and defects, stored in the
repository through Git LFS. [Passes and evidence](../concepts/passes-and-evidence.md)
explains the model; this page is the commands.

## Set up once

`gantry init` writes the `.gitattributes` line that stores the blobs
through Git LFS. Check the rest with `gantry doctor`:

```console
$ gantry doctor
ok   git  git version 2.54.0 (Apple Git-157)
ok   work tree  /path/to/project
ok   gantry.yaml  /path/to/project/gantry.yaml
ok   .gitattributes  * text=auto eol=lf
ok   git-lfs  git-lfs/3.8.1 (GitHub; darwin arm64; go 1.27.3)
ok   lfs filter  git-lfs filter-process
```

The evidence blob directory is created when you add the first frame. Until
you commit evidence, a freshly initialized project can be checked out without
Git LFS. With evidence committed, install Git LFS on contributor machines
and CI runners. Set up its filters with `git lfs install` before adding
blobs or checking out a working tree with evidence. If checkout reports
`git-lfs filter-process: git-lfs: command not found` followed by
`the remote end hung up unexpectedly`, check that `git-lfs` is on the
runner's PATH.

Some hosts cannot serve Git LFS files: a static site built straight from
the repository, for example, would publish the pointers, not the
screenshots. A project kept in such a repository can commit its blobs as
regular git objects instead, and say so in `gantry.yaml`:

```yaml
evidence:
  store:
    backend: git
```

With `backend: git`, `.gitattributes` needs no LFS line (mark the blobs
`binary`), [`evidence-not-lfs`](../rules/evidence-not-lfs.md) examines
nothing and `evidence add` does not warn. Every frame then stays in every
clone's history, so keep this for small projects such as examples.

If you initialized with an older Gantry version, you can remove the
tracked `evidence/blobs/.gitkeep` from your content directory and commit
the removal. Keep the LFS rule in `.gitattributes` for future evidence.

## Add frames

Your capture script (XCUITest, adb, Playwright, whatever takes the
screenshots) ends by adding them:

```console
$ gantry evidence add shot.png --pass 001 --platform ios \
    --device "iPhone 17 Pro" --appearance dark --label 001-ios-01-tab-bar
added 001-ios-01-tab-bar (dd6a29b0257f, 180x180)
git add docs/design/evidence/manifest.yaml and the new blobs under docs/design/evidence/blobs; Git LFS stores the blobs
```

The label is the frame's ID; records cite it. The commit is `HEAD` with a
dirty flag. `evidence add` warns when the project's `.gitattributes` would
not store the new blobs through Git LFS, and refuses a symlink that points
outside its directory.

Then cite the frame: in a defect's `frames`, in an amendment's `evidence`
(`gantry amend --evidence 001-ios-01-tab-bar …`), or as
`@evidence:001-ios-01-tab-bar` in any record's body. A frame nothing cites,
and that belongs to no pass, is [`evidence-unreferenced`](../rules/evidence-unreferenced.md).

## Clips and traces

Motion has two more kinds of evidence. A **clip** is a recording of a
transition (WebM, MP4 or GIF), for people to watch. A **trace** is the
timings a test measured (JSON), for the motion gate to check against the
Airframe `transition` tokens. Both are stored, hashed, pulled and verified
like frames; `--kind` says which one a file is:

```console
$ gantry evidence add sheet.webm --kind clip --pass 014 --platform web \
    --appearance light --label 014-web-sheet-enter
$ gantry evidence add sheet.trace.json --kind trace --pass 014 --platform web \
    --appearance light --label 014-web-sheet-enter-trace
```

A trace is version 1 of this format, and `evidence add` refuses one that is
not:

```json
{
  "version": 1,
  "reducedMotion": false,
  "screen": "cart.main",
  "state": "filled",
  "animations": [
    {"target": "button.checkout", "region": "checkout", "token": "checkout-push",
     "type": "transition", "property": "transform",
     "duration": 220, "delay": 0, "easing": "cubic-bezier(0.2, 0, 0, 1)"}
  ]
}
```

`version` and `animations` are required. Each animation needs a `target`,
`duration` and `delay` in milliseconds, and a CSS `easing`; `token` names
the transition token the build means it to play. The design is in
[the motion evidence spec](../specs/2026-12-17-motion-evidence.md).

## List, pull and verify

```console
$ gantry evidence ls
001-ios-01-tab-bar  pulled  ios/dark  001  180x180
```

Each frame is `pulled` (the real file), `pointer` (an LFS pointer not yet
pulled) or `missing`. In a clone that has not pulled the blobs, fetch one
pass's frames, then re-hash them against the manifest:

```bash
gantry evidence pull --pass 001     # git lfs pull for that pass's pointers
gantry evidence verify --pass 001   # exit 1 on any mismatch
```

`evidence pull` prints `nothing to pull` when every blob is already there.
A project open in the app or the desktop app picks up the pulled images
without a reload: when the window comes back into focus, or when the desktop
app sees the files change, the app reads again the start of each referenced
blob whose file changed, and its frames move from pointer to pulled.

`evidence pull` is `git lfs pull`, and it trusts the checkout the same way:
the repository's own git config chooses its LFS transfer agent, ssh command
and credential helper, which run as you. Pull only in a repository you cloned
or otherwise trust. Every other command reads git without running anything the
repository's config names.
`gantry show 001-ios-01-tab-bar` prints a frame's manifest entry.

## Shipped means seen

With `lint --base`, a ruling that moved from `proposed` to `ruled`, or a
Starboard screen that moved to `shipped`, needs a new frame that shows it
on each platform ([`shipped-unseen`](../rules/shipped-unseen.md)): an
amendment of the ruling cites one in `evidence`, or `starboard capture`
recorded the screen. A platform whose captures are not automated yet can be
excused, with the reason, under `evidence.uncaptured` in `gantry.yaml`.

## Compare captures with their comps

When the project's Starboard `screens.yaml` gives a screen a design `comp`,
`gantry fidelity` compares the screen's capture in a pass with it. Record
the captures with `starboard capture --pass 001`, which labels each frame
`<pass>-<platform>-<screen>-<form factor>` (`001-ios-trip-timeline-phone`
for `trip.timeline`), then declare the comparison as a gate:

```yaml
gates:
  fidelity:
    run: "gantry fidelity"
    checks: [perceptual, structural]
```

`gantry sweep` then runs it on the latest pass (`--pass ID` picks another).
It scales each capture and its comp to one small grid and scores two kinds
of drift, each from 0 (identical) to 1:

- **perceptual**: one minus their mean structural similarity, over 8×8
  windows of luma: how differently they look;
- **structural**: the share of a 16-column grid whose cells' mean colours
  differ by more than a tenth: how differently they are laid out.

A screen whose larger score is over the threshold (0.15, or `--threshold`;
`--area trip=0.25` sets one area's) is a finding. So is a shipped screen
with a comp and no capture in the pass, a frame that is not pulled, and a
comp gantry cannot read. An HTML comp is compared through the PNG beside it
with the same name (`day.html` through `day.png`), rendered at the
capture's size, since gantry renders no HTML. Each comparison writes a
side-by-side, comp | capture | difference, to `.gantry/fidelity/<frame>.png`
(`--out` picks another folder inside the project; add the folder to
`.gitignore`, since `--record` is how a side-by-side is kept);
`--record` also records it as a frame in the pass, labelled
`<frame>-fidelity`.

When the build is right to differ, say so in the ruling that covers the
screen. An amendment that `accepts` the screen's drift up to a score turns
the finding into an exemption, with the amendment's summary as its reason;
drift beyond that score fails again:

```bash
gantry amend --summary "The timeline drops the map preview on phones." \
  --replaces none --accepts trip.timeline --score 0.22 trip-timeline
```

## Check motion against its tokens

`gantry motion` holds every animation a pass's traces measured to the
Airframe `transition` token it should play. Declare it as a gate:

```yaml
gates:
  motion:
    run: "gantry motion"
    checks: [duration, delay, curve]
```

It reads the token contract Airframe's build writes (`tokens.json`, from
the platform in each `airframe.yaml` whose `emit` holds `json`), or the file
`--tokens` names. An animation whose trace names a `token` is held to it;
one that names none is held to the nearest of the tokens the live rulings
list in `motion:` (or of every transition token, when none lists any). A
trace taken with `reducedMotion: true` is held to the token's
`motion:reduced` value.

An animation is within when its duration and delay are each within 16 ms
and every cubic-bezier control point within 0.02. CSS keywords (`ease`,
`ease-out`, …) are read as their curves; a `linear(…)` or `steps(…)` easing
has its curve left unchecked. Anything over is a finding, as is a trace
that is not pulled or not valid, an animation naming a token the contract
lacks, and a pass with no traces. When the build is right to differ, an
amendment accepts a token's drift:

```bash
gantry amend --summary "The sheet settles over 400 ms on tablets." \
  --replaces none --accepts-token sheet-enter --duration 100 sheet-motion
```

`--duration`, `--delay` (milliseconds) and `--curve` each raise that
tolerance for the token; one left out keeps the gate's own.
`--file-defects --class C --severity S --ruling R` files one open defect
per token that animations play off, citing `@token:<name>` and the traces.

### Trace a web build

`gantry motion-helper > tests/gantry-motion.mjs` writes the helper a
Playwright test imports (`--types > tests/gantry-motion.d.mts` adds its
declarations, for TypeScript). `traceMotion` runs an action and returns a
trace of every animation it started:

```js
import { writeFile } from "node:fs/promises";
import { traceMotion } from "./gantry-motion.mjs";

test("the sheet opens on its token", async ({ page }) => {
  await page.goto("/cart");
  const trace = await traceMotion(page, () => page.click("#checkout"), {
    screen: "cart.main",
    state: "filled",
  });
  await writeFile("sheet.trace.json", JSON.stringify(trace, null, 2));
});
```

Mark the element with `data-motion-token="sheet-enter"` (on it or an
ancestor) to name the token it should play; without one the gate holds it
to the nearest. `page.emulateMedia({ reducedMotion: "reduce" })` before the
action takes the reduced-motion trace. Regenerate the file when you upgrade
gantry.

## Show the result in a pull request

`gantry pr-evidence --base origin/main` finds the screens a branch touches:
those whose Starboard `files:` or comp (or an HTML comp's rendered PNG)
the branch changed, committed or not. It prints a Markdown table for the pull request's description:
each screen's captures in the latest pass (or `--pass`) beside
its comp, with their drift, the gate's verdict (`within`, `accepted` or
`over`) and the `fidelity` Starboard records. A touched screen with no comp
or no capture gets a row that says so, and a capture that could not be
compared (no comp for its form factor, a comp that cannot be read, a frame
not pulled) gets a row with
the reason. `--link-base
https://github.com/OWNER/REPO/blob/SHA` links the comps and captures.
Without a readable Starboard registry it exits 1 rather than guess that
no screen was touched.

When the pass holds clips or traces, a **Motion** section follows the
table. Each clip is listed, and a GIF clip is shown inline when
`--link-base` is given, so the pull request plays it in place (WebM and MP4
are linked). Each traced animation gets a row with its token (and whether
the trace named it or it was the nearest), its duration and delay beside
the token's, how far its curve is off, and the motion gate's verdict;
traces that could not be checked say why. `--tokens` names the contract,
as for `gantry motion`.

## Figma-backed comps

A Starboard comp may name its source alongside its committed PNG:

```yaml
comp:
  phone:
    figma: https://www.figma.com/design/ExampleKey/Plans?node-id=1-2
    file: docs/design/comps/plans-phone.png
    version: "opaque-version"
```

Gantry reads `file` as the comp path. It ignores provider/version metadata and
compares that local PNG using the existing fidelity command, thresholds and
capture provenance. Export or refresh the PNG from Figma and commit it before
comparison. Gantry does not contact Figma or need a Figma token. Plain comp paths
can share the same form-factor mapping with source objects.

## A scheduled fidelity pass

Drift that nobody is looking for shows up late. A scheduled pass turns it
into backlog instead: once a week, or before each release, open a pass,
capture every shipped screen into it, compare, and file one defect for each
screen that drifted.

```bash
gantry new pass fidelity --title "Weekly fidelity pass"   # wrote …/passes/012-fidelity/pass.md
starboard capture --pass 012
gantry fidelity --pass 012 --record --file-defects --class visual --severity polish --ruling @ruling:visual-design
```

`--file-defects` files an open defect for each screen over its threshold.
Its title cites `@screen:<id>` and its score, and it lists the screen's
captures and side-by-sides as frames. A screen that already has an open
(or fixed, not yet closed) defect citing it is left alone, and so is drift an amendment accepts, so
running the pass again files only what is new. Use a class and a severity
your `gantry.yaml` defines, and name the ruling the drift breaks with
`--ruling` (repeat it for more than one). The ruling must hold now, not be
retired or superseded; class `unruled` cites instead the stub ruling, with
status `proposed`, made for the pattern. These are checked before anything is compared, so a
scheduled run never files a defect lint would reject. The command still exits 1 while drift remains:
the defects are its backlog, not its fix.

As a GitHub Actions workflow that opens a pull request with the pass, its
frames and the new defects (replace the capture step with however your
project builds and serves the app, and set the versions you use):

```yaml
name: fidelity pass
on:
  schedule: [{ cron: "0 6 * * 1" }]
  workflow_dispatch:
permissions: { contents: write, pull-requests: write }
jobs:
  pass:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
        with: { lfs: true }
      - id: gantry
        uses: c65llc/gantry@v0
        with: { version: v0.11.0, args: version }
      - name: Open a pass
        id: pass
        run: |
          out=$("${{ steps.gantry.outputs.path }}" new pass fidelity --title "Fidelity pass $(date +%F)")
          echo "id=$(printf '%s\n' "$out" | sed -n 's#^wrote .*/passes/\([0-9]*\)-.*#\1#p' | head -n1)" >> "$GITHUB_OUTPUT"
      - name: Capture every shipped screen
        run: |
          npm ci && npm run build && (npm run preview &)   # your app, served
          starboard capture --pass ${{ steps.pass.outputs.id }} --gantry "${{ steps.gantry.outputs.path }}"
      - name: Compare and file defects
        run: |
          "${{ steps.gantry.outputs.path }}" fidelity --pass ${{ steps.pass.outputs.id }} \
            --record --file-defects --class visual --severity polish --ruling @ruling:visual-design > fidelity.json || true
          "${{ steps.gantry.outputs.path }}" generate
      - uses: peter-evans/create-pull-request@v7
        with:
          branch: fidelity-pass
          title: Fidelity pass ${{ steps.pass.outputs.id }}
          add-paths: docs/design
```

Install `starboard` in the job the way your project installs it.

## In CI

Lint never needs the blobs: it checks each pointer's oid and size against
the manifest and reports frames that were not pulled by name, as
[`evidence-not-pulled`](../rules/evidence-not-pulled.md). Check out without LFS for the lint job; run
`gantry evidence verify` in a job that pulls them, if you want the files
themselves re-hashed.
