// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! git_head is the one process the app spawns: `git`, with a fixed argv
//! and the opened root as its working directory, for the commit a capture
//! is stamped with and whether tracked files differ from it. Nothing the
//! page sends reaches the argv.

use std::path::Path;
use std::process::{Command, Stdio};

use serde::Serialize;

/// The commit HEAD names, and whether tracked files differ from it.
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct Head {
    pub commit: String,
    pub dirty: bool,
}

/// The arguments every git call starts with. core.fsmonitor is off, so a
/// checkout's own config cannot have `git status` run a program of its
/// choosing (a hook set in .git/config); the pager and optional locks are
/// off, as nothing reads git's output but this.
const PRELUDE: [&str; 4] = [
    "-c",
    "core.fsmonitor=false",
    "--no-optional-locks",
    "--no-pager",
];

/// The two commands, whole: the commit, then the tracked changes.
pub const REV_PARSE: [&str; 2] = ["rev-parse", "HEAD"];
pub const STATUS: [&str; 3] = ["status", "--porcelain", "--untracked-files=no"];

/// run is git's standard output for args at root, or None when git is
/// missing, fails, or says something that is not UTF-8.
fn run(git: &str, root: &Path, args: &[&str]) -> Option<String> {
    let mut cmd = Command::new(git);
    cmd.args(PRELUDE)
        .args(args)
        .current_dir(root)
        .stdin(Stdio::null())
        .stderr(Stdio::null());
    // Settings from the environment that would point git at another
    // repository, or another config, than the root's own.
    for var in [
        "GIT_DIR",
        "GIT_WORK_TREE",
        "GIT_INDEX_FILE",
        "GIT_CONFIG_PARAMETERS",
        "GIT_CONFIG_COUNT",
        "GIT_EXTERNAL_DIFF",
    ] {
        cmd.env_remove(var);
    }
    #[cfg(windows)]
    {
        use std::os::windows::process::CommandExt;
        // CREATE_NO_WINDOW: no console flashes up for git.
        cmd.creation_flags(0x0800_0000);
    }
    let out = cmd.output().ok()?;
    if !out.status.success() {
        return None;
    }
    String::from_utf8(out.stdout).ok()
}

/// git_head is root's HEAD commit and whether tracked files differ from it,
/// or None when git is missing, root is not in a work tree, or it has no
/// commit yet.
pub fn git_head(root: &Path) -> Option<Head> {
    git_head_with("git", root)
}

/// git_head_with is git_head with the git program named, for the tests.
fn git_head_with(git: &str, root: &Path) -> Option<Head> {
    let commit = run(git, root, &REV_PARSE)?.trim().to_string();
    if commit.is_empty() || !commit.bytes().all(|b| b.is_ascii_hexdigit()) {
        return None;
    }
    let status = run(git, root, &STATUS)?;
    Some(Head {
        commit,
        dirty: !status.trim().is_empty(),
    })
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::testdir::TestDir;

    fn has_git() -> bool {
        Command::new("git")
            .arg("--version")
            .output()
            .map(|o| o.status.success())
            .unwrap_or(false)
    }

    fn git(dir: &Path, args: &[&str]) {
        let ok = Command::new("git")
            .args([
                "-c",
                "user.name=Gantry Test",
                "-c",
                "user.email=test@example.invalid",
                "-c",
                "commit.gpgsign=false",
            ])
            .args(args)
            .current_dir(dir)
            .output()
            .unwrap()
            .status
            .success();
        assert!(ok, "git {args:?}");
    }

    #[test]
    fn the_argv_is_fixed() {
        assert_eq!(REV_PARSE, ["rev-parse", "HEAD"]);
        assert_eq!(STATUS, ["status", "--porcelain", "--untracked-files=no"]);
        assert!(PRELUDE.contains(&"core.fsmonitor=false"));
    }

    #[test]
    fn no_git_or_no_work_tree_is_none() {
        let d = TestDir::new();
        assert_eq!(git_head_with("gantry-no-such-git-program", d.path()), None);
        if has_git() {
            // A temporary folder outside any repository.
            assert_eq!(git_head(d.path()), None);
        }
    }

    #[test]
    fn a_repository_gives_its_commit_and_whether_it_is_dirty() {
        if !has_git() {
            eprintln!("skipped: no git on PATH");
            return;
        }
        let d = TestDir::new();
        git(d.path(), &["init", "-q"]);
        // No commit yet.
        assert_eq!(git_head(d.path()), None);
        d.write("a.md", "one");
        git(d.path(), &["add", "a.md"]);
        git(d.path(), &["commit", "-q", "-m", "one"]);
        let head = git_head(d.path()).unwrap();
        assert_eq!(head.commit.len(), 40);
        assert!(!head.dirty);
        // An untracked file is not dirt; a changed tracked one is.
        d.write("new.md", "x");
        assert!(!git_head(d.path()).unwrap().dirty);
        d.write("a.md", "two");
        let after = git_head(d.path()).unwrap();
        assert!(after.dirty);
        assert_eq!(after.commit, head.commit);
    }
}
