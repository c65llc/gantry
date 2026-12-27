---
title: "The Gantry desktop app"
---

# The Gantry desktop app

The desktop app is the [web app](/guides/app/) in a window of its own, with native
access to your files. It opens a project by path, so Safari and Firefox users,
whose browsers cannot write to a folder, can edit in place. It adds capture
ingestion (drop a screenshot on the window, or point it at a folder that
screenshots land in) and a badge for open blocking defects. It runs the same
core as the CLI, compiled to WebAssembly in the window, so what it lints and
writes is what `gantry` lints and writes. Nothing leaves your machine: there
is no account, no server and no telemetry. The one request it makes on its own is the check for a newer
signed release on GitHub (see [Updates](#updates)). Beyond that, only if you set up the [Agent panel](/guides/agent-panel/) does the app send anything: the project's files go to the AI provider or coding agent you chose, as the agent reads them.

It runs on macOS (Apple silicon), Windows (x64) and Linux (x64).

## Install

Each [release](https://github.com/c65llc/gantry/releases) carries the
bundles and one checksum file. The home page's
[Download section](https://gantry.uijig.com/#download) links the current
release's bundle for each OS, puts yours first and walks through
installing it:

| OS | File |
|----|------|
| macOS (Apple silicon) | `Gantry_<version>_aarch64.dmg` |
| Windows (x64) | `Gantry_<version>_x64-setup.exe` |
| Linux (x64) | `Gantry_<version>_amd64.AppImage` |
| all | `gantry-desktop.sha256` |

There is no Intel Mac build: GitHub no longer offers Intel macOS runners to
build one on. Check a download before you open it (run it in the folder that
holds the files; `shasum -a 256 -c` on macOS):

```bash
sha256sum -c --ignore-missing gantry-desktop.sha256
```

The release's other desktop files, `Gantry_<version>_aarch64.app.tar.gz`,
the `.sig` files and `latest.json`, are for the app's own updates (below);
there is nothing to do with them by hand.

**The macOS app is signed and notarised.** It carries a Developer ID
signature and Apple's notarisation ticket. The Windows and Linux bundles are
not code signed yet, so those OSes warn about them; the checksum above is
how you know the file is the one the release built.

- **macOS.** Open the `.dmg` and drag Gantry to Applications, then open it.
  macOS checks it once and asks whether to open an app downloaded from the
  internet; choose **Open**. Later launches open straight away.
- **Windows.** Run the installer. SmartScreen says "Windows protected your
  PC": choose **More info**, then **Run anyway**.
- **Linux.** Make the file executable and run it:

  ```bash
  chmod +x Gantry_<version>_amd64.AppImage
  ./Gantry_<version>_amd64.AppImage
  ```

  The AppImage carries its own WebKitGTK 4.1 libraries, so it needs
  nothing else installed.

To update, install the next release over the old one. The app does not
check for updates.

## Updates

Once installed, the app keeps itself up to date. At launch, and from
**Check for Updates…** (in the **Gantry** menu on macOS, the **Help**
menu elsewhere), it looks at the newest release on GitHub. When there is a newer one, it asks whether to download it; once
the download is verified, it asks again before it closes to install it, so
save any unsaved work first. On Windows the release's own installer runs;
on macOS and Linux the app is replaced in place. Then it opens again.

On macOS the app can only replace itself once it is in a folder it can
change. An app opened from where it was downloaded, instead of after being
dragged to Applications, runs as a temporary, read-only copy (macOS's App
Translocation), and one opened inside its disk image is read-only too. In
either case, when an update is out, Gantry says so and offers to move
itself to Applications (or `~/Applications` if you cannot write to
`/Applications`) and open again from there, where it offers the update.

An update is installed only if it is signed with Gantry's release key: the
app checks the signature, and that it was made for the version offered,
before it installs anything. Only the AppImage updates itself on Linux.
Set `GANTRY_NO_UPDATE_CHECK=1` to skip the check at launch; **Check for
Updates…** still works. A copy installed before the app could update
itself needs one last download by hand.

## Command line tools

The app carries the `gantry` command, so installing the app is all it
takes to get the command line too. Choose **Install Command Line
Tools…** (the **Gantry** menu on macOS, **Help** elsewhere), confirm, then open a new terminal window and run:

```bash
gantry version
```

Until the command is installed, the start screen also offers it: choose
**Install Command Line Tools…** there, or **Not now** to hide it until
the app next opens.

| OS | What it does |
|----|--------------|
| macOS | Links `/usr/local/bin/gantry` to the command inside `Gantry.app`. macOS asks for your password if you cannot write to `/usr/local/bin`. Because it is a link, each update of the app updates the command too. |
| Windows | Copies `gantry.exe` to `%LOCALAPPDATA%\uijig\bin` and adds that folder to your own PATH (no administrator needed). |
| Linux | Copies `gantry` to `~/.local/bin`. If that folder is not on your PATH yet, the app says how to add it. |

On Windows and Linux the app checks its copy each time it opens and
replaces it when an update has brought a newer one. If a `gantry` that
the app did not install is already there, the app asks before it replaces
it.

On macOS, move the app to Applications and open it from there first: a
link to an app still on the disk image, or not yet moved, would stop
working, so the app asks you to move it.

Prefer the terminal? On macOS the same link is one command:

```bash
sudo ln -sf /Applications/Gantry.app/Contents/MacOS/gantry /usr/local/bin/gantry
```

The command is also published on its own, for machines without the app:
each release carries `gantry_<version>_<os>_<arch>` archives, and
`go install github.com/c65llc/gantry/cmd/gantry@latest` builds it.

## Open a project

Choose **Open Folder…** and pick the project's folder, the one that holds
`gantry.yaml`. The native dialog is the only way in: the app can read and write
only inside a folder you chose there, or one from the recent list that you
chose before. Projects you open are remembered under **Recent** (the last ten),
and under **File → Open Recent**.

**Open Example Project** opens `examples/reference-slice`, bundled with the
app, in memory. **File → Close Project** (Shift+Cmd/Ctrl+W), or Close
Project in the toolbar's project menu, goes back to the start screen.

Writes stay inside the project's content directory, which the app reads
from `gantry.yaml` itself: with `content: .` the content directory is the
project folder, so the app may write anywhere in the project except `.git`.
If the app cannot read the `content:` line for certain (it is quoted, holds
an escape, appears twice, or is written in a form the app's line reader does
not take, such as an anchor or a flow map), it writes nothing in that project
and says so: make such changes with the `gantry` CLI, or write the line as a
plain `content: <folder>`.

The app reads what `gantry` reads: `gantry.yaml`, the content directory and
the files your platforms' test globs match. It skips `.git` and `node_modules`,
so a test glob that reaches into `node_modules` finds nothing here, though the
CLI would. The history rules, which need git, show as skipped, as they do in
the web app.

## Navigate the workspace

On macOS, the titlebar shows the open project’s folder path. Press **⌘K**
to find a ruling, defect, or pass. Use **⌘[** and **⌘]** to go Back and Forward,
including to a filtered Ledger. Compare opens with an expanded canvas. Toggle
its panes from the toolbar or the View menu when you need them.

## Edit

Editing works as it does in the web app: amend a ruling, file and close a
defect, start a pass. The same views and the same forms, in the same
[guide](/guides/app/). A change writes the files `gantry` would write, and the app
shows a diff before it writes. If another program changes a file the app has
open, the app notices and reloads it.

## Add captures

Open **Passes**, select a pass, and choose **Import Captures…** or drop files
onto the window. You can also choose a **watch folder** where your screenshot
tool saves files. The pass shows whether watching is active. Select the active
control to stop watching, or set up a folder to resume.

In **Record captures**, confirm the capture platform and appearance. A file
whose name says one, such as `Board light.png`, is recorded as its name says,
and each file has its own choice beside its picture. The current pass, or the
one pass that is open, fills in automatically, and you can change it or remove
it.
Choose **Record** to write the evidence manifest and store each blob, then
choose **Open in Pass** or **Compare Now**. The prompt also accepts a device,
app and note. Other file types are stored as `.bin` blobs.

The limits:

- A file over 64 MiB is refused, the cap `gantry evidence add` holds.
- One drop takes at most 50 files and 256 MiB. The prompt holds at most 256 MiB
  waiting to be recorded; record or cancel those first, then bring in more.
- A dropped folder is refused: drop the files in it.
- The watch folder is for files that arrive after you set it; what is there
  already is not a capture. A partly written file waits until it stops
  changing. A symbolic link in the watch folder is **never followed** or read,
  because anyone who can write to that folder could point one anywhere. A
  dropped link is followed, because you chose it.
- Every refusal is listed in the prompt with its reason.

Each capture is stamped with the commit `HEAD` names. **The app does not check
whether your tracked files have uncommitted changes**, so it cannot record
that a frame was captured from a dirty tree, and the result carries a warning saying so. Where
that matters, add the evidence with the CLI, which checks it.

## The badge

The app shows how many open defects are at your most severe level (`blocking`
in both profiles). The count follows what you do and what changes on disk. What
each OS shows for the count:

- **macOS:** the number on the Dock icon.
- **Windows:** a small red mark on the taskbar button (it carries no number),
  and the window's title says how many.
- **Linux:** the window's title says how many. There is no Dock badge.

At zero the badge clears and the title is **Gantry** again.

## Git access

Settings… (Cmd+, on macOS; File → Settings… on Windows and Linux) has an
**Allow Git access** switch, on by default. It is for the whole app, every
project, and is kept in the app's settings file in your config folder.

Turned off, Gantry runs no `git` and reads nothing in a project's `.git`
folder: it shows no branch, and actions that need git (Lint Against main…, Pull Evidence… and the four base runs) are refused before they start, with a message naming the setting.
Every program the app starts, its command line tool (Run Sweep…, Run Doctor…,
Verify Evidence…) and a local agent, gets
`UIJIG_DENY_GIT=1`, and the `gantry` command then runs no git either. (A
local agent's own use of git is up to the agent.)

`UIJIG_DENY_GIT=1` works without the app too: set it in your shell and
`gantry`, like the other uijig command line tools, runs no git. If the app
itself is started with it set, the switch stays off and says why.

## Undo, and History

**Edit → Undo** (Cmd/Ctrl+Z) takes back the last thing you did, and the menu
names it: **Undo Amend Ruling**. It covers every change the app writes: edits,
new and renamed records, the Project menu's commands and an agent's
proposals you applied. In a text field it is the field's own undo first.
**Redo** makes the change again. The last 100 are kept while the project is
open.

Undo never writes over someone else's change. When a file changed since (an
editor, an agent, `git checkout`), the app says which file and writes
nothing; your other steps still work. Undoing the change that made a file
deletes the file, only while it holds exactly what the app wrote. A
decision git already has, staged or committed, is not taken back either:
the app offers **Amend Ruling** (or opens the defect or pass) instead, so the
record keeps both. Recording a capture is not undone.

**View → Show History** lists every change to the project's own files, newest
first: yours, a local agent's, another program's, and what changed while the
app was closed. Narrow it to the record you are looking at with **Show
changes to**. A change opens to its differences, and **Restore** puts one
file, or all of them, back to before or after it. The app shows what
would change and any new errors first, and Undo takes a restore back. The generated pages are made again, not kept, and captured images are not copied.

History is for this computer and your account alone: it is in the app's data
folder, not in the project, for 30 days and up to 200 MB. **Clear History…**
in Settings… deletes it. It is best effort: when it cannot be written, your
edits still save.

### Git

Gantry expects a project to be in git. One that isn't shows **Not in git**
in History, with the commands that set it up. With [Git access](#git-access)
on, History marks each file git does not have as it is now, and **Show
Versions in Git** lists the commits of a record's file, to look at or to
restore. The app reads git and never writes it: commit its changes as you
would your own.

## Menus

Gantry has no menu-bar or tray icon; everything is in its window's menus,
laid out the same way in Starboard, Airframe and Gantry, as each platform
expects:

- **Gantry** (macOS only): About Gantry (the version), Check for
  Updates…, Settings… (Cmd+,; [Git access](#git-access), and on to the agent's settings), Install Command Line
  Tools…, Hide and Quit.
- **File**: Open Folder… (Cmd/Ctrl+O), Open Recent, New Ruling…
  (Cmd/Ctrl+N), New Defect… (Shift+Cmd/Ctrl+N) and New Pass… (as `gantry
  new`), Watch Folder…, Close Window and Close Project (Shift+Cmd/Ctrl+W,
  back to the start screen). On Windows and Linux, Settings… and Quit are
  here too.
- **Edit**: [Undo and Redo](#undo-and-history), which name what they would
  take, Cut, Copy, Paste and Select All.
- **View**: Ledger, Defects, Passes and Compare, then the
  sidebar (Ctrl+Cmd+S on macOS, Ctrl+B elsewhere), the inspector
  (Alt+Cmd/Ctrl+I), the agent (Alt+Cmd/Ctrl+A), Show Problems
  (Shift+Cmd/Ctrl+M) and Show History; macOS adds Enter Full Screen.
- **Project**: **Format Files** (`gantry fmt`) and **Generate Pages**
  (`gantry generate`). The toolbar's project menu has them too, in the
  browser as well. The desktop app writes only under the content
  directory, so Format Files leaves a root `gantry.yaml` alone; run
  `gantry fmt` for that. Below them, in the desktop app only: **Run
  Sweep…** (`gantry sweep`), **Run Doctor…** (`gantry doctor`), **Lint
  Against main…** (`gantry lint --base main`, which runs the rules that
  compare the project with main; Problems offers it too), **Pull
  Evidence…** (`gantry evidence pull`) and **Verify Evidence…** (`gantry
  evidence verify`), and, when `gantry.yaml` extends a base ([Extends](/guides/extends/)),
  **Base Status…** (`gantry extends status`), **Check Base for Updates…**
  (`gantry extends update --dry-run`), **Vendor Base…** (`gantry extends
  vendor`) and **Update Base…** (`gantry extends update`). Vendor Base and
  Update Base write the lock, the vendored copy and (Update) the pin, so the
  app reads the project again after them, and refuses to start them while
  you have changes not yet saved (if you edit while one runs, it leaves your
  edits alone and asks you to save and reopen the project). Each asks first, in the app's own dialog, naming the
  command and the project's folder, then runs the command line tool the
  app carries in that folder and shows what it printed and how it ended.
  It runs with your login shell's PATH, so it finds `git-lfs` and a
  gate's tools as your terminal does. A run still going after 15 minutes
  is told to stop (a running gate is stopped with it) and killed 5
  seconds later; its output is cut at 1 MB.
- **Window**: Minimize and Zoom (macOS and Windows).
- **Help**: Gantry Help, Release Notes, Report an Issue and Source Code,
  which open in your browser. On Windows and Linux it also has Check for
  Updates…, Install Command Line Tools… and About Gantry.

Closing the window quits the app.

On macOS the window uses the overlay title bar: the traffic lights sit over
the app's sidebar, and the toolbar is the title bar you drag the window by.

## What the app never does

- It **runs nothing of the project's unless you ask and confirm.** It
  reads the repository's files to find the commit `HEAD` names, rather
  than running `git`, because a checkout's own config can make git run
  programs, and opening a project must run nothing of the project's. Only
  **Show Versions in Git** runs `git`, to list and read a file's commits,
  with hooks and the config that could run a program turned off. With
  [Git access](#git-access) off it does not read them either, and shows no
  commit. The processes it starts are an update's installer; when you install the
  command line tools, `osascript` (macOS, for the password prompt) or
  PowerShell (Windows, for your PATH); and the command line tool it
  carries, for Run Sweep…, Run Doctor…, Lint Against main…, Pull
  Evidence…, Verify Evidence… and the four base runs, each only after you confirm it in the
  app's dialog. Those run what the CLI runs: a sweep runs the commands the
  project's gates name, Lint Against main runs git to read main, Pull
  Evidence runs git and git-lfs, and the base runs run git to read the
  base's repository, so those six are refused while Git access is off.
- It **writes only inside the project's content directory** (the one
  `gantry.yaml` names), and each write is atomic: a temporary file, then a
  rename.
- It **never reads or writes inside `.git`**, and a path that tries to leave
  the project, by `..`, an absolute path or a symbolic link, is refused.
- It deletes only generated pages, under `<content>/generated/`, and a file
  it made itself, when you undo making it.
- It **makes no network request.** Its page security policy allows none.
- Its **window never leaves the app.** It may show only the app's own pages,
  so a link out (the docs, the source, a rule's page, a link in a record) is
  shown as text naming its URL, for you to open in your browser.

## Build it yourself

```bash
make desktop-build   # builds the bundles for this OS, unsigned
```

It needs Go, Node (see `web/.nvmrc`), pnpm and the Rust toolchain the repository
pins; on Linux, the WebKitGTK and AppIndicator development packages. A release
builds each OS's bundle on a runner of its own: see
[Releasing](https://github.com/c65llc/gantry/blob/main/docs/releasing.md).
