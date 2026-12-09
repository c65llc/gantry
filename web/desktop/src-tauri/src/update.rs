// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! Updates (tauri-plugin-updater). At launch, and from the tray menu's
//! Check for Updates…, the app reads the newest release's `latest.json` on GitHub
//! (tauri.conf.json's `plugins.updater.endpoints`). If it names a newer
//! version, a native dialog asks before anything is downloaded; on yes, the
//! update is downloaded, its signature checked against the public key in
//! tauri.conf.json (bound to the version it announces:
//! `requireSignedVersion`), installed, and the app restarts. Nothing is
//! installed unasked and nothing unsigned is installed.
//!
//! The page has no part in it: no command, event or permission. Rust makes
//! the request, shows the dialogs and runs the installer, which on Windows
//! is the release's own NSIS setup and on macOS and Linux a swap of the
//! .app or the AppImage in place.
//!
//! A development build (version 0.0.0…), a Linux build that is not the
//! AppImage (only the AppImage can replace itself), and, at launch only,
//! a run with GANTRY_NO_UPDATE_CHECK set (to anything but 0 or empty)
//! do not check.

use std::ffi::OsString;
use std::sync::atomic::{AtomicBool, Ordering};

use tauri::{AppHandle, Runtime};
use tauri_plugin_dialog::{DialogExt, MessageDialogButtons, MessageDialogKind};
use tauri_plugin_updater::UpdaterExt;

/// The menu entry the tray menu's Check for Updates….
pub const ID_CHECK: &str = "check-updates";

/// The environment variable that turns off the check at launch.
pub const OPT_OUT: &str = "GANTRY_NO_UPDATE_CHECK";

/// Set while a check, its question or its install is under way, so a second
/// check (the tray menu while the launch check runs) never asks twice.
static BUSY: AtomicBool = AtomicBool::new(false);

/// Why this run does not check for updates.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Skip {
    /// A development build: it has no release to update from.
    Dev,
    /// Linux, but not the AppImage, which is the only bundle that updates itself.
    NotAppImage,
    /// The launch check, with OPT_OUT set.
    OptedOut,
}

impl Skip {
    /// What the menu's check says when this run does not check.
    pub fn message(self) -> &'static str {
        match self {
            Skip::Dev => "This is a development build of Gantry, which does not update itself.",
            Skip::NotAppImage => {
                "Only the AppImage of Gantry updates itself. Download the newest release from GitHub."
            }
            Skip::OptedOut => "Checking for updates is turned off.",
        }
    }
}

/// opted_out is whether OPT_OUT's value turns the launch check off: set,
/// and neither empty nor 0.
pub fn opted_out(value: Option<OsString>) -> bool {
    value.is_some_and(|v| !v.is_empty() && v != "0")
}

/// skip is why a run of version on os (as std::env::consts::OS names it)
/// does not check, if it does not. appimage is whether it runs as an
/// AppImage (APPIMAGE is set), manual whether the user asked from the menu.
pub fn skip(
    version: &str,
    os: &str,
    appimage: bool,
    opted_out: bool,
    manual: bool,
) -> Option<Skip> {
    if version.starts_with("0.0.0") {
        return Some(Skip::Dev);
    }
    if os == "linux" && !appimage {
        return Some(Skip::NotAppImage);
    }
    if opted_out && !manual {
        return Some(Skip::OptedOut);
    }
    None
}

/// offer is the question asked when version is out and current runs.
pub fn offer(version: &str, current: &str) -> String {
    format!(
        "Gantry {version} is available. You have {current}.\n\n\
         Install it now? Gantry closes to install it and opens again when it is done."
    )
}

fn tell<R: Runtime>(app: &AppHandle<R>, kind: MessageDialogKind, text: impl Into<String>) {
    app.dialog()
        .message(text)
        .title("Gantry")
        .kind(kind)
        .show(|_| {});
}

fn done() {
    BUSY.store(false, Ordering::SeqCst);
}

