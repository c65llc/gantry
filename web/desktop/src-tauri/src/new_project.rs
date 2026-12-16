// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! New Project (`gantry init`): the page sends core.init's files, Rust asks
//! for the folder with its own dialog, refuses one that holds anything, and
//! writes the files with gantry.yaml last, so a half-written project never
//! looks like one. The page names no folder, and only a new project's
//! layout is written: gantry.yaml and .gitattributes at the root, a
//! .gitkeep in each kind of record's folder, and the generated pages.

use std::collections::BTreeMap;
use std::fs::{self, OpenOptions};
use std::io::Write;
use std::path::{Path, PathBuf};

use crate::{confine, Refusal};

/// The most files and bytes a new project may hold: core.init writes a dozen small files.
const MAX_FILES: usize = 64;
const MAX_BYTES: usize = 2_000_000;
const CONFIG: &str = "gantry.yaml";

fn refused(message: impl std::fmt::Display) -> Refusal {
    Refusal::new("ProjectCreationError", message.to_string())
}

/// in_layout reports whether path is a file a new project holds.
fn in_layout(path: &str) -> bool {
    if path == CONFIG || path == ".gitattributes" {
        return true;
    }
    let segments: Vec<&str> = path.split('/').collect();
    let plain = |segment: &&str| {
        !segment.is_empty()
            && !segment.ends_with('.')
            && !confine::is_git(segment)
            && segment
                .bytes()
                .all(|b| b.is_ascii_alphanumeric() || matches!(b, b'_' | b'-' | b'.'))
    };
    if path.len() > 240 || segments.len() < 2 || !segments.iter().all(plain) {
        return false;
    }
    let (name, folders) = segments.split_last().expect("two segments or more");
    let parent = folders.last().copied().unwrap_or_default();
    let dotted = folders.iter().any(|folder| folder.starts_with('.'));
    match *name {
        ".gitkeep" => !dotted && matches!(parent, "rulings" | "defects" | "primers" | "passes"),
        _ => {
            !dotted
                && !name.starts_with('.')
                && name.ends_with(".md")
                && folders.contains(&"generated")
        }
    }
}

/// validate_plan refuses files that are not a new project's, before the dialog opens.
pub fn validate_plan(files: &BTreeMap<String, String>) -> Result<(), Refusal> {
    let bytes: usize = files.values().map(String::len).sum();
    if let Some(path) = files.keys().find(|path| !in_layout(path)) {
        return Err(refused(format!(
            "The new project's files include {path:?}, which Gantry does not write. Update Gantry and retry New Project."
        )));
    }
    if !files.contains_key(CONFIG) || files.len() > MAX_FILES || bytes > MAX_BYTES {
        return Err(refused(
            "The new project's files lack gantry.yaml or are over the size limit. Update Gantry and retry New Project.",
        ));
    }
    Ok(())
}

/// create writes files into destination, the folder the dialog picked
/// (None: cancelled, nothing written), and gives its canonical path.
pub fn create(
    destination: Option<PathBuf>,
    files: &BTreeMap<String, String>,
) -> Result<Option<PathBuf>, Refusal> {
    let Some(destination) = destination else {
        return Ok(None);
    };
    validate_plan(files)?;
    let root = confine::canonical_root(&destination)?;
    if root
        .components()
        .any(|part| confine::is_git(&part.as_os_str().to_string_lossy()))
    {
        return Err(refused(
            "A .git folder cannot hold a project. Choose an empty folder and retry New Project.",
        ));
    }
    let mut entries =
        fs::read_dir(&root).map_err(|e| Refusal::io(&root.display().to_string(), &e))?;
    if let Some(entry) = entries.next() {
        let name = entry
            .map(|entry| entry.file_name().to_string_lossy().into_owned())
            .map_err(|e| Refusal::io(&root.display().to_string(), &e))?;
        return Err(refused(format!(
            "The folder already holds {name}. Choose an empty folder and retry New Project."
        )));
    }
    let rest = files.iter().filter(|(path, _)| path.as_str() != CONFIG);
    for (path, text) in rest.chain(files.get_key_value(CONFIG)) {
        write_new(&root, path, text).map_err(|cause| {
            refused(format!(
                "Gantry could not finish the new project: {}. Delete the files it wrote in {}, then retry New Project in an empty folder.",
                cause.message,
                root.display()
            ))
        })?;
    }
    Ok(Some(root))
}

