# Keep undo in the page and History in the app's data folder

- **Status:** Accepted
- **Date:** 2026-12-23
- **Related:** ../specs/2026-12-23-undo-and-history.md

## Context

Gantry writes plain files that editors, agents and git change too. Undo has to
be quick and to work in every host, a browser tab included. Getting back
what an agent changed yesterday needs something that outlives the window.
Git already keeps what was committed.

## Decision

Use three layers, each doing one thing:

1. **Undo** is the user's own last steps, in the page, as file texts before
   and after. It is shared code, byte-identical in the three apps
   (`web/app/src/undo-steps.ts`).
2. **History** is every change to the project's own files, kept by the
   desktop app's Rust side from the shared `tarmac-desktop` crate (`history`,
   behind `kept`), in the app's data folder.
3. **Git** is the lasting record. The apps read it, to say what it lacks and
   to list a file's versions, and never write it.

Steps hold whole texts, not reversed operations: a step can be checked
against the files exactly, and any edit core learns to make is covered.

Nothing is written to the project for History: a hidden folder there would
have to be ignored in every repository and would travel with it.

## Consequences

- Undo returns files byte for byte, or does nothing and says which file
  stopped it.
- Older texts of a project are on the user's disk outside it for up to 30
  days. They are readable by that account alone, and Settings… clears them.
- History starts when the app first opens a project; earlier versions are
  git's.
- The desktop host may delete a file the app itself made. Rust checks that
  the file still holds the app's text.
- Two copies of a project in different folders have a History each.
