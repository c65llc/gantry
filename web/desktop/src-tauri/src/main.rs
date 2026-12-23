// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! Gantry's desktop app: a Tauri window around web/app's PWA build, whose
//! `tauri` host (web/app/src/host/tauri.ts) reads and writes a project
//! through the commands here. The page names files only as project-relative
//! slash paths under a root the user opened, by its root_id: a root is
//! added only through the folder dialog (open_dialog) or a recent checkout
//! (open_recent), and every path goes through confine. All ledger logic
//! stays in the wasm core in the page; Rust does file I/O and nothing else,
//! and runs no process but an update's installer and, when the user
//! installs the command line tools (cli.rs), osascript (macOS) or PowerShell
//! (Windows) (git.rs reads the commit
//! from files; update.rs checks GitHub for a newer release at launch and
//! from the menu (menu.rs), and installs it only when the user says yes and its
//! signature checks out). Captures come
//! in from outside the roots only as the user brings them: dropped onto the
//! window (intake.rs), or settling in the watch folder they chose for the
//! project (watch.rs), which also watches the open root for changes.

#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

mod acp;
mod agent;
mod badge;
mod cli;
mod cli_run;
mod confine;
mod figma_link;
mod fsops;
mod git;
mod git_access;
mod history;
mod intake;
mod menu;
mod navigate;
mod new_project;
mod recents;
mod studio;
mod studio_index;
mod suite_index;
mod update;
mod watch;

use std::borrow::Cow;
use std::collections::{BTreeMap, HashSet};
use std::path::{Path, PathBuf};
use std::sync::{Arc, Mutex};

use serde::Serialize;
use tarmac_desktop::kept::{About, Kept};
use tauri::utils::assets::{AssetKey, AssetsIter, CspHash};
use tauri::{Assets, Emitter, Manager, Runtime};

use crate::confine::{canonical_root, confine};
use crate::recents::Recent;
use crate::watch::{Emit, Sink, Suppress};

/// The event the page's external-change check runs on: a write completed,
/// the page asked for a check (refresh), or the project watcher saw a
/// change on disk that the app did not make.
pub const FILES_CHANGED: &str = "files-changed";

/// A refusal, as the page receives it: the name of the error (the host's
/// own names, such as DeletionRefusedError, where it has one) and a
/// sentence saying what was refused and why.
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct Refusal {
    pub name: String,
    pub message: String,
}

impl Refusal {
    pub fn new(name: &str, message: String) -> Self {
        Self {
            name: name.to_string(),
            message,
        }
    }

    pub fn invalid_path(rel: &str) -> Self {
        Self::new(
            "InvalidPathError",
            format!(
                "{} is not a path inside the project; use a relative path written with /.",
                json_string(rel)
            ),
        )
    }

    pub fn deletion_refused(rel: &str) -> Self {
        Self::new(
            "DeletionRefusedError",
            format!(
                "Gantry deletes only generated pages, under the content directory's generated/ folder; \
                 {rel} was not deleted. Delete it yourself if you meant to."
            ),
        )
    }

    pub fn partial_write(rel: &str) -> Self {
        Self::new(
            "PartialWriteError",
            format!("{rel} is an evidence file Gantry read only the start of, so it cannot be written here."),
        )
    }

    pub fn vendored_base(rel: &str) -> Self {
        Self::new(
            "VendoredBaseError",
            format!(
                "{rel} is in the vendored copy of the base (.gantry/base/), which `gantry extends vendor` writes; \
                 Gantry does not edit it. Change the base in its own repository instead."
            ),
        )
    }

    pub fn io(rel: &str, err: &std::io::Error) -> Self {
        Self::new("IoError", format!("{rel}: {err}"))
    }

    fn unknown_root(id: u32) -> Self {
        Self::new(
            "UnknownRootError",
            format!("No folder is open as {id}; open the project again."),
        )
    }
}

fn json_string(s: &str) -> String {
    serde_json::to_string(s).unwrap_or_else(|_| s.to_string())
}

/// What opening a folder gives the page: the id it names the root by from
/// then on, and the folder's name for the header.
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct Opened {
    pub root_id: u32,
    pub name: String,
}

/// One opened root: its canonical path; its content directory, as Rust
/// read it from gantry.yaml when the root was opened (or why it could not),
/// the only folder a write may touch; and the resolved path of every file
/// a read has given only the head of (an evidence blob), which no write may
/// touch under any name.
struct Root {
    path: PathBuf,
    content: Result<String, Refusal>,
    heads: HashSet<PathBuf>,
}

/// The roots the user opened this session; a root_id is an index. The
/// same folder opened again keeps its id.
#[derive(Default)]
struct Roots(Vec<Root>);

impl Roots {
    /// add keeps path as a root, with its content directory; the same
    /// folder opened again keeps its id and takes the content read now.
    fn add(&mut self, path: PathBuf, content: Result<String, Refusal>) -> u32 {
        if let Some(i) = self.0.iter().position(|r| r.path == path) {
            self.0[i].content = content;
            return i as u32;
        }
        self.0.push(Root {
            path,
            content,
            heads: HashSet::new(),
        });
        (self.0.len() - 1) as u32
    }

    fn get(&self, id: u32) -> Result<&Root, Refusal> {
        self.0
            .get(id as usize)
            .ok_or_else(|| Refusal::unknown_root(id))
    }

    fn get_mut(&mut self, id: u32) -> Result<&mut Root, Refusal> {
        self.0
            .get_mut(id as usize)
            .ok_or_else(|| Refusal::unknown_root(id))
    }
}

/// The watchers of the root the window has open: the project itself, and
/// its watch folder when it has one.
struct Watching {
    root_id: u32,
    _project: Option<watch::ProjectWatch>,
    folder: Option<watch::FolderWatch>,
}

/// What setting a watch folder gives the page: the folder's name, not its path.
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct WatchFolder {
    pub name: String,
}

/// Desktop is the commands' state and their logic, apart from Tauri so the
/// tests drive it directly.
pub struct Desktop {
    roots: Mutex<Roots>,
    /// Where the recent checkouts are kept; None when the OS gives no config folder.
    recents_file: Option<PathBuf>,
    /// The watchers of the open root, replaced when another is opened.
    watching: Mutex<Option<Watching>>,
    /// The paths the app just wrote, which the project watcher passes over.
    suppress: Arc<Mutex<Suppress>>,
}

fn now_ms() -> f64 {
    std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .map_or(0.0, |d| d.as_secs_f64() * 1000.0)
}

impl Desktop {
    pub fn new(recents_file: Option<PathBuf>) -> Self {
        Self {
            roots: Mutex::new(Roots::default()),
            recents_file,
            watching: Mutex::new(None),
            suppress: Arc::new(Mutex::new(Suppress::default())),
        }
    }

    /// watch_file is where the watch folders are kept, beside the recents.
    fn watch_file(&self) -> Option<PathBuf> {
        self.recents_file.as_deref().map(watch::watch_file)
    }

    /// watch starts the watchers of root id, the one the window now has
    /// open, in place of any other root's: the project, and its watch
    /// folder when one is kept for it. A watcher that cannot start is
    /// reported and left out; the project still opens.
    fn watch(&self, id: u32, sink: &Sink) -> Result<(), Refusal> {
        let root = self.root(id)?;
        // The old watchers stop first, so no two run for one folder; the
        // new ones start (walking the project, perhaps) off the lock.
        let old = self
            .watching
            .lock()
            .unwrap_or_else(|e| e.into_inner())
            .take();
        drop(old);
        let project = watch::watch_project(id, root.clone(), self.suppress.clone(), sink.clone())
            .map_err(|e| eprintln!("gantry: could not watch {}: {e}", root.display()))
            .ok();
        let folder = self.kept_folder(id, &root).and_then(|f| {
            watch::watch_folder(id, f.clone(), sink.clone())
                .map_err(|e| eprintln!("gantry: could not watch {}: {e}", f.display()))
                .ok()
        });
        *self.watching.lock().unwrap_or_else(|e| e.into_inner()) = Some(Watching {
            root_id: id,
            _project: project,
            folder,
        });
        Ok(())
    }

    /// content is root id's content directory as Rust read it, if it could.
    fn content(&self, id: u32) -> Option<String> {
        self.lock().get(id).ok()?.content.clone().ok()
    }

    /// kept_folder is the watch folder kept for root, if it is still one it may have.
    fn kept_folder(&self, id: u32, root: &Path) -> Option<PathBuf> {
        let kept = watch::load(&self.watch_file()?);
        let folder = kept.get(&*root.to_string_lossy())?;
        watch::check_folder(root, self.content(id).as_deref(), Path::new(folder)).ok()
    }

