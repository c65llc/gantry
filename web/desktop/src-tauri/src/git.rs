// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! git_head is the commit a capture is stamped with, read from the
//! repository's files. Opening a project runs no process, git included
//! (cli_run runs the CLI only when the user asks and confirms): a
//! checkout's own config can make `git status` run programs of its choosing
//! (filter drivers, textconv, includeIf, fsmonitor), so opening a hostile
//! repository would run its code. Reading files runs nothing.
//!
//! HEAD is followed through `ref:` lines to a loose ref, then to
//! `packed-refs`; a detached HEAD is its commit. `.git` may be the
//! repository's folder, or a `gitdir:` file (a worktree or a submodule),
//! whose `commondir` names the folder that holds the refs. Whether tracked
//! files differ from HEAD would need the index and a hash of every tracked
//! file; it is not computed: dirty is false, and dirty_checked says so, for
//! the capture to warn.

use std::path::{Path, PathBuf};

use serde::Serialize;

/// The commit HEAD names. dirty is always false here, and dirty_checked
/// false with it: the app cannot tell whether tracked files differ.
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct Head {
    pub commit: String,
    pub dirty: bool,
    pub dirty_checked: bool,
}

/// The largest HEAD, ref or gitdir file read; packed-refs may be larger.
const MAX_SMALL: u64 = 4096;
const MAX_PACKED: u64 = 16 * 1024 * 1024;
/// How many `ref:` hops are followed before giving up (a loop).
const MAX_HOPS: usize = 5;

/// read_capped is the file's text when it exists, is a file, and is at most max bytes.
fn read_capped(path: &Path, max: u64) -> Option<String> {
    let meta = std::fs::metadata(path).ok()?;
    if !meta.is_file() || meta.len() > max {
        return None;
    }
    std::fs::read_to_string(path).ok()
}

/// is_commit reports whether s is a full SHA-1 or SHA-256 object name.
fn is_commit(s: &str) -> bool {
    (s.len() == 40 || s.len() == 64) && s.bytes().all(|b| matches!(b, b'0'..=b'9' | b'a'..=b'f'))
}

/// is_ref_name reports whether name is a ref under refs/ that names a file
/// inside the repository: plain segments, no `..`, no backslash.
fn is_ref_name(name: &str) -> bool {
    name.starts_with("refs/")
        && !name.contains('\\')
        && !name.contains('\0')
        && name
            .split('/')
            .all(|s| !s.is_empty() && s != "." && s != ".." && !s.contains(':'))
}

/// git_dirs is the folder holding HEAD and the folder holding the refs, for the work tree at root.
fn git_dirs(root: &Path) -> Option<(PathBuf, PathBuf)> {
    let dot = root.join(".git");
    let meta = std::fs::symlink_metadata(&dot).ok()?;
    let git_dir = if meta.is_dir() {
        dot
    } else if meta.is_file() {
        let text = read_capped(&dot, MAX_SMALL)?;
        let target = text.lines().next()?.strip_prefix("gitdir:")?.trim();
        if target.is_empty() {
            return None;
        }
        root.join(target)
    } else {
        return None;
    };
    let common = match read_capped(&git_dir.join("commondir"), MAX_SMALL) {
        Some(text) => {
            let c = text.lines().next()?.trim();
            if c.is_empty() {
                return None;
            }
            git_dir.join(c)
        }
        None => git_dir.clone(),
    };
    Some((git_dir, common))
}

/// packed is the commit packed-refs gives name, if any.
fn packed(common: &Path, name: &str) -> Option<String> {
    let text = read_capped(&common.join("packed-refs"), MAX_PACKED)?;
    text.lines()
        .filter(|l| !l.starts_with('#') && !l.starts_with('^'))
        .find_map(|l| {
            let (sha, r) = l.split_once(' ')?;
            (r.trim() == name && is_commit(sha)).then(|| sha.to_string())
        })
}

