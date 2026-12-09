// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! The tray icon, its menu, and the badge for open blocking defects.
//!
//! The menu has five entries: Open Gantry (shows and focuses the window),
//! Recent (a submenu of the recent checkouts, each of which sends the page
//! `open-recent {path}`; the page opens it through open_recent, which
//! refuses a path the recent list does not hold), Check for Updates…
//! (update.rs's check, which never involves the page), Install Command
//! Line Tools… (cli.rs, which puts the gantry CLI inside the app on PATH)
//! and Quit.
//!
//! set_badge takes a count and a tooltip from the page. The tooltip is
//! plain text everywhere: control characters are stripped and it is cut at
//! TOOLTIP_MAX characters here, whatever the page sent. What each OS shows:
//!
//! - macOS: the count as the dock icon's badge, and the tooltip on the
//!   tray icon. 0 clears the badge.
//! - Windows: a small red overlay icon on the taskbar button, drawn here in
//!   code (no image file), and the tooltip on the tray icon. A Windows
//!   overlay carries no number; the tooltip says how many.
//! - Linux: the tray icon's title and, where the desktop supports it (the
//!   AppIndicator backend shows no tooltip), its tooltip. No dock badge.

use serde::Serialize;
use tauri::menu::{Menu, MenuItem, PredefinedMenuItem, Submenu};
use tauri::tray::TrayIconBuilder;
use tauri::{AppHandle, Emitter, Manager, Runtime};

use crate::recents::Recent;
use crate::{Desktop, Refusal};

/// The event a recent checkout chosen in the tray's menu sends the page.
pub const OPEN_RECENT: &str = "open-recent";

/// The most characters of tooltip kept.
pub const TOOLTIP_MAX: usize = 200;

/// The most characters of a recent checkout's name shown in the menu.
const LABEL_MAX: usize = 48;

const TRAY_ID: &str = "gantry";
const MAIN_WINDOW: &str = "main";
const ID_OPEN: &str = "open";
const ID_QUIT: &str = "quit";
const ID_RECENT: &str = "recent:";

/// What open-recent carries: the path of a recent checkout, as Rust listed it.
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct OpenRecent {
    pub path: String,
}

