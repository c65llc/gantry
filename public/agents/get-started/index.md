---
title: "Get started with your agent"
description: "Set up Claude Code, Codex, Cursor, Copilot, Gemini or Aider to read your rulings before it changes a UI, and to file and close defects, in ten minutes. Install the command, the skills and the MCP server, then ask for a first change."
---

# Get started with your agent

Gantry is built to be read and edited by coding agents as well as by people.
An agent that knows Gantry reads the ruling for a pattern before it touches
the UI, files a defect when a screenshot disagrees with a ruling, and closes
it with the test that stops it coming back. `gantry lint` checks every record
it writes before you see it.

This page sets that up from nothing in about ten minutes. The pages after it
go deeper into each part:

| Page | What it covers |
| --- | --- |
| [The command line for agents](/agents/command-line/) | Installing `gantry`, and the commands, JSON output and exit codes an agent relies on. |
| [Install and use the skills](/agents/skills/) | The six skills, installing them for each agent, the hooks, and prompts that use each skill. |
| [Connect the MCP server](/agents/mcp/) | Typed tools for reading rulings and filing defects, set up for each agent, and the preview-then-write cycle. |
| [Walkthrough: rule, review and fix](/agents/walkthrough/) | A whole session with an agent: a ruling, a design pass, a defect and its fix. |

## Three ways an agent can use Gantry

- **The command and the skills.** The agent runs `gantry` in a terminal, as
  you would. The skills are short runbooks: which records to read before a UI
  change, how to file a defect, what closing one owes, and which commands to
  run after an edit. This works with every agent that can run commands.
- **The MCP server.** `gantry mcp` gives the agent typed tools
  (`gantry_ruling_for_platform`, `gantry_defect_new`, `gantry_evidence_get`
  and more), so it reads one ruling's answer for one platform in a single
  call, looks at a screenshot as an image, and previews each write before it
  makes it. Use it with the skills, which tell the agent when to call each
  tool.
- **The agent panel in the app.** The web and desktop apps have an Agent
  panel that works on the open project through the same tools. The
  [agent panel guide](/guides/agent-panel/) covers it; the rest of this
  section is about agents that work in your repository.

## 1. Install the command

The quickest way is the desktop app: [download it](https://gantry.uijig.com/#download),
open it, and choose **Install Command Line Tools…** from the **Gantry** menu
on macOS or the **Help** menu on Windows and Linux. With Go 1.27 or later you
can instead run:

```text
go install github.com/c65llc/gantry/cmd/gantry@latest
```

Open a new terminal and check that it runs:

```bash
gantry version
```

The agent runs the same `gantry` you do, so it must be on the `PATH` the
agent sees. If your agent runs inside an editor, restart the editor after
installing. [The command line for agents](/agents/command-line/) lists the other
ways to install it.

## 2. Open a project

Work in a Git repository that has a `gantry.yaml`. To try this on a new one,
make an empty folder, run `git init`, and create a project:

```bash
gantry init --profile minimal
```

`init` writes `gantry.yaml` with three platforms (`web`, `ios` and
`android`), the content directories under `docs/design/`, a `.gitattributes`
that keeps screenshots in Git LFS, and the generated ledger.

## 3. Install the skills

```bash
gantry skills install
```

Gantry looks at the project root to see which agents you use: a `.claude/`
folder means Claude Code, `AGENTS.md` means Codex, `.cursor/` means Cursor,
and so on. With a `.claude/` folder it writes one skill per folder:

```text
agents: claude-code (detected)
wrote .claude/skills/gantry-adopt/SKILL.md
wrote .claude/skills/gantry-amend/SKILL.md
wrote .claude/skills/gantry-close/SKILL.md
wrote .claude/skills/gantry-file/SKILL.md
wrote .claude/skills/gantry-pass/SKILL.md
wrote .claude/skills/gantry/SKILL.md
6 written, 0 unchanged, 0 staged
```

If nothing is detected, name the agent: `--agent claude-code`, `codex`,
`cursor`, `copilot`, `gemini` or `aider`. Commit the installed files and
`.gantry/skills.lock.json`, so everyone who clones the repository gets the
same skills.

## 4. Connect the MCP server

Print the configuration for your agent:

```bash
gantry skills mcp claude-code
```

```json
{
  "mcpServers": {
    "gantry": {
      "type": "stdio",
      "command": "gantry",
      "args": [
        "mcp"
      ]
    }
  }
}
```

Save it as `.mcp.json` at the project root (merge it in if the file already
exists), then restart the agent. Claude Code asks once whether to trust the
project's server; say yes. For Cursor, Copilot, Gemini and Codex, run the
same command with their name: it prints their format and says which file it
goes in. Gantry never edits your agent's settings itself.

## 5. Add the check after every edit (Claude Code)

The skills already tell the agent to run `gantry fmt` and `gantry lint`
after each edit. With Claude Code, a hook makes it automatic:

```bash
gantry skills hooks claude-code
```

Merge what it prints into `.claude/settings.json`. After every edit to a
record, Claude Code then runs `gantry hook claude-code`, and if lint finds an
error in that file the agent is told and fixes it before it carries on. The
[skills page](/agents/skills/#check-every-edit) shows the check for other agents
and for git.

## 6. Ask for a change

Start your agent in the project and ask in plain words. For example:

> Rule how deleting a note is confirmed on web: a dialog that names the note,
> with Cancel focused. Add a Playwright test that holds it.

With the skills installed, the agent starts the ruling with
`gantry new ruling`, fills in a cell for every platform, writes the test the
assertion names, and runs `gantry lint` until it is clean. Then try:

> Here is a screenshot of the delete dialog from today's build. Check it
> against the rulings and file a defect for anything that disagrees.

`gantry-file` records the screenshot as evidence, reads it against the
ruling's web cell, and files the defect with its class and frame. When the fix
lands, "close D-0001" makes `gantry-close` discharge what the defect owes.
The [walkthrough](/agents/walkthrough/) follows this whole session step by step,
with the output of every command.

## What to read next

- [Install and use the skills](/agents/skills/), for every agent and the prompts
  that use each skill.
- [Connect the MCP server](/agents/mcp/), for the typed tools and read-only mode
  for CI.
- [Working with coding agents](/guides/agents/), the full reference for
  skills, hooks, ownership and upgrades.
- [UI Jig with agents](https://uijig.com/walkthroughs/agents-setup/), to set
  up Airframe, Starboard and Gantry together.
