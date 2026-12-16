// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! The per-project catalog and jump requests shared by UI Jig desktop apps.

use std::collections::HashSet;
use std::fmt::{self, Write as _};
use std::fs;
use std::io::{self, Read as _};
use std::path::{Path, PathBuf};
use std::sync::atomic::{AtomicU64, Ordering};
use std::time::{SystemTime, UNIX_EPOCH};

use serde::{de::DeserializeOwned, Deserialize, Serialize};

use crate::fsops::atomic_write;

pub(crate) const MAX_CATALOG_ENTRIES: usize = 2_048;
const MAX_PACKET_BYTES: u64 = 2_097_152;
const MAX_ID_BYTES: usize = 256;
const MAX_LABEL_BYTES: usize = 256;
const MAX_DETAIL_BYTES: usize = 512;
const JUMP_LIFETIME_SECONDS: u64 = 120;
static UNIQUE: AtomicU64 = AtomicU64::new(0);

/// An app that publishes catalog records and receives jumps.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Deserialize, Serialize)]
#[serde(rename_all = "camelCase")]
pub(crate) enum SuiteApp {
    Starboard,
    Gantry,
    Airframe,
}

impl SuiteApp {
    fn name(self) -> &'static str {
        match self {
            Self::Starboard => "starboard",
            Self::Gantry => "gantry",
            Self::Airframe => "airframe",
        }
    }
}

/// A destination type selects an app route that the receiving app owns.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash, Deserialize, Serialize)]
#[serde(rename_all = "camelCase")]
pub(crate) enum SuiteKind {
    Screen,
    Region,
    Flow,
    Ruling,
    Defect,
    Pass,
    Frame,
    Token,
    Component,
}

impl SuiteKind {
    fn owner(self) -> SuiteApp {
        match self {
            Self::Screen | Self::Region | Self::Flow => SuiteApp::Starboard,
            Self::Ruling | Self::Defect | Self::Pass | Self::Frame => SuiteApp::Gantry,
            Self::Token | Self::Component => SuiteApp::Airframe,
        }
    }
}

/// A record identity as understood by its owning app.
#[derive(Debug, Clone, PartialEq, Eq, Hash, Deserialize, Serialize)]
#[serde(deny_unknown_fields)]
pub(crate) struct SuiteRecord {
    pub(crate) kind: SuiteKind,
    pub(crate) id: String,
}

/// A searchable catalog record and its display text.
#[derive(Debug, Clone, PartialEq, Eq, Deserialize, Serialize)]
#[serde(deny_unknown_fields)]
pub(crate) struct SuiteEntry {
    pub(crate) record: SuiteRecord,
    pub(crate) label: String,
    #[serde(default)]
    pub(crate) detail: String,
}

/// Why a native suite record could not be stored or read.
#[derive(Debug)]
pub(crate) enum SuiteIndexError {
    Io(io::Error),
    Json(serde_json::Error),
    Invalid(&'static str),
}

impl fmt::Display for SuiteIndexError {
    fn fmt(&self, formatter: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Self::Io(cause) => write!(formatter, "Suite workspace I/O failed: {cause}"),
            Self::Json(cause) => write!(formatter, "Suite cache data is invalid: {cause}"),
            Self::Invalid(reason) => formatter.write_str(reason),
        }
    }
}

impl std::error::Error for SuiteIndexError {
    fn source(&self) -> Option<&(dyn std::error::Error + 'static)> {
        match self {
            Self::Io(cause) => Some(cause),
            Self::Json(cause) => Some(cause),
            Self::Invalid(_) => None,
        }
    }
}

impl From<io::Error> for SuiteIndexError {
    fn from(cause: io::Error) -> Self {
        Self::Io(cause)
    }
}

impl From<serde_json::Error> for SuiteIndexError {
    fn from(cause: serde_json::Error) -> Self {
        Self::Json(cause)
    }
}

