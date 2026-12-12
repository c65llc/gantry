// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! Updates (tauri-plugin-updater). At launch, and from the File menu's
//! Check for Updates…, the app reads the newest release's `latest.json` on
//! GitHub (tauri.conf.json's `plugins.updater.endpoints`). If it names a newer
//! version, a native dialog asks before anything is downloaded; on yes, the
//! update is downloaded and its signature checked against the public key in
//! tauri.conf.json (bound to the version it announces:
//! `requireSignedVersion`). A second dialog then asks to restart, saying to
//! save any unsaved work first, as quitting would; only on yes is it
//! installed and the app restarted. So nothing is installed unasked, nothing
//! unsigned is installed, and the app never closes while the user may still
//! be typing in it. The check gives up after CHECK_TIMEOUT and the download
//! after DOWNLOAD_TIMEOUT, so a stalled connection ends in an error, not a
//! check that never finishes. A download whose connection fails or breaks
//! off part way (reqwest says "error decoding response body") is tried
//! again, up to DOWNLOAD_TRIES times, before the user is told; what they are
//! told names the cause beneath that message (explain), such as a reset
//! connection or a timeout.
//!
//! An update replaces the app where it is, so before offering one the app
//! checks it can (relocate::here). macOS runs an app that was opened from
//! where it was downloaded, instead of from Applications, as a read-only
//! copy (App Translocation), and an app opened inside its disk image is
//! read-only too; in both cases the app says so and offers to move itself
//! to Applications and reopen from there, where the update is offered
//! again. A folder the user cannot write to is named, with what to do. Only
//! a failure to reach GitHub is put down to the internet connection.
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
use std::path::PathBuf;
use std::sync::atomic::{AtomicBool, Ordering};
use std::time::Duration;

use tauri::{AppHandle, Runtime};
use tauri_plugin_dialog::{DialogExt, MessageDialogButtons, MessageDialogKind};
use tauri_plugin_updater::UpdaterExt;

use crate::relocate::{self, Place};

/// The File menu entry Check for Updates….
pub const ID_CHECK: &str = "check-updates";

/// The app's name, as the dialogs say it.
const APP: &str = "Gantry";

/// Where the user checks again, as the dialogs say it.
const CHECK_AGAIN: &str = "the File menu's Check for Updates…";

/// Where every release can be downloaded by hand.
const RELEASES: &str = "https://github.com/c65llc/gantry/releases";

/// How long reading latest.json may take.
const CHECK_TIMEOUT: Duration = Duration::from_secs(30);

/// How long downloading the update may take.
const DOWNLOAD_TIMEOUT: Duration = Duration::from_secs(15 * 60);

/// How many times the download is tried before the user is told it failed.
const DOWNLOAD_TRIES: u32 = 3;

/// How long to wait before trying the download again.
const RETRY_PAUSE: Duration = Duration::from_secs(2);

/// The environment variable that turns off the check at launch.
pub const OPT_OUT: &str = "GANTRY_NO_UPDATE_CHECK";

/// Set while a check, its question or its install is under way, so a second
/// check (the menu while the launch check runs) never asks twice.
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
        "{APP} {version} is available. You have {current}.\n\n\
         Download it now? {APP} asks again before it closes to install it."
    )
}

/// ready is the question asked once version is downloaded and verified.
pub fn ready(version: &str) -> String {
    format!(
        "{APP} {version} is downloaded and ready to install.\n\n\
         Save any unsaved work first: {APP} closes to install it, as when you \
         quit, and opens again when it is done."
    )
}

/// failed is what a dialog says when doing (\"check for updates\", ...)
/// failed with error: what failed, why, and what to do next. network is
/// whether it failed reaching GitHub: only then is the connection blamed.
pub fn failed(doing: &str, error: &str, network: bool) -> String {
    let next = if network {
        "Check your internet connection and try again"
    } else {
        "Try again"
    };
    format!(
        "Could not {doing}: {error}\n\n\
         {next} from {CHECK_AGAIN}, or download the newest release from {RELEASES}."
    )
}