/// git_head is root's HEAD commit, or None when root is not a work tree,
/// has no commit yet, or its repository's files do not read as one.
pub fn git_head(root: &Path) -> Option<Head> {
    let (git_dir, common) = git_dirs(root)?;
    let mut text = read_capped(&git_dir.join("HEAD"), MAX_SMALL)?
        .trim()
        .to_string();
    for _ in 0..MAX_HOPS {
        if is_commit(&text) {
            return Some(Head {
                commit: text,
                dirty: false,
                dirty_checked: false,
            });
        }
        let name = text.strip_prefix("ref:")?.trim().to_string();
        if !is_ref_name(&name) {
            return None;
        }
        // A per-worktree ref sits beside HEAD; the shared ones in the common folder.
        let loose = [git_dir.join(&name), common.join(&name)]
            .into_iter()
            .find_map(|p| read_capped(&p, MAX_SMALL));
        text = match loose {
            Some(t) => t.trim().to_string(),
            None => {
                return packed(&common, &name).map(|commit| Head {
                    commit,
                    dirty: false,
                    dirty_checked: false,
                })
            }
        };
    }
    None
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::testdir::TestDir;

    const A: &str = "0123456789abcdef0123456789abcdef01234567";
    const B: &str = "89abcdef0123456789abcdef0123456789abcdef";

    fn head(commit: &str) -> Option<Head> {
        Some(Head {
            commit: commit.to_string(),
            dirty: false,
            dirty_checked: false,
        })
    }

    #[test]
    fn a_loose_ref() {
        let d = TestDir::new();
        d.write(".git/HEAD", "ref: refs/heads/main\n");
        d.write(".git/refs/heads/main", &format!("{A}\n"));
        d.write(".git/packed-refs", &format!("{B} refs/heads/main\n"));
        // The loose ref wins over the packed one, as git reads them.
        assert_eq!(git_head(d.path()), head(A));
    }

    #[test]
    fn a_packed_ref() {
        let d = TestDir::new();
        d.write(".git/HEAD", "ref: refs/heads/feat/x\n");
        d.write(".git/packed-refs", &format!("# pack-refs with: peeled fully-peeled sorted \n{A} refs/heads/main\n{B} refs/heads/feat/x\n^{A}\n"));
        assert_eq!(git_head(d.path()), head(B));
    }

    #[test]
    fn a_detached_head() {
        let d = TestDir::new();
        d.write(".git/HEAD", &format!("{A}\n"));
        assert_eq!(git_head(d.path()), head(A));
    }

    #[test]
    fn a_symbolic_ref_chain_is_followed_and_a_loop_is_not() {
        let d = TestDir::new();
        d.write(".git/HEAD", "ref: refs/heads/alias\n");
        d.write(".git/refs/heads/alias", "ref: refs/heads/main\n");
        d.write(".git/refs/heads/main", A);
        assert_eq!(git_head(d.path()), head(A));
        d.write(".git/refs/heads/main", "ref: refs/heads/alias\n");
        assert_eq!(git_head(d.path()), None);
    }

    #[test]
    fn a_worktree_gitdir_file() {
        let d = TestDir::new();
        // The main repository, and a worktree checked out beside it.
        d.write("main/.git/refs/heads/main", A);
        d.write("main/.git/packed-refs", &format!("{B} refs/heads/wt\n"));
        d.write("main/.git/worktrees/wt/HEAD", "ref: refs/heads/wt\n");
        d.write("main/.git/worktrees/wt/commondir", "../..\n");
        d.write("wt/.git", "gitdir: ../main/.git/worktrees/wt\n");
        assert_eq!(git_head(&d.path().join("wt")), head(B));
        // A worktree on a detached HEAD.
        d.write("main/.git/worktrees/wt/HEAD", &format!("{A}\n"));
        assert_eq!(git_head(&d.path().join("wt")), head(A));
    }

    #[test]
    fn no_repository_or_a_malformed_one_is_none() {
        let d = TestDir::new();
        assert_eq!(git_head(d.path()), None);
        d.write(".git/HEAD", "ref: refs/heads/main\n");
        // No commit yet: the branch exists nowhere.
        assert_eq!(git_head(d.path()), None);
        for bad in [
            "garbage\n",
            "ref: ../../etc/passwd\n",
            "ref: refs/../../x\n",
            "ref: HEAD\n",
            "0123\n",
            "",
        ] {
            d.write(".git/HEAD", bad);
            assert_eq!(git_head(d.path()), None, "{bad:?}");
        }
        d.write(".git/HEAD", "ref: refs/heads/main\n");
        d.write(".git/refs/heads/main", "not a sha\n");
        assert_eq!(git_head(d.path()), None);
        let e = TestDir::new();
        e.write(".git", "not a gitdir line\n");
        assert_eq!(git_head(e.path()), None);
    }

    #[test]
    fn the_head_serializes_with_dirty_unchecked() {
        let v = serde_json::to_value(head(A).unwrap()).unwrap();
        assert_eq!(
            v,
            serde_json::json!({"commit": A, "dirty": false, "dirtyChecked": false})
        );
    }
}
