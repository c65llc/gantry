// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! Optional links between records in the same open desktop project.

pub(crate) use crate::suite_index::SuiteCatalogPublisher;
use crate::suite_index::{
    SuiteApp, SuiteEntry, SuiteIndex, SuiteIndexError, SuiteRecord, MAX_CATALOG_ENTRIES,
};
use crate::{Desktop, Refusal, Reply};

fn own_app() -> Reply<SuiteApp> {
    match env!("CARGO_PKG_NAME") {
        "starboard-desktop" => Ok(SuiteApp::Starboard),
        "gantry-desktop" => Ok(SuiteApp::Gantry),
        "airframe-desktop" => Ok(SuiteApp::Airframe),
        _ => Err(Refusal::new(
            "SuiteAppUnknown",
            "This build has no suite identity. Start an installed UI Jig app.".into(),
        )),
    }
}

fn index_refusal(error: SuiteIndexError) -> Refusal {
    let reason = error.to_string();
    Refusal::new(
        "SuiteIndexFailed",
        format!(
            "Could not use the suite catalog: {}. Open the same project in both apps and retry.",
            reason.trim_end_matches('.')
        ),
    )
}

fn index_for(desktop: &Desktop, root_id: u32) -> Reply<SuiteIndex> {
    if !cfg!(target_os = "macos") {
        return Err(Refusal::new(
            "SuiteLinksUnavailable",
            "Linked project records require the macOS desktop app. Open the other app and use its search.".into(),
        ));
    }
    SuiteIndex::open(&desktop.root(root_id)?).map_err(index_refusal)
}

#[cfg(any(target_os = "macos", test))]
const fn bundle_id(app: SuiteApp) -> &'static str {
    match app {
        SuiteApp::Starboard => "com.c65llc.starboard",
        SuiteApp::Gantry => "com.c65llc.gantry",
        SuiteApp::Airframe => "com.c65llc.airframe",
    }
}

#[cfg(target_os = "macos")]
fn activate_destination(app: SuiteApp) -> Result<(), SuiteIndexError> {
    use std::io;
    use std::process::Command;

    // The framework receives one of our fixed bundle IDs. Project paths,
    // filenames and record identifiers never reach an OS command.
    let output = Command::new("/usr/bin/open")
        .args(["-b", bundle_id(app)])
        .output()?;
    if output.status.success() {
        return Ok(());
    }
    let cause = String::from_utf8_lossy(&output.stderr);
    Err(io::Error::other(format!(
        "Could not open {}: {}",
        bundle_id(app),
        cause.trim()
    ))
    .into())
}

#[cfg(not(target_os = "macos"))]
fn activate_destination(_app: SuiteApp) -> Result<(), SuiteIndexError> {
    Err(SuiteIndexError::Invalid(
        "Linked project records require the macOS desktop app.",
    ))
}

#[tauri::command]
pub async fn studio_publish(
    desktop: tauri::State<'_, Desktop>,
    publisher: tauri::State<'_, SuiteCatalogPublisher>,
    root_id: u32,
    entries: Vec<SuiteEntry>,
) -> Reply<()> {
    index_for(&desktop, root_id)?
        .publish(&publisher, own_app()?, &entries)
        .map_err(index_refusal)
}

#[tauri::command]
pub async fn studio_read(
    desktop: tauri::State<'_, Desktop>,
    root_id: u32,
    app: SuiteApp,
) -> Reply<Vec<SuiteEntry>> {
    index_for(&desktop, root_id)?
        .read(app)
        .map_err(index_refusal)
}

#[tauri::command]
pub async fn studio_send(
    desktop: tauri::State<'_, Desktop>,
    root_id: u32,
    app: SuiteApp,
    record: SuiteRecord,
) -> Reply<()> {
    if app == own_app()? {
        return Err(Refusal::new(
            "SuiteLinkLocal",
            "This record belongs to the current app. Open it with the workspace search.".into(),
        ));
    }
    index_for(&desktop, root_id)?
        .request_jump(app, &record, || activate_destination(app))
        .map_err(index_refusal)
}

#[tauri::command]
pub async fn studio_take(
    desktop: tauri::State<'_, Desktop>,
    root_id: u32,
    records: Vec<SuiteRecord>,
) -> Reply<Option<SuiteRecord>> {
    if records.len() > MAX_CATALOG_ENTRIES {
        return Err(Refusal::new(
            "SuiteCatalogTooLarge",
            "The workspace catalog exceeds 2,048 records. Use the app’s own search for this project.".into(),
        ));
    }
    let current: std::collections::HashSet<_> = records.into_iter().collect();
    index_for(&desktop, root_id)?
        .take_jump(own_app()?, |record| current.contains(record))
        .map_err(index_refusal)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn only_owned_desktop_bundle_ids_can_be_selected() {
        assert_eq!(bundle_id(SuiteApp::Starboard), "com.c65llc.starboard");
        assert_eq!(bundle_id(SuiteApp::Gantry), "com.c65llc.gantry");
        assert_eq!(bundle_id(SuiteApp::Airframe), "com.c65llc.airframe");
    }
}
