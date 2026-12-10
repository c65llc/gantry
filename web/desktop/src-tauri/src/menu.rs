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
//! - **Close Project** (Shift+Cmd/Ctrl+W) sends the page `menu-close`,
//!   which goes back to the start screen, as the project menu's Close
//!   Project does (@ruling:chrome-brand-on-start-only);
//! - **Check for Updates…** runs update.rs's check, which never involves
//!   the page;
//! - **Install Command Line Tools…** runs cli.rs's install, which puts the
//!   `gantry` CLI inside the app on PATH, and never involves the page.
//!
//! The menu is rebuilt (refresh) whenever the recent list may have changed.
//! Quit is where each OS keeps it: the Gantry menu on macOS, File elsewhere.
//!
//! The About item (in the app menu on macOS, in Help elsewhere) is Tauri's
//! native About panel, given the version, copyright, license and website
//! (about_metadata): the version is there, and nowhere in the window
//! (@ruling:chrome-version-in-about).

use serde::Serialize;
use tauri::menu::{
    AboutMetadata, IsMenuItem, Menu, MenuItem, MenuItemKind, PredefinedMenuItem, Submenu,
};
use tauri::{AppHandle, Emitter, Manager, Runtime};

use crate::recents::Recent;
use crate::Desktop;

/// The event a recent checkout chosen in Open Recent sends the page.
pub const OPEN_RECENT: &str = "open-recent";

/// The event File → Close Project sends the page.
pub const MENU_CLOSE: &str = "menu-close";

/// The About panel's website and copyright.
pub const WEBSITE: &str = "https://gantry.uijig.com";
pub const SOURCE: &str = "https://github.com/c65llc/gantry";
pub const COPYRIGHT: &str = "© 2026 C65 LLC";
pub const LICENSE: &str = "AGPL-3.0-only";

/// The window the page is in.
const MAIN_WINDOW: &str = "main";

const ID_OPEN_RECENT: &str = "open-recent";
const ID_NO_RECENT: &str = "no-recent";
const ID_RECENT: &str = "recent:";
const ID_CLOSE_PROJECT: &str = "close-project";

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
        accelerator: Option<&'static str>,
    },
    Submenu {
        id: String,
        label: String,
        items: Vec<Entry>,
    },
    Separator,
}

