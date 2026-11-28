// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! confine is the one guard every command's path goes through: a
//! project-relative slash path the page names becomes a file under a root
//! the user opened, or an error. Nothing outside the root is ever named,
//! whether the path tries to get there by `..`, an absolute path, a
//! backslash, a drive or verbatim prefix, or a symbolic link inside the
//! root that points out of it. No path names anything in a `.git` folder,
//! either as written or once its links are resolved: the repository's own
//! files (hooks, config) are never the app's to touch.
//!
//! A race remains, and is accepted: confine resolves a path, and the
//! command then opens it, so a link swapped in between (by another program
//! writing in the project at that instant) is followed. Closing it needs
//! openat-style calls (O_NOFOLLOW at each step) that std does not offer on
//! every platform. The page cannot make the swap itself: it has no command
//! that creates a link.

use std::path::{Component, Path, PathBuf};

use crate::Refusal;

/// check_rel refuses rel unless it is a clean project-relative slash path:
/// not empty, no leading `/`, no `\`, no empty, `.` or `..` segment, no
/// drive prefix (`C:`), no NUL, and no `.git` segment (is_git). On Windows a
/// `:` anywhere is refused too, as it names an alternate data stream.
pub fn check_rel(rel: &str) -> Result<(), Refusal> {
    let bad = || Refusal::invalid_path(rel);
    if rel.is_empty() || rel.starts_with('/') || rel.contains('\\') || rel.contains('\0') {
        return Err(bad());
    }
    let segments: Vec<&str> = rel.split('/').collect();
    if segments
        .iter()
        .any(|s| s.is_empty() || *s == "." || *s == ".." || is_git(s))
    {
        return Err(bad());
    }
    if is_drive(segments[0]) || (cfg!(windows) && rel.contains(':')) {
        return Err(bad());
    }
    // Belt and braces: what Path makes of it must be plain names alone.
    if !Path::new(rel)
        .components()
        .all(|c| matches!(c, Component::Normal(_)))
    {
        return Err(bad());
    }
    Ok(())
}

/// is_git reports whether a path segment names a `.git` folder, in any case,
/// and with the trailing dots and spaces Windows ignores (`.GIT.`).
pub fn is_git(segment: &str) -> bool {
    segment
        .trim_end_matches(['.', ' '])
        .eq_ignore_ascii_case(".git")
}

/// is_drive reports whether segment is a drive prefix such as `C:` or `c:x`.
fn is_drive(segment: &str) -> bool {
    let b = segment.as_bytes();
    b.len() >= 2 && b[0].is_ascii_alphabetic() && b[1] == b':'
}

/// canonical_root is root with every symbolic link resolved, as the roots
/// are kept: a directory, or an error.
pub fn canonical_root(root: &Path) -> Result<PathBuf, Refusal> {
    let real =
        std::fs::canonicalize(root).map_err(|e| Refusal::io(&root.display().to_string(), &e))?;
    if !real.is_dir() {
        return Err(Refusal::new(
            "NotADirectory",
            format!("{} is not a folder.", root.display()),
        ));
    }
    Ok(real)
}

/// confine is the file rel names under root, which must already be
/// canonical (canonical_root). rel is checked (check_rel), joined onto
/// root, and its nearest existing ancestor, the path itself included, is
/// resolved: its real path must lie under root, compared component by
/// component. A symbolic link that cannot be resolved (one whose target is
/// missing) is refused, as writing through it would create its target. The
/// result is that real ancestor with the rest of rel, not yet made, joined on.
pub fn confine(root: &Path, rel: &str) -> Result<PathBuf, Refusal> {
    check_rel(rel)?;
    let outside = || {
        Refusal::new(
            "OutsideRootError",
            format!("{rel} leads outside the project, so Gantry does not touch it."),
        )
    };
    // Segment by segment: a Windows verbatim root (\\?\C:\…) takes no `/`.
    let mut at = root.to_path_buf();
    for seg in rel.split('/') {
        at.push(seg);
    }
    let mut rest: Vec<std::ffi::OsString> = Vec::new();
    loop {
        match std::fs::symlink_metadata(&at) {
            Ok(_) => {
                let real = std::fs::canonicalize(&at).map_err(|_| outside())?;
                let inside = real.strip_prefix(root).map_err(|_| outside())?;
                if inside
                    .components()
                    .any(|c| is_git(&c.as_os_str().to_string_lossy()))
                {
                    return Err(Refusal::invalid_path(rel));
                }
                let mut out = real;
                for name in rest.iter().rev() {
                    out.push(name);
                }
                return Ok(out);
            }
            Err(e) if e.kind() == std::io::ErrorKind::NotFound => {
                let name = at.file_name().ok_or_else(outside)?.to_os_string();
                rest.push(name);
                if !at.pop() || !at.starts_with(root) {
                    return Err(outside());
                }
            }
            Err(e) => return Err(Refusal::io(rel, &e)),
        }
    }
}

