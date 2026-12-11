---
title: Gantry — Design decisions that hold
description: Keep design rulings and defects in Git and enforce your cross-platform design process in CI with Gantry.
hero:
  firstLine: Design
  secondLine: decisions
  emphasis: that hold.
  summary: Gantry keeps design rulings and defects in Git, checks that every platform follows the same process, and holds each screen to its design comp.
  diagramAlt: Diagram of an overhead gantry labeled Ruling, Defect, and Check.
features:
  title: One record of what was decided.
  records:
    title: Keep decisions in Git
    summary: Record platform rulings, defects, primers, and design passes in Markdown. Gantry checks that their references resolve.
  defects:
    title: Make fixes stick
    summary: Closing a defect requires a follow-up that can prevent it from recurring, such as a check or an update to a platform primer.
  checks:
    title: Run checks in CI
    beforeCommand: Lint the records, check that generated pages are current, and run your configured project checks with
fidelity:
  title: Shipped means
  emphasis: seen.
  summary: Hold each screen to its design comp. Gantry compares the build's screenshots with the comps, fails a change that ships what nobody looked at, and shows the evidence in the pull request.
  gate:
    title: Gate on the comps
    beforeCommand: Score each screen's capture in a pass against its Starboard comp, for how differently it looks and how differently it is laid out, and fail a screen over its threshold with
  seen:
    title: Ship only what was seen
    summary: A ruling that moves to ruled, or a screen that moves to shipped, needs a new frame of it on each platform. Lint fails the change that has none.
  evidence:
    title: Show it in the pull request
    beforeCommand: Print a table of the screens a change touches, each comp beside its latest capture with the drift and the verdict, with
  scheduled:
    title: Catch drift on a schedule
    summary: A weekly or pre-release pass captures every shipped screen, compares, and files one defect for each screen that drifted, skipping screens that already have one.
app:
  title: Review in the app.
  emphasis: Or ask an agent.
  summary: The web and desktop apps open a project folder and edit the same Markdown records the CLI lints, through the same core. There is no account and no server.
  shotAlt: "Gantry's Ledger view on the reference-slice example: the rulings filtered by status and app in the sidebar, a table of each ruling's status and owner with its answer on each platform, the selected ruling's text below, and the Inspector on the right."
  views:
    title: Every ruling on every platform
    summary: The Ledger shows each ruling against each platform, Defects lists what diverged and what is owed before it closes, and Compare puts two frames side by side. Amending a ruling previews the change as a diff before anything is written.
  agent:
    title: An agent that drafts the records
    summary: Ask the agent to start a ruling, file a defect or amend one. It works with Gantry's own tools, and you see every change before it is saved. Use an Anthropic, OpenAI or compatible API key, or, in the desktop app, Claude Code, Codex or Gemini CLI from your computer.
  desktop:
    title: A native desktop app
    summary: Neutral grey chrome, so the only colour on screen is the evidence you are reviewing. The open defects at your most severe level show on the Dock icon or in the window title, and the app updates itself from signed releases.
  cli:
    title: The command line, from the app
    summary: Choose Install Command Line Tools from the start screen or the File menu, and gantry is on your PATH, kept at the app's version by every update.
workflow:
  title: From ruling
  emphasis: to check.
  summary: Set up a project, lint the records, and generate the ledger, defect index, and platform pages.
---