fn item(id: &str, label: &str, enabled: bool, accelerator: Option<&'static str>) -> Entry {
    Entry::Item {
        id: id.to_string(),
        label: label.to_string(),
        enabled,
        accelerator,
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
/// disabled line saying there are none), Close Project, a separator, Check
/// for Updates…, Install Command Line Tools…, and a separator.
pub fn file_entries(recents: &[Recent]) -> Vec<Entry> {
    let mut list: Vec<Entry> = recents
        .iter()
        .map(|r| item(&recent_id(&r.path), &menu_label(&r.name), true, None))
        .collect();
    if list.is_empty() {
        list.push(item(ID_NO_RECENT, "No Recent Projects", false, None));
    }
    vec![
        Entry::Submenu {
            id: ID_OPEN_RECENT.to_string(),
            label: "Open Recent".to_string(),
            items: list,
        },
        item(
            ID_CLOSE_PROJECT,
            "Close Project",
            true,
            Some("Shift+CmdOrCtrl+W"),
        ),
        Entry::Separator,
        item(crate::update::ID_CHECK, "Check for Updates…", true, None),
        item(
            crate::cli::ID_INSTALL,
            "Install Command Line Tools…",
            true,
            None,
        ),
        Entry::Separator,
    ]
}

/// make is entry built by Tauri.
fn make<R: Runtime>(app: &AppHandle<R>, entry: &Entry) -> tauri::Result<Box<dyn IsMenuItem<R>>> {
    Ok(match entry {
        Entry::Item {
            id,
            label,
            enabled,
            accelerator,
        } => Box::new(MenuItem::with_id(
            app,
            id.as_str(),
            label,
            *enabled,
            *accelerator,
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

/// about_metadata is what the native About panel shows: the app's name and
/// version, the copyright, the license and the website, with the source's
/// address as the comment.
pub fn about_metadata(name: &str, version: &str) -> AboutMetadata<'static> {
    AboutMetadata {
        name: Some(name.to_string()),
        version: Some(version.to_string()),
        short_version: about_build(),
        copyright: Some(COPYRIGHT.to_string()),
        license: Some(LICENSE.to_string()),
        website: Some(WEBSITE.to_string()),
        website_label: Some("gantry.uijig.com".to_string()),
        comments: Some(format!(
            "Design decisions and defects, as plain files.\nSource: {SOURCE}"
        )),
        credits: Some(format!("Source: {SOURCE}")),
        ..Default::default()
    }
}

/// about_build is the About panel's build, shown in brackets after the
/// version. macOS reads it from the bundle's CFBundleVersion when it is not
/// given, which Tauri sets to the version itself, so the panel said the
/// version twice ("1.2.3 (1.2.3)"); an empty build shows none. Elsewhere
/// muda puts any build in brackets after the version, so there is none.
fn about_build() -> Option<String> {
    cfg!(target_os = "macos").then(String::new)
}

/// is_about reports whether a predefined item labelled text is Tauri's About.
pub fn is_about(text: &str) -> bool {
    text.starts_with("About")
}

/// with_about puts an About with about_metadata in place of Tauri's own
/// (whose panel has no license or website), wherever Tauri's menu put it:
/// the app menu on macOS, Help elsewhere.
fn with_about<R: Runtime>(app: &AppHandle<R>, menu: &Menu<R>) -> tauri::Result<()> {
    let info = app.package_info();
    let meta = about_metadata(&info.name, &info.version.to_string());
    for kind in menu.items()? {
        let Some(sub) = kind.as_submenu() else {
            continue;
        };
        for (at, item) in sub.items()?.iter().enumerate() {
            if let MenuItemKind::Predefined(p) = item {
                if is_about(&p.text()?) {
                    sub.remove(p)?;
                    let ours = PredefinedMenuItem::about(app, None, Some(meta))?;
                    return sub.insert(&ours, at);
                }
            }
        }
    }
    Ok(())
}

/// build is Tauri's standard menu, its About given about_metadata, with
/// file_entries at the top of File.
pub fn build<R: Runtime>(app: &AppHandle<R>, recents: &[Recent]) -> tauri::Result<Menu<R>> {
    let menu = Menu::default(app)?;
    with_about(app, &menu)?;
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
/// update::check, Install Command Line Tools… cli::install, Close Project
/// sends the page menu-close, and a recent checkout is sent to the page as
/// open-recent.
pub fn on_event<R: Runtime>(app: &AppHandle<R>, id: &str) {
    if id == ID_CLOSE_PROJECT {
        if let Err(e) = app.emit_to(MAIN_WINDOW, MENU_CLOSE, ()) {
            eprintln!("gantry: could not emit {MENU_CLOSE}: {e}");
        }
        return;
    }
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
                Entry::Item {
                    id, label, enabled, ..
                } => (id.clone(), label.clone(), *enabled),
                other => panic!("not an item: {other:?}"),
            })
            .collect()
    }

    #[test]
    fn file_lists_the_recent_checkouts_close_project_then_updates_and_the_command_line_tools() {
        let entries = file_entries(&[recent("/w/alpha", "alpha"), recent("/w/beta", "beta")]);
        assert_eq!(
            recent_items(&entries),
            [
                ("recent:/w/alpha".to_string(), "alpha".to_string(), true),
                ("recent:/w/beta".to_string(), "beta".to_string(), true),
            ]
        );
        assert_eq!(
            entries[1],
            item(
                ID_CLOSE_PROJECT,
                "Close Project",
                true,
                Some("Shift+CmdOrCtrl+W")
            )
        );
        assert_eq!(entries[2], Entry::Separator);
        assert_eq!(
            entries[3],
            item(crate::update::ID_CHECK, "Check for Updates…", true, None)
        );
        assert_eq!(
            entries[4],
            item(
                crate::cli::ID_INSTALL,
                "Install Command Line Tools…",
                true,
                None
            )
        );
        assert_eq!(entries[5], Entry::Separator);
        assert_eq!(entries.len(), 6);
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
            ID_CLOSE_PROJECT,
            crate::update::ID_CHECK,
            crate::cli::ID_INSTALL,
            "",
        ] {
            assert_eq!(recent_path(none), None, "{none}");
        }
    }

    /// Close Project goes back to the start screen: the page closes the
    /// project on menu-close, and no recent checkout opens.
    #[test]
    fn close_project_sends_the_page_menu_close() {
        assert_eq!(MENU_CLOSE, "menu-close");
        assert_eq!(recent_path(ID_CLOSE_PROJECT), None);
    }

    /// The version is in About, with the copyright, license and website.
    #[test]
    fn about_shows_the_version_copyright_license_and_website() {
        let meta = about_metadata("Gantry", "1.2.3");
        assert_eq!(meta.name.as_deref(), Some("Gantry"));
        assert_eq!(meta.version.as_deref(), Some("1.2.3"));
        // The version once: no build after it, on macOS an empty one.
        let build = meta.short_version.clone();
        if cfg!(target_os = "macos") {
            assert_eq!(build.as_deref(), Some(""));
        } else {
            assert_eq!(build, None);
        }
        assert_eq!(meta.copyright.as_deref(), Some("© 2026 C65 LLC"));
        assert_eq!(meta.license.as_deref(), Some("AGPL-3.0-only"));
        assert_eq!(meta.website.as_deref(), Some("https://gantry.uijig.com"));
        assert!(meta.comments.unwrap().contains(SOURCE));
        assert!(is_about("About Gantry"));
        assert!(!is_about("Quit Gantry"));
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
