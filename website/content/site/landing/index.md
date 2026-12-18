---
title: Gantry — Design decisions that hold
description: Keep design rulings and defects in Git and enforce your cross-platform design process in CI with Gantry.
hero:
  firstLine: Design
  secondLine: decisions
  emphasis: that hold.
  summary: Review rulings, compare evidence and resolve defects in the app. Keep every platform accountable to the same design decisions.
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
motion:
  title: Moving means
  emphasis: measured.
  summary: Hold every transition to the Airframe token it should play. A Playwright test traces what each click or swipe starts, and Gantry checks the timing and the curve against the token, for reduced motion too.
  tokens:
    title: Gate on the tokens
    beforeCommand: Hold each traced animation to its transition token, within 16 ms on duration and delay and 0.02 on the curve, and fail what plays off it with
  traces:
    title: Trace it from a test
    beforeCommand: Print the module a Playwright test imports to trace the animations an action starts, ready for the pass, with
  gestures:
    title: Rule every gesture
    summary: A swipe, a shortcut or a long press that Starboard lists on a shipped screen needs a ruling that says how it behaves. Lint lists the ones that have none
  review:
    title: Watch it in review
    summary: Clips and each animation's verdict join the pull request's evidence table, and the app plays the clips.
app:
  title: Review in the app.
  emphasis: Or ask an agent.
  summary: The web and desktop apps open a project folder and edit the same Markdown records the CLI lints, through the same core. There is no account and no server.
  shotAlt: "Gantry's Ledger view in the desktop app, showing Hoardstone's design rulings and their status on the web platform."
  views:
    title: Every ruling on every platform
    summary: The Ledger shows each ruling against each platform, Defects lists what diverged and what is owed before it closes, Passes imports and verifies review evidence, and Compare offers side by side, split wipe, onion skin and pixel diff. Amending a ruling previews the change as a diff before anything is written.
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
agents:
  heading: Use with your agent.
  lede: Claude Code, Codex, Cursor, Copilot, Gemini and Aider read the ruling for a pattern before they change a UI, file defects from screenshots, and close them with the test that stops them coming back. gantry lint checks every record they write.
  prompts:
    - What does the delete-confirm ruling say for web, and is anything open against it?
    - Run a design pass on today's web screenshots and file a defect for each disagreement.
    - The focus fix landed. Close D-0001 with the test that holds it.
---
