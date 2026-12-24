---
title: "Walkthrough: rule, review and fix"
description: "A whole session with a coding agent and Gantry, from an empty repository to a ruled pattern, a design pass that finds a defect, the fix, and the defect closed with the test that stops it coming back. Every command's output is shown."
---

# Walkthrough: rule, review and fix

This walkthrough follows one session with a coding agent, step by step. A
small notes app has a delete button on web. You ask the agent to rule how
deleting a note is confirmed, then to review a screenshot of the build, and
the agent finds that the dialog focuses the wrong button. It files the defect,
the fix lands, and the agent closes the defect with a test, so the same
mistake fails CI next time.

Each step shows what you ask, what the agent runs and the output it gets.
The agent here is Claude Code with the skills, the hook and the MCP server
from [get started](/agents/get-started/); any agent with the skills does the same
with the commands.

## Set up

In a new Git repository:

```console
$ git init
$ mkdir .claude
$ gantry init --profile minimal
gantry.yaml
docs/design/rulings/.gitkeep
docs/design/defects/.gitkeep
docs/design/primers/.gitkeep
docs/design/passes/.gitkeep
.gitattributes
docs/design/generated/defects.md
docs/design/generated/ledger.md
docs/design/generated/platforms/android.md
docs/design/generated/platforms/ios.md
docs/design/generated/platforms/web.md
$ gantry skills install
agents: claude-code (detected)
wrote .claude/skills/gantry-adopt/SKILL.md
wrote .claude/skills/gantry-amend/SKILL.md
wrote .claude/skills/gantry-close/SKILL.md
wrote .claude/skills/gantry-file/SKILL.md
wrote .claude/skills/gantry-pass/SKILL.md
wrote .claude/skills/gantry/SKILL.md
6 written, 0 unchanged, 0 staged
```

Save `gantry skills mcp claude-code` as `.mcp.json` and merge
`gantry skills hooks claude-code` into `.claude/settings.json`, then start
Claude Code in the folder.

## 1. Rule the pattern

> Rule how deleting a note is confirmed on web: a dialog that names the note,
> with Cancel focused and Delete in the danger colour. We only have a web app
> for now. Add a Playwright test in `web/e2e/` that holds it.

The `gantry` skill says a pattern with no ruling gets a stub first:

```console
$ gantry new ruling --noun "Delete confirmation" delete-confirm
wrote docs/design/rulings/delete-confirm.md
generated pages may be stale; run gantry generate
```

The stub is `proposed`, with a blank cell for every platform in
`gantry.yaml`. The agent fills it in and rules it. iOS and Android get
`n/a` with a reason, because a blank cell is an error:

```markdown
---
id: delete-confirm
noun: Delete confirmation
status: ruled
owner: system
cells:
  web: "A dialog that names the note being deleted, with Cancel focused and Delete in the danger colour."
  ios: "n/a: no iOS app yet"
  android: "n/a: no Android app yet"
assertions:
  - {kind: ui-test, ref: deleting a note asks for confirmation, platform: web}
---
Deleting a note cannot be undone, so the dialog names what goes and the safe
choice is the default: Enter cancels.
```

The hook lints the file as soon as it is saved. The assertion names a test
that does not exist yet, and the generated pages are behind:

```console
$ gantry lint --strict
docs/design/generated/ledger.md: error generated-stale: docs/design/generated/ledger.md is out of date
docs/design/generated/platforms/android.md: error generated-stale: docs/design/generated/platforms/android.md is out of date
docs/design/generated/platforms/ios.md: error generated-stale: docs/design/generated/platforms/ios.md is out of date
docs/design/generated/platforms/web.md: error generated-stale: docs/design/generated/platforms/web.md is out of date
docs/design/rulings/delete-confirm.md:11: error assertion-unresolved: ui-test deleting a note asks for confirmation is not declared in the web test files (**/*.test.ts, **/e2e/**/*.ts) (assertions[0])
…
5 errors, 0 warnings, 4 infos
```

(Every run also prints a tally of each rule and what it examined; it is cut
here.) The agent writes the test the assertion names, in
`web/e2e/notes.spec.ts`:

```ts
import { expect, test } from "@playwright/test";

test("deleting a note asks for confirmation", async ({ page }) => {
  await page.goto("/notes/groceries");
  await page.getByRole("button", { name: "Delete note" }).click();
  const dialog = page.getByRole("dialog", { name: "Delete “Groceries”?" });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByRole("button", { name: "Delete" })).toHaveClass(/danger/);
});
```

Lint finds the test by its title in the web `tests` globs; it never runs it,
which is your CI's job. Then the agent regenerates and lints again:

```console
$ gantry fmt
$ gantry generate
docs/design/generated/ledger.md
docs/design/generated/platforms/android.md
docs/design/generated/platforms/ios.md
docs/design/generated/platforms/web.md
$ gantry lint --strict
gantry.yaml:8: info test-globs-empty: web: no file matches "**/*.test.ts" (platforms.web.tests[0])
gantry.yaml:11: info test-globs-empty: ios: no file matches "**/*UITests*/**/*.swift" (platforms.ios.tests[0])
gantry.yaml:14: info test-globs-empty: android: no file matches "**/src/*Test/**/*.kt" (platforms.android.tests[0])
…
0 errors, 0 warnings, 3 infos
```

The infos only say that some test globs match nothing yet. Notice the test
does not check which button is focused, though the ruling says Cancel is.
That gap is what the rest of the walkthrough is about. You commit.

## 2. Review the build in a design pass

The delete dialog ships. You take a screenshot of it and ask:

> Run a design pass on web with this screenshot, `delete-dialog.png`. Read it
> against the rulings.

`gantry-pass` opens the next pass and records the screenshot as evidence,
with its platform and appearance:

```console
$ gantry new pass --title "Notes on web" notes-web
wrote docs/design/passes/001-notes-web/pass.md
generated pages may be stale; run gantry generate
$ gantry evidence add --pass 001 --platform web --appearance light --label delete-dialog delete-dialog.png
added delete-dialog (5b40657f5f41, 640x400)
git add docs/design/evidence/manifest.yaml and the new blobs under docs/design/evidence/blobs; Git LFS stores the blobs
```

The agent then looks at the frame itself, through `gantry_evidence_get`,
which returns the image, and reads the web cell with
`gantry_ruling_for_platform`:

<figure class="shot">
  <a href="/agents/delete-dialog.webp"><img src="/agents/delete-dialog.webp" width="640" height="400" alt="A dialog titled Delete “Groceries”? with Cancel and a red Delete button; the focus ring is on Delete." loading="lazy" decoding="async"></a>
  <figcaption>The frame <code>delete-dialog</code>: the title names the note and Delete is red, but the focus ring is on Delete.</figcaption>
</figure>

The title and the colour follow the ruling. The focus does not: Enter would
delete the note.

## 3. File the defect

`gantry-file` picks the class. A ruling answers the question and the build
did not follow it, so the class is `unread`, which in the minimal profile
owes an assertion to close. It files the defect citing the ruling and the
frame:

```console
$ gantry new defect --title "Delete dialog focuses Delete, not Cancel" --class unread --severity blocking --ruling delete-confirm --platform web --frame delete-dialog
wrote docs/design/defects/D-0001.md
generated pages may be stale; run gantry generate
```

and writes what it saw under the front matter:

```markdown
---
id: D-0001
title: Delete dialog focuses Delete, not Cancel
platforms: [web]
rulings: [delete-confirm]
severity: blocking
class: unread
status: open
frames: [delete-dialog]
---
The ruling's web cell says Cancel is focused when the dialog opens. In the
frame from pass 001, the focus ring is on Delete, so Enter deletes the note.
The dialog's title and the danger colour follow the ruling.
```

Every frame has been read, so the agent lists what the pass covered and
marks it landed:

```markdown
---
id: "001"
title: Notes on web
date: "2026-12-18"
status: landed
rulings: [delete-confirm]
defects: [D-0001]
---
Read the delete dialog on web against delete-confirm.
```

`gantry generate` and `gantry lint --strict` are clean again, and the agent
tells you: "Filed D-0001 (unread, blocking) against delete-confirm. Closing
it owes a web test that checks Cancel has focus." You commit.

