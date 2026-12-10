// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! The badge for open blocking defects. (The app has no tray icon: the
//! controls it once held are in the File menu, menu.rs.)
//!
//! set_badge takes a count and a tooltip from the page. The tooltip is
//! plain text everywhere: control characters are stripped and it is cut at
//! TOOLTIP_MAX characters here, whatever the page sent. What each OS shows:
//!
//! - macOS: the count as the dock icon's badge. 0 clears the badge.
//! - Windows: a small red overlay icon on the taskbar button, drawn here in
//!   code (no image file). An overlay carries no number, so while the count
//!   is above 0 the tooltip is also the window's title, which says how many.
//! - Linux: no dock badge; the tooltip is the window's title, as on Windows.
//!
//! On Windows and Linux the title goes back to "Gantry" at 0.

use tauri::{AppHandle, Manager, Runtime};

use crate::Refusal;

/// The most characters of tooltip kept.
pub const TOOLTIP_MAX: usize = 200;

const MAIN_WINDOW: &str = "main";

/// The window's title when there is no count to show.
#[cfg_attr(target_os = "macos", allow(dead_code))]
const TITLE: &str = "Gantry";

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

/// apply_badge puts count and tooltip where this OS shows them.
fn apply_badge<R: Runtime>(app: &AppHandle<R>, count: u32, tooltip: &str) -> tauri::Result<()> {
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
    #[cfg(not(target_os = "macos"))]
    if let Some(w) = &window {
        w.set_title(if count > 0 { tooltip } else { TITLE })?;
    }
    #[cfg(target_os = "macos")]
    let _ = tooltip;
    Ok(())
}

/// set_badge shows count (0 clears it) and tooltip, as plain text, on the
/// dock or taskbar icon, and on Windows and Linux in the window title.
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
    fn the_overlay_is_a_red_dot_with_clear_corners() {
        let (px, size) = overlay_rgba();
        assert_eq!(px.len(), (size * size * 4) as usize);
        let at = |x: u32, y: u32| &px[((y * size + x) * 4) as usize..][..4];
        assert_eq!(at(0, 0)[3], 0);
        let mid = at(size / 2, size / 2);
        assert_eq!(mid[3], 255);
        assert!(mid[0] > mid[1] && mid[0] > mid[2]);
    }
}
