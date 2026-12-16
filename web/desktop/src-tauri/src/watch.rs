// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! watch is the app's two file watchers, both on `notify`, for the one
//! project the window has open.
//!
//! - The project watcher follows the opened root (`.git` and
//!   `node_modules` aside) and emits files-changed once things have been
//!   quiet for DEBOUNCE, which runs the page's external-change check. The
//!   app's own writes are not news: the paths a write just wrote (and the
//!   temporary files and folders it made for them) are passed over for one
//!   DEBOUNCE after it (Suppress). A steady stream of changes still emits
//!   at least every MAX_WAIT. Where the OS watches folder by folder
//!   (inotify, kqueue), the skipped folders are never registered at all
//!   (WatchMode::PerFolder).
//! - The watch folder, which the user chose for the project through the
//!   folder dialog, takes captures: a file there is ready once its size
//!   and modified time are the same at two polls STABLE_POLL apart (a
//!   screenshot tool writes in chunks), and capture-ready is emitted once
//!   per path and modification (Stability). Files there when watching
//!   starts are not captures. Dotfiles and the names downloads and editors
//!   write while they work are skipped (is_capture_name), as is anything
//!   but a regular file: a link there is never followed, nor read
//!   (intake::read_capture_nofollow). A file that cannot be taken (over
//!   the cap, unreadable) is sent as a refusal, so the page says so.
//!
//! The watch folder each project has is kept beside the recent checkouts,
//! in `<config dir>/gantry/watch.json`, by the root's canonical path:
//! never in the project.

use std::collections::{BTreeMap, HashMap, HashSet};
use std::path::{Component, Path, PathBuf};
use std::sync::mpsc::{self, RecvTimeoutError};
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant, SystemTime};

use notify::{EventKind, RecursiveMode, Watcher};
use serde::Serialize;

use crate::confine::is_git;
use crate::fsops::SKIPPED_DIRS;
use crate::intake::{self, Incoming, Refused};
use crate::Refusal;

/// How long the project must be quiet before files-changed is emitted.
pub const DEBOUNCE: Duration = Duration::from_millis(300);

/// The longest files-changed waits on a project that never goes quiet.
pub const MAX_WAIT: Duration = Duration::from_secs(2);

/// How far apart the two polls are that must find a capture unchanged.
pub const STABLE_POLL: Duration = Duration::from_millis(500);

/// The event a settled watch-folder file is sent to the page as.
pub const CAPTURE_READY: &str = "capture-ready";

/// capture-ready's payload: the root whose watch folder it came from, and
/// the file, in files when it was read or in refused (with why) when not.
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct CaptureReady {
    pub root_id: u32,
    pub files: Vec<Incoming>,
    pub refused: Vec<Refused>,
}

/// What a watcher tells the page.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum Emit {
    FilesChanged { root_id: u32 },
    CaptureReady(CaptureReady),
}

/// Where a watcher's news goes: main.rs emits it to the page; tests collect it.
pub type Sink = Arc<dyn Fn(Emit) + Send + Sync>;

// ---------------------------------------------------------------------
// The watch folder: which files count, and when they are ready.

/// is_capture_name reports whether a file of this name in the watch
/// folder may be a capture: not a dotfile, not Office's `~$` lock file,
/// and not a partial download or temporary file (`.tmp`, `.part`,
/// `.crdownload`, in any case).
pub fn is_capture_name(name: &str) -> bool {
    let lower = name.to_ascii_lowercase();
    !(name.is_empty()
        || name.starts_with('.')
        || name.starts_with("~$")
        || [".tmp", ".part", ".crdownload"]
            .iter()
            .any(|ext| lower.ends_with(ext)))
}

/// A file's size and modified time, as the stability check compares them.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash)]
pub struct FileStamp {
    pub size: u64,
    pub mtime: SystemTime,
}

/// file_stamp is the stamp of a regular file at path, or None for
/// anything else (missing, a folder, a link).
pub fn file_stamp(path: &Path) -> Option<FileStamp> {
    let m = std::fs::symlink_metadata(path).ok()?;
    m.is_file().then(|| FileStamp {
        size: m.len(),
        mtime: m.modified().unwrap_or(SystemTime::UNIX_EPOCH),
    })
}

/// Stability decides when a watch-folder file is ready. touch makes a path
/// a candidate; each poll stamps the candidates, and one whose stamp equals
/// the last poll's is ready, unless that (path, stamp) was ready before: a
/// file is a capture once per modification.
#[derive(Debug, Default)]
pub struct Stability {
    candidates: HashMap<PathBuf, Option<FileStamp>>,
    seen: HashSet<(PathBuf, FileStamp)>,
}

impl Stability {
    /// baseline records path as it is now as already seen: a file in the
    /// folder before watching began is not a capture until it changes.
    pub fn baseline(&mut self, path: PathBuf, stamp: FileStamp) {
        self.seen.insert((path, stamp));
    }

    /// touch makes path a candidate, keeping the stamp the last poll gave
    /// it: the polls alone say whether it settled.
    pub fn touch(&mut self, path: PathBuf) {
        self.candidates.entry(path).or_insert(None);
    }

    /// pending reports whether any candidate waits on a poll.
    pub fn pending(&self) -> bool {
        !self.candidates.is_empty()
    }