#[derive(Deserialize, Serialize)]
#[serde(deny_unknown_fields)]
struct Catalog {
    project: String,
    app: SuiteApp,
    entries: Vec<SuiteEntry>,
}

#[derive(Deserialize, Serialize)]
#[serde(deny_unknown_fields)]
struct Jump {
    project: String,
    target: SuiteApp,
    record: SuiteRecord,
    issued_at: u64,
}

/// Only native code can construct an index, using the root the user already opened.
pub(crate) struct SuiteIndex {
    directory: PathBuf,
    project: String,
}

impl SuiteIndex {
    /// Open the suite cache for an already-open native project directory.
    pub(crate) fn open(open_project_root: &Path) -> Result<Self, SuiteIndexError> {
        let cache = dirs::cache_dir().ok_or(SuiteIndexError::Invalid(
            "No local cache is available for UI Jig.",
        ))?;
        fs::create_dir_all(&cache)?;
        Self::at(&cache.join("uijig-suite-index-v1"), open_project_root)
    }

    fn at(cache: &Path, open_project_root: &Path) -> Result<Self, SuiteIndexError> {
        let root = fs::canonicalize(open_project_root)?;
        if !root.is_dir() {
            return Err(SuiteIndexError::Invalid(
                "Open a project folder before sharing suite records.",
            ));
        }
        let root_bytes = root.as_os_str().as_encoded_bytes();
        // The fixed hash selects a folder consistently across app releases. Include the
        // exact root identity in the packet so even a hash collision cannot cross projects.
        let hash = root_bytes.iter().fold(0xcbf29ce484222325u64, |hash, byte| {
            (hash ^ u64::from(*byte)).wrapping_mul(0x100000001b3)
        });
        let mut project = String::with_capacity(root_bytes.len() * 2);
        for byte in root_bytes {
            let _ = write!(project, "{byte:02x}");
        }

        private_directory(cache)?;
        let directory = cache.join(format!("{hash:016x}"));
        private_directory(&directory)?;
        Ok(Self { directory, project })
    }

    /// Atomically replace an app's catalog for this root after validating every entry.
    pub(crate) fn publish(
        &self,
        app: SuiteApp,
        entries: &[SuiteEntry],
    ) -> Result<(), SuiteIndexError> {
        validate_entries(app, entries)?;
        write_packet(
            &self.catalog_path(app),
            &Catalog {
                project: self.project.clone(),
                app,
                entries: entries.to_vec(),
            },
        )
    }

    /// Read one app's catalog for this root. An unpublished catalog is empty.
    pub(crate) fn read(&self, app: SuiteApp) -> Result<Vec<SuiteEntry>, SuiteIndexError> {
        let Some(catalog) = read_packet::<Catalog>(&self.catalog_path(app))? else {
            return Ok(Vec::new());
        };
        if catalog.project != self.project || catalog.app != app {
            return Err(SuiteIndexError::Invalid(
                "The suite catalog belongs to a different project or app.",
            ));
        }
        validate_entries(app, &catalog.entries)?;
        Ok(catalog.entries)
    }

    /// Validate a destination, prepare its app, then replace its pending jump.
    pub(crate) fn request_jump(
        &self,
        target: SuiteApp,
        record: &SuiteRecord,
        prepare_target: impl FnOnce() -> Result<(), SuiteIndexError>,
    ) -> Result<(), SuiteIndexError> {
        validate_record(target, record)?;
        if !self
            .read(target)?
            .iter()
            .any(|entry| &entry.record == record)
        {
            return Err(SuiteIndexError::Invalid(
                "The destination is unavailable. Open it in its app and search again.",
            ));
        }
        prepare_target()?;
        let inbox = self.jump_lock(target)?;
        inbox.lock()?;
        write_packet(
            &self.jump_path(target),
            &Jump {
                project: self.project.clone(),
                target,
                record: record.clone(),
                issued_at: now(),
            },
        )
    }

