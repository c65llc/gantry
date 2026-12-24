---
title: "Install and use the skills"
description: "Install Gantry's six agent skills for Claude Code, Codex, Cursor, Copilot, Gemini or Aider, check every agent edit with fmt and lint, and use each skill with prompts that work."
---

# Install and use the skills

A skill is a short runbook that teaches a coding agent one job: which records
to read, what to write, which commands to run afterwards and how to fix what
they report. Gantry ships six, and each release of the `gantry` binary carries
the versions that match its own commands and rules. This page installs them,
adds the check that runs after every edit, and then uses each skill.

It assumes `gantry` is installed ([the command line for agents](/agents/command-line/))
and that you are in a Git repository with a `gantry.yaml`. To follow along in
an empty folder, run `git init` and `gantry init --profile minimal` first.

## The six skills

```console
$ gantry skills list
gantry        Use in a project that has a gantry.yaml, before any UI change: read the ruling for the pattern, its platform cell, the platform primer, and open defects. Then keep every edit to the design records formatted and lint-clean.
gantry-adopt  Use when bringing an existing ledger into Gantry.
gantry-amend  Use when a ruling changes: write the amendment with `replaces`, assertions and evidence.
gantry-close  Use after a fix: discharge `owes`, then lint.
gantry-file   Use when a screenshot or report disagrees with a ruling: classify it, file the defect, attach frames.
gantry-pass   Use when running a design pass: create it, ingest captures, read every frame against the rulings.
```

The line after each name is what the agent reads to decide when to use it,
so you rarely have to name a skill: ask for the job, and the agent picks the
skill that fits. You can still name one ("use gantry-file") when you want to
be sure.

## Install them

```console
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

Gantry decided which agents to install for from what is at the project root.
This folder has a `.claude/` directory, so it installed for Claude Code. Each
agent looks for its instructions in a different place:

| Agent | Detected from | The skills go to |
| --- | --- | --- |
| Claude Code (`claude-code`) | `.claude/` | `.claude/skills/<name>/SKILL.md`, one per skill |
| Cursor (`cursor`) | `.cursor/` | `.cursor/commands/<name>.md`, one per skill |
| GitHub Copilot (`copilot`) | `.github/copilot-instructions.md` or `.github/prompts/` | `.github/prompts/<name>.prompt.md`, one per skill |
| Codex (`codex`) | `AGENTS.md` | one section of `AGENTS.md` |
| Gemini CLI (`gemini`) | `GEMINI.md` | one section of `GEMINI.md` |
| Aider (`aider`) | `CONVENTIONS.md` | one section of `CONVENTIONS.md` |

When the project has none of these yet, or you want an agent it did not
detect, name it. You can name several, and `--dry-run` shows what would
change without writing anything:

```console
$ gantry skills install --agent codex --dry-run
would write AGENTS.md
1 written, 0 unchanged, 0 staged (dry run)
```

In a shared file such as `AGENTS.md`, Gantry owns only the section between
`<!-- gantry:skills:start -->` and `<!-- gantry:skills:end -->`; the rest of
the file is yours. Starboard and Airframe add their own sections to the same
file, so all three tools can share one `AGENTS.md`.

Commit the installed files and `.gantry/skills.lock.json`. The lock records
what Gantry wrote, so a later install can tell your edits from its own:
after you upgrade Gantry, run `gantry skills install` again; files you have
not edited are updated, and files you have edited are left alone with the new
version staged under `.gantry/pending/` for you to compare.
[Working with coding agents](/guides/agents/#ownership-and-pending-files)
explains the rules.

## Check every edit

The skills tell the agent to run `gantry fmt` and `gantry lint --json` after
every edit to a record. A hook makes it automatic, so a broken record never
survives the agent's next step. `gantry skills hooks` prints the configuration
and edits nothing.

**Claude Code** runs a command after each edit:

```console
$ gantry skills hooks claude-code
{
  "hooks": {
    "PostToolUse": [
      {
        "matcher": "Edit|Write|MultiEdit",
        "hooks": [
          {
            "type": "command",
            "command": "gantry hook claude-code"
          }
        ]
      }
    ]
  }
}
Merge this into .claude/settings.json (or .claude/settings.local.json); gantry never edits it.
```

When the edited file is `gantry.yaml` or a record, the hook lints the project
and, if that file has errors, hands them back to the agent to fix. Other
files pass straight through.

**Cursor, Copilot, Codex, Gemini and Aider** have no edit hook, so the same
command prints a paragraph for the agent's instructions instead, and says
where it goes:

```console
$ gantry skills hooks cursor
## Gantry checks

