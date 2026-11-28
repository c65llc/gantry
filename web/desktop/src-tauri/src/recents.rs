// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! The recent checkouts: the folders the user opened, newest first, at most
//! MAX_RECENTS, each once. They are kept in the app's config folder as
//! `gantry/recents.json`, never in a project. A page may reopen a folder only
//! when its path is in this list (open_recent), so the list is also what
//! stands between the page and any other folder on the machine.

use std::path::{Path, PathBuf};

use serde::{Deserialize, Serialize};

/// How many recent checkouts are kept.
pub const MAX_RECENTS: usize = 10;

/// One recent checkout: its canonical path, its folder name, and when it
/// was last opened, in milliseconds since the epoch.
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Recent {
    pub path: String,
    pub name: String,
    pub opened_at: f64,
}

/// recents_file is where the list is kept: `<config dir>/gantry/recents.json`.
pub fn recents_file() -> Option<PathBuf> {
    dirs::config_dir().map(|d| d.join("gantry").join("recents.json"))
}

/// load is the list in file, or empty when there is none or it does not
/// read as one (a damaged file is started afresh, not an error). Entries
/// past MAX_RECENTS, and repeats, are dropped.
pub fn load(file: &Path) -> Vec<Recent> {
    let Ok(text) = std::fs::read_to_string(file) else {
        return Vec::new();
    };
    let list: Vec<Recent> = serde_json::from_str(&text).unwrap_or_default();
    let mut out: Vec<Recent> = Vec::new();
    for r in list {
        if !out.iter().any(|o| o.path == r.path) && out.len() < MAX_RECENTS {
            out.push(r);
        }
    }
    out
}

/// save writes list to file, atomically, making its folder if need be.
pub fn save(file: &Path, list: &[Recent]) -> std::io::Result<()> {
    let text = serde_json::to_string_pretty(list).map_err(std::io::Error::other)?;
    crate::fsops::atomic_write(file, text.as_bytes())
}

/// remember is list with path first, opened at now: an entry already there
/// moves up (and takes the new name), and the oldest past MAX_RECENTS go.
pub fn remember(list: &[Recent], path: &str, name: &str, now: f64) -> Vec<Recent> {
    let mut out = vec![Recent {
        path: path.to_string(),
        name: name.to_string(),
        opened_at: now,
    }];
    out.extend(list.iter().filter(|r| r.path != path).cloned());
    out.truncate(MAX_RECENTS);
    out
}

/// contains reports whether path is one of list's.
pub fn contains(list: &[Recent], path: &str) -> bool {
    list.iter().any(|r| r.path == path)
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::testdir::TestDir;

    #[test]
    fn remember_puts_the_newest_first_once() {
        let mut list = Vec::new();
        for i in 0..3 {
            list = remember(&list, &format!("/p/{i}"), &format!("p{i}"), i as f64);
        }
        list = remember(&list, "/p/0", "renamed", 9.0);
        let paths: Vec<&str> = list.iter().map(|r| r.path.as_str()).collect();
        assert_eq!(paths, ["/p/0", "/p/2", "/p/1"]);
        assert_eq!(list[0].name, "renamed");
        assert_eq!(list[0].opened_at, 9.0);
    }

    #[test]
    fn remember_keeps_the_ten_most_recent() {
        let mut list = Vec::new();
        for i in 0..15 {
            list = remember(&list, &format!("/p/{i}"), "p", i as f64);
        }
        assert_eq!(list.len(), MAX_RECENTS);
        assert_eq!(list[0].path, "/p/14");
        assert_eq!(list[9].path, "/p/5");
        assert!(!contains(&list, "/p/4"));
        assert!(contains(&list, "/p/5"));
    }

    #[test]
    fn save_and_load_round_trip() {
        let d = TestDir::new();
        let file = d.path().join("gantry").join("recents.json");
        assert_eq!(load(&file), Vec::new());
        let list = remember(&remember(&[], "/a", "a", 1.0), "/b", "b", 2.0);
        save(&file, &list).unwrap();
        assert_eq!(load(&file), list);
        let text = std::fs::read_to_string(&file).unwrap();
        assert!(text.contains("\"openedAt\""), "{text}");
    }

    #[test]
    fn a_damaged_or_overlong_file_loads_clean() {
        let d = TestDir::new();
        let file = d.path().join("recents.json");
        std::fs::write(&file, "{not json").unwrap();
        assert_eq!(load(&file), Vec::new());
        let many: Vec<Recent> = (0..12)
            .map(|i| Recent {
                path: format!("/p/{}", i % 11),
                name: "p".into(),
                opened_at: 0.0,
            })
            .collect();
        std::fs::write(&file, serde_json::to_string(&many).unwrap()).unwrap();
        let got = load(&file);
        assert_eq!(got.len(), MAX_RECENTS);
        let mut paths: Vec<&str> = got.iter().map(|r| r.path.as_str()).collect();
        paths.dedup();
        assert_eq!(paths.len(), MAX_RECENTS);
    }
}