    /// set_watch_folder keeps folder (which the user chose in the dialog)
    /// as root id's watch folder and, when id is the open root, watches it
    /// in place of the one before.
    fn set_watch_folder(
        &self,
        id: u32,
        folder: &Path,
        sink: &Sink,
    ) -> Result<WatchFolder, Refusal> {
        let root = self.root(id)?;
        let real = watch::check_folder(&root, self.content(id).as_deref(), folder)?;
        let file = self.watch_file().ok_or_else(|| {
            Refusal::new(
                "IoError",
                "This system gives Gantry no settings folder to keep the watch folder in.".into(),
            )
        })?;
        watch::save(&file, &root.to_string_lossy(), &real.to_string_lossy())
            .map_err(|e| Refusal::new("IoError", format!("The watch folder was not kept: {e}")))?;
        let mut watching = self.watching.lock().unwrap_or_else(|e| e.into_inner());
        if let Some(w) = watching.as_mut().filter(|w| w.root_id == id) {
            w.folder = None;
            w.folder = Some(
                watch::watch_folder(id, real.clone(), sink.clone()).map_err(|e| {
                    Refusal::new("IoError", format!("Could not watch the folder: {e}"))
                })?,
            );
        }
        Ok(WatchFolder {
            name: intake::base_name(&real),
        })
    }

    fn lock(&self) -> std::sync::MutexGuard<'_, Roots> {
        // A panic elsewhere never leaves the list half changed: each change is one push.
        self.roots.lock().unwrap_or_else(|e| e.into_inner())
    }

    /// root is the canonical path of the root id names.
    fn root(&self, id: u32) -> Result<PathBuf, Refusal> {
        Ok(self.lock().get(id)?.path.clone())
    }

    /// open adds the folder at path as a root, once it is seen to be a
    /// Gantry project (it holds gantry.yaml), and puts it first in the
    /// recent checkouts. Only open_dialog and open_recent call it.
    fn open(&self, path: &Path) -> Result<Opened, Refusal> {
        let root = canonical_root(path)?;
        let name = root.file_name().map_or_else(
            || root.display().to_string(),
            |n| n.to_string_lossy().into_owned(),
        );
        let config = confine(&root, "gantry.yaml")?;
        if !config.is_file() {
            return Err(Refusal::new(
                "NoProjectError",
                format!(
                    "{name} has no gantry.yaml, so it is not a Gantry project. \
                     Choose the folder that holds gantry.yaml, or run `gantry init` in it first."
                ),
            ));
        }
        let content = std::fs::read_to_string(&config)
            .map_err(|e| Refusal::io("gantry.yaml", &e))
            .and_then(|text| {
                let content = scan_content(&text).map_err(|why| unread_content(&why))?;
                fsops::bounds(&root, &content).map(|_| content)
            });
        let key = root.to_string_lossy().into_owned();
        let root_id = self.lock().add(root, content);
        if let Some(file) = &self.recents_file {
            let list = recents::remember(&recents::load(file), &key, &name, now_ms());
            // Not remembering it is no reason to refuse the folder.
            if let Err(e) = recents::save(file, &list) {
                eprintln!(
                    "gantry: could not save the recent checkouts to {}: {e}",
                    file.display()
                );
            }
        }
        Ok(Opened { root_id, name })
    }

    /// open_recent opens path, which must be one of the recent checkouts.
    fn open_recent(&self, path: &str) -> Result<Opened, Refusal> {
        let listed = self
            .recents_file
            .as_deref()
            .map(recents::load)
            .unwrap_or_default();
        if !recents::contains(&listed, path) {
            return Err(Refusal::new(
                "NotRecentError",
                "That folder is not among the recent checkouts; open it with Open folder… instead."
                    .to_string(),
            ));
        }
        self.open(Path::new(path))
    }

    fn recents(&self) -> Vec<Recent> {
        self.recents_file
            .as_deref()
            .map(recents::load)
            .unwrap_or_default()
    }

    fn list(&self, id: u32) -> Result<Vec<String>, Refusal> {
        fsops::list(&self.root(id)?)
    }

    fn read_text(&self, id: u32, path: &str) -> Result<Option<String>, Refusal> {
        fsops::read_text(&self.root(id)?, path)
    }

    /// read_head reads the head and remembers path as read only in part.
    fn read_head(&self, id: u32, path: &str, n: u64) -> Result<Option<String>, Refusal> {
        let root = self.root(id)?;
        let head = fsops::read_head(&root, path, n)?;
        if head.is_some() {
            // By its resolved path, so no other name (a link) reaches it.
            let real = confine(&root, path)?;
            self.lock().get_mut(id)?.heads.insert(real);
        }
        Ok(head)
    }

    fn read_blob(&self, id: u32, path: &str) -> Result<Vec<u8>, Refusal> {
        fsops::read_bytes(&self.root(id)?, path)?
            .ok_or_else(|| Refusal::new("NotFoundError", format!("{path} does not exist.")))
    }

    fn stat(&self, id: u32, path: &str) -> Result<Option<fsops::Stamp>, Refusal> {
        fsops::stat(&self.root(id)?, path)
    }

    /// write writes under the content directory Rust read from gantry.yaml; the page names none.
    /// History keeps the texts before and after, as about says; a failure to
    /// keep them stops nothing.
    fn write(
        &self,
        id: u32,
        changes: &BTreeMap<String, Option<String>>,
        blobs: &BTreeMap<String, String>,
        about: &About,
        kept: &Kept,
    ) -> Result<Vec<String>, Refusal> {
        let (root, content, heads) = {
            let roots = self.lock();
            let r = roots.get(id)?;
            (r.path.clone(), r.content.clone(), r.heads.clone())
        };
        let bounds = fsops::bounds(&root, &content?)?;
        // The project watcher passes over these, the app's own, from
        // before the first byte lands (a write refused whole lands none).
        let named: Vec<String> = changes.keys().chain(blobs.keys()).cloned().collect();
        self.suppress
            .lock()
            .unwrap_or_else(|e| e.into_inner())
            .note(id, &named, std::time::Instant::now());
        kept.write(
            &root,
            about,
            changes,
            &|path| history::read(&root, path),
            || {
                fsops::write(&root, &bounds, changes, blobs, &heads, &|path| {
                    kept.may_delete(&root, path)
                })
            },
        )
    }

    fn git_head(&self, id: u32) -> Result<Option<git::Head>, Refusal> {
        Ok(git::git_head(&self.root(id)?))
    }
}

/// The content directory gantry.yaml gives when it gives none.
const DEFAULT_CONTENT: &str = "docs/design";

