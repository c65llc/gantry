// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! The app's native menu bar, laid out by tarmac_desktop::menu the same way
//! in all three uijig apps: the Gantry menu on macOS (About, Check for
//! Updates…, Settings…, Install Command Line Tools…), File (Open Folder…,
//! Open Recent, the page's New Ruling…, New Defect…, New Pass… and Watch
//! Folder…, Close Project), Edit, View (the page's views and panes),
//! Project (the page's Format Files and Generate Pages), Window and Help.
//! The app has no tray icon.
//!
//! This file says what is Gantry's own: its name and links (MENU), the
//! recent checkouts for Open Recent, and the Tauri command through which
//! the page sends its commands (menu_commands) and what its Undo and Redo
//! would take (menu_undo). Edit's Undo and Redo go to the page, which keeps
//! the project's undo steps. The version is in About and
//! nowhere in the window (@ruling:chrome-version-in-about); Close Project
//! goes back to the start screen (@ruling:chrome-brand-on-start-only).

use tarmac_desktop::menu::{self as shared, Command, Own, Recent, UndoLabels};
use tauri::{AppHandle, Manager, Runtime};

use crate::Desktop;

/// The About panel's website and the source.
pub const WEBSITE: &str = "https://gantry.uijig.com";
pub const SOURCE: &str = "https://github.com/c65llc/gantry";

/// Gantry, as the menu says it and links to it.
pub static MENU: shared::App = shared::App {
    name: "Gantry",
    tagline: "Design decisions and defects, as plain files.",
    website: WEBSITE,
    website_label: "gantry.uijig.com",
    source: SOURCE,
    copyright: "© 2026 C65 LLC",
    license: "AGPL-3.0-only",
    help: &[
        ("Gantry Help", "https://gantry.uijig.com/"),
        ("Release Notes", "https://gantry.uijig.com/releases/"),
        ("-", ""),
        ("Report an Issue", "https://github.com/c65llc/gantry/issues"),
        ("Source Code", SOURCE),
    ],
    own_undo: true,
};

fn recents_now<R: Runtime>(app: &AppHandle<R>) -> Vec<Recent> {
    app.try_state::<Desktop>()
        .map(|d| d.recents())
        .unwrap_or_default()
        .into_iter()
        .map(|r| Recent {
            path: r.path,
            name: r.name,
        })
        .collect()
}

/// install sets the app's menu, with the recent list as it is now.
pub fn install<R: Runtime>(app: &AppHandle<R>) -> tauri::Result<()> {
    shared::install(app, &MENU, &recents_now(app))
}

/// refresh rebuilds the menu, so Open Recent and the page's commands show
/// as they now are.
pub fn refresh<R: Runtime>(app: &AppHandle<R>) {
    if let Err(e) = install(app) {
        eprintln!("gantry: could not update the menu: {e}");
    }
}

/// on_event does what a chosen entry asks (tarmac_desktop::menu::on_event),
/// and runs Check for Updates… and Install Command Line Tools… itself.
pub fn on_event<R: Runtime>(app: &AppHandle<R>, id: &str) {
    match shared::on_event(app, &MENU, id) {
        Some(Own::CheckForUpdates) => crate::update::check(app, true),
        Some(Own::InstallCommandLineTools) => crate::cli::install(app),
        None => {}
    }
}

/// menu_commands is the page's list of its commands (New Ruling…, its
/// views, Format Files…), sent whenever it changes; the menu shows them,
/// and one chosen sends the page menu-command with its id.
#[tauri::command]
pub fn menu_commands<R: Runtime>(app: AppHandle<R>, commands: Vec<Command>) {
    shared::set_commands(&app, commands);
    refresh(&app);
}

/// menu_undo is what the page's undo and redo would take, which the Edit
/// menu's own Undo and Redo then say ("Undo Edit Ruling").
#[tauri::command]
pub fn menu_undo<R: Runtime>(app: AppHandle<R>, labels: UndoLabels) {
    shared::set_undo_labels(&app, labels);
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn help_links_are_gantrys_and_https() {
        for (label, url) in MENU.help {
            assert!(*label == "-" || url.starts_with("https://"), "{label}");
            assert!(*label == "-" || url.contains("gantry"), "{label}");
        }
        assert!(
            MENU.own_undo,
            "Edit's Undo is the page's, which keeps the project's steps"
        );
    }
}