## 4. Fix it and close the defect

You (or the agent) fix the dialog's initial focus. Then:

> The focus fix landed. Close D-0001.

`gantry-close` reads what the class owes: an assertion. Closing with nothing
fails at once, as it would if the agent skipped the step:

```console
$ gantry close D-0001
wrote docs/design/defects/D-0001.md
docs/design/defects/D-0001.md:8: error defect-closed-owing: a closed defect owes nothing: it closes by discharging a gate check, a primer line, an assertion or a ruling amendment (owes)
generated pages may be stale; run gantry generate
```

Naming a test that does not exist yet fails too:

```console
$ gantry close --owes "assertion:ui-test:web:the delete dialog opens with Cancel focused" D-0001
wrote docs/design/defects/D-0001.md
docs/design/defects/D-0001.md:12: error owes-unresolved: ui-test the delete dialog opens with Cancel focused is not declared in the web test files (**/*.test.ts, **/e2e/**/*.ts) (owes[0].ref)
generated pages may be stale; run gantry generate
```

Both exit 1. So the skill has the agent write the test first, in the same
spec file:

```ts
test("the delete dialog opens with Cancel focused", async ({ page }) => {
  await page.goto("/notes/groceries");
  await page.getByRole("button", { name: "Delete note" }).click();
  const dialog = page.getByRole("dialog", { name: "Delete “Groceries”?" });
  await expect(dialog.getByRole("button", { name: "Cancel" })).toBeFocused();
});
```

and then close it:

```console
$ gantry close --owes "assertion:ui-test:web:the delete dialog opens with Cancel focused" D-0001
wrote docs/design/defects/D-0001.md
generated pages may be stale; run gantry generate
```

The defect is now `closed`, and its `owes` names the test:

```yaml
status: closed
frames: [delete-dialog]
owes:
  - kind: assertion
    ref:
      kind: ui-test
      ref: the delete dialog opens with Cancel focused
      platform: web
```

## 5. Hold the ruling with the new test

The new test checks part of the ruling, so the agent adds it to the ruling's
assertions. A ruled answer never changes by editing it in place, so it
appends an amendment that says nothing about the answer changed
(`--change none`) and brings the assertion:

```console
$ gantry amend --summary "Cancel focus now has its own test." --replaces none --change none --by design --pass 001 --assertion "ui-test:web:the delete dialog opens with Cancel focused" delete-confirm
wrote docs/design/rulings/delete-confirm.md
generated pages may be stale; run gantry generate
```

```yaml
amendments:
  - date: "2026-12-18"
    pass: "001"
    by: design
    summary: Cancel focus now has its own test.
    change: none
    replaces: none
    assertions:
      - {kind: ui-test, ref: the delete dialog opens with Cancel focused, platform: web}
```

A last check, including the history rules against the previous commit:

```console
$ gantry generate
docs/design/generated/defects.md
docs/design/generated/ledger.md
docs/design/generated/platforms/web.md
$ gantry lint --strict --base HEAD~1
…
0 errors, 0 warnings, 3 infos
```

The ledger now shows the ruling with its latest amendment and no open
defects:

```markdown
| Pattern | Owner | Web | iOS | Android | Assertions | Open defects |
| --- | --- | --- | --- | --- | --- | --- |
| [Delete confirmation](../rulings/delete-confirm.md) | system | ✓ | n/a | n/a | 1 | - |
```

## What the session left behind

- A ruling that says what the delete dialog does on each platform, held by
  two tests.
- A design pass with the screenshot that showed the problem, in Git LFS.
- A closed defect that records what went wrong, what showed it, and the test
  that now fails if focus moves back to Delete.

The next agent that touches the dialog reads all of it through
`gantry_ruling_for_platform` before it changes a line.

## Next

- Run `gantry lint --strict --base origin/main` in CI with the
  [GitHub Action](/reference/github-action/), so an agent's pull request
  is checked the same way.
- [UI Jig with agents](https://uijig.com/walkthroughs/agents-end-to-end/):
  the same kind of session across Airframe, Starboard and Gantry.
