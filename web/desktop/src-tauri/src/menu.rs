// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! The app's native menu: Tauri's standard one (Menu::default), whose Edit
//! menu keeps copy and paste working and whose Window menu has the window
//! commands, with Gantry's own entries at the top of File (a File menu of
//! their own on Linux, where Tauri's has none, ending in Quit). This is the
//! same layout as Starboard's File menu. The app has no tray icon.
//!
//! - **Open Recent** is a submenu of the recent checkouts, each of which
//!   sends the page `open-recent {path}`; the page opens it through
//!   open_recent, which refuses a path the recent list does not hold;
//! - **Check for Updates…** runs update.rs's check, which never involves
//!   the page;
//! - **Install Command Line Tools…** runs cli.rs's install, which puts the
//!   `gantry` CLI inside the app on PATH, and never involves the page.
//!
//! The menu is rebuilt (refresh) whenever the recent list may have changed.
//! Quit is where each OS keeps it: the Gantry menu on macOS, File elsewhere.

use serde::Serialize;
use tauri::menu::{IsMenuItem, Menu, MenuItem, PredefinedMenuItem, Submenu};
use tauri::{AppHandle, Emitter, Manager, Runtime};

use crate::recents::Recent;
use crate::Desktop;

/// The event a recent checkout chosen in Open Recent sends the page.
pub const OPEN_RECENT: &str = "open-recent";

/// The window the page is in.
const MAIN_WINDOW: &str = "main";

const ID_OPEN_RECENT: &str = "open-recent";
const ID_NO_RECENT: &str = "no-recent";
const ID_RECENT: &str = "recent:";

/// The most characters of a recent checkout's name shown in the menu.
const LABEL_MAX: usize = 48;

/// What open-recent carries: the path of a recent checkout, as Rust listed it.
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct OpenRecent {
    pub path: String,
}

/// One entry of File's part of the menu, before Tauri builds it.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum Entry {
    Item {
        id: String,
        label: String,
        enabled: bool,
    },
    Submenu {
        id: String,
        label: String,
        items: Vec<Entry>,
    },
    Separator,
}

fn item(id: &str, label: &str, enabled: bool) -> Entry {
    Entry::Item {
        id: id.to_string(),
        label: label.to_string(),
        enabled,
    }
}

/// menu_label is a recent checkout's name as a menu entry: cut to
/// LABEL_MAX characters, control characters out, and `&` doubled where a
/// menu would take it for a mnemonic.
pub fn menu_label(name: &str) -> String {
    let clean: String = name
        .chars()
        .map(|c| if c.is_control() { ' ' } else { c })
        .take(LABEL_MAX)
        .collect();
    let clean = clean.trim();
    let shown = if clean.is_empty() { "(unnamed)" } else { clean };
    shown.replace('&', "&&")
}

fn recent_id(path: &str) -> String {
    format!("{ID_RECENT}{path}")
}

/// recent_path is the path a recent checkout's menu id carries.
fn recent_path(id: &str) -> Option<&str> {
    id.strip_prefix(ID_RECENT).filter(|p| !p.is_empty())
}

/// file_entries is what the menu puts at the top of File, for the recent
/// list given: Open Recent with each recent checkout newest first (or a
/// disabled line saying there are none), a separator, Check for Updates…,
/// Install Command Line Tools…, and a separator.
pub fn file_entries(recents: &[Recent]) -> Vec<Entry> {
    let mut list: Vec<Entry> = recents
        .iter()
        .map(|r| item(&recent_id(&r.path), &menu_label(&r.name), true))
        .collect();
    if list.is_empty() {
        list.push(item(ID_NO_RECENT, "No Recent Projects", false));
    }
    vec![
        Entry::Submenu {
            id: ID_OPEN_RECENT.to_string(),
            label: "Open Recent".to_string(),
            items: list,
        },
        Entry::Separator,
        item(crate::update::ID_CHECK, "Check for Updates…", true),
        item(crate::cli::ID_INSTALL, "Install Command Line Tools…", true),
        Entry::Separator,
    ]
}

/// make is entry built by Tauri.
fn make<R: Runtime>(app: &AppHandle<R>, entry: &Entry) -> tauri::Result<Box<dyn IsMenuItem<R>>> {
    Ok(match entry {
        Entry::Item { id, label, enabled } => Box::new(MenuItem::with_id(
            app,
            id.as_str(),
            label,
            *enabled,
            None::<&str>,
        )?),
        Entry::Submenu { id, label, items } => {
            let sub = Submenu::with_id(app, id.as_str(), label, true)?;
            for e in items {
                sub.append(make(app, e)?.as_ref())?;
            }
            Box::new(sub)
        }
        Entry::Separator => Box::new(PredefinedMenuItem::separator(app)?),
    })
}