/// scan_content is gantry.yaml's top-level `content:` scalar, read by a
/// line scan rather than a YAML parser (none is among the allowed crates).
/// It fails closed: it reads only the plain form, `content: <path>` at the
/// start of a line, with an optional ` # comment`, once in the file. Without
/// one, or with an empty, `~` or `null` value, it is DEFAULT_CONTENT, as
/// the CLI's config defaults it. Anything it cannot read for certain the
/// way the CLI's YAML parser would is an error saying why: a quoted or
/// escaped value, a tag, an anchor or alias, a flow or block scalar, an
/// indented line after the content line, a line break other than \n or
/// \r\n, a document indented as a whole, a `---` or `...` marker with
/// more than a comment after it, a second top-level `content`, a key spelled
/// another way (`"content":`, `content :`, `? content`), a merge key, a
/// flow-style document, or more than one document. The caller then keeps
/// content unset, so every write is refused. The result is checked by the
/// caller (fsops::bounds) as a folder inside the root.
fn scan_content(yaml: &str) -> Result<String, String> {
    let yaml = yaml.strip_prefix('\u{feff}').unwrap_or(yaml);
    // YAML breaks a line at \r, U+0085, U+2028 and U+2029 as well as at
    // \n; `lines()` splits on \n and \r\n only, so a line this scan sees
    // whole may be several to the CLI's parser. Refuse them, anywhere.
    let mut chars = yaml.chars().peekable();
    while let Some(c) = chars.next() {
        let lone_cr = c == '\r' && chars.peek() != Some(&'\n');
        if lone_cr || matches!(c, '\u{85}' | '\u{2028}' | '\u{2029}') {
            return Err("it has a line break other than \\n or \\r\\n".into());
        }
    }
    let lines: Vec<&str> = yaml.lines().collect();
    let meaningful = |l: &str| {
        let t = l.trim();
        !t.is_empty() && !t.starts_with('#')
    };
    let indented = |l: &str| l.starts_with([' ', '\t']);
    let mut found: Option<(usize, &str)> = None;
    let mut seen_body = false;
    let mut seen_first = false;
    for (i, line) in lines.iter().enumerate() {
        if !meaningful(line) {
            continue;
        }
        let is_marker = |m: &str| {
            line.strip_prefix(m)
                .is_some_and(|r| r.is_empty() || r.starts_with([' ', '\t']))
        };
        for m in ["---", "..."] {
            // A marker carries nothing after it but a comment.
            if is_marker(m) {
                let after = line[3..].trim();
                if !after.is_empty() && !after.starts_with('#') {
                    return Err(format!("its {m} line has content after the marker"));
                }
            }
        }
        if is_marker("---") {
            if seen_body {
                return Err("it holds more than one YAML document".into());
            }
            seen_body = true;
            continue;
        }
        if is_marker("...") {
            return Err("it marks the end of a YAML document (...)".into());
        }
        if line.starts_with('%') && !seen_body {
            continue; // a directive, before the document
        }
        if !seen_first {
            seen_first = true;
            if indented(line) {
                return Err("the whole document is indented".into());
            }
        }
        seen_body = true;
        if line.starts_with(['{', '[']) {
            return Err("it is written in flow style ({ } or [ ])".into());
        }
        if line.starts_with("<<") {
            return Err("it merges in a mapping (<<)".into());
        }
        if line.starts_with(['"', '\'']) && line[1..].starts_with("content") {
            return Err("its content key is quoted".into());
        }
        if line.starts_with('?') {
            return Err("it has a complex key (?)".into());
        }
        let Some(rest) = line.strip_prefix("content") else {
            continue;
        };
        if rest.trim_start().starts_with(':') && !rest.starts_with(':') {
            return Err("its content key has a space before the colon".into());
        }
        let Some(rest) = rest.strip_prefix(':') else {
            continue; // another key, such as contents:
        };
        if !(rest.is_empty() || rest.starts_with([' ', '\t'])) {
            continue; // content:x is a plain scalar, not this key
        }
        if found.is_some() {
            return Err("it has content twice at the top level".into());
        }
        found = Some((i, rest));
    }
    let Some((at, rest)) = found else {
        return Ok(DEFAULT_CONTENT.to_string());
    };
    let mut value = rest.trim();
    if value.starts_with('#') {
        value = "";
    } else if let Some(c) = value.find(" #").or_else(|| value.find("\t#")) {
        value = value[..c].trim_end();
    }
    // An indented line next belongs to the value, empty or not: a plain
    // scalar continues onto it (`content: .` then `  x` reads `. x`).
    let continues = lines[at + 1..]
        .iter()
        .find(|l| meaningful(l))
        .is_some_and(|l| indented(l));
    if value.is_empty() {
        if continues {
            return Err("its content value goes on to the next line".into());
        }
        return Ok(DEFAULT_CONTENT.to_string());
    }
    if matches!(value, "~" | "null" | "Null" | "NULL") {
        if continues {
            return Err("its content value goes on to the next line".into());
        }
        return Ok(DEFAULT_CONTENT.to_string());
    }
    let first = value.chars().next().unwrap_or(' ');
    let why = match first {
        '"' | '\'' => Some("its content value is quoted"),
        '&' | '*' => Some("its content value is an anchor or an alias"),
        '!' => Some("its content value has a tag"),
        '|' | '>' => Some("its content value is a block scalar"),
        '{' | '[' => Some("its content value is in flow style"),
        '@' | '`' | '%' | ',' | '?' | ':' => {
            Some("its content value starts with a character YAML reserves")
        }
        '-' if value == "-" || value.starts_with("- ") => Some("its content value is a list"),
        _ => None,
    };
    if let Some(why) = why {
        return Err(why.into());
    }
    if value.contains('\\') {
        return Err("its content value has a backslash, which may be an escape".into());
    }
    if value.contains(": ") || value.ends_with(':') {
        return Err("its content value holds a colon and a space".into());
    }
    if continues {
        return Err("its content value goes on to the next line".into());
    }
    Ok(value.to_string())
}

/// unread_content is the refusal every write meets when scan_content could
/// not read gantry.yaml's content line for certain.
fn unread_content(why: &str) -> Refusal {
    Refusal::new(
        "ContentUnreadError",
        format!(
            "The desktop app could not read gantry.yaml's content setting for certain ({why}), \
             so it writes nothing in this project. Make the change with the gantry CLI, \
             or write the setting as a plain `content: <folder>` line."
        ),
    )
}

/// The files-changed event's payload: which root changed.
#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
struct FilesChanged {
    root_id: u32,
}

fn files_changed<R: Runtime>(app: &tauri::AppHandle<R>, root_id: u32) {
    if let Err(e) = app.emit(FILES_CHANGED, FilesChanged { root_id }) {
        eprintln!("gantry: could not emit {FILES_CHANGED}: {e}");
    }
}

/// sink is where the watchers' news goes: an event to the page.
fn sink<R: Runtime>(app: &tauri::AppHandle<R>) -> Sink {
    let app = app.clone();
    Arc::new(move |e| match e {
        Emit::FilesChanged { root_id } => files_changed(&app, root_id),
        Emit::CaptureReady(c) => {
            if let Err(e) = app.emit(watch::CAPTURE_READY, c) {
                eprintln!("gantry: could not emit {}: {e}", watch::CAPTURE_READY);
            }
        }
    })
}

/// opened starts watching the root just opened, and gives it to the page.
fn opened<R: Runtime>(app: &tauri::AppHandle<R>, desktop: &Desktop, o: Opened) -> Reply<Opened> {
    desktop.watch(o.root_id, &sink(app))?;
    menu::refresh(app);
    Ok(o)
}

/// IntakeQueue is the one worker that reads drops, in turn: a drop
/// waits for the one before, so a burst of drops holds one in memory at
/// a time, not one per thread.
struct IntakeQueue(Mutex<std::sync::mpsc::Sender<Box<dyn FnOnce() + Send>>>);

impl IntakeQueue {
    fn start() -> Self {
        let (tx, rx) = std::sync::mpsc::channel::<Box<dyn FnOnce() + Send>>();
        std::thread::Builder::new()
            .name("gantry-intake".into())
            .spawn(move || {
                for job in rx {
                    job();
                }
            })
            .expect("could not start the intake worker");
        Self(Mutex::new(tx))
    }

    fn push(&self, job: Box<dyn FnOnce() + Send>) {
        let tx = self.0.lock().unwrap_or_else(|e| e.into_inner());
        if tx.send(job).is_err() {
            eprintln!("gantry: the intake worker has stopped; the drop was not read");
        }
    }
}

/// on_drop queues the reading of what was dropped onto window, off the
/// window's thread, and sends it to that window as capture-dropped.
fn on_drop<R: Runtime>(window: &tauri::Window<R>, paths: Vec<PathBuf>) {
    let w = window.clone();
    window.state::<IntakeQueue>().push(Box::new(move || {
        let dropped = intake::read_dropped(&paths);
        if let Err(e) = w.emit_to(w.label(), intake::CAPTURE_DROPPED, dropped) {
            eprintln!("gantry: could not emit {}: {e}", intake::CAPTURE_DROPPED);
        }
    }));
}

// ---------------------------------------------------------------------
// The commands. Each is async, so Tauri runs it off the main thread and
// file I/O never stalls the window.

type Reply<T> = Result<T, Refusal>;

#[tauri::command]
async fn open_dialog<R: Runtime>(
    app: tauri::AppHandle<R>,
    desktop: tauri::State<'_, Desktop>,
) -> Reply<Option<Opened>> {
    use tauri_plugin_dialog::DialogExt;
    let Some(picked) = app
        .dialog()
        .file()
        .set_title("Open a Gantry project")
        .blocking_pick_folder()
    else {
        return Ok(None);
    };
    let path = picked
        .into_path()
        .map_err(|e| Refusal::new("IoError", e.to_string()))?;
    opened(&app, &desktop, desktop.open(&path)?).map(Some)
}

/// initialize_project is New Project: the page sends core.init's files,
/// Rust's own dialog picks the folder (the page names none), new_project
/// writes them into it if it is empty, and the new project opens.
#[tauri::command]
async fn initialize_project<R: Runtime>(
    app: tauri::AppHandle<R>,
    desktop: tauri::State<'_, Desktop>,
    files: BTreeMap<String, String>,
) -> Reply<Option<Opened>> {
    use tauri_plugin_dialog::DialogExt;
    new_project::validate_plan(&files)?;
    let picked = app
        .dialog()
        .file()
        .set_title("Choose an empty folder for the new Gantry project")
        .blocking_pick_folder();
    let destination = picked
        .map(|picked| {
            picked
                .into_path()
                .map_err(|e| Refusal::new("IoError", e.to_string()))
        })
        .transpose()?;
    let Some(root) = new_project::create(destination, &files)? else {
        return Ok(None);
    };
    let project = desktop.open(&root).map_err(|e| {
        Refusal::new(
            "ProjectCreationError",
            format!("The project was written, but Gantry could not open it: {} Use Open Folder… to open it.", e.message),
        )
    })?;
    opened(&app, &desktop, project).map(Some)
}

#[tauri::command]
async fn open_recent<R: Runtime>(
    app: tauri::AppHandle<R>,
    desktop: tauri::State<'_, Desktop>,
    path: String,
) -> Reply<Opened> {
    opened(&app, &desktop, desktop.open_recent(&path)?)
}