/// check looks for an update without waiting for it. manual is whether the
/// user asked (the menu): only then does it say there is none, or why it
/// could not look. At launch, a failure is only logged.
pub fn check<R: Runtime>(app: &AppHandle<R>, manual: bool) {
    let current = app.package_info().version.to_string();
    if let Some(why) = skip(
        &current,
        std::env::consts::OS,
        std::env::var_os("APPIMAGE").is_some(),
        opted_out(std::env::var_os(OPT_OUT)),
        manual,
    ) {
        if manual {
            tell(app, MessageDialogKind::Info, why.message());
        }
        return;
    }
    if BUSY.swap(true, Ordering::SeqCst) {
        return;
    }
    let app = app.clone();
    tauri::async_runtime::spawn(async move {
        let found = match app.updater() {
            Ok(updater) => updater.check().await,
            Err(e) => Err(e),
        };
        match found {
            Ok(Some(update)) => ask(app, update, current),
            Ok(None) => {
                done();
                if manual {
                    tell(
                        &app,
                        MessageDialogKind::Info,
                        format!("You have the newest Gantry, {current}."),
                    );
                }
            }
            Err(e) => {
                done();
                eprintln!("gantry: could not check for updates: {e}");
                if manual {
                    tell(
                        &app,
                        MessageDialogKind::Warning,
                        format!("Could not check for updates: {e}"),
                    );
                }
            }
        }
    });
}

fn ask<R: Runtime>(app: AppHandle<R>, update: tauri_plugin_updater::Update, current: String) {
    app.dialog()
        .message(offer(&update.version, &current))
        .title("Update Gantry")
        .kind(MessageDialogKind::Info)
        .buttons(MessageDialogButtons::OkCancelCustom(
            "Install and Restart".to_string(),
            "Later".to_string(),
        ))
        .show(move |yes| {
            if !yes {
                done();
                return;
            }
            tauri::async_runtime::spawn(async move {
                // On Windows this runs the setup and the app exits here.
                match update.download_and_install(|_, _| {}, || {}).await {
                    Ok(()) => app.restart(),
                    Err(e) => {
                        done();
                        eprintln!("gantry: could not install the update: {e}");
                        tell(
                            &app,
                            MessageDialogKind::Error,
                            format!("Could not install the update: {e}"),
                        );
                    }
                }
            });
        });
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_development_build_never_checks() {
        for v in ["0.0.0-dev", "0.0.0"] {
            for manual in [false, true] {
                assert_eq!(
                    skip(v, "macos", false, false, manual),
                    Some(Skip::Dev),
                    "{v}"
                );
            }
        }
    }

    #[test]
    fn on_linux_only_the_appimage_checks() {
        assert_eq!(
            skip("0.7.0", "linux", false, false, true),
            Some(Skip::NotAppImage)
        );
        assert_eq!(skip("0.7.0", "linux", true, false, true), None);
        assert_eq!(skip("0.7.0", "macos", false, false, false), None);
        assert_eq!(skip("0.7.0", "windows", false, false, false), None);
    }

    #[test]
    fn opting_out_stops_the_launch_check_but_not_the_menus() {
        assert_eq!(
            skip("0.7.0", "windows", false, true, false),
            Some(Skip::OptedOut)
        );
        assert_eq!(skip("0.7.0", "windows", false, true, true), None);
    }

    #[test]
    fn the_opt_out_is_any_value_but_empty_or_zero() {
        assert!(!opted_out(None));
        assert!(!opted_out(Some(OsString::from(""))));
        assert!(!opted_out(Some(OsString::from("0"))));
        assert!(opted_out(Some(OsString::from("1"))));
        assert!(opted_out(Some(OsString::from("yes"))));
    }

    #[test]
    fn the_offer_names_both_versions() {
        let text = offer("0.8.0", "0.7.1");
        assert!(
            text.starts_with("Gantry 0.8.0 is available. You have 0.7.1."),
            "{text}"
        );
    }
}