/// write_new creates rel under root, refusing one already there (a symbolic link included).
fn write_new(root: &Path, rel: &str, text: &str) -> Result<(), Refusal> {
    let path = confine::confine(root, rel)?;
    if let Some(parent) = path.parent() {
        fs::create_dir_all(parent).map_err(|e| Refusal::io(rel, &e))?;
    }
    // Again, now the folders exist: one may have been swapped for a link.
    let path = confine::confine(root, rel)?;
    let mut file = OpenOptions::new()
        .write(true)
        .create_new(true)
        .open(path)
        .map_err(|e| Refusal::io(rel, &e))?;
    file.write_all(text.as_bytes())
        .and_then(|()| file.sync_all())
        .map_err(|e| Refusal::io(rel, &e))
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::testdir::TestDir;

    fn plan() -> BTreeMap<String, String> {
        BTreeMap::from([
            (CONFIG.into(), "version: 1\n".into()),
            (".gitattributes".into(), "* text=auto eol=lf\n".into()),
            ("docs/design/rulings/.gitkeep".into(), String::new()),
            ("docs/design/passes/.gitkeep".into(), String::new()),
            (
                "docs/design/generated/ledger.md".into(),
                "# Ledger — 雪\n".into(),
            ),
        ])
    }

    fn count(dir: &Path) -> usize {
        fs::read_dir(dir).unwrap().count()
    }

    #[test]
    fn should_write_every_file_into_an_empty_folder() {
        let dir = TestDir::new();
        let files = plan();
        let root = create(Some(dir.path().to_path_buf()), &files)
            .unwrap()
            .unwrap();
        assert_eq!(root, fs::canonicalize(dir.path()).unwrap());
        for (path, text) in &files {
            assert_eq!(&dir.read(path), text);
        }
    }

    #[test]
    fn should_write_nothing_when_the_dialog_is_cancelled() {
        assert!(create(None, &plan()).unwrap().is_none());
    }

    #[test]
    fn should_refuse_a_folder_holding_anything_hidden_files_and_empty_folders_too() {
        for name in [CONFIG, ".hidden", ".git"] {
            let dir = TestDir::new();
            dir.write(name, "keep");
            let err = create(Some(dir.path().to_path_buf()), &plan()).unwrap_err();
            assert_eq!(err.name, "ProjectCreationError");
            assert!(
                err.message.contains("Choose an empty folder"),
                "{}",
                err.message
            );
            assert_eq!(dir.read(name), "keep");
            assert_eq!(count(dir.path()), 1);
        }
        let dir = TestDir::new();
        fs::create_dir(dir.path().join("empty")).unwrap();
        assert!(create(Some(dir.path().to_path_buf()), &plan()).is_err());
        assert_eq!(count(dir.path()), 1);
    }

    #[test]
    fn should_refuse_files_outside_a_new_projects_layout_before_writing() {
        for path in [
            "../outside",
            ".git/config",
            "docs/.GIT./config",
            "AGENTS.md",
            "docs/design/rulings/tabs.md",
            "docs/design/generated/.hidden.md",
            "docs/.hooks/generated/x.md",
            "docs/design/generated/script.sh",
            "docs/design/other/.gitkeep",
            "/absolute",
            "C:/escape",
            "docs\\design\\generated\\x.md",
            "docs//generated/x.md",
        ] {
            let dir = TestDir::new();
            let mut files = plan();
            files.insert(path.into(), "x".into());
            let err = create(Some(dir.path().to_path_buf()), &files).unwrap_err();
            assert!(
                err.message.contains("does not write"),
                "{path}: {}",
                err.message
            );
            assert_eq!(count(dir.path()), 0, "{path}");
        }
    }

    #[test]
    fn should_refuse_a_plan_without_gantry_yaml_or_over_the_limits() {
        let mut big = plan();
        big.insert(CONFIG.into(), "x".repeat(MAX_BYTES + 1));
        let mut many = plan();
        for i in 0..MAX_FILES {
            many.insert(format!("docs/design/generated/{i}.md"), String::new());
        }
        let mut headless = plan();
        headless.remove(CONFIG);
        for files in [BTreeMap::new(), big, many, headless] {
            let dir = TestDir::new();
            let err = create(Some(dir.path().to_path_buf()), &files).unwrap_err();
            assert!(err.message.contains("size limit"), "{}", err.message);
            assert_eq!(count(dir.path()), 0);
        }
    }

    #[test]
    fn should_refuse_a_dot_git_folder_even_when_empty() {
        let dir = TestDir::new();
        let git = dir.path().join(".GIT.");
        fs::create_dir(&git).unwrap();
        let err = create(Some(git.clone()), &plan()).unwrap_err();
        assert!(err.message.contains(".git folder"), "{}", err.message);
        assert_eq!(count(&git), 0);
    }

    #[test]
    fn should_never_replace_a_file_that_appears_while_writing() {
        let dir = TestDir::new();
        dir.write(CONFIG, "someone else's");
        let err = write_new(&fs::canonicalize(dir.path()).unwrap(), CONFIG, "ours").unwrap_err();
        assert_eq!(err.name, "IoError");
        assert_eq!(dir.read(CONFIG), "someone else's");
    }

    #[test]
    fn should_name_the_file_and_the_cleanup_when_a_write_fails_part_way() {
        let dir = TestDir::new();
        let mut files = plan();
        // The page is written first, then its name is needed as a folder.
        files.insert("docs/generated/x.md".into(), String::new());
        files.insert("docs/generated/x.md/rulings/.gitkeep".into(), String::new());
        let err = create(Some(dir.path().to_path_buf()), &files).unwrap_err();
        assert_eq!(err.name, "ProjectCreationError");
        assert!(
            err.message.contains("docs/generated/x.md/rulings/.gitkeep"),
            "{}",
            err.message
        );
        assert!(
            err.message.contains("Delete the files it wrote"),
            "{}",
            err.message
        );
        assert!(
            !dir.path().join(CONFIG).exists(),
            "gantry.yaml is written last"
        );
    }

    #[test]
    fn should_allow_initialize_project_only_from_the_main_window() {
        use tauri::ipc::Origin;
        use tauri::utils::acl::{capability::Capability, manifest::Manifest, resolved::Resolved};
        use tauri::utils::platform::Target;
        let manifests: BTreeMap<String, Manifest> =
            serde_json::from_str(include_str!("../gen/schemas/acl-manifests.json")).unwrap();
        let capabilities: BTreeMap<String, Capability> =
            serde_json::from_str(include_str!("../gen/schemas/capabilities.json")).unwrap();
        let resolved = Resolved::resolve(&manifests, capabilities, Target::current()).unwrap();
        let authority = tauri::runtime_authority!(manifests, resolved);
        assert!(authority
            .resolve_access("initialize_project", "main", "main", &Origin::Local)
            .is_some());
        assert!(authority
            .resolve_access("initialize_project", "other", "other", &Origin::Local)
            .is_none());
        let remote = Origin::Remote {
            url: "https://example.invalid".parse().unwrap(),
        };
        assert!(authority
            .resolve_access("initialize_project", "main", "main", &remote)
            .is_none());
    }
}
