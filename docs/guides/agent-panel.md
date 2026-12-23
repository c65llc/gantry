---
title: The agent chat panel
description: Chat with the AI model you choose inside Gantry's app; it reads the ledger and proposes rulings, defects and amendments with Gantry's own tools, and nothing is saved until you apply them.
art:
  image: /tutorials/agent/settings.webp
  tools: [gantry]
  alt: "The Agent panel beside the ledger, open at its settings."
---

The web app has an **Agent** panel: a chat with the AI model you choose,
which reads and edits the open project through the same tools Gantry's
[MCP server](agents.md) gives a coding agent. Ask it to start a ruling, file a
defect or amend a ruling, and it proposes the change; you see a diff of every
file it would touch, and apply or discard it.

## Set it up

1. Open a project and choose **Agent** (✦) in the toolbar. The panel docks
   in the right pane, beside the Inspector.
2. Pick a provider: **Anthropic**, or **OpenAI or compatible** for OpenAI,
   OpenRouter, or a model server on your own machine (Ollama, LM Studio) at
   `http://localhost`.
3. Check the API address and model, paste an API key, and **Save**.

<figure class="shot">
  <a href="/tutorials/agent/settings.webp"><img src="/tutorials/agent/settings.webp" width="1400" height="880" alt="The Agent panel open beside the ledger, showing its settings: provider, API address, model and API key." loading="lazy" decoding="async"></a>
  <figcaption>The panel’s settings: provider, API address, model and key.</figcaption>
</figure>

In the browser, the key stays in the tab's memory and is gone when you
close it, unless you tick **Remember the key in this browser**, which keeps
it in the browser's local storage. In the desktop app it is saved in your
system's keychain (Keychain on macOS, Credential Manager on Windows, the
Secret Service on Linux), and the app sends each request itself: the window
never sees the key. It is sent only to the API address you gave, which must be
https or this machine. In the browser, the page's content security policy
lets it reach only Anthropic, OpenAI, OpenRouter and `localhost`; the
desktop app sends a key only to the address it was saved for.

## How a change is made

- The agent reads the project with Gantry's tools: show, query, a
  ruling's rule for a platform, lint and the evidence frames. It cannot
  record a screenshot in the panel (`gantry evidence add` does that). What the project says reaches the
  model inside `<untrusted-data>` fences, which the model is told are data,
  not instructions.
- Its writes go to a copy of the project in the page: later reads see them,
  your files do not. The **Proposed changes** card lists each file with a
  diff.
- **Apply** makes the same edits through the app's own edit (start a
  ruling, file or close a defect, amend a ruling), only if the files still
  hold what the agent started from; otherwise nothing is written and the
  panel says so. **Discard** drops them, and the agent is told. The app's
  **Undo** takes an applied proposal back, until git has the record; then
  amend the ruling or close the defect, as you would by hand.

The project's files go to the provider you chose as the agent reads them.

## Where it is offered

The panel is in the web app and the desktop app. The VS Code panel
follows.

## Your own coding agent (desktop app)

Only the desktop app can start a program on your computer, so this kind
is not offered in the browser; the browser's settings say so. In the
desktop app, **Settings** offers it first: **Claude Code, Codex or another
coding agent on this computer**. Pick Claude Code, Codex or Gemini CLI,
or type the command of any agent that speaks the
[Agent Client Protocol](https://agentclientprotocol.com). The app runs it
in the open project's folder through your login shell, so it finds what
your terminal finds and uses your own sign-in; no API key is needed.

The list marks an agent **(not found)** when your terminal's `PATH` has no
`claude`, `codex` or `gemini`, and says what is missing. Claude Code and
Codex run through an adapter that `npx` starts, so they also need Node.js.
Until you choose, the app picks the first agent it finds. Install the CLI
and sign in to it in a terminal once before you use it here.

| Agent | Command the app runs |
|-------|----------------------|
| Claude Code | `npx -y --package=@agentclientprotocol/claude-agent-acp -- claude-agent-acp` |
| Codex | `npx -y --package=@agentclientprotocol/codex-acp -- codex-acp` |
| Gemini CLI | `gemini --acp` |

The agent gets Gantry's own tools (the `gantry` CLI the app carries,
as an MCP server on the project) and its own. It edits the files on disk,
and the app shows each change as it lands. Before each step the agent
asks permission for, the panel shows what it would do and waits for
**Allow** or **Reject**. **Stop** asks the agent to end its turn; **New
chat** ends the agent. There is no Apply or Undo for this kind: use your
version control to review and take back its changes.

The command comes only from the app's settings, never from a project, so
opening a project cannot make the app run anything.