/// stuck is what a dialog says when version is out but the app, at place,
/// cannot replace itself there.
pub fn stuck(version: &str, place: &Place) -> String {
    let why = match place {
        Place::Translocated => format!(
            "macOS is running a temporary, read-only copy of {APP} because it \
             was opened from where it was downloaded, not from the Applications \
             folder."
        ),
        Place::DiskImage => {
            format!("{APP} is running from its disk image, which is read-only.")
        }
        Place::ReadOnly(dir) => {
            return format!(
                "{APP} {version} is available, but {APP} cannot update itself: \
                 it is in {}, where you cannot make changes.\n\n\
                 Move {APP} to a folder you can change, or download the newest \
                 release from {RELEASES}.",
                dir.display()
            )
        }
        Place::Writable => return format!("{APP} {version} is available."),
    };
    format!(
        "{APP} {version} is available, but {APP} cannot update itself where it \
         is running now. {why}\n\n\
         Move {APP} to Applications and open it again? It offers the update \
         again from there."
    )
}

/// moved is the question asked once the app has been copied to dest.
pub fn moved(dest: &std::path::Path) -> String {
    format!(
        "{APP} is now in {}.\n\n\
         Save any unsaved work first: {APP} closes and opens again from there, \
         and then offers the update. Choose Later to quit and open it from \
         there yourself.",
        dest.parent().unwrap_or(dest).display()
    )
}

/// move_failed is what a dialog says when moving the app to Applications
/// failed with error.
pub fn move_failed(error: &str) -> String {
    format!(
        "Could not move {APP} to Applications: {error}\n\n\
         Quit {APP}. In Finder, drag it into the Applications folder, open it \
         from there, and try again from {CHECK_AGAIN}."
    )
}

/// explain is error followed by the causes beneath it, each said once, as
/// "error: cause: cause". reqwest's own message says only where a request
/// failed ("error decoding response body" for any break while reading the
/// download); its causes say why.
pub fn explain(error: &(dyn std::error::Error + 'static)) -> String {
    let mut text = error.to_string();
    let mut cause = error.source();
    while let Some(e) = cause {
        let said = e.to_string();
        if !said.is_empty() && !text.contains(&said) {
            text.push_str(": ");
            text.push_str(&said);
        }
        cause = e.source();
    }
    text
}

/// retryable is whether a download that failed with error may work if
/// tried again: its connection failed or broke off. A refused request, a
/// bad signature or the whole DOWNLOAD_TIMEOUT running out is not tried
/// again.
fn retryable(error: &tauri_plugin_updater::Error) -> bool {
    matches!(error, tauri_plugin_updater::Error::Reqwest(e) if !e.is_timeout())
}

/// network is whether error came from reaching GitHub (a failed or refused
/// request), not from the update itself or installing it.
fn network(error: &tauri_plugin_updater::Error) -> bool {
    matches!(
        error,
        tauri_plugin_updater::Error::Reqwest(_) | tauri_plugin_updater::Error::Network(_)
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
        let found = match app.updater_builder().timeout(CHECK_TIMEOUT).build() {
            Ok(updater) => updater.check().await,
            Err(e) => Err(e),
        };
        match found {
            Ok(Some(update)) => match relocate::here() {
                Some((bundle, place)) if place != Place::Writable => {
                    cannot_update(app, &update.version, bundle, place)
                }
                _ => ask(app, update, current),
            },
            Ok(None) => {
                done();
                if manual {
                    tell(
                        &app,
                        MessageDialogKind::Info,
                        format!("You have the newest {APP}, {current}."),
                    );
                }
            }
            Err(e) => {
                done();
                eprintln!("{}: could not check for updates: {e}", APP.to_lowercase());
                if manual {
                    tell(
                        &app,
                        MessageDialogKind::Warning,
                        failed("check for updates", &explain(&e), network(&e)),
                    );
                }
            }
        }
    });
}

