# @c65llc/gantry-desktop

Gantry's desktop app: a [Tauri v2](https://v2.tauri.app) window around the
PWA (`web/app`), for macOS, Windows and Linux. It gives every platform,
Safari's and Firefox's users included, in-place editing through native file
access confined to the project folder the user opened.

## How it fits together

- **The page is the PWA's own build.** Tauri serves `web/app/dist` (no
  copy) under the `/app/` base the build expects (`PwaAssets` in
  `src-tauri/src/main.rs`), without the web deployment's CSP meta tag: the
  policy is `tauri.conf.json`'s. The service worker is not registered in
  the app (`web/app/src/pwa.ts`).
- **The `tauri` host** (`web/app/src/host/tauri.ts`) reads and writes
  through the Rust commands; `tauri-messages.ts` guards every argument and
  answer. Core runs in the page's worker, as in the PWA. The host writes
  only a change equal to a `core.edit` or `core.capture` result it computed
  from its own read, as the VS Code panel does.
- **Rust** (`src-tauri/src/`) does file I/O, updates (`update.rs`),
  installs the command line tools (`cli.rs`), sends the agent panel's
  provider requests (`agent.rs`) and runs its local agent (`acp.rs`), and
  nothing else. It runs no process but an update's installer, for the
  command line tools `osascript` (macOS) or Windows PowerShell, and the
  user's own coding agent; never git: a checkout's own git config can make git run programs of its
  choosing.
  - `agent.rs`: the agent panel's provider keys, in the OS keychain
    (`keyring`), and its requests: the page sends each without a key, and
    Rust adds the key saved for that origin and sends it with `reqwest`.
    Only the provider's own API path and three page headers are allowed,
    over https or to this machine, so the page can't send a key elsewhere.
  - `acp.rs`: the agent panel's local agent: a preset (Claude Code, Codex,
    Gemini CLI) or the command the user typed, kept in the app's config
    folder and never read from a project, run through the login shell in
    the project's folder. Rust is its Agent Client Protocol client (JSON
    lines on stdio), offers it no file system or terminal, hands it the
    bundled `gantry` CLI as its MCP server, and passes its progress and
    permission requests to the page (agent-update, agent-permission,
    agent-exit).
  - `confine.rs`: the one guard every path goes through. A path is
    project-relative, written with `/`; `..`, absolute paths, backslashes,
    drive and verbatim prefixes, symbolic links that lead out of the root,
    and anything in a `.git` folder (in any case) are refused.
  - `fsops.rs`: list, read, stat and atomic writes (a temporary file
    beside the target, synced, then renamed). A write lands only under the
    content directory, which Rust reads from `gantry.yaml` itself when the
    folder is opened; the page never names it. Deletions are only of names
    in `<content>/generated/` (a link there is removed, never followed),
    and a file read only in part is never written under any name: each
    rule is checked on the resolved path.
  - `git.rs`: the HEAD commit, read from the repository's files (`HEAD`,
    loose refs, `packed-refs`, a worktree's `gitdir:` file). Uncommitted
    changes are not checked, and a capture says so.
  - `recents.rs`: the ten most recent checkouts, in
    `<config dir>/gantry/recents.json`.
  - `intake.rs`: the files a capture brings in from outside the project.
    A drop onto the window is the user's say-so for Rust to read what was
    dropped: regular files only (a folder, or a link to one, is refused),
    each at most 64 MiB, core.capture's cap, and one drop at most 50
    files and 256 MiB in all (the rest are refused, with why). Drops are
    read in turn by one worker. The window is sent
    `capture-dropped {files: [{name, base64}], refused: [{name, reason}]}`,
    by base name: no path on the machine reaches the page. With no
    project open, the Open screen says to open one first, or that a
    dropped folder may be the project to open.
  - `watch.rs`: the two watchers, on `notify`, for the root the window has
    open. The project watcher (`.git` and `node_modules` aside) emits
    `files-changed` after 300 ms of quiet, passing over the paths the
    app's own write just wrote. The watch folder, chosen per project with
    **Watch Folder…** (in the project menu; `set_watch_folder`, the native dialog: the page
    names no path) and kept by the project's path in
    `<config dir>/gantry/watch.json`, emits `capture-ready {rootId, files,
    refused}` for a file once its size and modified time are unchanged at
    two polls 500 ms apart, once per path and modification; a file it
    cannot take (over 64 MiB, unreadable) comes as a refusal, which the
    prompt lists. It may be any folder but the project's own, one inside
    `.git`, or one in `<content>/evidence`; dotfiles, `*.tmp`, `*.part`,
    `*.crdownload` and `~$*` are skipped, a link there is never followed
    nor read, and files there when watching starts are not captures. The
    project watcher also emits at least every 2 s while changes keep
    coming, and on Linux registers folder by folder so `.git` and
    `node_modules` are never watched at all.
  - `update.rs`: updates (`tauri-plugin-updater`), through the updater the
    three uijig desktop apps share, `tarmac_desktop::update` from
    [tarmac](https://github.com/c65llc/tarmac) (pinned in `Cargo.toml`);
    this file gives it only the app's name, menu wording, releases page and
    opt-out variable. At launch and from
    **Check for Updates…** (`menu.rs`), it reads the newest release's
    `latest.json` on GitHub and, if it names a newer version, asks in a
    native dialog before downloading anything. The download is kept only
    if its signature checks against the public key in `tauri.conf.json`
    and names that version (`requireSignedVersion`). A second dialog then asks to restart, saying to save
    unsaved work first, as quitting would; only then is it installed and
    the app restarted. The check times out after 30 s and the download
    after 15 min.
    On Windows the install is the release's own NSIS setup. The page has
    no part in it: no command, event or permission. Development builds
    (`0.0.0…`, the committed version) and Linux builds other than the
    AppImage do not check, and `GANTRY_NO_UPDATE_CHECK=1` turns the launch
    check off. The signing side is in `docs/releasing.md` (Desktop
    updates).
  - `cli.rs`: **Install Command Line Tools…** (the Gantry menu on macOS,
    Help elsewhere). The app
    carries the `gantry` CLI beside its own executable
    (`bundle.externalBin`, built by `make desktop-cli` into
    `src-tauri/binaries/`, named for the Rust target triple as Tauri
    expects). On macOS it links `/usr/local/bin/gantry` to it, asking for an
    administrator's password through `osascript` only when the user cannot
    write there; an app run from the disk image or translocated is asked to
    move to Applications first. On Windows it copies it to
    `%LOCALAPPDATA%\uijig\bin` and adds that folder to the user's PATH with
    PowerShell (the folder passed in an environment variable); on Linux it
    copies it to `~/.local/bin`. A copy is noted in
    `<config dir>/gantry/cli-installed` and replaced at each launch when the
    app carries a different one. Anything at the target the app did not
    install is replaced only when the user confirms. The page has no part
    in it.
  - `menu.rs`: the menu bar, laid out by `tarmac_desktop::menu` the same
    way in all three uijig apps: the Gantry menu on macOS (About, Check for
    Updates…, Settings…, Install Command Line Tools…), File (Open Folder…,
    Open Recent, New Ruling…, New Defect…, New Pass…, Watch Folder…, Close
    Project), Edit, View (the views and panes), Project (Format Files,
    Generate Pages), Window and Help (links that open in the browser).
    Windows and Linux end File with Settings… and Quit, and Help with Check
    for Updates…, Install Command Line Tools… and About. The app has no
    tray icon. Open Folder… and Open Recent send the page `menu-open`
    (`{kind: "folder"}` or `{kind: "recent", path}`, opened through
    `open_recent`), Close Project `menu-close`. The page owns the rest
    (web/app `src/menu-commands.ts`): it sends its commands through
    `menu_commands` and runs the one chosen when the menu sends
    `menu-command`, so the toolbar's project menu and the menu bar list the
    same commands. About is the native About panel, with the version,
    copyright, license and website: the window itself shows no version.
  - `tauri.conf.json`: on macOS the window has the overlay title bar
    (`titleBarStyle: Overlay`, `hiddenTitle`, and `trafficLightPosition`
    to centre the traffic lights in the 52px toolbar; other platforms
    ignore all three): the traffic lights sit over the page's sidebar, the
    toolbar is the drag region and zooms on a double-click
    (`core:window:allow-start-dragging`,
    `core:window:allow-internal-toggle-maximize`), and the page sets
    `data-chrome="mac-overlay"` to leave room for them, but for in full
    screen, where macOS hides them (`core:window:allow-is-fullscreen`,
    web/app's `src/host/window-chrome.ts`).
  - `badge.rs`: the count of open blocking defects: the Dock badge on
    macOS, a taskbar overlay on Windows, and on Windows and Linux the
    window title.
  - `main.rs`: the commands. A page names a root only by the id
    `open_dialog` (the native folder dialog) or `open_recent` (a path
    already in the recents) gave it.
- After every write, on `refresh` (the window regaining focus), and when
  the project watcher sees a change, Rust emits `files-changed`, which runs
  the app's check of the files on disk.
- A capture brought in opens the **Record captures** prompt
  (`web/app/src/components/Ingest.tsx`): the files and their sizes, what
  was refused, and platform, appearance and pass selects with device, app
  and note. The reviewer confirms platform and appearance. Save runs
  `core.capture` stamped with `git_head`, then the host writes the evidence.
  The confirmation shows the new frame IDs and offers **Open in Pass** and
  **Compare Now**. The Pass view can import files and stop or resume the
  watcher. Rust returns only its active folder name to the page.

## Commands

From the repository root:

- `make desktop-cli`: builds the `gantry` CLI the app carries into
  `src-tauri/binaries/` at `VERSION` (`make desktop-app` runs it;
  `tauri-build` needs it before any cargo command).
- `make desktop-test`: builds the PWA, then runs `cargo test` here and the
  tauri host's Vitest in `web/app`.
- `make desktop-build`: the bundles for this OS (`pnpm tauri build`),
  unsigned.

Every crate is pinned exactly (`=x.y.z`) and locked in the committed
`Cargo.lock`, each version published at least three days before it was
added; the only Tauri plugins are `tauri-plugin-dialog` and
`tauri-plugin-updater`.