/// clean_tooltip is raw as plain text for a tooltip: control characters
/// (newlines and tabs among them) become spaces, runs of space become
/// one, and at most TOOLTIP_MAX characters are kept. Nothing is left that
/// is empty: an empty tooltip is "Gantry".
pub fn clean_tooltip(raw: &str) -> String {
    let flat: String = raw
        .chars()
        .map(|c| if c.is_control() { ' ' } else { c })
        .collect();
    let joined = flat.split_whitespace().collect::<Vec<_>>().join(" ");
    let cut: String = joined.chars().take(TOOLTIP_MAX).collect();
    if cut.is_empty() {
        "Gantry".to_string()
    } else {
        cut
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

/// recent_id is the menu id of a recent checkout.
fn recent_id(path: &str) -> String {
    format!("{ID_RECENT}{path}")
}

/// recent_path is the path a recent checkout's menu id carries.
fn recent_path(id: &str) -> Option<&str> {
    id.strip_prefix(ID_RECENT).filter(|p| !p.is_empty())
}

/// overlay_rgba is the Windows taskbar overlay: a red dot, SIZE pixels
/// square, with a soft edge and transparent corners.
#[cfg_attr(not(windows), allow(dead_code))]
pub fn overlay_rgba() -> (Vec<u8>, u32) {
    const SIZE: u32 = 16;
    let mut px = Vec::with_capacity((SIZE * SIZE * 4) as usize);
    let c = (SIZE as f32 - 1.0) / 2.0;
    for y in 0..SIZE {
        for x in 0..SIZE {
            let d = ((x as f32 - c).powi(2) + (y as f32 - c).powi(2)).sqrt();
            let alpha = (c + 1.0 - d).clamp(0.0, 1.0);
            px.extend_from_slice(&[0xd9, 0x2d, 0x20, (alpha * 255.0) as u8]);
        }
    }
    (px, SIZE)
}

fn show_window<R: Runtime>(app: &AppHandle<R>) {
    if let Some(w) = app.get_webview_window(MAIN_WINDOW) {
        // Failing to show or focus is not worth more than the menu doing nothing.
        let _ = w.unminimize();
        let _ = w.show();
        let _ = w.set_focus();
    }
}

fn menu<R: Runtime>(app: &AppHandle<R>, recents: &[Recent]) -> tauri::Result<Menu<R>> {
    let open = MenuItem::with_id(app, ID_OPEN, "Open Gantry", true, None::<&str>)?;
    let quit = MenuItem::with_id(app, ID_QUIT, "Quit", true, None::<&str>)?;
    let updates = MenuItem::with_id(
        app,
        crate::update::ID_CHECK,
        "Check for Updates…",
        true,
        None::<&str>,
    )?;
    let install_cli = MenuItem::with_id(
        app,
        crate::cli::ID_INSTALL,
        "Install Command Line Tools…",
        true,
        None::<&str>,
    )?;
    let recent = Submenu::with_id(app, "recent", "Recent", true)?;
    if recents.is_empty() {
        recent.append(&MenuItem::with_id(
            app,
            "none",
            "No recent projects",
            false,
            None::<&str>,
        )?)?;
    }
    for r in recents {
        recent.append(&MenuItem::with_id(
            app,
            recent_id(&r.path),
            menu_label(&r.name),
            true,
            None::<&str>,
        )?)?;
    }
    Menu::with_items(
        app,
        &[
            &open,
            &recent,
            &PredefinedMenuItem::separator(app)?,
            &updates,
            &install_cli,
            &PredefinedMenuItem::separator(app)?,
            &quit,
        ],
    )
}

fn recents_now<R: Runtime>(app: &AppHandle<R>) -> Vec<Recent> {
    app.try_state::<Desktop>()
        .map(|d| d.recents())
        .unwrap_or_default()
}

/// build puts the tray icon in the system tray, with the app's own icon.
pub fn build<R: Runtime>(app: &AppHandle<R>) -> tauri::Result<()> {
    let mut tray = TrayIconBuilder::with_id(TRAY_ID)
        .tooltip("Gantry")
        .menu(&menu(app, &recents_now(app))?)
        .show_menu_on_left_click(true)
        .on_menu_event(|app, event| {
            let id = event.id().as_ref();
            match id {
                ID_OPEN => show_window(app),
                ID_QUIT => app.exit(0),
                crate::update::ID_CHECK => crate::update::check(app, true),
                crate::cli::ID_INSTALL => crate::cli::install(app),
                _ => {
                    if let Some(path) = recent_path(id) {
                        show_window(app);
                        let payload = OpenRecent {
                            path: path.to_string(),
                        };
                        if let Err(e) = app.emit_to(MAIN_WINDOW, OPEN_RECENT, payload) {
                            eprintln!("gantry: could not emit {OPEN_RECENT}: {e}");
                        }
                    }
                }
            }
        });
    if let Some(icon) = app.default_window_icon() {
        tray = tray.icon(icon.clone());
    }
    tray.build(app)?;
    Ok(())
}

/// refresh_menu rebuilds the menu, so Recent shows the checkout just opened.
pub fn refresh_menu<R: Runtime>(app: &AppHandle<R>) {
    let Some(tray) = app.tray_by_id(TRAY_ID) else {
        return;
    };
    match menu(app, &recents_now(app)) {
        Ok(m) => {
            if let Err(e) = tray.set_menu(Some(m)) {
                eprintln!("gantry: could not update the tray menu: {e}");
            }
        }
        Err(e) => eprintln!("gantry: could not build the tray menu: {e}"),
    }
}

/// apply_badge puts count and tooltip where this OS shows them.
fn apply_badge<R: Runtime>(app: &AppHandle<R>, count: u32, tooltip: &str) -> tauri::Result<()> {
    if let Some(tray) = app.tray_by_id(TRAY_ID) {
        tray.set_tooltip(Some(tooltip))?;
        #[cfg(target_os = "linux")]
        tray.set_title(Some(tooltip))?;
    }
    let window = app.get_webview_window(MAIN_WINDOW);
    #[cfg(target_os = "macos")]
    if let Some(w) = &window {
        w.set_badge_count((count > 0).then_some(i64::from(count)))?;
    }
    #[cfg(windows)]
    if let Some(w) = &window {
        if count > 0 {
            let (rgba, size) = overlay_rgba();
            w.set_overlay_icon(Some(tauri::image::Image::new_owned(rgba, size, size)))?;
        } else {
            w.set_overlay_icon(None)?;
        }
    }
    #[cfg(not(any(target_os = "macos", windows)))]
    let _ = (&window, count);
    Ok(())
}

/// set_badge shows count (0 clears it) and tooltip, as plain text, on the
/// dock, taskbar and tray icons.
#[tauri::command]
pub async fn set_badge<R: Runtime>(
    app: AppHandle<R>,
    count: u32,
    tooltip: String,
) -> Result<(), Refusal> {
    apply_badge(&app, count, &clean_tooltip(&tooltip))
        .map_err(|e| Refusal::new("BadgeError", format!("The badge could not be set: {e}")))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_tooltip_is_plain_text_on_one_line() {
        assert_eq!(
            clean_tooltip("Gantry: 3\nopen\tblocking\u{0}\u{7f}\u{1b}[31m defects"),
            "Gantry: 3 open blocking [31m defects"
        );
        assert_eq!(clean_tooltip("  a   b  "), "a b");
    }

    #[test]
    fn a_tooltip_is_cut_by_characters_not_bytes() {
        let long = "é".repeat(TOOLTIP_MAX + 50);
        let cut = clean_tooltip(&long);
        assert_eq!(cut.chars().count(), TOOLTIP_MAX);
        assert!(cut.chars().all(|c| c == 'é'));
        assert_eq!(clean_tooltip(&"x".repeat(TOOLTIP_MAX)).len(), TOOLTIP_MAX);
    }

    #[test]
    fn an_empty_tooltip_is_the_apps_name() {
        assert_eq!(clean_tooltip(""), "Gantry");
        assert_eq!(clean_tooltip("\n\t\u{0}"), "Gantry");
    }

    #[test]
    fn markup_is_left_as_the_text_it_is() {
        assert_eq!(clean_tooltip("<b>2</b> & <i>x</i>"), "<b>2</b> & <i>x</i>");
    }

    #[test]
    fn a_menu_label_is_cut_cleaned_and_keeps_ampersands_literal() {
        assert_eq!(menu_label("Tom & Jerry"), "Tom && Jerry");
        assert_eq!(menu_label("a\nb"), "a b");
        assert_eq!(menu_label(&"n".repeat(100)).chars().count(), LABEL_MAX);
        assert_eq!(menu_label("  "), "(unnamed)");
    }

    #[test]
    fn a_recent_checkout_comes_back_from_its_menu_id() {
        let id = recent_id("/some/where");
        assert_eq!(recent_path(&id), Some("/some/where"));
        assert_eq!(recent_path("recent:"), None);
        assert_eq!(recent_path(ID_OPEN), None);
        assert_eq!(recent_path(ID_QUIT), None);
    }

    #[test]
    fn the_overlay_is_a_red_dot_with_clear_corners() {
        let (px, size) = overlay_rgba();
        assert_eq!(px.len(), (size * size * 4) as usize);
        let at = |x: u32, y: u32| &px[((y * size + x) * 4) as usize..][..4];
        assert_eq!(at(0, 0)[3], 0);
        let mid = at(size / 2, size / 2);
        assert_eq!(mid[3], 255);
        assert!(mid[0] > mid[1] && mid[0] > mid[2]);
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
