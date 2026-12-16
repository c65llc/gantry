// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! The studio can activate a fixed suite bundle and read the opened project's
//! Git HEAD. It does not accept a launch command, path, or arbitrary Git ref.

use std::fs::{self, File};
use std::io::Read;
use std::path::{Path, PathBuf};

use crate::{Desktop, Refusal, Reply};

pub fn studio_bundle_id(app: &str) -> Option<&'static str> {
    match app {
        "starboard" => Some("com.c65llc.starboard"),
        "gantry" => Some("com.c65llc.gantry"),
        "airframe" => Some("com.c65llc.airframe"),
        _ => None,
    }
}

fn read_git_metadata(path: &Path) -> Option<String> {
    let metadata = fs::symlink_metadata(path).ok()?;
    if !metadata.is_file() || metadata.len() > 4096 {
        return None;
    }
    let mut text = String::new();
    File::open(path)
        .ok()?
        .take(4097)
        .read_to_string(&mut text)
        .ok()?;
    (text.len() <= 4096).then_some(text)
}

fn git_dir(root: &Path) -> Option<PathBuf> {
    let dot_git = root.join(".git");
    let metadata = fs::symlink_metadata(&dot_git).ok()?;
    if metadata.is_dir() {
        return Some(dot_git);
    }
    let pointer = read_git_metadata(&dot_git)?;
    let git_dir = root.join(pointer.trim().strip_prefix("gitdir: ")?);
    // Only follow linked worktrees whose Git administrative directory points
    // back to the project's marker. An unrelated path is never a project HEAD.
    let backlink = read_git_metadata(&git_dir.join("gitdir"))?;
    if fs::canonicalize(git_dir.join(backlink.trim())).ok()? != fs::canonicalize(dot_git).ok()? {
        return None;
    }
    Some(git_dir)
}

fn branch_from_head(head: &str) -> Option<String> {
    let head = head.trim();
    if let Some(branch) = head.strip_prefix("ref: refs/heads/") {
        if branch.is_empty()
            || branch.len() > 256
            || branch.chars().any(char::is_control)
            || branch
                .split('/')
                .any(|part| part.is_empty() || part == "." || part == "..")
        {
            return None;
        }
        return Some(branch.to_string());
    }
    ((head.len() == 40 || head.len() == 64) && head.bytes().all(|byte| byte.is_ascii_hexdigit()))
        .then(|| format!("detached {}", &head[..7]))
}

#[tauri::command]
pub async fn studio_branch(
    desktop: tauri::State<'_, Desktop>,
    root_id: u32,
) -> Reply<Option<String>> {
    let root = desktop.root(root_id)?;
    Ok(git_dir(&root)
        .and_then(|directory| read_git_metadata(&directory.join("HEAD")))
        .and_then(|head| branch_from_head(&head)))
}

#[tauri::command]
pub async fn studio_activate(app: String) -> Reply<()> {
    let bundle = studio_bundle_id(&app).ok_or_else(|| {
        Refusal::new(
            "UnknownSuiteApp",
            "Choose Starboard, Gantry or Airframe in the suite switcher.".into(),
        )
    })?;
    #[cfg(target_os = "macos")]
    {
        let output = std::process::Command::new("/usr/bin/open")
            .args(["-b", bundle])
            .output()
            .map_err(|error| {
                Refusal::new(
                    "SuiteAppLaunchFailed",
                    format!("Could not open {app}: {error}. Try opening it from Applications."),
                )
            })?;
        if output.status.success() {
            return Ok(());
        }
        Err(Refusal::new(
            "SuiteAppUnavailable",
            format!(
                "Could not open {app}. Check that it is installed in Applications, then try again."
            ),
        ))
    }
    #[cfg(not(target_os = "macos"))]
    {
        let _ = bundle;
        Err(Refusal::new(
            "SuiteSwitcherUnavailable",
            format!("Open {app} from your system's app launcher."),
        ))
    }
}

#[cfg(test)]
#[path = "studio_test.rs"]
mod tests;