    /// poll stamps every candidate with stat and gives, in path order,
    /// those now ready. A candidate stat gives no stamp for (gone, or no
    /// longer a regular file) is dropped.
    pub fn poll(&mut self, mut stat: impl FnMut(&Path) -> Option<FileStamp>) -> Vec<PathBuf> {
        let mut ready = Vec::new();
        let paths: Vec<PathBuf> = self.candidates.keys().cloned().collect();
        for path in paths {
            let Some(now) = stat(&path) else {
                self.candidates.remove(&path);
                continue;
            };
            if self.candidates.get(&path) == Some(&Some(now)) {
                self.candidates.remove(&path);
                if self.seen.insert((path.clone(), now)) {
                    ready.push(path);
                }
            } else {
                self.candidates.insert(path, Some(now));
            }
        }
        ready.sort();
        ready
    }
}

/// FolderWatch watches a watch folder until it is dropped.
pub struct FolderWatch {
    pub name: String,
    _watcher: notify::RecommendedWatcher,
}

/// watch_folder watches folder for captures for root_id, sending each
/// ready one to sink as capture-ready.
pub fn watch_folder(root_id: u32, folder: PathBuf, sink: Sink) -> notify::Result<FolderWatch> {
    let (tx, rx) = mpsc::channel::<notify::Result<notify::Event>>();
    let mut watcher = notify::recommended_watcher(move |res| {
        // The receiver is gone only once the watch is being dropped.
        let _ = tx.send(res);
    })?;
    watcher.watch(&folder, RecursiveMode::NonRecursive)?;
    let mut stability = Stability::default();
    if let Ok(entries) = std::fs::read_dir(&folder) {
        for entry in entries.flatten() {
            let path = entry.path();
            if let Some(stamp) = file_stamp(&path) {
                stability.baseline(path, stamp);
            }
        }
    }
    let name = intake::base_name(&folder);
    std::thread::Builder::new()
        .name("gantry-watch-folder".into())
        .spawn(move || folder_loop(root_id, &folder, &rx, stability, &sink))
        .map_err(notify::Error::io)?;
    Ok(FolderWatch {
        name,
        _watcher: watcher,
    })
}

/// in_folder reports whether path is a capture-named file directly in folder.
fn in_folder(folder: &Path, path: &Path) -> bool {
    path.parent() == Some(folder)
        && path
            .file_name()
            .and_then(|n| n.to_str())
            .is_some_and(is_capture_name)
}

fn folder_loop(
    root_id: u32,
    folder: &Path,
    rx: &mpsc::Receiver<notify::Result<notify::Event>>,
    mut stability: Stability,
    sink: &Sink,
) {
    let mut last_poll = Instant::now();
    loop {
        // Wait for an event, or the next poll while a candidate waits on one.
        let wait = if stability.pending() {
            STABLE_POLL.saturating_sub(last_poll.elapsed())
        } else {
            Duration::from_secs(3600)
        };
        match rx.recv_timeout(wait) {
            Ok(Ok(event)) => {
                if matches!(event.kind, EventKind::Access(_)) {
                    continue;
                }
                let was_idle = !stability.pending();
                for path in event.paths {
                    if in_folder(folder, &path) {
                        stability.touch(path);
                    }
                }
                // The first poll comes one interval after the first news.
                if was_idle && stability.pending() {
                    last_poll = Instant::now();
                }
            }
            Ok(Err(e)) => eprintln!("gantry: the watch folder's watcher failed: {e}"),
            Err(RecvTimeoutError::Timeout) => {}
            Err(RecvTimeoutError::Disconnected) => return,
        }
        if stability.pending() && last_poll.elapsed() >= STABLE_POLL {
            last_poll = Instant::now();
            for path in stability.poll(file_stamp) {
                send_capture(root_id, &path, &mut stability, sink);
            }
        }
    }
}

/// send_capture reads a ready file and sends it, unless it changed while
/// it was read (it is then a candidate again) or cannot be taken.
fn send_capture(root_id: u32, path: &Path, stability: &mut Stability, sink: &Sink) {
    let before = file_stamp(path);
    let name = intake::base_name(path);
    let (files, refused) = match intake::read_capture_nofollow(path) {
        Ok(_) if file_stamp(path) != before => {
            stability.touch(path.to_path_buf());
            return;
        }
        Ok(bytes) => (
            vec![Incoming {
                name,
                base64: intake::encode_base64(&bytes),
            }],
            vec![],
        ),
        Err(reason) => (vec![], vec![Refused { name, reason }]),
    };
    sink(Emit::CaptureReady(CaptureReady {
        root_id,
        files,
        refused,
    }));
}

// ---------------------------------------------------------------------
// The project watcher.

/// Suppress is the paths the app itself just wrote, by root and
/// project-relative slash path, each until one DEBOUNCE after the write.
#[derive(Debug, Default)]
pub struct Suppress {
    until: HashMap<(u32, String), Instant>,
}

/// The suffix fsops::atomic_write's temporary files carry.
const TEMP_MARK: &str = ".gantry-tmp-";

impl Suppress {
    /// note records that the app wrote each of rels under root_id at now:
    /// the files themselves, and the folders a write may have made for them.
    pub fn note(&mut self, root_id: u32, rels: &[String], now: Instant) {
        let until = now + DEBOUNCE;
        for rel in rels {
            let mut at = rel.as_str();
            loop {
                self.until.insert((root_id, at.to_string()), until);
                match at.rfind('/') {
                    Some(i) => at = &at[..i],
                    None => break,
                }
            }
        }
        self.until.retain(|_, t| *t > now);
    }

