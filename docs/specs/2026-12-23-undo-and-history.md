# Undo and History

- **Status:** Accepted
- **Date:** 2026-12-23
- **Related:** ../adr/2026-12-23-undo-and-history.md

## Goal

Anything a person does in Gantry that writes files can be taken back, and any
change to a project's own files in the last 30 days, whoever made it, can be
looked at and put back. Starboard, Airframe and Gantry behave the same way.

## Behaviour

### Undo and Redo

- A step is one saved change: its name, and each file's text before and
  after. The last 100 of the open project are kept, and forgotten on close.
- The Edit menu, the project menu, the notice and Cmd/Ctrl+Z take the same
  step, in every view. The menus name it. A text field's own undo comes first.
- Before a step is taken each file it touches must hold what the step left.
  If one does not, the app names it, writes nothing and drops that step.
  Generated files are not held to this: they are made again.
- Changes to one value within a second of each other are one step.
- Undoing the change that made a file deletes it, only while it holds
  exactly what the app wrote. The host checks this again.

### Decisions git has

- Undo of a change is refused while git's index holds a record exactly as
  that change left it, staged or committed. The notice offers **Amend
  Ruling**, or opens the defect or pass. The step is dropped; older ones stay.
- Where git cannot be asked (no repository found, Git access off), undo goes
  on: git has lost nothing.
- A restore of such a record is allowed, and its preview says so first.
- The desktop host and the VS Code extension write back only text they have
  read, made with core or been given by History for that file (`replay`), so a
  page still cannot write text of its own.
- Recording a capture is not a step.

### History (desktop)

- It keeps `gantry.yaml` and what is under the content directory, not the generated pages, and not evidence blobs.
- It is kept in the app's data folder, for the user's account alone, for 30
  days and up to 200 MB. Settings… clears it.
- It records the app's own saves with their names, a local agent's turns,
  other programs' changes, and what changed while the app was closed. A
  commit made or a branch switched is one line.
- Restore shows the differences and any new errors first, never deletes a
  file, and is itself an undo step.

### Git

- A project outside git shows a notice with the commands that set it up.
- Files git does not have as they are now are marked. **Show Versions in
  Git** lists a file's commits.
- The app never writes git. With **Allow Git access** off none of this shows
  and no `.git` file is read.

## Failure

History must never stop a save: what it cannot do is logged, and the save
goes on. The text a save replaces is stored before the save starts, so a
crash part way leaves the old or the new text to be found.

## Not included

A Commit button; undo across sessions; History in the browser and VS Code
(whose Timeline has it).