/// build is Tauri's standard menu with file_entries at the top of File.
pub fn build<R: Runtime>(app: &AppHandle<R>, recents: &[Recent]) -> tauri::Result<Menu<R>> {
    let menu = Menu::default(app)?;
    let made = file_entries(recents)
        .iter()
        .map(|e| make(app, e))
        .collect::<tauri::Result<Vec<_>>>()?;
    let ours: Vec<&dyn IsMenuItem<R>> = made.iter().map(|b| b.as_ref()).collect();
    let mut file = None;
    for kind in menu.items()? {
        if let Some(sub) = kind.as_submenu() {
            if sub.text()? == "File" {
                file = Some(sub.clone());
                break;
            }
        }
    }
    match file {
        Some(file) => file.insert_items(&ours, 0)?,
        None => {
            // Linux: Tauri's menu has no File (and so no Quit); ours goes
            // first, and ends in Quit.
            let file = Submenu::with_items(app, "File", true, &ours)?;
            file.append(&PredefinedMenuItem::quit(app, None)?)?;
            menu.prepend(&file)?;
        }
    }
    Ok(menu)
}

fn recents_now<R: Runtime>(app: &AppHandle<R>) -> Vec<Recent> {
    app.try_state::<Desktop>()
        .map(|d| d.recents())
        .unwrap_or_default()
}

/// install sets the app's menu, with the recent list as it is now.
pub fn install<R: Runtime>(app: &AppHandle<R>) -> tauri::Result<()> {
    app.set_menu(build(app, &recents_now(app))?)?;
    Ok(())
}

/// refresh rebuilds the menu, so Open Recent shows the checkout just opened.
pub fn refresh<R: Runtime>(app: &AppHandle<R>) {
    if let Err(e) = install(app) {
        eprintln!("gantry: could not update the menu: {e}");
    }
}

/// on_event runs what a chosen menu entry asks: Check for Updates… runs
/// update::check, Install Command Line Tools… cli::install, and a recent
/// checkout is sent to the page as open-recent.
pub fn on_event<R: Runtime>(app: &AppHandle<R>, id: &str) {
    if id == crate::update::ID_CHECK {
        crate::update::check(app, true);
        return;
    }
    if id == crate::cli::ID_INSTALL {
        crate::cli::install(app);
        return;
    }
    if let Some(path) = recent_path(id) {
        let payload = OpenRecent {
            path: path.to_string(),
        };
        if let Err(e) = app.emit_to(MAIN_WINDOW, OPEN_RECENT, payload) {
            eprintln!("gantry: could not emit {OPEN_RECENT}: {e}");
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn recent(path: &str, name: &str) -> Recent {
        Recent {
            path: path.to_string(),
            name: name.to_string(),
            opened_at: 0.0,
        }
    }

    fn recent_items(entries: &[Entry]) -> Vec<(String, String, bool)> {
        let Some(Entry::Submenu { id, label, items }) = entries.first() else {
            panic!("no Open Recent submenu: {entries:?}");
        };
        assert_eq!(
            (id.as_str(), label.as_str()),
            (ID_OPEN_RECENT, "Open Recent")
        );
        items
            .iter()
            .map(|e| match e {
                Entry::Item { id, label, enabled } => (id.clone(), label.clone(), *enabled),
                other => panic!("not an item: {other:?}"),
            })
            .collect()
    }

    #[test]
    fn file_lists_the_recent_checkouts_then_updates_and_the_command_line_tools() {
        let entries = file_entries(&[recent("/w/alpha", "alpha"), recent("/w/beta", "beta")]);
        assert_eq!(
            recent_items(&entries),
            [
                ("recent:/w/alpha".to_string(), "alpha".to_string(), true),
                ("recent:/w/beta".to_string(), "beta".to_string(), true),
            ]
        );
        assert_eq!(entries[1], Entry::Separator);
        assert_eq!(
            entries[2],
            item(crate::update::ID_CHECK, "Check for Updates…", true)
        );
        assert_eq!(
            entries[3],
            item(crate::cli::ID_INSTALL, "Install Command Line Tools…", true)
        );
        assert_eq!(entries[4], Entry::Separator);
        assert_eq!(entries.len(), 5);
    }

    #[test]
    fn with_no_recent_checkouts_open_recent_says_so_and_offers_nothing() {
        assert_eq!(
            recent_items(&file_entries(&[])),
            [(
                ID_NO_RECENT.to_string(),
                "No Recent Projects".to_string(),
                false
            )]
        );
    }

    #[test]
    fn a_recent_checkout_comes_back_from_its_menu_id() {
        let entries = file_entries(&[recent("C:\\w\\a & b", "a & b")]);
        let (id, label, _) = recent_items(&entries).remove(0);
        assert_eq!(label, "a && b");
        assert_eq!(recent_path(&id), Some("C:\\w\\a & b"));
        for none in [
            "recent:",
            ID_OPEN_RECENT,
            ID_NO_RECENT,
            crate::update::ID_CHECK,
            crate::cli::ID_INSTALL,
            "",
        ] {
            assert_eq!(recent_path(none), None, "{none}");
        }
    }

    #[test]
    fn a_menu_label_is_cut_cleaned_and_keeps_ampersands_literal() {
        assert_eq!(menu_label("Tom & Jerry"), "Tom && Jerry");
        assert_eq!(menu_label("a\nb"), "a b");
        assert_eq!(menu_label(&"n".repeat(100)).chars().count(), LABEL_MAX);
        assert_eq!(menu_label("  "), "(unnamed)");
    }

    #[test]
    fn open_recent_carries_the_path_alone() {
        let json = serde_json::to_string(&OpenRecent {
            path: "/p".to_string(),
        })
        .unwrap();
        assert_eq!(json, r#"{"path":"/p"}"#);
    }
}