/// Returns only the active capture watcher's folder name for this project root.
#[tauri::command]
fn get_watch_folder(
    desktop: tauri::State<'_, Desktop>,
    root_id: u32,
) -> Reply<Option<WatchFolder>> {
    desktop.root(root_id)?;
    let watching = desktop.watching.lock().unwrap_or_else(|e| e.into_inner());
    Ok(watching
        .as_ref()
        .filter(|watch| watch.root_id == root_id)
        .and_then(|watch| watch.folder.as_ref())
        .map(|folder| WatchFolder {
            name: folder.name.clone(),
        }))
}

/// Stops intake for the active root and forgets its capture folder setting.
#[tauri::command]
fn clear_watch_folder(desktop: tauri::State<'_, Desktop>, root_id: u32) -> Reply<()> {
    let root = desktop.root(root_id)?;
    let mut watching = desktop.watching.lock().unwrap_or_else(|e| e.into_inner());
    if let Some(watch) = watching.as_mut().filter(|watch| watch.root_id == root_id) {
        if let Some(file) = desktop.watch_file() {
            watch::clear(&file, &root.to_string_lossy()).map_err(|error| {
                Refusal::new(
                    "IoError",
                    format!("Gantry could not clear the watch folder setting: {error}"),
                )
            })?;
        }
        watch.folder = None;
    }
    Ok(())
}

/// set_watch_folder asks the user, through the folder dialog, for the
/// folder root_id's captures arrive in; null when they cancel. The page
/// names no path.
#[tauri::command]
async fn set_watch_folder<R: Runtime>(
    app: tauri::AppHandle<R>,
    desktop: tauri::State<'_, Desktop>,
    root_id: u32,
) -> Reply<Option<WatchFolder>> {
    use tauri_plugin_dialog::DialogExt;
    desktop.root(root_id)?;
    let Some(picked) = app
        .dialog()
        .file()
        .set_title("Choose the folder captures arrive in")
        .blocking_pick_folder()
    else {
        return Ok(None);
    };
    let path = picked
        .into_path()
        .map_err(|e| Refusal::new("IoError", e.to_string()))?;
    desktop
        .set_watch_folder(root_id, &path, &sink(&app))
        .map(Some)
}

/// cli_run is Project → Run Sweep, Run Doctor, Pull Evidence, Verify
/// Evidence and the base runs (`gantry extends`): Rust asks first in its own dialog, naming the command and the
/// open project, then runs the CLI the app carries there (cli_run). None:
/// the user said no, and nothing ran.
#[tauri::command]
async fn cli_run<R: Runtime>(
    app: tauri::AppHandle<R>,
    desktop: tauri::State<'_, Desktop>,
    git: tauri::State<'_, Arc<tarmac_desktop::git_access::GitAccess>>,
    root_id: u32,
    action: cli_run::Action,
) -> Reply<Option<cli_run::Ran>> {
    use tauri_plugin_dialog::{DialogExt, MessageDialogButtons, MessageDialogKind};
    // Refused before the dialog: asking to run what will be refused helps no one.
    if let Some(what) = action.git_action() {
        git.check(what).map_err(git_access::refusal)?;
    }
    let git = Arc::clone(&git);
    let root = desktop.root(root_id)?;
    let exe = std::env::current_exe()
        .ok()
        .and_then(|exe| cli_run::bundled(&exe, std::env::consts::OS))
        .ok_or_else(|| {
            Refusal::new(
                "CliMissingError",
                "Gantry could not find its own executable. Run the command in a terminal.".into(),
            )
        })?;
    if !exe.is_file() {
        return Err(cli_run::not_bundled(action, &exe));
    }
    let yes = app
        .dialog()
        .message(cli_run::confirm_text(action, &root))
        .title(format!("Run {}", action.command()))
        .kind(MessageDialogKind::Info)
        .buttons(MessageDialogButtons::OkCancelCustom(
            "Run".into(),
            "Cancel".into(),
        ))
        .blocking_show();
    if !yes {
        return Ok(None);
    }
    tauri::async_runtime::spawn_blocking(move || {
        // The login shell's PATH: an app opened from the Finder has a bare one.
        let path = acp::login_path();
        let mut cmd = cli_run::cli_command(&exe, &root, action, path.as_deref());
        git.apply(&mut cmd);
        cli_run::run(cmd, action.command(), cli_run::LIMITS)
    })
    .await
    .map_err(|e| {
        Refusal::new(
            "CliRunError",
            format!(
                "The run of `{}` failed: {e}. Run it in a terminal.",
                action.command()
            ),
        )
    })?
    .map(Some)
}

#[tauri::command]
async fn recents(desktop: tauri::State<'_, Desktop>) -> Reply<Vec<Recent>> {
    Ok(desktop.recents())
}

#[tauri::command]
async fn list(desktop: tauri::State<'_, Desktop>, root_id: u32) -> Reply<Vec<String>> {
    desktop.list(root_id)
}

#[tauri::command]
async fn read_text(
    desktop: tauri::State<'_, Desktop>,
    root_id: u32,
    path: String,
) -> Reply<Option<String>> {
    desktop.read_text(root_id, &path)
}

#[tauri::command]
async fn read_head(
    desktop: tauri::State<'_, Desktop>,
    root_id: u32,
    path: String,
    n: u64,
) -> Reply<Option<String>> {
    desktop.read_head(root_id, &path, n)
}

/// read_blob answers with the raw bytes (an ArrayBuffer in the page), not a JSON list of numbers.
#[tauri::command]
async fn read_blob(
    desktop: tauri::State<'_, Desktop>,
    root_id: u32,
    path: String,
) -> Reply<tauri::ipc::Response> {
    desktop
        .read_blob(root_id, &path)
        .map(tauri::ipc::Response::new)
}

#[tauri::command]
async fn stat(
    desktop: tauri::State<'_, Desktop>,
    root_id: u32,
    path: String,
) -> Reply<Option<fsops::Stamp>> {
    desktop.stat(root_id, &path)
}

#[tauri::command]
async fn write<R: Runtime>(
    app: tauri::AppHandle<R>,
    desktop: tauri::State<'_, Desktop>,
    root_id: u32,
    changes: BTreeMap<String, Option<String>>,
    blobs: BTreeMap<String, String>,
    about: About,
    kept: tauri::State<'_, Arc<Kept>>,
) -> Reply<Vec<String>> {
    let written = desktop.write(root_id, &changes, &blobs, &about, &kept)?;
    files_changed(&app, root_id);
    Ok(written)
}

#[tauri::command]
async fn git_head(
    desktop: tauri::State<'_, Desktop>,
    git: tauri::State<'_, Arc<tarmac_desktop::git_access::GitAccess>>,
    root_id: u32,
) -> Reply<Option<git::Head>> {
    // With Git access off in Settings, nothing in .git is read.
    if git.denied() {
        desktop.root(root_id)?;
        return Ok(None);
    }
    desktop.git_head(root_id)
}

/// refresh asks for the external-change check: it emits files-changed for root_id.
#[tauri::command]
async fn refresh<R: Runtime>(
    app: tauri::AppHandle<R>,
    desktop: tauri::State<'_, Desktop>,
    root_id: u32,
) -> Reply<()> {
    desktop.root(root_id)?;
    files_changed(&app, root_id);
    Ok(())
}

// ---------------------------------------------------------------------
// Serving the PWA build.

/// pwa_key maps a request for the PWA's base path, /app/…, to the file in
/// web/app/dist: the build is made for the web, where it is served from
/// /app/, and Tauri serves dist/ itself from /. None for any other path.
fn pwa_key(key: &str) -> Option<String> {
    key.strip_prefix("/app/").map(|rest| format!("/{rest}"))
}

/// strip_csp_meta takes the PWA's own Content-Security-Policy meta tag out
/// of its page. The web deployment's policy allows no IPC, and a page with
/// two policies is held to both; under Tauri the policy is the one
/// tauri.conf.json gives, which Tauri sends with the page.
fn strip_csp_meta(html: &str) -> Cow<'_, str> {
    const OPEN: &str = "<meta http-equiv=\"Content-Security-Policy\"";
    let Some(start) = html.find(OPEN) else {
        return Cow::Borrowed(html);
    };
    let Some(len) = html[start..].find('>') else {
        return Cow::Borrowed(html);
    };
    let mut end = start + len + 1;
    // The line it stood on goes too.
    if html[end..].starts_with('\n') {
        end += 1;
    }
    let line_start = html[..start].rfind('\n').map_or(start, |i| {
        if html[i + 1..start].trim().is_empty() {
            i + 1
        } else {
            start
        }
    });
    Cow::Owned(format!("{}{}", &html[..line_start], &html[end..]))
}

/// PwaAssets is web/app/dist as Tauri embeds it, served under the /app/
/// base the build expects, its page without the web's CSP meta tag.
struct PwaAssets<R: Runtime> {
    inner: Box<dyn Assets<R>>,
}