After editing `gantry.yaml` or a ruling, defect, pass or primer under the
content directory, run `gantry fmt` then `gantry lint --json`, and fix
every finding by its `rule` before you finish.
Never hand-edit `generated/`; `gantry generate` rewrites it.
Add this to a Cursor rule under .cursor/rules/, or to AGENTS.md outside the skills section.
```

**Git** can refuse a commit whose records are unformatted or failing lint,
whoever made it:

```console
$ gantry skills hooks pre-commit
#!/bin/sh
# Gantry: refuse a commit whose design records are not formatted or not
# lint-clean. "gantry fmt" rewrites them; commit what it changes.
gantry fmt --check && gantry lint
Save this as .git/hooks/pre-commit and make it executable, or run its last line from your hook manager.
```

## Use each skill

These prompts work as written in any agent with the skills installed. Each
says what the agent does, so you know what to check.

### `gantry`: read the rulings before a UI change

> Make the note editor's toolbar sticky on web.

Before it writes code, the agent finds the rulings that govern the toolbar,
reads each one's web cell, the web primer and the open defects, and follows
them. If no ruling covers the pattern it stops and writes a proposed stub
rather than guessing. Ask "which ruling did you follow?" to check.

### `gantry-pass`: run a design pass

> Run a design pass on today's web screenshots in `captures/`. Read every
> frame against the rulings.

The agent opens the next pass with `gantry new pass`, adds each screenshot
with `gantry evidence add`, looks at every frame (as an image, through the
MCP server when it is connected), and files a defect for each disagreement.
When every frame is read it lists the rulings and defects on the pass and sets
its status to `landed`.

### `gantry-file`: file a defect

> This screenshot of the delete dialog has the focus on Delete. File it.

The agent records the screenshot as evidence first, reads the ruling's cell,
picks the class (here `unread`: a ruling answers it and the build did not
follow it), and files the defect with `gantry new defect`, citing the ruling
and the frame. It tells you the ID and what closing it will owe.

### `gantry-close`: close a defect

> The focus fix landed. Close D-0001.

The agent reads what the defect's class owes, makes sure the owe exists (for
an `unread` defect, a test that holds the ruling), closes it with
`gantry close --owes …`, regenerates and lints. If the owe does not satisfy
the class, `close` exits 1 and the agent writes the missing test first.

### `gantry-amend`: change a ruling

> We decided the delete dialog's Delete button stays neutral until hovered.
> Amend the ruling.

The agent edits the cell to the new answer, updates or writes the test that
holds it, and appends an amendment with `gantry amend`, saying what it
replaces and why. With `gantry lint --base`, a ruling whose answer changed
without an amendment is an error, so this is the only way a ruled answer
moves.

### `gantry-adopt`: bring an existing ledger in

> We keep our UI decisions in `design/decisions.md` and bugs in a
> spreadsheet export. Bring them into Gantry.

The agent picks a profile, converts the ledger into one file per record with
`gantry import`, turns lint rules on in order of cost and baselines what is
left, then cuts CI over in one pull request. This is a long job; review it
record by record. The [migration guide](/guides/migrate/) covers it in
full.

## Next

- [Connect the MCP server](/agents/mcp/), so the agent reads one ruling per call
  and looks at screenshots directly.
- [Walkthrough: rule, review and fix](/agents/walkthrough/), a whole session with
  every command's output.