fn ask<R: Runtime>(app: AppHandle<R>, mut update: tauri_plugin_updater::Update, current: String) {
    app.dialog()
        .message(offer(&update.version, &current))
        .title(format!("Update {APP}"))
        .kind(MessageDialogKind::Info)
        .buttons(MessageDialogButtons::OkCancelCustom(
            "Download".to_string(),
            "Later".to_string(),
        ))
        .show(move |yes| {
            if !yes {
                done();
                return;
            }
            update.timeout = Some(DOWNLOAD_TIMEOUT);
            tauri::async_runtime::spawn(async move {
                // download checks the signature: what it returns is verified.
                let mut tries = 1;
                let downloaded = loop {
                    match update.download(|_, _| {}, || {}).await {
                        Err(e) if tries < DOWNLOAD_TRIES && retryable(&e) => {
                            eprintln!(
                                "{}: download {tries} of {DOWNLOAD_TRIES} failed, trying again: {}",
                                APP.to_lowercase(),
                                explain(&e)
                            );
                            tries += 1;
                            let _ = tauri::async_runtime::spawn_blocking(|| {
                                std::thread::sleep(RETRY_PAUSE)
                            })
                            .await;
                        }
                        other => break other,
                    }
                };
                match downloaded {
                    Ok(bytes) => restart(app, update, bytes),
                    Err(e) => fail(&app, "download the update", &explain(&e), network(&e)),
                }
            });
        });
}

fn restart<R: Runtime>(app: AppHandle<R>, update: tauri_plugin_updater::Update, bytes: Vec<u8>) {
    app.dialog()
        .message(ready(&update.version))
        .title(format!("Update {APP}"))
        .kind(MessageDialogKind::Info)
        .buttons(MessageDialogButtons::OkCancelCustom(
            "Restart Now".to_string(),
            "Later".to_string(),
        ))
        .show(move |yes| {
            if !yes {
                done();
                return;
            }
            // On Windows this runs the setup and the app exits here.
            match update.install(bytes) {
                Ok(()) => app.restart(),
                Err(e) => fail(&app, "install the update", &explain(&e), false),
            }
        });
}

fn fail<R: Runtime>(app: &AppHandle<R>, doing: &str, error: &str, network: bool) {
    done();
    eprintln!("{}: could not {doing}: {error}", APP.to_lowercase());
    tell(app, MessageDialogKind::Error, failed(doing, error, network));
}

/// cannot_update says version is out but the app at bundle cannot replace
/// itself where it is (place), and, where moving it fixes that, offers to
/// move it to Applications and reopen it from there.
fn cannot_update<R: Runtime>(app: AppHandle<R>, version: &str, bundle: PathBuf, place: Place) {
    eprintln!(
        "{}: {version} is out, but {} cannot be replaced: {place:?}",
        APP.to_lowercase(),
        bundle.display()
    );
    if !(cfg!(target_os = "macos") && place.can_move()) {
        done();
        tell(&app, MessageDialogKind::Warning, stuck(version, &place));
        return;
    }
    app.dialog()
        .message(stuck(version, &place))
        .title(format!("Update {APP}"))
        .kind(MessageDialogKind::Warning)
        .buttons(MessageDialogButtons::OkCancelCustom(
            "Move to Applications".to_string(),
            "Later".to_string(),
        ))
        .show(move |yes| {
            if !yes {
                done();
                return;
            }
            tauri::async_runtime::spawn(async move {
                let moved = tauri::async_runtime::spawn_blocking(move || {
                    relocate::move_to_applications(&bundle)
                })
                .await
                .unwrap_or_else(|e| Err(e.to_string()));
                match moved {
                    Ok(dest) => reopen(app, dest),
                    Err(e) => {
                        done();
                        eprintln!(
                            "{}: could not move to Applications: {e}",
                            APP.to_lowercase()
                        );
                        tell(&app, MessageDialogKind::Error, move_failed(&e));
                    }
                }
            });
        });
}

