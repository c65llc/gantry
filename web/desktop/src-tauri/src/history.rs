// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! History and git, as the page asks for them: the versions the app has
//! kept of the open project's files, and what git has of them (tarmac's
//! kept, history and project_git). This file says what is Gantry's own:
//! where History is kept, how a file is read (fsops, so every path the page
//! names is confined to the project), and the commands. The page never
//! names a text to put back by itself: it names a step, and Rust gives the
//! text kept.

use std::io;
use std::path::{Path, PathBuf};
use std::sync::Arc;

use tarmac_desktop::git_access::GitAccess;
use tarmac_desktop::history::{Cause, StepView, Texts};
use tarmac_desktop::kept::Kept;
use tarmac_desktop::project_git::{Look, Version};

use crate::{fsops, Desktop, Refusal, Reply};

/// history_dir is where History is kept: the app's folder in the user's
/// data folder, or None when the OS gives none.
fn history_dir() -> Option<PathBuf> {
    dirs::data_local_dir().map(|d| d.join("gantry").join("history"))
}

/// load is the app's History, with git behind the Git access setting.
pub fn load(git: Arc<GitAccess>) -> Arc<Kept> {
    Arc::new(Kept::new("Gantry", history_dir(), git))
}

/// read gives a file as History keeps it. One that is not UTF-8 is not
/// kept: fsops reads it with marks in place of what it can't, and putting
/// that back would lose the rest.
pub fn read(root: &Path, path: &str) -> io::Result<Option<String>> {
    match fsops::read_text(root, path) {
        Ok(Some(text)) if text.contains('\u{fffd}') => {
            Err(io::Error::other(format!("{path} is not UTF-8 text")))
        }
        Ok(text) => Ok(text),
        Err(e) => Err(io::Error::other(e.message)),
    }
}

fn refusal(message: String) -> Refusal {
    Refusal::new("HistoryError", message)
}

/// history_sync looks at paths, the files the page has read, for changes
/// made by something else.
#[tauri::command]
pub async fn history_sync(
    desktop: tauri::State<'_, Desktop>,
    kept: tauri::State<'_, Arc<Kept>>,
    root_id: u32,
    paths: Vec<String>,
    cause: Cause,
) -> Reply<()> {
    let root = desktop.root(root_id)?;
    kept.sync(&root, &paths, &cause, &|p| read(&root, p))
        .map_err(refusal)
}

/// history_list is the project's steps, the newest first.
#[tauri::command]
pub async fn history_list(
    desktop: tauri::State<'_, Desktop>,
    kept: tauri::State<'_, Arc<Kept>>,
    root_id: u32,
) -> Reply<Vec<StepView>> {
    kept.steps(&desktop.root(root_id)?).map_err(refusal)
}

/// history_texts is each file's text before and after the step id.
#[tauri::command]
pub async fn history_texts(
    desktop: tauri::State<'_, Desktop>,
    kept: tauri::State<'_, Arc<Kept>>,
    root_id: u32,
    id: u64,
) -> Reply<Texts> {
    kept.texts(&desktop.root(root_id)?, id).map_err(refusal)
}

/// history_clear forgets every project's History (Settings…).
#[tauri::command]
pub async fn history_clear(kept: tauri::State<'_, Arc<Kept>>) -> Reply<()> {
    kept.clear().map_err(refusal)
}

/// git_look tells what git has of paths, or null with Git access off.
#[tauri::command]
pub async fn git_look(
    desktop: tauri::State<'_, Desktop>,
    kept: tauri::State<'_, Arc<Kept>>,
    root_id: u32,
    paths: Vec<String>,
) -> Reply<Option<Look>> {
    let root = desktop.root(root_id)?;
    Ok(kept.look(&root, &paths, &|p| read(&root, p)))
}

/// git_versions lists the commits that changed path, which runs git.
#[tauri::command]
pub async fn git_versions(
    desktop: tauri::State<'_, Desktop>,
    kept: tauri::State<'_, Arc<Kept>>,
    root_id: u32,
    path: String,
) -> Reply<Vec<Version>> {
    let root = desktop.root(root_id)?;
    crate::confine::confine(&root, &path)?;
    kept.versions(&root, &path).map_err(refusal)
}

/// git_version_text is path as commit has it, or null where it has none.
#[tauri::command]
pub async fn git_version_text(
    desktop: tauri::State<'_, Desktop>,
    kept: tauri::State<'_, Arc<Kept>>,
    root_id: u32,
    path: String,
    commit: String,
) -> Reply<Option<String>> {
    let root = desktop.root(root_id)?;
    crate::confine::confine(&root, &path)?;
    kept.version_text(&root, &path, &commit).map_err(refusal)
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::testdir::TestDir;

    #[test]
    fn history_is_kept_in_the_apps_own_data_folder() {
        assert!(history_dir().is_none_or(|d| d.ends_with("gantry/history")));
    }

    #[test]
    fn a_path_out_of_the_project_and_a_file_that_is_not_text_are_not_read() {
        let d = TestDir::new();
        d.write("a.md", "text");
        std::fs::write(d.path().join("b.md"), [0xff, 0xfe]).unwrap();
        let root = std::fs::canonicalize(d.path()).unwrap();
        assert_eq!(read(&root, "a.md").unwrap().as_deref(), Some("text"));
        assert_eq!(read(&root, "gone.md").unwrap(), None);
        assert!(read(&root, "../a.md").is_err());
        assert!(read(&root, ".git/config").is_err());
        assert!(read(&root, "b.md").is_err());
    }
}
