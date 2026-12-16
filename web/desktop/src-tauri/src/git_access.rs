// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! Settings…'s Git access switch (tarmac's git_access): app-wide, kept in
//! the app's config folder. While it is off the app runs no git, reads
//! nothing in a `.git` folder, refuses the actions that need git before
//! asking anything, and starts every program (the bundled CLI, a local
//! agent) with UIJIG_DENY_GIT=1, which the CLIs honour.

use std::path::PathBuf;
use std::sync::Arc;

use tarmac_desktop::git_access::{App, GitAccess, State};

use crate::Refusal;

/// The app as git_access names it, and the variable all three CLIs honour.
pub const APP: App = App {
    name: "Gantry",
    env: "UIJIG_DENY_GIT",
};

/// settings_file is where the setting is kept: the app's settings.json.
/// With no config folder the path is empty, so the setting cannot be saved
/// and Settings says why.
pub fn settings_file() -> PathBuf {
    dirs::config_dir()
        .map(|d| d.join("gantry").join("settings.json"))
        .unwrap_or_default()
}

/// load reads the setting once, at start.
pub fn load() -> Arc<GitAccess> {
    Arc::new(GitAccess::load(APP, settings_file()))
}

/// refusal is git_access's message as the page's error: for an action
/// that needs git, `git.check("Pull evidence").map_err(refusal)`.
pub fn refusal(message: String) -> Refusal {
    Refusal::new("GitAccessError", message)
}

/// git_access_state is the setting, for Settings.
#[tauri::command]
pub async fn git_access_state(git: tauri::State<'_, Arc<GitAccess>>) -> Result<State, Refusal> {
    Ok(git.state())
}

/// git_access_set turns git off (denied) or on and saves it, giving the
/// setting as it now is, or why it could not change.
#[tauri::command]
pub async fn git_access_set(
    git: tauri::State<'_, Arc<GitAccess>>,
    denied: bool,
) -> Result<State, Refusal> {
    git.set(denied).map_err(refusal)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn refusals_name_the_setting() {
        let dir = std::env::temp_dir().join(format!("git-access-app-{}", std::process::id()));
        let git = GitAccess::from_parts(APP, dir.join("settings.json"), true);
        let error = refusal(git.check("Pull evidence").unwrap_err());
        assert_eq!(error.name, "GitAccessError");
        assert!(
            error.message.contains("UIJIG_DENY_GIT"),
            "{}",
            error.message
        );
        assert!(error.message.contains("Gantry"), "{}", error.message);
        let open = GitAccess::from_parts(APP, dir.join("settings.json"), false);
        assert!(open.check("Pull evidence").is_ok());
        assert!(
            settings_file().ends_with("gantry/settings.json")
                || settings_file().as_os_str().is_empty()
        );
    }
}