impl<R: Runtime> PwaAssets<R> {
    fn key(key: &AssetKey) -> AssetKey {
        pwa_key(key.as_ref()).map_or_else(|| key.clone(), AssetKey::from)
    }
}

impl<R: Runtime> Assets<R> for PwaAssets<R> {
    fn setup(&self, app: &tauri::App<R>) {
        self.inner.setup(app);
    }

    fn get(&self, key: &AssetKey) -> Option<Cow<'_, [u8]>> {
        let key = Self::key(key);
        let bytes = self.inner.get(&key)?;
        if key.as_ref() != "/index.html" {
            return Some(bytes);
        }
        let html = String::from_utf8_lossy(&bytes);
        Some(Cow::Owned(strip_csp_meta(&html).into_owned().into_bytes()))
    }

    fn iter(&self) -> Box<AssetsIter<'_>> {
        self.inner.iter()
    }

    fn csp_hashes(&self, html_path: &AssetKey) -> Box<dyn Iterator<Item = CspHash<'_>> + '_> {
        self.inner.csp_hashes(&Self::key(html_path))
    }
}

/// Empty stands in for the assets while PwaAssets takes them over.
struct Empty;

impl<R: Runtime> Assets<R> for Empty {
    fn get(&self, _: &AssetKey) -> Option<Cow<'_, [u8]>> {
        None
    }
    fn iter(&self) -> Box<AssetsIter<'_>> {
        Box::new(std::iter::empty())
    }
    fn csp_hashes(&self, _: &AssetKey) -> Box<dyn Iterator<Item = CspHash<'_>> + '_> {
        Box::new(std::iter::empty())
    }
}

/// agent_key_status says whether a key is saved for base_url's origin.
#[tauri::command]
async fn agent_key_status(agent: tauri::State<'_, agent::Agent>, base_url: String) -> Reply<bool> {
    agent.has_key(&base_url)
}

/// agent_key_set saves key in the keychain for base_url's origin.
#[tauri::command]
async fn agent_key_set(
    agent: tauri::State<'_, agent::Agent>,
    base_url: String,
    key: String,
) -> Reply<()> {
    agent.set_key(&base_url, &key)
}

#[tauri::command]
async fn agent_key_delete(agent: tauri::State<'_, agent::Agent>, base_url: String) -> Reply<()> {
    agent.delete_key(&base_url)
}

/// agent_audit logs the audit line of one of the panel's tool calls to
/// stderr, as the MCP server logs its own: on one line, with no control
/// characters, cut at MAX_AUDIT_LINE characters.
#[tauri::command]
fn agent_audit(line: String) {
    eprintln!("{}", audit_line(&line));
}

const MAX_AUDIT_LINE: usize = 4096;

fn audit_line(line: &str) -> String {
    line.chars()
        .filter(|c| !c.is_control())
        .take(MAX_AUDIT_LINE)
        .collect()
}

/// agent_request sends the panel's request with the saved key added.
#[tauri::command]
async fn agent_request(
    agent: tauri::State<'_, agent::Agent>,
    request: agent::AgentRequest,
) -> Reply<agent::AgentResponse> {
    agent.send(&request).await
}

/// The events a local agent sends the page: its progress (a session/update's
/// update), a permission it asks for, and that it ended.
const AGENT_UPDATE: &str = "agent-update";
const AGENT_PERMISSION: &str = "agent-permission";
const AGENT_EXIT: &str = "agent-exit";

/// acp_sink passes what the local agent says to the page as events.
fn acp_sink<R: tauri::Runtime>(
    app: &tauri::AppHandle<R>,
) -> Arc<dyn Fn(acp::Incoming) + Send + Sync> {
    use tauri::Emitter;
    let app = app.clone();
    Arc::new(move |m| {
        let sent = match m {
            acp::Incoming::Update(u) => app.emit(AGENT_UPDATE, u),
            acp::Incoming::Permission { id, params } => app.emit(
                AGENT_PERMISSION,
                serde_json::json!({"id": id, "request": params}),
            ),
            acp::Incoming::Closed => app.emit(AGENT_EXIT, ()),
        };
        if let Err(e) = sent {
            eprintln!("starboard: could not send the agent's news: {e}");
        }
    })
}

/// blocking runs f off the async runtime: talking to an agent waits on it.
async fn blocking<T: Send + 'static>(f: impl FnOnce() -> Reply<T> + Send + 'static) -> Reply<T> {
    tauri::async_runtime::spawn_blocking(f)
        .await
        .map_err(|e| Refusal::new("AgentError", format!("The agent's task failed: {e}")))?
}

/// acp_agents lists the local agents the panel offers.
#[tauri::command]
async fn acp_agents(acp: tauri::State<'_, Arc<acp::Acp>>) -> Reply<acp::Agents> {
    let acp = acp.inner().clone();
    // Asking the login shell takes a moment, so it runs off the main thread.
    blocking(move || Ok(acp.agents())).await
}

/// acp_set_custom keeps the command line of the user's own agent.
#[tauri::command]
async fn acp_set_custom(acp: tauri::State<'_, Arc<acp::Acp>>, command: String) -> Reply<()> {
    acp.set_custom(&command)
}

/// acp_start starts agent_id in the folder of root_id and opens a session.
#[tauri::command]
async fn acp_start<R: tauri::Runtime>(
    app: tauri::AppHandle<R>,
    desktop: tauri::State<'_, Desktop>,
    acp: tauri::State<'_, Arc<acp::Acp>>,
    agent_id: String,
    root_id: u32,
) -> Reply<()> {
    let root = desktop.root(root_id)?;
    let acp = acp.inner().clone();
    let on = acp_sink(&app);
    blocking(move || acp.start(&agent_id, &root, on)).await
}

/// acp_prompt sends the user's message and waits for the agent's turn to end.
#[tauri::command]
async fn acp_prompt(acp: tauri::State<'_, Arc<acp::Acp>>, text: String) -> Reply<String> {
    let acp = acp.inner().clone();
    blocking(move || acp.prompt(&text)).await
}

/// acp_permission answers a permission request: option_id, or none to refuse all.
#[tauri::command]
async fn acp_permission(
    acp: tauri::State<'_, Arc<acp::Acp>>,
    id: serde_json::Value,
    option_id: Option<String>,
) -> Reply<()> {
    acp.permission_reply(id, option_id.as_deref())
}

#[tauri::command]
async fn acp_cancel(acp: tauri::State<'_, Arc<acp::Acp>>) -> Reply<()> {
    acp.cancel()
}

#[tauri::command]
async fn acp_stop(acp: tauri::State<'_, Arc<acp::Acp>>) -> Reply<()> {
    acp.stop();
    Ok(())
}

fn main() {
    let mut context = tauri::generate_context!();
    let inner = context.set_assets(Box::new(Empty));
    context.set_assets(Box::new(PwaAssets { inner }));
    tauri::Builder::default()
        .plugin(tauri_plugin_dialog::init())
        .plugin(tauri_plugin_updater::Builder::new().build())
        .plugin(navigate::plugin())
        .setup(|app| {
            app.manage(agent::Agent::new(Box::new(agent::Keychain)));
            let git = git_access::load();
            app.manage(git.clone());
            app.manage(history::load(git.clone()));
            app.manage(Arc::new(
                acp::Acp::new(acp::settings_file()).with_git_access(git),
            ));
            app.manage(Desktop::new(recents::recents_file()));
            app.manage(studio_index::SuiteCatalogPublisher::default());
            app.manage(IntakeQueue::start());
            // Without the menu the app still opens: the page does all it does.
            if let Err(e) = menu::install(app.handle()) {
                eprintln!("gantry: could not set the menu: {e}");
            }
            update::check(app.handle(), false);
            cli::refresh();
            Ok(())
        })
        .on_menu_event(|app, event| menu::on_event(app, event.id().as_ref()))
        .on_window_event(|window, event| {
            if let tauri::WindowEvent::DragDrop(tauri::DragDropEvent::Drop { paths, .. }) = event {
                on_drop(window, paths.clone());
            }
        })
        .invoke_handler(tauri::generate_handler![
            open_dialog,
            figma_link::open_figma_node,
            initialize_project,
            studio::studio_branch,
            git_access::git_access_state,
            git_access::git_access_set,
            studio::studio_path,
            studio_index::studio_publish,
            studio_index::studio_read,
            studio_index::studio_send,
            studio_index::studio_take,
            open_recent,
            recents,
            list,
            read_text,
            read_head,
            read_blob,
            stat,
            write,
            git_head,
            refresh,
            set_watch_folder,
            cli_run,
            get_watch_folder,
            clear_watch_folder,
            badge::set_badge,
            agent_key_status,
            agent_key_set,
            agent_key_delete,
            agent_request,
            agent_audit,
            acp_agents,
            acp_set_custom,
            acp_start,
            acp_prompt,
            acp_permission,
            acp_cancel,
            acp_stop,
            cli::cli_offer,
            cli::cli_install,
            menu::menu_commands,
            menu::menu_undo,
            history::history_sync,
            history::history_list,
            history::history_texts,
            history::history_clear,
            history::git_look,
            history::git_versions,
            history::git_version_text
        ])
        .run(context)
        .expect("error while running Gantry");
}

