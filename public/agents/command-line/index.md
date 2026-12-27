---
title: "The command line for agents"
description: "Install gantry where your agent can run it, and the commands, JSON output and exit codes a coding agent uses to read rulings, write records and check its work."
---

# The command line for agents

Every Gantry skill works through the `gantry` command, so the first thing an
agent needs is the binary on its `PATH`. This page covers installing it, then
the commands an agent uses most, grouped by what it is doing: reading the
records, writing them, and checking its work.

## Install it where the agent can run it

Any of these puts `gantry` on your `PATH`:

- **The desktop app.** [Download it](https://gantry.uijig.com/#download) and
  choose **Install Command Line Tools…** on its start screen, in the
  **Gantry** menu on macOS, or in the **Help** menu on Windows and Linux.
  Each app update updates the command.
- **A release archive.** Each [release](https://github.com/c65llc/gantry/releases)
  has an archive per platform and a `checksums.txt`; the
  [install page](/getting-started/install/) shows how to check and
  extract one.
- **Go 1.27 or later:**

```text
go install github.com/c65llc/gantry/cmd/gantry@latest
```

Then check it from a new terminal, and from inside your agent:

```bash
gantry version
gantry doctor
```

`doctor`, run in a project, checks `git`, the work tree, `gantry.yaml`,
`.gitattributes` and `git-lfs`. An agent that runs inside an editor sees the
editor's `PATH`, so restart the editor after installing. If the agent still
cannot find `gantry`, give it the full path in its instructions or in the MCP
configuration's `command`.

Every command finds the project by walking up from the working directory to
the folder holding `gantry.yaml`. In a monorepo, pass `--dir <path>` to work
on a project somewhere else.

## Exit codes

Agents decide what to do next from the exit code, so Gantry keeps them
simple:

| Code | Means |
| --- | --- |
| `0` | Clean: the command did what it said, and lint found no errors. |
| `1` | Findings: lint or sweep found errors, or `close` was given owes that do not discharge the defect. |
| `2` | Usage error, or no project here. |

## Read before changing a UI

The `gantry` skill tells the agent to read the ruling for the pattern it is
about to change, that ruling's cell for its platform, the platform's primer,
and the open defects. These commands do it:

| Command | Gives |
| --- | --- |
| `gantry query 'rulings status=ruled'` | The IDs of the records that match. A list field matches by membership: `'defects rulings=delete-confirm status=open'`. |
| `gantry show <ref>` | One ruling, defect, pass, primer or evidence frame. Add `--json` for `{kind, id, file, front, body}`. |
| `gantry explain <ref>` | A record and every record that cites it, such as a ruling and its defects. |
| `gantry explain <rule-id>` | What a lint rule checks and how to fix it. |
| `gantry evidence ls` | The screenshots, their platform, appearance and pass. |

For example, after a session that ruled a pattern and closed one defect
against it:

```console
$ gantry query 'defects status=closed'
D-0001
$ gantry explain delete-confirm
ruling delete-confirm (docs/design/rulings/delete-confirm.md)

---
id: delete-confirm
noun: Delete confirmation
status: ruled
…
Cited by:
  defect D-0001 (docs/design/defects/D-0001.md)
```

## Write records with commands, not by hand

An agent can edit the Markdown records directly, but the commands write them
in canonical form under the right ID, so lint has less to complain about:

| Command | Writes |
| --- | --- |
| `gantry new ruling --noun N <id>` | A proposed ruling stub with a blank cell per platform. |
| `gantry new pass --title T <slug>` | An open design pass under the next number. |
| `gantry evidence add --pass P --platform P --appearance A --label L <file>` | A screenshot, hashed into the evidence store and listed in the manifest. Labels are kebab-case. |
| `gantry new defect --title T --body TEXT --class C --severity S --ruling R --platform P --frame F` | An open defect under the next ID. `--body -` reads what is wrong from standard input. |
| `gantry close --owes <owe>... <defect>` | Closes a defect with what discharges it. It runs no gate, so sweep the one you name first. |
| `gantry amend --summary S --replaces R --change C <ruling>` | An amendment, dated today: the only way a ruled answer changes. |

An owe names what keeps the defect from coming back:
`assertion:<kind>:<platform>:<symbol>`, `primer:<platform>:<line-id>`,
`gate:<gate>#<check>` or `amendment:<ruling>@<date>`. The defect's class says
which kinds it needs ([defects and owes](/concepts/defects-and-owes/)).
`close` exits 1 when they are not enough, so the agent sees it at once:

```console
$ gantry close D-0001
wrote docs/design/defects/D-0001.md
docs/design/defects/D-0001.md:8: error defect-closed-owing: a closed defect owes nothing: it closes by discharging a gate check, a primer line, an assertion or a ruling amendment (owes)
generated pages may be stale; run gantry generate
$ echo $?
1
```

## Check the work

After every edit, the skills run:

```bash
gantry fmt
gantry generate
gantry lint --json
```

`fmt` rewrites the records into canonical form, `generate` rewrites the
ledger and platform pages under `generated/` (never edit those by hand), and
`lint --json` reports what is left. Each finding has the rule ID, the file,
the line and a link to the rule's page, so the agent can fix it by rule:

```json
{
  "version": 1,
  "errors": [],
  "warnings": [],
  "infos": [
    {
      "rule": "test-globs-empty",
      "severity": "info",
      "file": "gantry.yaml",
      "path": "platforms.ios.tests[0]",
      "line": 11,
      "message": "ios: no file matches \"**/*UITests*/**/*.swift\"",
      "docs": "https://gantry.uijig.com/rules/test-globs-empty/"
    }
  ],
  "tally": […]
}
```

Two more checks matter before a pull request:

- `gantry lint --strict --base origin/main` also runs the history rules,
  which compare with the base branch: a ruling whose answer changed without an
  amendment, a defect ID that was reused, a baseline that grew.
- `gantry sweep` runs the project's gates, the checks it declares in
  `gantry.yaml`, and fails on any that finds something.

## Every command

`gantry --help` lists every command and flag, and
[llms.txt](https://gantry.uijig.com/llms.txt) carries the same list with the
MCP tools, for an agent that reads the web.