    /// Claim a pending jump once and return it only when the receiving app confirms it.
    ///
    /// The receiving app checks `contains` against its current model for this same root.
    pub(crate) fn take_jump(
        &self,
        target: SuiteApp,
        contains: impl FnOnce(&SuiteRecord) -> bool,
    ) -> Result<Option<SuiteRecord>, SuiteIndexError> {
        let inbox = self.jump_lock(target)?;
        match inbox.try_lock() {
            Ok(()) => {}
            Err(fs::TryLockError::WouldBlock) => return Ok(None),
            Err(fs::TryLockError::Error(error)) => return Err(error.into()),
        }
        let claim = self.directory.join(format!(
            "{}.claim.{}.{}",
            target.name(),
            std::process::id(),
            UNIQUE.fetch_add(1, Ordering::Relaxed),
        ));
        match fs::rename(self.jump_path(target), &claim) {
            Ok(()) => {}
            Err(error) if error.kind() == io::ErrorKind::NotFound => return Ok(None),
            Err(error) => return Err(error.into()),
        }

        // Hold the inbox through cleanup so competing Windows receivers
        // cannot move or remove the packet while this receiver claims it.
        let packet = read_packet::<Jump>(&claim);
        let cleanup = fs::remove_file(&claim);
        drop(inbox);
        let jump = packet?;
        match cleanup {
            Ok(()) => {}
            Err(error) if error.kind() == io::ErrorKind::NotFound => return Ok(None),
            Err(error) => return Err(error.into()),
        }
        let Some(jump) = jump else { return Ok(None) };
        if jump.project != self.project || jump.target != target {
            return Err(SuiteIndexError::Invalid(
                "The suite jump belongs to a different project or app.",
            ));
        }
        validate_record(target, &jump.record)?;
        let current_time = now();
        if jump.issued_at > current_time || current_time - jump.issued_at >= JUMP_LIFETIME_SECONDS {
            return Ok(None);
        }
        Ok(contains(&jump.record).then_some(jump.record))
    }

    fn catalog_path(&self, app: SuiteApp) -> PathBuf {
        self.directory.join(format!("{}.catalog.json", app.name()))
    }

    fn jump_path(&self, target: SuiteApp) -> PathBuf {
        self.directory.join(format!("{}.jump.json", target.name()))
    }

    fn jump_lock(&self, target: SuiteApp) -> io::Result<fs::File> {
        fs::OpenOptions::new()
            .read(true)
            .write(true)
            .create(true)
            .truncate(false)
            .open(self.directory.join(format!("{}.jump.lock", target.name())))
    }
}

fn private_directory(path: &Path) -> Result<(), SuiteIndexError> {
    let directory = fs::DirBuilder::new();
    #[cfg(unix)]
    let directory = {
        use std::os::unix::fs::DirBuilderExt;
        let mut directory = directory;
        directory.mode(0o700);
        directory
    };
    match directory.create(path) {
        Ok(()) => Ok(()),
        Err(error) if error.kind() == io::ErrorKind::AlreadyExists => {
            if fs::symlink_metadata(path)?.is_dir() {
                Ok(())
            } else {
                Err(SuiteIndexError::Invalid(
                    "The suite cache directory is unavailable.",
                ))
            }
        }
        Err(error) => Err(error.into()),
    }
}

fn validate_entries(app: SuiteApp, entries: &[SuiteEntry]) -> Result<(), SuiteIndexError> {
    if entries.len() > MAX_CATALOG_ENTRIES {
        return Err(SuiteIndexError::Invalid(
            "The suite catalog contains too many records.",
        ));
    }
    let mut records = HashSet::with_capacity(entries.len());
    for entry in entries {
        validate_record(app, &entry.record)?;
        if entry.label.trim().is_empty()
            || !valid_text(&entry.label, MAX_LABEL_BYTES)
            || !valid_text(&entry.detail, MAX_DETAIL_BYTES)
            || !records.insert(&entry.record)
        {
            return Err(SuiteIndexError::Invalid(
                "The suite catalog contains invalid or duplicate records.",
            ));
        }
    }
    Ok(())
}