#[cfg(test)]
pub mod testdir {
    //! TestDir is a fresh folder under the system's temporary folder,
    //! removed when it is dropped.

    use std::path::{Path, PathBuf};

    pub struct TestDir(PathBuf);

    impl Default for TestDir {
        fn default() -> Self {
            Self::new()
        }
    }

    impl TestDir {
        pub fn new() -> Self {
            use std::hash::{BuildHasher, Hasher};
            let mut h = std::collections::hash_map::RandomState::new().build_hasher();
            h.write_u32(std::process::id());
            let dir = std::env::temp_dir().join(format!("gantry-desktop-test-{:016x}", h.finish()));
            std::fs::create_dir_all(&dir).unwrap();
            Self(dir)
        }

        pub fn path(&self) -> &Path {
            &self.0
        }

        pub fn write(&self, rel: &str, text: &str) {
            let p = self.0.join(rel);
            std::fs::create_dir_all(p.parent().unwrap()).unwrap();
            std::fs::write(p, text).unwrap();
        }

        pub fn read(&self, rel: &str) -> String {
            std::fs::read_to_string(self.0.join(rel)).unwrap()
        }
    }

    impl Drop for TestDir {
        fn drop(&mut self) {
            let _ = std::fs::remove_dir_all(&self.0);
        }
    }
}

#[cfg(test)]
mod tests {
    #[test]
    fn an_audit_line_stays_one_line() {
        assert_eq!(
            super::audit_line("tool=x\nforged=1\r\u{1b}[2J"),
            "tool=xforged=1[2J"
        );
        assert_eq!(
            super::audit_line(&"a".repeat(5000)).len(),
            super::MAX_AUDIT_LINE
        );
    }

    use super::*;
    use crate::testdir::TestDir;

    use tarmac_desktop::git_access::GitAccess;

    impl Desktop {
        /// put is write by an app with nowhere to keep a History.
        fn put(
            &self,
            id: u32,
            changes: &BTreeMap<String, Option<String>>,
            blobs: &BTreeMap<String, String>,
        ) -> Result<Vec<String>, Refusal> {
            let git = GitAccess::from_parts(git_access::APP, PathBuf::new(), false);
            let kept = Kept::new("Gantry", None, Arc::new(git));
            self.write(id, changes, blobs, &About::default(), &kept)
        }
    }

    #[test]
    fn a_save_is_kept_and_only_a_file_the_app_made_can_be_unmade() {
        let d = TestDir::new();
        d.write("alpha/gantry.yaml", "version: 1\n");
        let desk = Desktop::new(None);
        let id = desk.open(&d.path().join("alpha")).unwrap().root_id;
        let git = GitAccess::from_parts(git_access::APP, d.path().join("settings.json"), false);
        let kept = Kept::new("Gantry", Some(d.path().join("history")), Arc::new(git));
        let write = |path: &str, text: Option<&str>| {
            let changes = [(path.to_string(), text.map(str::to_string))].into();
            let about = About {
                label: "New File".into(),
                kept: vec![path.into()],
            };
            desk.write(id, &changes, &BTreeMap::new(), &about, &kept)
        };
        let new = "docs/design/rulings/new.md";
        write(new, Some("x")).unwrap();
        let root = desk.root(id).unwrap();
        let steps = kept.steps(&root).unwrap();
        assert_eq!(steps[0].label, "New File");
        assert_eq!(steps[0].files[0].path, new);

        let theirs = "docs/design/rulings/theirs.md";
        d.write(&format!("alpha/{theirs}"), "x");
        assert_eq!(
            write(theirs, None).unwrap_err().name,
            "DeletionRefusedError"
        );
        write(new, Some("y")).unwrap();
        d.write(&format!("alpha/{new}"), "changed by hand");
        assert_eq!(write(new, None).unwrap_err().name, "DeletionRefusedError");
        d.write(&format!("alpha/{new}"), "y");
        write(new, None).unwrap();
        assert!(!d.path().join("alpha").join(new).exists());
        assert_eq!(kept.steps(&root).unwrap()[0].files[0].change, "deleted");
    }

    fn project(d: &TestDir, name: &str) -> PathBuf {
        d.write(&format!("{name}/gantry.yaml"), "version: 1\n");
        d.path().join(name)
    }

    #[test]
    fn opening_a_project_gives_a_root_id_and_remembers_it() {
        let d = TestDir::new();
        let desk = Desktop::new(Some(d.path().join("cfg/recents.json")));
        let a = desk.open(&project(&d, "alpha")).unwrap();
        assert_eq!(
            a,
            Opened {
                root_id: 0,
                name: "alpha".into()
            }
        );
        let b = desk.open(&project(&d, "beta")).unwrap();
        assert_eq!(b.root_id, 1);
        // The same folder again keeps its id.
        assert_eq!(desk.open(&d.path().join("alpha")).unwrap().root_id, 0);
        let names: Vec<String> = desk.recents().into_iter().map(|r| r.name).collect();
        assert_eq!(names, ["alpha", "beta"]);
        let canonical = std::fs::canonicalize(d.path().join("alpha")).unwrap();
        assert_eq!(desk.recents()[0].path, canonical.to_string_lossy());
    }

    #[test]
    fn a_folder_without_gantry_yaml_is_refused_and_not_remembered() {
        let d = TestDir::new();
        d.write("plain/readme.md", "x");
        let desk = Desktop::new(Some(d.path().join("recents.json")));
        assert_eq!(
            desk.open(&d.path().join("plain")).unwrap_err().name,
            "NoProjectError"
        );
        assert_eq!(
            desk.open(&d.path().join("missing")).unwrap_err().name,
            "IoError"
        );
        assert!(desk.recents().is_empty());
        assert!(desk.list(0).is_err());
    }

    #[test]
    fn open_recent_takes_only_a_listed_path() {
        let d = TestDir::new();
        let desk = Desktop::new(Some(d.path().join("recents.json")));
        let p = project(&d, "alpha");
        project(&d, "other");
        assert_eq!(
            desk.open_recent(&p.to_string_lossy()).unwrap_err().name,
            "NotRecentError"
        );
        desk.open(&p).unwrap();
        let listed = desk.recents()[0].path.clone();
        // A fresh session: the list is read from the file.
        let later = Desktop::new(Some(d.path().join("recents.json")));
        assert_eq!(later.open_recent(&listed).unwrap().name, "alpha");
        for bad in [
            d.path().join("other").to_string_lossy().into_owned(),
            "/".into(),
            "".into(),
            format!("{listed}/.."),
        ] {
            assert_eq!(
                later.open_recent(&bad).unwrap_err().name,
                "NotRecentError",
                "{bad}"
            );
        }
    }

    #[test]
    fn an_unknown_root_id_is_refused_by_every_command() {
        let d = TestDir::new();
        let desk = Desktop::new(None);
        desk.open(&project(&d, "alpha")).unwrap();
        let (none, no_blobs): (BTreeMap<String, Option<String>>, BTreeMap<String, String>) =
            (BTreeMap::new(), BTreeMap::new());
        assert_eq!(desk.list(7).unwrap_err().name, "UnknownRootError");
        assert!(desk.read_text(7, "gantry.yaml").is_err());
        assert!(desk.read_head(7, "gantry.yaml", 4).is_err());
        assert!(desk.read_blob(7, "gantry.yaml").is_err());
        assert!(desk.stat(7, "gantry.yaml").is_err());
        assert!(desk.put(7, &none, &no_blobs).is_err());
        assert!(desk.git_head(7).is_err());
    }

    #[test]
    fn every_command_refuses_a_path_that_escapes_the_root() {
        let d = TestDir::new();
        d.write("secret.txt", "secret");
        let desk = Desktop::new(None);
        let id = desk.open(&project(&d, "alpha")).unwrap().root_id;
        for bad in ["../secret.txt", "/etc/hosts", "C:\\x", "\\\\?\\C:\\x"] {
            assert!(desk.read_text(id, bad).is_err(), "{bad}");
            assert!(desk.read_head(id, bad, 4).is_err(), "{bad}");
            assert!(desk.read_blob(id, bad).is_err(), "{bad}");
            assert!(desk.stat(id, bad).is_err(), "{bad}");
            let changes: BTreeMap<String, Option<String>> =
                [(bad.to_string(), Some("x".to_string()))].into();
            assert!(desk.put(id, &changes, &BTreeMap::new()).is_err(), "{bad}");
        }
        assert_eq!(d.read("secret.txt"), "secret");
    }