    /// covers reports whether rel (or the temporary file a write of it
    /// made) is one the app wrote under root_id less than DEBOUNCE ago.
    pub fn covers(&self, root_id: u32, rel: &str, now: Instant) -> bool {
        let rel = match rel.rfind(TEMP_MARK) {
            Some(i) if !rel[i..].contains('/') => &rel[..i],
            _ => rel,
        };
        self.until
            .get(&(root_id, rel.to_string()))
            .is_some_and(|t| *t > now)
    }
}

/// relative is path under root as a slash path, or None when it is not under root.
fn relative(root: &Path, path: &Path) -> Option<String> {
    let rest = path.strip_prefix(root).ok()?;
    let mut parts = Vec::new();
    for c in rest.components() {
        match c {
            Component::Normal(s) => parts.push(s.to_string_lossy().into_owned()),
            _ => return None,
        }
    }
    Some(parts.join("/"))
}

/// is_news reports whether a change at path is the page's business: not
/// in a skipped folder, and not a write the app itself just made. A path
/// outside root (a watcher may name one by another spelling) counts,
/// unless it passes through a `.git` folder.
pub fn is_news(root_id: u32, root: &Path, path: &Path, suppress: &Suppress, now: Instant) -> bool {
    let skipped = |s: &str| is_git(s) || SKIPPED_DIRS.contains(&s);
    match relative(root, path) {
        Some(rel) => {
            !rel.split('/').any(skipped) && !(rel.is_empty() || suppress.covers(root_id, &rel, now))
        }
        None => !path
            .components()
            .any(|c| matches!(c, Component::Normal(s) if skipped(&s.to_string_lossy()))),
    }
}

/// Debounce is the trailing debounce of the project's news: it fires once
/// DEBOUNCE has passed since the last news, or MAX_WAIT since the first
/// news it has not fired for, and not again without more.
#[derive(Debug, Default)]
pub struct Debounce {
    first: Option<Instant>,
    last: Option<Instant>,
}

impl Debounce {
    pub fn news(&mut self, now: Instant) {
        self.first.get_or_insert(now);
        self.last = Some(now);
    }

    /// wait is how long until it may fire, or None when nothing is pending.
    pub fn wait(&self, now: Instant) -> Option<Duration> {
        let (first, last) = (self.first?, self.last?);
        let quiet = DEBOUNCE.saturating_sub(now.saturating_duration_since(last));
        let most = MAX_WAIT.saturating_sub(now.saturating_duration_since(first));
        Some(quiet.min(most))
    }

    /// fire reports whether the quiet spell (or the longest wait) is over, and clears it if so.
    pub fn fire(&mut self, now: Instant) -> bool {
        if self.wait(now) == Some(Duration::ZERO) {
            self.first = None;
            self.last = None;
            return true;
        }
        false
    }
}

/// How the project watcher registers the root.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum WatchMode {
    /// One recursive watch, where the OS watches a tree as one (FSEvents,
    /// ReadDirectoryChangesW): the skipped folders' events are filtered.
    Recursive,
    /// A watch per folder, where the OS watches folder by folder (inotify,
    /// kqueue): the skipped folders are never registered, and a folder
    /// made later is registered when its creation is seen.
    PerFolder,
}

impl WatchMode {
    /// The mode for this OS.
    pub fn native() -> Self {
        if cfg!(any(target_os = "macos", windows)) {
            Self::Recursive
        } else {
            Self::PerFolder
        }
    }
}

/// is_skipped_dir reports whether a folder of this name is never watched: SKIPPED_DIRS, `.git` in any case.
fn is_skipped_dir(name: &str) -> bool {
    is_git(name) || SKIPPED_DIRS.contains(&name)
}

/// watch_tree registers dir and every folder under it, but the skipped
/// ones and links, each without recursion.
fn watch_tree(watcher: &mut notify::RecommendedWatcher, dir: &Path) {
    if let Err(e) = watcher.watch(dir, RecursiveMode::NonRecursive) {
        eprintln!("gantry: could not watch {}: {e}", dir.display());
        return;
    }
    let Ok(entries) = std::fs::read_dir(dir) else {
        return;
    };
    for entry in entries.flatten() {
        let is_dir = entry.file_type().is_ok_and(|t| t.is_dir());
        if is_dir && !is_skipped_dir(&entry.file_name().to_string_lossy()) {
            watch_tree(watcher, &entry.path());
        }
    }
}

/// ProjectWatch watches an opened root until it is dropped. The thread
/// holds the watcher only weakly (to register new folders), so dropping
/// this drops it, which ends the thread.
pub struct ProjectWatch {
    _watcher: Arc<Mutex<notify::RecommendedWatcher>>,
}

/// watch_project watches root for root_id, in the OS's own mode, sending
/// files-changed to sink once a change other than the app's own has been
/// followed by DEBOUNCE of quiet (or MAX_WAIT has passed).
pub fn watch_project(
    root_id: u32,
    root: PathBuf,
    suppress: Arc<Mutex<Suppress>>,
    sink: Sink,
) -> notify::Result<ProjectWatch> {
    watch_project_in(WatchMode::native(), root_id, root, suppress, sink)
}