/// confine_parent is, for a file rel names, its folder confined (the root
/// for a top-level file) and its own name, unresolved: for removing a file,
/// where the last component must not be followed (removing a link removes
/// the link, never what it points to).
pub fn confine_parent(root: &Path, rel: &str) -> Result<(PathBuf, String), Refusal> {
    check_rel(rel)?;
    match rel.rsplit_once('/') {
        Some((dir, name)) => Ok((confine(root, dir)?, name.to_string())),
        None => Ok((root.to_path_buf(), rel.to_string())),
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::testdir::TestDir;

    #[test]
    fn check_rel_takes_clean_relative_paths() {
        for ok in [
            "gantry.yaml",
            "docs/design/rulings/a.md",
            "a/b/c.png",
            "dot.in.name",
            ".gitattributes",
            "a/.hidden",
        ] {
            assert!(check_rel(ok).is_ok(), "{ok}");
        }
    }

    #[test]
    fn check_rel_refuses_every_escape_and_unclean_path() {
        for bad in [
            "",
            "/etc/hosts",
            "/",
            "../x",
            "a/../../b",
            "a/..",
            "..",
            ".",
            "./a",
            "a/./b",
            "a//b",
            "a/",
            "C:\\x",
            "C:/x",
            "c:x",
            "C:",
            "\\\\?\\C:\\x",
            "\\\\server\\share",
            "a\\b",
            "a\0b",
        ] {
            let err = check_rel(bad).expect_err(bad);
            assert_eq!(err.name, "InvalidPathError", "{bad}");
        }
    }

    #[test]
    fn confine_maps_a_path_under_the_root() {
        let d = TestDir::new();
        d.write("docs/a.md", "x");
        let root = canonical_root(d.path()).unwrap();
        assert_eq!(
            confine(&root, "docs/a.md").unwrap(),
            root.join("docs").join("a.md")
        );
        // A file not yet made, in folders not yet made.
        assert_eq!(
            confine(&root, "docs/new/b.md").unwrap(),
            root.join("docs").join("new").join("b.md")
        );
    }

    #[test]
    fn confine_refuses_each_review_focus_case() {
        let d = TestDir::new();
        d.write("in.md", "x");
        let root = canonical_root(d.path()).unwrap();
        for bad in ["../x", "/etc/hosts", "C:\\x", "\\\\?\\C:\\x", "a/../../x"] {
            assert!(confine(&root, bad).is_err(), "{bad}");
        }
    }

    #[cfg(unix)]
    #[test]
    fn confine_refuses_a_symlink_that_points_out() {
        let outside = TestDir::new();
        outside.write("secret.txt", "secret");
        let d = TestDir::new();
        std::os::unix::fs::symlink(outside.path().join("secret.txt"), d.path().join("link.txt"))
            .unwrap();
        std::os::unix::fs::symlink(outside.path(), d.path().join("out")).unwrap();
        let root = canonical_root(d.path()).unwrap();
        for bad in [
            "link.txt",
            "out",
            "out/secret.txt",
            "out/new.txt",
            "out/deeper/new.txt",
        ] {
            assert_eq!(
                confine(&root, bad).expect_err(bad).name,
                "OutsideRootError",
                "{bad}"
            );
        }
    }

    #[cfg(unix)]
    #[test]
    fn confine_refuses_a_dangling_symlink() {
        let outside = TestDir::new();
        let d = TestDir::new();
        // Its target does not exist yet: writing through it would make it.
        std::os::unix::fs::symlink(
            outside.path().join("made.txt"),
            d.path().join("dangling.txt"),
        )
        .unwrap();
        let root = canonical_root(d.path()).unwrap();
        assert_eq!(
            confine(&root, "dangling.txt").unwrap_err().name,
            "OutsideRootError"
        );
        assert!(!outside.path().join("made.txt").exists());
    }

    #[cfg(unix)]
    #[test]
    fn confine_follows_a_symlink_that_stays_inside() {
        let d = TestDir::new();
        d.write("real/a.md", "x");
        std::os::unix::fs::symlink(d.path().join("real"), d.path().join("alias")).unwrap();
        let root = canonical_root(d.path()).unwrap();
        assert_eq!(
            confine(&root, "alias/a.md").unwrap(),
            root.join("real").join("a.md")
        );
    }

    #[cfg(unix)]
    #[test]
    fn a_root_reached_through_a_symlink_is_kept_canonical() {
        let d = TestDir::new();
        d.write("proj/a.md", "x");
        std::os::unix::fs::symlink(d.path().join("proj"), d.path().join("via")).unwrap();
        let root = canonical_root(&d.path().join("via")).unwrap();
        assert_eq!(root, std::fs::canonicalize(d.path().join("proj")).unwrap());
        assert!(confine(&root, "a.md").is_ok());
    }

    #[test]
    fn a_sibling_whose_name_extends_the_root_is_outside() {
        // /x/proj-evil is not under /x/proj: compared by component, not by string.
        let d = TestDir::new();
        d.write("proj/a.md", "x");
        d.write("proj-evil/b.md", "x");
        let root = canonical_root(&d.path().join("proj")).unwrap();
        let evil = std::fs::canonicalize(d.path().join("proj-evil")).unwrap();
        assert!(!evil.starts_with(&root));
    }

    #[test]
    fn canonical_root_refuses_a_file() {
        let d = TestDir::new();
        d.write("f.txt", "x");
        assert_eq!(
            canonical_root(&d.path().join("f.txt")).unwrap_err().name,
            "NotADirectory"
        );
    }
}