fn validate_record(app: SuiteApp, record: &SuiteRecord) -> Result<(), SuiteIndexError> {
    if record.kind.owner() != app
        || record.id.trim().is_empty()
        || record.id.contains(['/', '\\'])
        || !valid_text(&record.id, MAX_ID_BYTES)
    {
        return Err(SuiteIndexError::Invalid(
            "The suite record has an invalid identifier or destination app.",
        ));
    }
    Ok(())
}

fn valid_text(value: &str, max_bytes: usize) -> bool {
    value.len() <= max_bytes && !value.chars().any(char::is_control)
}

fn write_packet<T: Serialize>(path: &Path, packet: &T) -> Result<(), SuiteIndexError> {
    let bytes = serde_json::to_vec(packet)?;
    if bytes.len() as u64 > MAX_PACKET_BYTES {
        return Err(SuiteIndexError::Invalid(
            "The suite cache data is too large.",
        ));
    }
    atomic_write(path, &bytes)?;
    Ok(())
}

fn read_packet<T: DeserializeOwned>(path: &Path) -> Result<Option<T>, SuiteIndexError> {
    let metadata = match fs::symlink_metadata(path) {
        Ok(metadata) => metadata,
        Err(error) if error.kind() == io::ErrorKind::NotFound => return Ok(None),
        Err(error) => return Err(error.into()),
    };
    if !metadata.is_file() || metadata.len() > MAX_PACKET_BYTES {
        return Err(SuiteIndexError::Invalid(
            "The suite cache file is invalid or too large.",
        ));
    }
    // The claim can disappear after its metadata check while another receiver moves it.
    let file = match fs::File::open(path) {
        Ok(file) => file,
        Err(error) if error.kind() == io::ErrorKind::NotFound => return Ok(None),
        Err(error) => return Err(error.into()),
    };
    let mut bytes = Vec::new();
    file.take(MAX_PACKET_BYTES + 1).read_to_end(&mut bytes)?;
    if bytes.len() as u64 > MAX_PACKET_BYTES {
        return Err(SuiteIndexError::Invalid(
            "The suite cache data is too large.",
        ));
    }
    Ok(Some(serde_json::from_slice(&bytes)?))
}

fn now() -> u64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .unwrap_or_default()
        .as_secs()
}

#[cfg(test)]
mod tests {
    use super::*;

    struct Fixture {
        directory: PathBuf,
    }

    impl Fixture {
        fn new() -> Self {
            let directory = std::env::temp_dir().join(format!(
                "uijig-suite-index-test-{}-{}",
                std::process::id(),
                UNIQUE.fetch_add(1, std::sync::atomic::Ordering::Relaxed)
            ));
            fs::create_dir(&directory).unwrap();
            Self { directory }
        }

        fn index(&self, project: &str) -> SuiteIndex {
            let root = self.directory.join(project);
            fs::create_dir_all(&root).unwrap();
            SuiteIndex::at(&self.directory.join("cache"), &root).unwrap()
        }
    }

    impl Drop for Fixture {
        fn drop(&mut self) {
            let _ = fs::remove_dir_all(&self.directory);
        }
    }

    fn token(id: &str) -> SuiteEntry {
        SuiteEntry {
            record: SuiteRecord {
                kind: SuiteKind::Token,
                id: id.to_string(),
            },
            label: id.to_string(),
            detail: "Semantic token".to_string(),
        }
    }