/// watch_project_in is watch_project in the mode given.
pub fn watch_project_in(
    mode: WatchMode,
    root_id: u32,
    root: PathBuf,
    suppress: Arc<Mutex<Suppress>>,
    sink: Sink,
) -> notify::Result<ProjectWatch> {
    let (tx, rx) = mpsc::channel::<notify::Result<notify::Event>>();
    let mut watcher = notify::recommended_watcher(move |res| {
        let _ = tx.send(res);
    })?;
    match mode {
        WatchMode::Recursive => watcher.watch(&root, RecursiveMode::Recursive)?,
        WatchMode::PerFolder => {
            watcher.watch(&root, RecursiveMode::NonRecursive)?;
            watch_tree(&mut watcher, &root);
        }
    }
    let watcher = Arc::new(Mutex::new(watcher));
    let weak = Arc::downgrade(&watcher);
    std::thread::Builder::new()
        .name("gantry-watch-project".into())
        .spawn(move || {
            let mut debounce = Debounce::default();
            loop {
                let wait = debounce
                    .wait(Instant::now())
                    .unwrap_or(Duration::from_secs(3600));
                match rx.recv_timeout(wait) {
                    Ok(Ok(event)) => {
                        if matches!(event.kind, EventKind::Access(_)) {
                            continue;
                        }
                        let now = Instant::now();
                        let news = {
                            let s = suppress.lock().unwrap_or_else(|e| e.into_inner());
                            event
                                .paths
                                .iter()
                                .any(|p| is_news(root_id, &root, p, &s, now))
                        };
                        if news {
                            // A failing watcher test shows what it took for news.
                            #[cfg(test)]
                            eprintln!("watch news: {:?} {:?}", event.kind, event.paths);
                            debounce.news(now);
                        }
                        if mode == WatchMode::PerFolder
                            && matches!(event.kind, EventKind::Create(_))
                        {
                            register_new_folders(&weak, &root, &event.paths);
                        }
                    }
                    Ok(Err(e)) => eprintln!("gantry: the project's watcher failed: {e}"),
                    Err(RecvTimeoutError::Timeout) => {}
                    Err(RecvTimeoutError::Disconnected) => return,
                }
                if debounce.fire(Instant::now()) {
                    sink(Emit::FilesChanged { root_id });
                }
            }
        })
        .map_err(notify::Error::io)?;
    Ok(ProjectWatch { _watcher: watcher })
}

/// register_new_folders watches each folder among paths made under root,
/// and those under it, unless it is (or is in) a skipped folder.
fn register_new_folders(
    watcher: &std::sync::Weak<Mutex<notify::RecommendedWatcher>>,
    root: &Path,
    paths: &[PathBuf],
) {
    let Some(watcher) = watcher.upgrade() else {
        return;
    };
    for path in paths {
        let in_skipped = relative(root, path).is_none_or(|rel| rel.split('/').any(is_skipped_dir));
        let is_dir = std::fs::symlink_metadata(path).is_ok_and(|m| m.is_dir());
        if is_dir && !in_skipped {
            watch_tree(&mut watcher.lock().unwrap_or_else(|e| e.into_inner()), path);
        }
    }
}

// ---------------------------------------------------------------------
// The watch folder each project has.

/// watch_file is where the watch folders are kept: beside the recent checkouts.
pub fn watch_file(recents_file: &Path) -> PathBuf {
    recents_file.with_file_name("watch.json")
}

/// load is each root's watch folder, by the root's canonical path; empty
/// when there is no file or it does not read as one.
pub fn load(file: &Path) -> BTreeMap<String, String> {
    std::fs::read_to_string(file)
        .ok()
        .and_then(|t| serde_json::from_str(&t).ok())
        .unwrap_or_default()
}

/// save sets root's watch folder to folder, atomically.
pub fn save(file: &Path, root: &str, folder: &str) -> std::io::Result<()> {
    let mut all = load(file);
    all.insert(root.to_string(), folder.to_string());
    let text = serde_json::to_string_pretty(&all).map_err(std::io::Error::other)?;
    crate::fsops::atomic_write(file, text.as_bytes())
}

/// clear removes just this project's watch-folder setting, preserving other projects.
pub fn clear(file: &Path, root: &str) -> std::io::Result<()> {
    let mut all = load(file);
    if all.remove(root).is_none() {
        return Ok(());
    }
    let text = serde_json::to_string_pretty(&all).map_err(std::io::Error::other)?;
    crate::fsops::atomic_write(file, text.as_bytes())
}