    #[test]
    fn a_head_read_is_never_written_afterwards() {
        let d = TestDir::new();
        let p = project(&d, "alpha");
        d.write(
            "alpha/gantry.yaml",
            "version: 1\ncontent: docs # the records\n",
        );
        d.write("alpha/docs/evidence/blobs/x.png", "PNGDATA");
        let desk = Desktop::new(None);
        let id = desk.open(&p).unwrap().root_id;
        assert_eq!(
            desk.read_head(id, "docs/evidence/blobs/x.png", 3)
                .unwrap()
                .as_deref(),
            Some("PNG")
        );
        let changes: BTreeMap<String, Option<String>> = [(
            "docs/evidence/blobs/x.png".to_string(),
            Some("PNG".to_string()),
        )]
        .into();
        assert_eq!(
            desk.put(id, &changes, &BTreeMap::new()).unwrap_err().name,
            "PartialWriteError"
        );
        assert_eq!(d.read("alpha/docs/evidence/blobs/x.png"), "PNGDATA");
        // A head of a missing file marks nothing.
        assert_eq!(desk.read_head(id, "docs/a.md", 3).unwrap(), None);
        let ok: BTreeMap<String, Option<String>> =
            [("docs/a.md".to_string(), Some("x".to_string()))].into();
        assert!(desk.put(id, &ok, &BTreeMap::new()).is_ok());
    }

    #[test]
    fn read_blob_of_a_missing_file_is_not_found() {
        let d = TestDir::new();
        let desk = Desktop::new(None);
        let id = desk.open(&project(&d, "alpha")).unwrap().root_id;
        assert_eq!(
            desk.read_blob(id, "nope.png").unwrap_err().name,
            "NotFoundError"
        );
        assert_eq!(desk.read_blob(id, "gantry.yaml").unwrap(), b"version: 1\n");
    }

    #[test]
    fn pwa_paths_map_to_dist() {
        assert_eq!(
            pwa_key("/app/assets/index.js").as_deref(),
            Some("/assets/index.js")
        );
        assert_eq!(pwa_key("/app/index.html").as_deref(), Some("/index.html"));
        assert_eq!(
            pwa_key("/app/core/gantry.wasm").as_deref(),
            Some("/core/gantry.wasm")
        );
        assert_eq!(pwa_key("/index.html"), None);
        assert_eq!(pwa_key("/application.js"), None);
    }

    #[test]
    fn the_web_csp_meta_tag_is_taken_out() {
        let html = "<head>\n    <meta http-equiv=\"Content-Security-Policy\" content=\"default-src 'self'; connect-src 'self'\" />\n    <meta charset=\"utf-8\" />\n</head>";
        assert_eq!(
            strip_csp_meta(html),
            "<head>\n    <meta charset=\"utf-8\" />\n</head>"
        );
        let none = "<head><meta charset=\"utf-8\" /></head>";
        assert_eq!(strip_csp_meta(none), none);
    }

    #[test]
    fn refusals_serialize_with_name_and_message() {
        let v = serde_json::to_value(Refusal::deletion_refused("docs/a.md")).unwrap();
        assert_eq!(v["name"], "DeletionRefusedError");
        assert!(v["message"]
            .as_str()
            .unwrap()
            .contains("docs/a.md was not deleted"));
        let o = serde_json::to_value(Opened {
            root_id: 3,
            name: "x".into(),
        })
        .unwrap();
        assert_eq!(o, serde_json::json!({"rootId": 3, "name": "x"}));
    }

    #[test]
    fn scan_content_reads_the_plain_forms() {
        let ok = |y: &str| scan_content(y).unwrap_or_else(|e| panic!("{y:?}: {e}"));
        assert_eq!(ok("version: 1\n"), "docs/design");
        assert_eq!(ok(""), "docs/design");
        assert_eq!(ok("version: 1\ncontent: docs\n"), "docs");
        assert_eq!(ok("\u{feff}content: my docs # x\n"), "my docs");
        assert_eq!(ok("content: .\n"), ".");
        assert_eq!(ok("content: a/b-c_d.e\n"), "a/b-c_d.e");
        assert_eq!(ok("content: records # where they live\n"), "records");
        assert_eq!(ok("content:\n"), "docs/design");
        assert_eq!(ok("content: # none\nversion: 1\n"), "docs/design");
        assert_eq!(ok("content:\n# a comment\nversion: 1\n"), "docs/design");
        assert_eq!(ok("content: ~\n"), "docs/design");
        assert_eq!(ok("content: null\n"), "docs/design");
        assert_eq!(ok("---\ncontent: docs\n"), "docs");
        assert_eq!(ok("%YAML 1.2\n---\ncontent: docs\n"), "docs");
        // Indented, it belongs to another key: not the top-level content.
        assert_eq!(
            ok("platforms:\n  web:\n    content: elsewhere\n"),
            "docs/design"
        );
        assert_eq!(ok("# content: commented\ncontent: real\n"), "real");
        // Other keys that start alike.
        assert_eq!(ok("contents: x\ncontent_dir: y\ncontent: z\n"), "z");
    }

    #[test]
    fn scan_content_fails_closed_on_anything_it_cannot_read_for_certain() {
        for (yaml, why) in [
            ("content: \"my docs\"\n", "quoted"),
            ("content: 'a/b'\n", "quoted"),
            ("content: docs\\design\n", "backslash"),
            ("content: docs\nversion: 1\ncontent: other\n", "twice"),
            ("content: docs\n---\ncontent: other\n", "more than one"),
            ("---\nversion: 1\n---\nversion: 2\n", "more than one"),
            ("content: docs\n...\n", "end of a YAML document"),
            ("content: &c docs\n", "anchor"),
            ("base: &c docs\ncontent: *c\n", "anchor"),
            ("<<: *defaults\nversion: 1\n", "merges"),
            ("{content: docs}\n", "flow style"),
            ("content: {dir: docs}\n", "flow style"),
            ("content: [docs]\n", "flow style"),
            ("content: |\n  docs\n", "block scalar"),
            ("content: >-\n  docs\n", "block scalar"),
            ("content:\n  docs\n", "next line"),
            ("\"content\": docs\n", "quoted"),
            ("'content': docs\n", "quoted"),
            ("content : docs\n", "space before the colon"),
            ("? content\n: docs\n", "complex key"),
            ("content: !!str docs\n", "tag"),
            ("content: - docs\n", "list"),
            ("content: a: b\n", "colon"),
        ] {
            let err = scan_content(yaml).expect_err(yaml);
            assert!(err.contains(why), "{yaml:?}: {err}");
        }
    }

    #[test]
    fn scan_content_refuses_a_value_that_continues_onto_an_indented_line() {
        // core reads `content: .` then `  x` as ". x".
        for yaml in [
            "content: .\n  x\n",
            "content: docs\n  more\n",
            "content: docs\n# c\n\tmore\n",
            "content: docs\n\n  more\n",
            "content: ~\n  x\n",
            "content: null\n  x\n",
        ] {
            let err = scan_content(yaml).expect_err(yaml);
            assert!(err.contains("next line"), "{yaml:?}: {err}");
        }
    }

    #[test]
    fn scan_content_refuses_line_breaks_yaml_knows_and_lines_does_not() {
        for yaml in [
            "content: docs\rmore\n",
            "version: 1\rcontent: docs\n",
            "content: docs\r",
            "content: docs\u{85}more\n",
            "content: docs\u{2028}more\n",
            "content: docs\u{2029}more\n",
        ] {
            let err = scan_content(yaml).expect_err(yaml);
            assert!(err.contains("line break"), "{yaml:?}: {err}");
        }
        // \r\n is the one ordinary pair.
        assert_eq!(
            scan_content("content: docs\r\nversion: 1\r\n").unwrap(),
            "docs"
        );
    }

    #[test]
    fn scan_content_refuses_a_document_indented_as_a_whole() {
        for yaml in [
            "  content: docs\n",
            "---\n  content: docs\n",
            "# c\n\n\tcontent: docs\n",
        ] {
            let err = scan_content(yaml).expect_err(yaml);
            assert!(err.contains("indented"), "{yaml:?}: {err}");
        }
    }

    #[test]
    fn scan_content_refuses_a_marker_with_more_than_a_comment_after_it() {
        for yaml in [
            "--- !!map\ncontent: docs\n",
            "--- {content: docs}\n",
            "--- |\n  content: docs\n",
            "content: docs\n... x\n",
        ] {
            let err = scan_content(yaml).expect_err(yaml);
            assert!(err.contains("after the marker"), "{yaml:?}: {err}");
        }
        assert_eq!(scan_content("--- # top\ncontent: docs\n").unwrap(), "docs");
        assert_eq!(scan_content("---  \ncontent: docs\n").unwrap(), "docs");
    }