    #[test]
    fn publishes_a_catalog_only_for_the_same_open_project() {
        let fixture = Fixture::new();
        let sender = fixture.index("greenhouse");
        let peer = fixture.index("greenhouse");
        let different_project = fixture.index("other");
        let entries = vec![token("button-bg"), token("button-ink")];
        sender.publish(SuiteApp::Airframe, &entries).unwrap();
        assert_eq!(peer.read(SuiteApp::Airframe).unwrap(), entries);
        assert!(peer.read(SuiteApp::Starboard).unwrap().is_empty());
        assert!(different_project
            .read(SuiteApp::Airframe)
            .unwrap()
            .is_empty());
    }

    #[test]
    fn rejects_wrong_app_path_like_ids_and_duplicates_without_replacing_catalog() {
        let fixture = Fixture::new();
        let index = fixture.index("greenhouse");
        let old_entries = vec![token("button-bg")];
        index.publish(SuiteApp::Airframe, &old_entries).unwrap();
        assert!(index.publish(SuiteApp::Starboard, &old_entries).is_err());
        assert!(index
            .publish(SuiteApp::Airframe, &[token("../button-ink")])
            .is_err());
        assert!(index
            .publish(
                SuiteApp::Airframe,
                &[token("button-ink"), token("button-ink")]
            )
            .is_err());
        assert_eq!(index.read(SuiteApp::Airframe).unwrap(), old_entries);
    }

    #[test]
    fn reads_at_most_the_catalog_byte_limit() {
        let fixture = Fixture::new();
        let index = fixture.index("greenhouse");
        let path = index.catalog_path(SuiteApp::Airframe);
        fs::File::create(path)
            .unwrap()
            .set_len(MAX_PACKET_BYTES + 1)
            .unwrap();
        assert!(index.read(SuiteApp::Airframe).is_err());
    }

    #[test]
    fn refuses_a_catalog_copied_to_another_project() {
        let fixture = Fixture::new();
        let source = fixture.index("greenhouse");
        let other = fixture.index("other");
        source
            .publish(SuiteApp::Airframe, &[token("button-bg")])
            .unwrap();
        fs::copy(
            source.catalog_path(SuiteApp::Airframe),
            other.catalog_path(SuiteApp::Airframe),
        )
        .unwrap();
        assert!(other.read(SuiteApp::Airframe).is_err());
    }

    #[cfg(unix)]
    #[test]
    fn refuses_to_read_a_symbolic_link_as_a_catalog() {
        let fixture = Fixture::new();
        let index = fixture.index("greenhouse");
        let unrelated_file = fixture.directory.join("unrelated.json");
        fs::write(&unrelated_file, "{}").unwrap();
        std::os::unix::fs::symlink(unrelated_file, index.catalog_path(SuiteApp::Airframe)).unwrap();
        assert!(matches!(
            index.read(SuiteApp::Airframe),
            Err(SuiteIndexError::Invalid(_)),
        ));
    }

    #[test]
    fn an_empty_publication_withdraws_the_closed_project_from_reads_and_jumps() {
        let fixture = Fixture::new();
        let destination = fixture.index("greenhouse");
        let peer = fixture.index("greenhouse");
        let entry = token("button-bg");
        destination
            .publish(SuiteApp::Airframe, std::slice::from_ref(&entry))
            .unwrap();
        assert_eq!(peer.read(SuiteApp::Airframe).unwrap().len(), 1);
        destination.publish(SuiteApp::Airframe, &[]).unwrap();
        assert!(peer.read(SuiteApp::Airframe).unwrap().is_empty());
        assert!(peer
            .request_jump(SuiteApp::Airframe, &entry.record, || panic!(
                "closed project activated"
            ))
            .is_err());
    }