/// check_folder is folder, canonical, as root's watch folder: any folder
/// but the root itself, one in a `.git` folder (the project's or any
/// other), so a capture never stands for the repository's own files, and
/// one in the project's evidence folder (`<content>/evidence`, content as
/// Rust read it from gantry.yaml), where Gantry's own blobs land.
pub fn check_folder(root: &Path, content: Option<&str>, folder: &Path) -> Result<PathBuf, Refusal> {
    let real = std::fs::canonicalize(folder)
        .map_err(|e| Refusal::new("IoError", format!("The watch folder: {e}")))?;
    if !real.is_dir() {
        return Err(Refusal::new(
            "WatchFolderError",
            "The watch folder must be a folder.".into(),
        ));
    }
    if real == root {
        return Err(Refusal::new(
            "WatchFolderError",
            "The project's own folder cannot be its watch folder; choose a folder for captures, such as a captures folder inside it.".into(),
        ));
    }
    if real
        .components()
        .any(|c| matches!(c, Component::Normal(s) if is_git(&s.to_string_lossy())))
    {
        return Err(Refusal::new(
            "WatchFolderError",
            "A folder inside .git cannot be a watch folder.".into(),
        ));
    }
    if let Some(content) = content {
        let evidence = root.join(content).join("evidence");
        let evidence = std::fs::canonicalize(&evidence).unwrap_or(evidence);
        if real.starts_with(&evidence) {
            return Err(Refusal::new(
                "WatchFolderError",
                "The project's evidence folder cannot be its watch folder: Gantry writes the evidence there itself. Choose a folder for captures outside it.".into(),
            ));
        }
    }
    Ok(real)
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::testdir::TestDir;

    fn stamp(size: u64, secs: u64) -> FileStamp {
        FileStamp {
            size,
            mtime: SystemTime::UNIX_EPOCH + Duration::from_secs(secs),
        }
    }

    /// stats answers each poll from a table the test changes between polls.
    fn poll_with(s: &mut Stability, table: &HashMap<PathBuf, FileStamp>) -> Vec<PathBuf> {
        s.poll(|p| table.get(p).copied())
    }

    #[test]
    fn a_file_is_ready_only_once_two_polls_find_it_unchanged() {
        let p = PathBuf::from("/w/shot.png");
        let mut s = Stability::default();
        let mut disk = HashMap::new();
        s.touch(p.clone());
        // Written in chunks: each poll finds it grown.
        for (size, t) in [(100, 1), (200, 2), (300, 3)] {
            disk.insert(p.clone(), stamp(size, t));
            assert!(poll_with(&mut s, &disk).is_empty(), "{size}");
            // More chunks land, each an event.
            s.touch(p.clone());
        }
        // Same size, newer mtime: still being written.
        disk.insert(p.clone(), stamp(300, 4));
        assert!(poll_with(&mut s, &disk).is_empty());
        // Unchanged across two polls: ready.
        assert_eq!(poll_with(&mut s, &disk), std::slice::from_ref(&p));
        assert!(!s.pending());
    }

    #[test]
    fn a_file_is_a_capture_once_per_modification() {
        let p = PathBuf::from("/w/shot.png");
        let mut s = Stability::default();
        let mut disk = HashMap::from([(p.clone(), stamp(10, 1))]);
        let mut ready = 0;
        for _ in 0..3 {
            // Events for the same, unchanged file (a touch, a rename onto it).
            s.touch(p.clone());
            ready += poll_with(&mut s, &disk).len();
            ready += poll_with(&mut s, &disk).len();
        }
        assert_eq!(ready, 1, "the same (path, mtime, size) is ready once");
        // Changed: once more.
        disk.insert(p.clone(), stamp(12, 2));
        s.touch(p.clone());
        assert!(poll_with(&mut s, &disk).is_empty());
        assert_eq!(poll_with(&mut s, &disk), std::slice::from_ref(&p));
        s.touch(p.clone());
        poll_with(&mut s, &disk);
        assert!(poll_with(&mut s, &disk).is_empty());
    }

    #[test]
    fn a_baselined_file_is_not_a_capture_until_it_changes() {
        let p = PathBuf::from("/w/old.png");
        let mut s = Stability::default();
        let mut disk = HashMap::from([(p.clone(), stamp(10, 1))]);
        s.baseline(p.clone(), stamp(10, 1));
        s.touch(p.clone());
        poll_with(&mut s, &disk);
        assert!(poll_with(&mut s, &disk).is_empty());
        disk.insert(p.clone(), stamp(11, 2));
        s.touch(p.clone());
        poll_with(&mut s, &disk);
        assert_eq!(poll_with(&mut s, &disk), [p]);
    }

    #[test]
    fn a_file_that_goes_away_is_dropped() {
        let p = PathBuf::from("/w/gone.png");
        let mut s = Stability::default();
        let mut disk = HashMap::from([(p.clone(), stamp(10, 1))]);
        s.touch(p.clone());
        poll_with(&mut s, &disk);
        disk.clear();
        assert!(poll_with(&mut s, &disk).is_empty());
        assert!(!s.pending());
    }

    #[test]
    fn several_files_settle_on_their_own_and_come_in_order() {
        let (a, b) = (PathBuf::from("/w/a.png"), PathBuf::from("/w/b.png"));
        let mut s = Stability::default();
        let mut disk = HashMap::from([(a.clone(), stamp(1, 1)), (b.clone(), stamp(1, 1))]);
        s.touch(b.clone());
        s.touch(a.clone());
        poll_with(&mut s, &disk);
        disk.insert(b.clone(), stamp(2, 2));
        assert_eq!(poll_with(&mut s, &disk), std::slice::from_ref(&a));
        assert_eq!(poll_with(&mut s, &disk), [b]);
    }

    #[test]
    fn capture_names_skip_dotfiles_and_files_still_being_written() {
        for good in [
            "shot.png",
            "Screen Shot 2026-11-28.png",
            "a.pdf",
            "tmp.png",
            "x.tmp.png",
        ] {
            assert!(is_capture_name(good), "{good}");
        }
        for bad in [
            "",
            ".DS_Store",
            ".shot.png",
            "shot.png.tmp",
            "SHOT.TMP",
            "video.mp4.part",
            "big.png.crdownload",
            "~$report.docx",
        ] {
            assert!(!is_capture_name(bad), "{bad}");
        }
    }

    #[test]
    fn suppress_covers_the_apps_own_write_for_one_debounce() {
        let t0 = Instant::now();
        let mut s = Suppress::default();
        let rel = "docs/design/evidence/manifest.yaml".to_string();
        s.note(0, std::slice::from_ref(&rel), t0);
        assert!(s.covers(0, &rel, t0));
        assert!(s.covers(
            0,
            "docs/design/evidence/manifest.yaml.gantry-tmp-00ff00ff00ff00ff",
            t0
        ));
        // The folders a write may make for it.
        assert!(s.covers(0, "docs/design/evidence", t0));
        assert!(s.covers(0, "docs", t0));
        // Not another file, another root, or after the window.
        assert!(!s.covers(0, "docs/design/rulings/a.md", t0));
        assert!(!s.covers(1, &rel, t0));
        assert!(!s.covers(0, &rel, t0 + DEBOUNCE));
        // A later note drops what has expired.
        s.note(0, &["docs/x.md".to_string()], t0 + DEBOUNCE * 2);
        assert!(!s.until.contains_key(&(0, rel)));
    }

    #[test]
    fn news_skips_git_node_modules_and_the_apps_own_writes() {
        let root = Path::new("/p/proj");
        let t0 = Instant::now();
        let mut s = Suppress::default();
        s.note(3, &["docs/design/rulings/a.md".to_string()], t0);
        let news = |p: &str| is_news(3, root, Path::new(p), &s, t0);
        assert!(news("/p/proj/docs/design/rulings/b.md"));
        assert!(news("/p/proj/gantry.yaml"));
        assert!(news("/elsewhere/proj/docs/x.md"));
        assert!(!news("/p/proj/.git/index"));
        assert!(!news("/p/proj/.GIT/HEAD"));
        assert!(!news("/p/proj/web/node_modules/x/y.js"));
        assert!(!news("/other/.git/x"));
        assert!(!news("/p/proj/docs/design/rulings/a.md"));
        assert!(!news(
            "/p/proj/docs/design/rulings/a.md.gantry-tmp-0123456789abcdef"
        ));
        assert!(!news("/p/proj"));
        assert!(is_news(
            3,
            root,
            Path::new("/p/proj/docs/design/rulings/a.md"),
            &s,
            t0 + DEBOUNCE
        ));
    }

    #[test]
    fn debounce_fires_once_after_a_quiet_spell() {
        let t0 = Instant::now();
        let mut d = Debounce::default();
        assert_eq!(d.wait(t0), None);
        assert!(!d.fire(t0));
        d.news(t0);
        d.news(t0 + Duration::from_millis(200));
        // 300 ms after the first, but not after the last: not yet.
        assert!(!d.fire(t0 + Duration::from_millis(300)));
        assert_eq!(
            d.wait(t0 + Duration::from_millis(300)),
            Some(Duration::from_millis(200))
        );
        assert!(d.fire(t0 + Duration::from_millis(500)));
        assert!(!d.fire(t0 + Duration::from_millis(900)));
        assert_eq!(d.wait(t0 + Duration::from_millis(900)), None);
    }

    #[test]
    fn debounce_fires_by_max_wait_when_the_project_never_goes_quiet() {
        let t0 = Instant::now();
        let mut d = Debounce::default();
        let ms = |n: u64| t0 + Duration::from_millis(n);
        // News every 100 ms, for longer than MAX_WAIT.
        let mut fired = Vec::new();
        for n in (0..=4000).step_by(100) {
            if d.fire(ms(n)) {
                fired.push(n);
            }
            d.news(ms(n));
        }
        assert_eq!(fired, [2000, 4000]);
        // Near the end of the longest wait, the wait is what is left of it.
        let mut e = Debounce::default();
        e.news(t0);
        e.news(ms(1900));
        assert_eq!(e.wait(ms(1900)), Some(Duration::from_millis(100)));
    }

    #[test]
    fn the_watch_folder_is_any_folder_but_the_root_or_one_in_git() {
        let d = TestDir::new();
        d.write("proj/gantry.yaml", "version: 1\n");
        d.write("proj/captures/.keep", "");
        d.write("proj/.git/refs/x", "");
        d.write("shots/.keep", "");
        d.write("plain.txt", "x");
        let root = std::fs::canonicalize(d.path().join("proj")).unwrap();
        let ok = |p: &str| check_folder(&root, Some("docs/design"), &d.path().join(p));
        assert_eq!(ok("proj/captures").unwrap(), root.join("captures"));
        assert!(ok("shots").is_ok());
        assert_eq!(ok("proj").unwrap_err().name, "WatchFolderError");
        assert_eq!(ok("proj/captures/..").unwrap_err().name, "WatchFolderError");
        assert_eq!(ok("proj/.git").unwrap_err().name, "WatchFolderError");
        assert_eq!(ok("proj/.git/refs").unwrap_err().name, "WatchFolderError");
        assert_eq!(ok("plain.txt").unwrap_err().name, "WatchFolderError");
        assert_eq!(ok("missing").unwrap_err().name, "IoError");
        // Not where Gantry writes the evidence itself, nor under it.
        d.write("proj/docs/design/evidence/blobs/.keep", "");
        d.write("proj/docs/design/shots/.keep", "");
        assert_eq!(
            ok("proj/docs/design/evidence").unwrap_err().name,
            "WatchFolderError"
        );
        assert_eq!(
            ok("proj/docs/design/evidence/blobs").unwrap_err().name,
            "WatchFolderError"
        );
        assert!(ok("proj/docs/design/shots").is_ok());
        // Content "." puts the evidence at the root's evidence/.
        d.write("proj/evidence/.keep", "");
        assert!(check_folder(&root, Some("docs/design"), &d.path().join("proj/evidence")).is_ok());
        assert_eq!(
            check_folder(&root, Some("."), &d.path().join("proj/evidence"))
                .unwrap_err()
                .name,
            "WatchFolderError"
        );
    }

    #[test]
    fn watch_folders_are_kept_by_root_beside_the_recents() {
        let d = TestDir::new();
        let file = watch_file(&d.path().join("gantry").join("recents.json"));
        assert_eq!(file, d.path().join("gantry").join("watch.json"));
        assert!(load(&file).is_empty());
        save(&file, "/p/a", "/shots/a").unwrap();
        save(&file, "/p/b", "/shots/b").unwrap();
        save(&file, "/p/a", "/shots/a2").unwrap();
        let all = load(&file);
        assert_eq!(all.get("/p/a").map(String::as_str), Some("/shots/a2"));
        assert_eq!(all.get("/p/b").map(String::as_str), Some("/shots/b"));
        std::fs::write(&file, "{not json").unwrap();
        assert!(load(&file).is_empty());
    }

    #[test]
    fn clearing_a_watch_folder_keeps_other_projects() {
        let directory = TestDir::new();
        let file = directory.path().join("watch.json");
        save(&file, "/p/a", "/shots/a").unwrap();
        save(&file, "/p/b", "/shots/b").unwrap();

        clear(&file, "/p/a").unwrap();
        clear(&file, "/p/a").unwrap();

        assert_eq!(
            load(&file),
            BTreeMap::from([("/p/b".into(), "/shots/b".into())])
        );
    }

    /// collect is a Sink and the list it fills.
    fn collect() -> (Sink, Arc<Mutex<Vec<Emit>>>) {
        let got = Arc::new(Mutex::new(Vec::new()));
        let g = got.clone();
        (Arc::new(move |e| g.lock().unwrap().push(e)), got)
    }

    /// settle waits until the watcher has sent nothing for a second (at
    /// most ten), then forgets what it sent: FSEvents can deliver the
    /// writes that set the test up, made just before the watch began.
    fn settle(got: &Arc<Mutex<Vec<Emit>>>) {
        let start = Instant::now();
        let mut seen = usize::MAX;
        let mut quiet_since = Instant::now();
        while start.elapsed() < Duration::from_secs(10) {
            let n = got.lock().unwrap().len();
            if n != seen {
                seen = n;
                quiet_since = Instant::now();
            } else if quiet_since.elapsed() >= Duration::from_secs(1) {
                break;
            }
            std::thread::sleep(Duration::from_millis(50));
        }
        got.lock().unwrap().clear();
    }

    fn wait_for(got: &Arc<Mutex<Vec<Emit>>>, n: usize, within: Duration) -> Vec<Emit> {
        let start = Instant::now();
        while start.elapsed() < within {
            if got.lock().unwrap().len() >= n {
                break;
            }
            std::thread::sleep(Duration::from_millis(50));
        }
        got.lock().unwrap().clone()
    }

    #[test]
    fn the_watch_folder_sends_a_written_file_once_it_settles() {
        let d = TestDir::new();
        d.write("shots/before.png", "old");
        let folder = std::fs::canonicalize(d.path().join("shots")).unwrap();
        let (sink, got) = collect();
        let _w = watch_folder(4, folder.clone(), sink).unwrap();
        // Let the watcher start before anything is written.
        std::thread::sleep(Duration::from_millis(300));
        std::fs::write(folder.join(".hidden.png"), "h").unwrap();
        std::fs::write(folder.join("shot.png.part"), "p").unwrap();
        // A capture written in chunks, faster than the window.
        {
            use std::io::Write;
            let mut f = std::fs::File::create(folder.join("shot.png")).unwrap();
            for chunk in [b"PNG-", b"one-", b"two."] {
                f.write_all(chunk).unwrap();
                f.sync_all().unwrap();
                std::thread::sleep(Duration::from_millis(150));
            }
        }
        let emitted = wait_for(&got, 1, Duration::from_secs(10));
        assert_eq!(
            emitted,
            [Emit::CaptureReady(CaptureReady {
                root_id: 4,
                files: vec![Incoming {
                    name: "shot.png".into(),
                    base64: intake::encode_base64(b"PNG-one-two."),
                }],
                refused: vec![],
            })]
        );
        // Nothing more: not the baseline file, the dotfile, the partial download, nor shot.png again.
        std::thread::sleep(Duration::from_millis(1500));
        assert_eq!(got.lock().unwrap().len(), 1);
    }

    #[test]
    fn a_file_the_watch_folder_cannot_take_is_sent_as_a_refusal() {
        let d = TestDir::new();
        d.write("shots/.keep", "");
        let folder = std::fs::canonicalize(d.path().join("shots")).unwrap();
        let (sink, got) = collect();
        let _w = watch_folder(1, folder.clone(), sink).unwrap();
        std::thread::sleep(Duration::from_millis(300));
        let f = std::fs::File::create(folder.join("huge.mov")).unwrap();
        f.set_len(intake::MAX_CAPTURE_BYTES + 1).unwrap();
        drop(f);
        let emitted = wait_for(&got, 1, Duration::from_secs(10));
        let [Emit::CaptureReady(c)] = emitted.as_slice() else {
            panic!("{emitted:?}");
        };
        assert_eq!((c.root_id, c.files.len()), (1, 0));
        assert_eq!(c.refused[0].name, "huge.mov");
        assert!(
            c.refused[0].reason.contains("over 64 MiB"),
            "{:?}",
            c.refused
        );
    }

    #[cfg(unix)]
    #[test]
    fn a_link_in_the_watch_folder_is_never_offered_nor_read() {
        let d = TestDir::new();
        d.write("home/.ssh/id_rsa", "PRIVATE KEY");
        d.write("shots/.keep", "");
        let folder = std::fs::canonicalize(d.path().join("shots")).unwrap();
        let (sink, got) = collect();
        let _w = watch_folder(1, folder.clone(), sink).unwrap();
        std::thread::sleep(Duration::from_millis(300));
        std::os::unix::fs::symlink(d.path().join("home/.ssh/id_rsa"), folder.join("shot.png"))
            .unwrap();
        // A real file after it, so the wait has an end.
        std::thread::sleep(Duration::from_millis(200));
        std::fs::write(folder.join("real.png"), "PNG").unwrap();
        let emitted = wait_for(&got, 1, Duration::from_secs(10));
        std::thread::sleep(Duration::from_millis(1500));
        let all = got.lock().unwrap().clone();
        assert_eq!(all.len(), 1, "{all:?}");
        let [Emit::CaptureReady(c)] = emitted.as_slice() else {
            panic!("{emitted:?}");
        };
        assert_eq!(c.files[0].name, "real.png");
        assert!(c.refused.is_empty());
        let shown = format!("{all:?}");
        assert!(
            !shown.contains(&intake::encode_base64(b"PRIVATE KEY")),
            "{shown}"
        );
        // Nor would the read follow it, were it asked.
        assert!(intake::read_capture_nofollow(&folder.join("shot.png")).is_err());
    }

    #[test]
    fn each_os_watches_in_its_own_mode() {
        let want = if cfg!(any(target_os = "macos", windows)) {
            WatchMode::Recursive
        } else {
            WatchMode::PerFolder
        };
        assert_eq!(WatchMode::native(), want);
    }

    // Each mode is tested on the OSes that use it (WatchMode::native): a
    // mode's events are the OS's own, so another OS's say nothing of it.

    /// Recursive, on macOS (FSEvents) and Windows (ReadDirectoryChangesW):
    /// writes in .git and node_modules are filtered out, the app's own
    /// write is passed over, and a burst from outside is one event.
    #[cfg(any(target_os = "macos", windows))]
    #[test]
    fn the_project_watcher_sends_one_files_changed_per_burst_and_none_for_own_writes() {
        project_watcher_case(WatchMode::Recursive);
    }

    /// PerFolder, on Linux and the BSDs (inotify, kqueue): .git and
    /// node_modules are never registered, and new folders are followed.
    #[cfg(not(any(target_os = "macos", windows)))]
    #[test]
    fn the_project_watcher_per_folder_registers_no_skipped_folder_and_follows_new_ones() {
        project_watcher_case(WatchMode::PerFolder);
    }

    fn project_watcher_case(mode: WatchMode) {
        let d = TestDir::new();
        d.write("proj/gantry.yaml", "version: 1\n");
        d.write("proj/.git/HEAD", "ref: refs/heads/main\n");
        d.write("proj/web/node_modules/pkg/index.js", "x\n");
        let root = std::fs::canonicalize(d.path().join("proj")).unwrap();
        let suppress = Arc::new(Mutex::new(Suppress::default()));
        let (sink, got) = collect();
        let _w = watch_project_in(mode, 2, root.clone(), suppress.clone(), sink).unwrap();
        settle(&got);
        // Inside .git or node_modules: nothing.
        std::fs::write(root.join(".git/HEAD"), "ref: refs/heads/other\n").unwrap();
        std::fs::write(root.join("web/node_modules/pkg/index.js"), "y\n").unwrap();
        std::fs::create_dir_all(root.join("web/node_modules/new/deep")).unwrap();
        std::fs::write(root.join("web/node_modules/new/deep/a.js"), "z\n").unwrap();
        std::thread::sleep(Duration::from_millis(800));
        assert!(got.lock().unwrap().is_empty(), "{:?}", got.lock().unwrap());
        // The app's own write: nothing.
        let rel = "docs/design/rulings/a.md".to_string();
        suppress
            .lock()
            .unwrap()
            .note(2, std::slice::from_ref(&rel), Instant::now());
        crate::fsops::atomic_write(&root.join(&rel), b"mine").unwrap();
        std::thread::sleep(Duration::from_millis(800));
        assert!(got.lock().unwrap().is_empty(), "{:?}", got.lock().unwrap());
        // A burst from outside: one event.
        for i in 0..3 {
            std::fs::write(root.join(format!("docs/design/rulings/b{i}.md")), "x").unwrap();
            std::thread::sleep(Duration::from_millis(50));
        }
        let emitted = wait_for(&got, 1, Duration::from_secs(10));
        std::thread::sleep(Duration::from_millis(800));
        assert_eq!(emitted.first(), Some(&Emit::FilesChanged { root_id: 2 }));
        assert_eq!(got.lock().unwrap().len(), 1);
    }
}