    /// The golden the Go test (internal/config) writes: every file there
    /// is one core's config.Load either reads as the value given or Rust
    /// refuses. Rust must accept exactly the cases marked accepted, with
    /// exactly that value.
    #[test]
    fn scan_content_agrees_with_the_golden_core_is_tested_against() {
        #[derive(serde::Deserialize)]
        struct Case {
            name: String,
            yaml: String,
            accept: bool,
            #[serde(default)]
            value: String,
        }
        let cases: Vec<Case> =
            serde_json::from_str(include_str!("../testdata/scan-content.json")).unwrap();
        assert!(cases.len() > 40, "the golden is empty or missing");
        for c in cases {
            match (c.accept, scan_content(&c.yaml)) {
                (true, Ok(v)) => assert_eq!(v, c.value, "{}", c.name),
                (false, Err(_)) => {}
                (true, Err(e)) => panic!("{}: refused an accepted form: {e}", c.name),
                (false, Ok(v)) => panic!("{}: accepted a refused form as {v:?}", c.name),
            }
        }
    }

    #[test]
    fn a_content_line_read_unclearly_refuses_every_write_and_says_to_use_the_cli() {
        let d = TestDir::new();
        let p = project(&d, "alpha");
        d.write("alpha/gantry.yaml", "version: 1\ncontent: \"docs\"\n");
        let desk = Desktop::new(None);
        // The project opens, to be read; nothing may be written.
        let id = desk.open(&p).unwrap().root_id;
        for rel in ["docs/a.md", "docs/design/a.md"] {
            let changes: BTreeMap<String, Option<String>> =
                [(rel.to_string(), Some("x".to_string()))].into();
            let err = desk.put(id, &changes, &BTreeMap::new()).unwrap_err();
            assert_eq!(err.name, "ContentUnreadError", "{rel}");
            assert!(err.message.contains("gantry CLI"), "{}", err.message);
        }
        assert!(!p.join("docs").exists());
    }

    #[test]
    fn writes_go_only_under_the_content_directory_rust_read() {
        let d = TestDir::new();
        let p = project(&d, "alpha");
        d.write("alpha/.git/config", "[core]\n");
        d.write("alpha/.git/hooks/pre-commit", "#!/bin/sh\n");
        let desk = Desktop::new(None);
        let id = desk.open(&p).unwrap().root_id;
        for forged in [
            ".git/hooks/pre-commit",
            ".git/config",
            ".GIT/config",
            "gantry.yaml",
            "src/app.rs",
            "docs/other.md",
        ] {
            let changes: BTreeMap<String, Option<String>> =
                [(forged.to_string(), Some("pwned".to_string()))].into();
            assert!(
                desk.put(id, &changes, &BTreeMap::new()).is_err(),
                "{forged}"
            );
            let blobs: BTreeMap<String, String> = [(forged.to_string(), "eA==".to_string())].into();
            assert!(desk.put(id, &BTreeMap::new(), &blobs).is_err(), "{forged}");
        }
        assert_eq!(d.read("alpha/.git/config"), "[core]\n");
        assert_eq!(d.read("alpha/.git/hooks/pre-commit"), "#!/bin/sh\n");
        assert_eq!(d.read("alpha/gantry.yaml"), "version: 1\n");
        let ok: BTreeMap<String, Option<String>> = [(
            "docs/design/rulings/a.md".to_string(),
            Some("x".to_string()),
        )]
        .into();
        assert!(desk.put(id, &ok, &BTreeMap::new()).is_ok());
    }

    fn no_sink() -> Sink {
        Arc::new(|_| {})
    }

    #[test]
    fn a_watch_folder_is_kept_per_project_by_name_only_to_the_page() {
        let d = TestDir::new();
        let p = project(&d, "alpha");
        d.write("alpha/captures/.keep", "");
        d.write("alpha/.git/refs/.keep", "");
        let desk = Desktop::new(Some(d.path().join("cfg/gantry/recents.json")));
        let id = desk.open(&p).unwrap().root_id;
        desk.watch(id, &no_sink()).unwrap();
        assert_eq!(
            desk.set_watch_folder(id, &p, &no_sink()).unwrap_err().name,
            "WatchFolderError"
        );
        assert_eq!(
            desk.set_watch_folder(id, &p.join(".git/refs"), &no_sink())
                .unwrap_err()
                .name,
            "WatchFolderError"
        );
        assert!(desk
            .set_watch_folder(9, &p.join("captures"), &no_sink())
            .is_err());
        d.write("alpha/docs/design/evidence/blobs/.keep", "");
        assert_eq!(
            desk.set_watch_folder(id, &p.join("docs/design/evidence"), &no_sink())
                .unwrap_err()
                .name,
            "WatchFolderError"
        );
        let set = desk
            .set_watch_folder(id, &p.join("captures"), &no_sink())
            .unwrap();
        assert_eq!(
            set,
            WatchFolder {
                name: "captures".into()
            }
        );
        assert_eq!(
            serde_json::to_value(&set).unwrap(),
            serde_json::json!({"name": "captures"})
        );
        // Kept beside the recents, by the root's canonical path.
        let root = std::fs::canonicalize(&p).unwrap();
        let kept = watch::load(&d.path().join("cfg/gantry/watch.json"));
        assert_eq!(
            kept.get(&*root.to_string_lossy()).map(String::as_str),
            Some(&*root.join("captures").to_string_lossy())
        );
        assert_eq!(desk.kept_folder(id, &root), Some(root.join("captures")));
        // A fresh session finds it again, and watches it.
        let later = Desktop::new(Some(d.path().join("cfg/gantry/recents.json")));
        let id = later.open(&p).unwrap().root_id;
        later.watch(id, &no_sink()).unwrap();
        assert!(later
            .watching
            .lock()
            .unwrap()
            .as_ref()
            .unwrap()
            .folder
            .is_some());
    }

    #[test]
    fn a_write_is_passed_over_by_the_project_watcher() {
        let d = TestDir::new();
        let p = project(&d, "alpha");
        let desk = Desktop::new(None);
        let id = desk.open(&p).unwrap().root_id;
        let rel = "docs/design/rulings/a.md".to_string();
        let changes: BTreeMap<String, Option<String>> = [(rel.clone(), Some("x".into()))].into();
        desk.put(id, &changes, &BTreeMap::new()).unwrap();
        let now = std::time::Instant::now();
        {
            let s = desk.suppress.lock().unwrap();
            assert!(s.covers(id, &rel, now));
            assert!(!s.covers(id, "docs/design/rulings/b.md", now));
        }
        // In production order: the project watched, the app writes (noted
        // before the bytes land), and no files-changed comes of it; a write
        // from outside then does.
        let got = Arc::new(Mutex::new(Vec::new()));
        let g = got.clone();
        let sink: Sink = Arc::new(move |e| g.lock().unwrap().push(e));
        desk.watch(id, &sink).unwrap();
        // FSEvents can deliver the writes made just before the watch began:
        // wait for a quiet second (at most ten), then forget them.
        let start = std::time::Instant::now();
        let (mut seen, mut quiet) = (usize::MAX, std::time::Instant::now());
        while start.elapsed().as_secs() < 10 {
            let n = got.lock().unwrap().len();
            if n != seen {
                (seen, quiet) = (n, std::time::Instant::now());
            } else if quiet.elapsed().as_secs() >= 1 {
                break;
            }
            std::thread::sleep(std::time::Duration::from_millis(50));
        }
        got.lock().unwrap().clear();
        let mine: BTreeMap<String, Option<String>> =
            [("docs/design/rulings/c.md".to_string(), Some("mine".into()))].into();
        desk.put(id, &mine, &BTreeMap::new()).unwrap();
        std::thread::sleep(std::time::Duration::from_millis(900));
        assert!(got.lock().unwrap().is_empty(), "{:?}", got.lock().unwrap());
        d.write("alpha/docs/design/rulings/theirs.md", "x");
        let start = std::time::Instant::now();
        while got.lock().unwrap().is_empty() && start.elapsed().as_secs() < 10 {
            std::thread::sleep(std::time::Duration::from_millis(50));
        }
        assert_eq!(
            got.lock().unwrap().first(),
            Some(&Emit::FilesChanged { root_id: id })
        );
    }

    #[test]
    fn a_content_directory_outside_the_root_takes_no_write() {
        let d = TestDir::new();
        let p = project(&d, "alpha");
        d.write("alpha/gantry.yaml", "content: ../elsewhere\n");
        let desk = Desktop::new(None);
        // The project still opens, to be read; nothing may be written.
        let id = desk.open(&p).unwrap().root_id;
        let changes: BTreeMap<String, Option<String>> =
            [("elsewhere/a.md".to_string(), Some("x".to_string()))].into();
        assert_eq!(
            desk.put(id, &changes, &BTreeMap::new()).unwrap_err().name,
            "InvalidPathError"
        );
    }
}