/// reopen asks, once the app has been copied to dest, before it closes and
/// opens that copy: the app stayed usable during the copy, so it says to
/// save first, as restarting for an update does.
fn reopen<R: Runtime>(app: AppHandle<R>, dest: PathBuf) {
    app.dialog()
        .message(moved(&dest))
        .title(format!("Update {APP}"))
        .kind(MessageDialogKind::Info)
        .buttons(MessageDialogButtons::OkCancelCustom(
            "Restart Now".to_string(),
            "Later".to_string(),
        ))
        .show(move |yes| {
            done();
            if !yes {
                return;
            }
            match relocate::reopen(&dest, std::process::id()) {
                Ok(()) => app.exit(0),
                Err(e) => tell(
                    &app,
                    MessageDialogKind::Error,
                    move_failed(&format!("could not open {}: {e}", dest.display())),
                ),
            }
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
    fn restarting_says_to_save_first() {
        let text = ready("0.8.0");
        assert!(text.starts_with("Gantry 0.8.0 is downloaded"), "{text}");
        assert!(text.contains("Save any unsaved work first"), "{text}");
    }

    #[test]
    fn a_failure_says_what_failed_why_and_what_to_do() {
        let text = failed("download the update", "timed out", true);
        assert!(
            text.starts_with("Could not download the update: timed out"),
            "{text}"
        );
        assert!(text.contains("Check your internet connection"), "{text}");
        assert!(
            text.contains(&format!("try again from {CHECK_AGAIN}")),
            "{text}"
        );
        assert!(text.contains(RELEASES), "{text}");
    }

    #[test]
    fn only_a_network_failure_blames_the_connection() {
        let text = failed(
            "install the update",
            "Read-only file system (os error 30)",
            false,
        );
        assert!(!text.contains("internet"), "{text}");
        assert!(
            text.contains(&format!("Try again from {CHECK_AGAIN}")),
            "{text}"
        );
        assert!(network(&tauri_plugin_updater::Error::Network("404".into())));
        let io = std::io::Error::new(std::io::ErrorKind::ReadOnlyFilesystem, "read-only");
        assert!(!network(&tauri_plugin_updater::Error::Io(io)));
    }

    #[test]
    fn a_translocated_app_is_told_why_and_offered_the_move() {
        let text = stuck("0.23.0", &Place::Translocated);
        assert!(
            text.starts_with("Gantry 0.23.0 is available, but Gantry cannot update itself"),
            "{text}"
        );
        assert!(
            text.contains("opened from where it was downloaded"),
            "{text}"
        );
        assert!(text.contains("Move Gantry to Applications"), "{text}");
        assert!(!text.contains("internet"), "{text}");
        let text = stuck("0.23.0", &Place::DiskImage);
        assert!(text.contains("disk image"), "{text}");
        assert!(text.contains("Move Gantry to Applications"), "{text}");
    }

    #[test]
    fn a_read_only_folder_is_named() {
        let text = stuck("0.23.0", &Place::ReadOnly(PathBuf::from("/Applications")));
        assert!(text.contains("it is in /Applications"), "{text}");
        assert!(text.contains(RELEASES), "{text}");
        assert!(!text.contains("open it again"), "{text}");
    }

    #[test]
    fn after_the_move_it_says_to_save_before_it_reopens() {
        let text = moved(std::path::Path::new("/Applications/Gantry.app"));
        assert!(
            text.starts_with("Gantry is now in /Applications."),
            "{text}"
        );
        assert!(text.contains("Save any unsaved work first"), "{text}");
    }

    #[test]
    fn a_failed_move_says_how_to_move_it_by_hand() {
        let text = move_failed("Operation not permitted");
        assert!(
            text.starts_with("Could not move Gantry to Applications: Operation not permitted"),
            "{text}"
        );
        assert!(
            text.contains("drag it into the Applications folder"),
            "{text}"
        );
    }

    #[derive(Debug)]
    struct Cause(&'static str, Option<Box<Cause>>);

    impl std::fmt::Display for Cause {
        fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
            f.write_str(self.0)
        }
    }

    impl std::error::Error for Cause {
        fn source(&self) -> Option<&(dyn std::error::Error + 'static)> {
            self.1.as_deref().map(|c| c as _)
        }
    }

    #[test]
    fn an_error_is_explained_by_its_causes_each_said_once() {
        let error = Cause(
            "error decoding response body",
            Some(Box::new(Cause(
                "request or response body error",
                Some(Box::new(Cause("connection reset by peer", None))),
            ))),
        );
        assert_eq!(
            explain(&error),
            "error decoding response body: request or response body error: connection reset by peer"
        );
        let repeated = Cause("timed out", Some(Box::new(Cause("timed out", None))));
        assert_eq!(explain(&repeated), "timed out");
        assert_eq!(explain(&Cause("plain", None)), "plain");
    }

    #[test]
    fn only_a_broken_connection_is_tried_again() {
        let refused =
            tauri_plugin_updater::Error::Network("Download request failed with status: 404".into());
        assert!(!retryable(&refused));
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
