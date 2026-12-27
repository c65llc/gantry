---
title: "Gantry — Design decisions that hold"
description: "Keep design rulings and defects in Git and enforce your cross-platform design process in CI with Gantry."
---

# Design decisions that hold.

Review rulings, compare evidence and resolve defects in the app. Keep every platform accountable to the same design decisions.

## One record of what was decided.

### Keep decisions in Git

Record platform rulings, defects, primers, and design passes in Markdown. Gantry checks that their references resolve.

### Make fixes stick

Closing a defect requires a follow-up that can prevent it from recurring, such as a check or an update to a platform primer.

### Run checks in CI

Lint the records, check that generated pages are current, and run your configured project checks with

## Shipped means seen.

Hold each screen to its design comp. Gantry compares the build's screenshots with the comps, fails a change that ships what nobody looked at, and shows the evidence in the pull request.

### Gate on the comps

Score each screen's capture in a pass against its Starboard comp, for how differently it looks and how differently it is laid out, and fail a screen over its threshold with

### Ship only what was seen

A ruling that moves to ruled, or a screen that moves to shipped, needs a new frame of it on each platform. Lint fails the change that has none.

### Show it in the pull request

Print a table of the screens a change touches, each comp beside its latest capture with the drift and the verdict, with

### Catch drift on a schedule

A weekly or pre-release pass captures every shipped screen, compares, and files one defect for each screen that drifted, skipping screens that already have one.

## Moving means measured.

Hold every transition to the Airframe token it should play. A Playwright test traces what each click or swipe starts, and Gantry checks the timing and the curve against the token, for reduced motion too.

### Gate on the tokens

Hold each traced animation to its transition token, within 16 ms on duration and delay and 0.02 on the curve, and fail what plays off it with

### Trace it from a test

Print the module a Playwright test imports to trace the animations an action starts, ready for the pass, with

### Rule every gesture

A swipe, a shortcut or a long press that Starboard lists on a shipped screen needs a ruling that says how it behaves. Lint lists the ones that have none

### Watch it in review

Clips and each animation's verdict join the pull request's evidence table, and the app plays the clips.

## Review in the app. Or ask an agent.

The web and desktop apps open a project folder and edit the same Markdown records the CLI lints, through the same core. There is no account and no server.

### Every ruling on every platform

The Ledger shows each ruling against each platform, Defects lists what diverged and what is owed before it closes, Passes imports and verifies review evidence, and Compare offers side by side, split wipe, onion skin and pixel diff. Amending a ruling previews the change as a diff before anything is written.

### An agent that drafts the records

Ask the agent to start a ruling, file a defect or amend one. It works with Gantry's own tools, and you see every change before it is saved. Use an Anthropic, OpenAI or compatible API key, or, in the desktop app, Claude Code, Codex or Gemini CLI from your computer.

### A native desktop app

Neutral grey chrome, so the only colour on screen is the evidence you are reviewing. The open defects at your most severe level show on the Dock icon or in the window title, and the app updates itself from signed releases.

### The command line, from the app

Choose Install Command Line Tools from the start screen or the File menu, and gantry is on your PATH, kept at the app's version by every update.

## From ruling to check.

Set up a project, lint the records, and generate the ledger, defect index, and platform pages.

## Use with your agent.

Claude Code, Codex, Cursor, Copilot, Gemini and Aider read the ruling for a pattern before they change a UI, file defects from screenshots, and close them with the test that stops them coming back. gantry lint checks every record they write.

## Next

- Getting started: /getting-started/install/
- Use with your agent: /agents/get-started/
- Download the desktop app: /#download
- Web app: /app/
- Every command and MCP tool: /llms.txt
- Part of UI Jig, with Airframe (https://airframe.uijig.com/) and Starboard (https://starboard.uijig.com/): https://uijig.com/