    #[test]
    fn confirms_a_pending_jump_in_the_current_model_before_returning_it() {
        let fixture = Fixture::new();
        let index = fixture.index("greenhouse");
        let entry = token("button-bg");
        assert!(index
            .request_jump(SuiteApp::Airframe, &entry.record, || panic!(
                "unpublished app activated"
            ))
            .is_err());
        index
            .publish(SuiteApp::Airframe, std::slice::from_ref(&entry))
            .unwrap();
        index
            .request_jump(SuiteApp::Airframe, &entry.record, || Ok(()))
            .unwrap();
        assert_eq!(
            fixture
                .index("other")
                .take_jump(SuiteApp::Airframe, |_| true)
                .unwrap(),
            None,
        );
        assert_eq!(
            index.take_jump(SuiteApp::Airframe, |_| false).unwrap(),
            None
        );
        assert_eq!(index.take_jump(SuiteApp::Airframe, |_| true).unwrap(), None);
        index
            .request_jump(SuiteApp::Airframe, &entry.record, || Ok(()))
            .unwrap();
        assert_eq!(
            index
                .take_jump(SuiteApp::Airframe, |record| record == &entry.record)
                .unwrap(),
            Some(entry.record),
        );
    }

    #[test]
    fn a_busy_receiver_leaves_the_pending_jump_available() {
        let fixture = Fixture::new();
        let index = fixture.index("greenhouse");
        let entry = token("button-bg");
        index
            .publish(SuiteApp::Airframe, std::slice::from_ref(&entry))
            .unwrap();
        index
            .request_jump(SuiteApp::Airframe, &entry.record, || Ok(()))
            .unwrap();
        let inbox = fs::OpenOptions::new()
            .read(true)
            .write(true)
            .create(true)
            .truncate(false)
            .open(index.directory.join("airframe.jump.lock"))
            .unwrap();
        inbox.lock().unwrap();
        assert_eq!(index.take_jump(SuiteApp::Airframe, |_| true).unwrap(), None);
        drop(inbox);
        assert_eq!(
            index.take_jump(SuiteApp::Airframe, |_| true).unwrap(),
            Some(entry.record),
        );
    }

    #[test]
    fn only_one_receiver_claims_a_pending_jump() {
        let fixture = Fixture::new();
        let index = fixture.index("greenhouse");
        let entry = token("button-bg");
        index
            .publish(SuiteApp::Airframe, std::slice::from_ref(&entry))
            .unwrap();
        index
            .request_jump(SuiteApp::Airframe, &entry.record, || Ok(()))
            .unwrap();
        let start = std::sync::Barrier::new(4);
        std::thread::scope(|scope| {
            let receivers: Vec<_> = (0..4)
                .map(|_| {
                    scope.spawn(|| {
                        start.wait();
                        index.take_jump(SuiteApp::Airframe, |_| true).unwrap()
                    })
                })
                .collect();
            let claims = receivers
                .into_iter()
                .filter_map(|receiver| receiver.join().unwrap())
                .count();
            assert_eq!(claims, 1);
        });
    }

    #[test]
    fn discards_a_jump_that_expired_while_the_destination_was_closed() {
        let fixture = Fixture::new();
        let index = fixture.index("greenhouse");
        write_packet(
            &index.jump_path(SuiteApp::Airframe),
            &Jump {
                project: index.project.clone(),
                target: SuiteApp::Airframe,
                record: token("button-bg").record,
                issued_at: now().saturating_sub(JUMP_LIFETIME_SECONDS),
            },
        )
        .unwrap();
        assert_eq!(index.take_jump(SuiteApp::Airframe, |_| true).unwrap(), None);
    }

    #[test]
    fn leaves_no_jump_when_the_destination_app_cannot_start() {
        let fixture = Fixture::new();
        let index = fixture.index("greenhouse");
        let entry = token("button-bg");
        index
            .publish(SuiteApp::Airframe, std::slice::from_ref(&entry))
            .unwrap();
        let result = index.request_jump(SuiteApp::Airframe, &entry.record, || {
            Err(SuiteIndexError::Io(io::Error::other("Could not open app")))
        });
        assert!(matches!(result, Err(SuiteIndexError::Io(_))));
        assert_eq!(index.take_jump(SuiteApp::Airframe, |_| true).unwrap(), None);
    }
}
