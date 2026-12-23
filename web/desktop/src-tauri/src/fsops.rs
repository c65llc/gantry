// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! fsops is every file operation the page may ask for, on one opened root:
//! list, read (in full, the head, the bytes), stat and write. Every path
//! goes through confine first. A write is checked whole before any of it
//! happens: no deletion outside `<content>/generated/`, no write to a file
//! the last read gave only the head of, and every path confined. Each file
//! is written atomically: to a temporary file beside it, synced, then
//! renamed over it.

use std::collections::{BTreeMap, HashSet};
use std::fs;
use std::io::{Read, Write};
use std::path::{Path, PathBuf};

use serde::Serialize;

use crate::confine::{confine, confine_parent, is_git};
use crate::Refusal;

/// The folders a listing skips anywhere: version control and installed
/// packages, as web/core's SKIPPED_DIRS does, so the app reads a project
/// exactly as the PWA and the VS Code extension do.
pub const SKIPPED_DIRS: [&str; 2] = [".git", "node_modules"];

/// The most bytes read_head returns: web/app's MAX_HEAD_BYTES.
pub const MAX_HEAD_BYTES: u64 = 64 * 1024;

/// The largest file read_text or read_blob reads, and the largest blob a
/// write takes: evidence over 64 MiB is refused, as core.capture refuses it.
pub const MAX_FILE_BYTES: u64 = 64 * 1024 * 1024;

/// A file's modified time, in milliseconds since the epoch, and its size in bytes.
#[derive(Debug, Clone, Copy, PartialEq, Serialize)]
pub struct Stamp {
    pub mtime: f64,
    pub size: u64,
}

/// list is every file under root, at any depth, as project-relative slash
/// paths in order. SKIPPED_DIRS are skipped, symbolic links to folders are
/// not followed, a link to a file is listed only when it resolves inside
/// the root (and not into .git). Symlinked .gitignore files and names
/// that are not UTF-8 are left out.
pub fn list(root: &Path) -> Result<Vec<String>, Refusal> {
    let mut out = Vec::new();
    walk(root, root, "", &mut out)?;
    out.sort();
    Ok(out)
}

fn walk(root: &Path, dir: &Path, prefix: &str, out: &mut Vec<String>) -> Result<(), Refusal> {
    let entries = fs::read_dir(dir).map_err(|e| Refusal::io(prefix, &e))?;
    for entry in entries {
        let entry = entry.map_err(|e| Refusal::io(prefix, &e))?;
        let Ok(name) = entry.file_name().into_string() else {
            continue;
        };
        let rel = format!("{prefix}{name}");
        let kind = entry.file_type().map_err(|e| Refusal::io(&rel, &e))?;
        if kind.is_dir() {
            if !SKIPPED_DIRS.contains(&name.as_str()) && !is_git(&name) {
                walk(root, &entry.path(), &format!("{rel}/"), out)?;
            }
        } else if kind.is_file() {
            out.push(rel);
        } else if kind.is_symlink()
            && name != ".gitignore"
            && entry.path().is_file()
            && confine(root, &rel).is_ok()
        {
            // A link to a file is listed only when it resolves inside the
            // root, and not into .git: confine's own test.
            out.push(rel);
        }
    }
    Ok(())
}

/// open_file opens the file rel names under root for reading, or None when
/// there is none; a folder is no file.
fn open_file(root: &Path, rel: &str) -> Result<Option<(fs::File, u64)>, Refusal> {
    let path = confine(root, rel)?;
    match fs::metadata(&path) {
        Ok(m) if m.is_file() => {}
        Ok(_) => return Ok(None),
        Err(e) if e.kind() == std::io::ErrorKind::NotFound => return Ok(None),
        Err(e) => return Err(Refusal::io(rel, &e)),
    }
    let f = fs::File::open(&path).map_err(|e| Refusal::io(rel, &e))?;
    let size = f.metadata().map_err(|e| Refusal::io(rel, &e))?.len();
    Ok(Some((f, size)))
}

fn too_big(rel: &str) -> Refusal {
    Refusal::new(
        "TooBigError",
        format!("{rel} is over {MAX_FILE_BYTES} bytes, more than Gantry reads."),
    )
}

/// read_bytes is the whole file, or None when there is none.
pub fn read_bytes(root: &Path, rel: &str) -> Result<Option<Vec<u8>>, Refusal> {
    let Some((f, size)) = open_file(root, rel)? else {
        return Ok(None);
    };
    if size > MAX_FILE_BYTES {
        return Err(too_big(rel));
    }
    let mut buf = Vec::with_capacity(size as usize);
    // One byte past the cap tells a file that grew since its stat.
    f.take(MAX_FILE_BYTES + 1)
        .read_to_end(&mut buf)
        .map_err(|e| Refusal::io(rel, &e))?;
    if buf.len() as u64 > MAX_FILE_BYTES {
        return Err(too_big(rel));
    }
    Ok(Some(buf))
}

/// read_text is the file's text (invalid UTF-8 replaced, as a browser's
/// File.text() does), or None when there is none.
pub fn read_text(root: &Path, rel: &str) -> Result<Option<String>, Refusal> {
    Ok(read_bytes(root, rel)?.map(|b| String::from_utf8_lossy(&b).into_owned()))
}

/// read_head is the file's first n bytes as text, decoded as read_text
/// decodes, or None when there is none.
pub fn read_head(root: &Path, rel: &str, n: u64) -> Result<Option<String>, Refusal> {
    if n > MAX_HEAD_BYTES {
        return Err(Refusal::new(
            "InvalidArgument",
            format!("a head is at most {MAX_HEAD_BYTES} bytes"),
        ));
    }
    let Some((f, _)) = open_file(root, rel)? else {
        return Ok(None);
    };
    let mut buf = Vec::new();
    f.take(n)
        .read_to_end(&mut buf)
        .map_err(|e| Refusal::io(rel, &e))?;
    Ok(Some(String::from_utf8_lossy(&buf).into_owned()))
}

/// stat is the file's stamp, or None when there is no such file.
pub fn stat(root: &Path, rel: &str) -> Result<Option<Stamp>, Refusal> {
    let path = confine(root, rel)?;
    let m = match fs::metadata(&path) {
        Ok(m) if m.is_file() => m,
        Ok(_) => return Ok(None),
        Err(e) if e.kind() == std::io::ErrorKind::NotFound => return Ok(None),
        Err(e) => return Err(Refusal::io(rel, &e)),
    };
    let mtime = m
        .modified()
        .ok()
        .and_then(|t| t.duration_since(std::time::UNIX_EPOCH).ok())
        .map_or(0.0, |d| d.as_secs_f64() * 1000.0);
    Ok(Some(Stamp {
        mtime,
        size: m.len(),
    }))
}

/// The folders a write is confined to, resolved: the content directory,
/// and its generated/ folder, the only place a file may be deleted from.
/// generated is None when generated/ is not plainly a folder of content (a
/// link to elsewhere): then nothing may be deleted.
pub struct Bounds {
    content: PathBuf,
    generated: Option<PathBuf>,
}

/// bounds resolves content (`.` or a clean relative folder, as gantry.yaml
/// gives it) under root.
pub fn bounds(root: &Path, content: &str) -> Result<Bounds, Refusal> {
    let (dir, generated_rel) = if content == "." {
        (root.to_path_buf(), "generated".to_string())
    } else {
        (confine(root, content)?, format!("{content}/generated"))
    };
    let generated = confine(root, &generated_rel)?;
    let plain = generated == dir.join("generated");
    Ok(Bounds {
        content: dir,
        generated: plain.then_some(generated),
    })
}

fn outside_content(rel: &str) -> Refusal {
    Refusal::new(
        "OutsideContentError",
        format!("{rel} is not under the project's content directory, so Gantry does not write it."),
    )
}

/// What one write does to one file.
enum Op {
    Text(String),
    Bytes(Vec<u8>),
    Delete,
}

/// target is where a text or blob write of rel lands: confined, under the
/// content directory once resolved, and not a file a read gave only the
/// head of (heads holds their resolved paths, so no alias reaches one).
fn target(
    root: &Path,
    b: &Bounds,
    rel: &str,
    heads: &HashSet<PathBuf>,
) -> Result<PathBuf, Refusal> {
    let path = confine(root, rel)?;
    if !path.starts_with(&b.content) || path == b.content {
        return Err(outside_content(rel));
    }
    if in_vendor(root, &path) {
        return Err(Refusal::vendored_base(rel));
    }
    if heads.contains(&path) {
        return Err(Refusal::partial_write(rel));
    }
    Ok(path)
}

/// in_vendor reports whether path (resolved, under root) is in the
/// vendored copy of a base, `.gantry/base/` (in any case), which only
/// `gantry extends vendor` writes. The page refuses it first; this holds
/// with content `.`, where the copy is under the content directory.
fn in_vendor(root: &Path, path: &Path) -> bool {
    let Ok(rel) = path.strip_prefix(root) else {
        return false;
    };
    let mut parts = rel
        .components()
        .map(|c| c.as_os_str().to_string_lossy().to_ascii_lowercase());
    parts.next().as_deref() == Some(".gantry") && parts.next().as_deref() == Some("base")
}

/// write applies changes (text, or None to delete) and blobs (base64
/// bytes) under root, within b (bounds: the content directory gantry.yaml
/// names, which Rust read itself). heads is the resolved path of every file
/// a read gave only the head of. The whole write is checked first and
/// refused, writing nothing, when any path is not confined, resolves
/// outside the content directory, is in both maps, or is one of heads; a
/// deletion's folder does not resolve to `<content>/generated/` itself, and
/// it is not of a file the app made and nothing changed since (is_own); or
/// a blob is not base64 or is too big. Then each file is written
/// atomically, in path order; a deletion removes the name itself, never
/// what a link there points to. It gives the paths written.
pub fn write(
    root: &Path,
    b: &Bounds,
    changes: &BTreeMap<String, Option<String>>,
    blobs: &BTreeMap<String, String>,
    heads: &HashSet<PathBuf>,
    is_own: &dyn Fn(&str) -> bool,
) -> Result<Vec<String>, Refusal> {
    let mut plan: BTreeMap<String, (PathBuf, Op)> = BTreeMap::new();
    for (rel, value) in changes {
        let (path, op) = match value {
            Some(text) => (target(root, b, rel, heads)?, Op::Text(text.clone())),
            // Undoing the edit that made the file, reached through no link.
            None if is_own(rel) && target(root, b, rel, heads)? == root.join(rel) => {
                (root.join(rel), Op::Delete)
            }
            None => {
                let (dir, name) = confine_parent(root, rel)?;
                match &b.generated {
                    Some(g) if dir.starts_with(g) => (dir.join(name), Op::Delete),
                    _ => return Err(Refusal::deletion_refused(rel)),
                }
            }
        };
        plan.insert(rel.clone(), (path, op));
    }
    for (rel, data) in blobs {
        if plan.contains_key(rel) {
            return Err(Refusal::new(
                "InvalidArgument",
                format!("{rel} is both a text change and a blob"),
            ));
        }
        let path = target(root, b, rel, heads)?;
        let bytes = decode_base64(data).ok_or_else(|| {
            Refusal::new("InvalidArgument", format!("{rel}: the blob is not base64"))
        })?;
        if bytes.len() as u64 > MAX_FILE_BYTES {
            return Err(too_big(rel));
        }
        plan.insert(rel.clone(), (path, Op::Bytes(bytes)));
    }
    let mut written = Vec::new();
    for (rel, (path, op)) in plan {
        match op {
            Op::Text(t) => atomic_write(&path, t.as_bytes()),
            Op::Bytes(b) => atomic_write(&path, &b),
            Op::Delete => match fs::remove_file(&path) {
                Err(e) if e.kind() != std::io::ErrorKind::NotFound => Err(e),
                _ => Ok(()),
            },
        }
        .map_err(|e| Refusal::io(&rel, &e))?;
        written.push(rel);
    }
    Ok(written)
}

/// temp_name is a name for a temporary file beside target, unlikely to be
/// taken: `<target>.gantry-tmp-<random>`.
fn temp_name(target: &Path) -> PathBuf {
    use std::hash::{BuildHasher, Hasher};
    use std::sync::atomic::{AtomicU64, Ordering};
    static COUNT: AtomicU64 = AtomicU64::new(0);
    // RandomState is seeded from the OS's randomness, once per process,
    // and varies per instance; the count and the clock vary it further.
    let mut h = std::collections::hash_map::RandomState::new().build_hasher();
    h.write_u64(COUNT.fetch_add(1, Ordering::Relaxed));
    h.write_u128(
        std::time::SystemTime::now()
            .duration_since(std::time::UNIX_EPOCH)
            .map_or(0, |d| d.as_nanos()),
    );
    h.write_u32(std::process::id());
    let mut name = target.file_name().unwrap_or_default().to_os_string();
    name.push(format!(".gantry-tmp-{:016x}", h.finish()));
    target.with_file_name(name)
}

/// atomic_write writes data to path: to a temporary file in the same
/// folder (made if missing), synced to disk, then renamed over path, so a
/// reader sees the old file or the new one, never part of either.
pub fn atomic_write(path: &Path, data: &[u8]) -> std::io::Result<()> {
    if let Some(dir) = path.parent() {
        fs::create_dir_all(dir)?;
    }
    let tmp = temp_name(path);
    let result = (|| {
        let mut f = fs::OpenOptions::new()
            .write(true)
            .create_new(true)
            .open(&tmp)?;
        f.write_all(data)?;
        f.sync_all()?;
        drop(f);
        fs::rename(&tmp, path)
    })();
    if result.is_err() {
        let _ = fs::remove_file(&tmp);
    }
    result
}

/// decode_base64 decodes standard base64 (RFC 4648, with padding), or None
/// when s is not that. Written here, as no base64 crate is among the
/// allowed dependencies.
pub fn decode_base64(s: &str) -> Option<Vec<u8>> {
    fn val(c: u8) -> Option<u32> {
        Some(match c {
            b'A'..=b'Z' => c - b'A',
            b'a'..=b'z' => c - b'a' + 26,
            b'0'..=b'9' => c - b'0' + 52,
            b'+' => 62,
            b'/' => 63,
            _ => return None,
        } as u32)
    }
    let b = s.as_bytes();
    if !b.len().is_multiple_of(4) {
        return None;
    }
    let mut out = Vec::with_capacity(b.len() / 4 * 3);
    for (i, chunk) in b.chunks(4).enumerate() {
        let last = i == b.len() / 4 - 1;
        let pad = chunk.iter().rev().take_while(|&&c| c == b'=').count();
        if pad > 2 || (pad > 0 && !last) {
            return None;
        }
        let mut n: u32 = 0;
        for &c in &chunk[..4 - pad] {
            n = (n << 6) | val(c)?;
        }
        n <<= 6 * pad as u32;
        let bytes = [(n >> 16) as u8, (n >> 8) as u8, n as u8];
        // The bits padding drops must be zero, or the text is not canonical.
        match pad {
            0 => out.extend_from_slice(&bytes),
            1 if bytes[2] == 0 => out.extend_from_slice(&bytes[..2]),
            2 if bytes[1] == 0 && bytes[2] == 0 => out.push(bytes[0]),
            _ => return None,
        }
    }
    Some(out)
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::confine::canonical_root;
    use crate::testdir::TestDir;

    fn root(d: &TestDir) -> PathBuf {
        canonical_root(d.path()).unwrap()
    }

    fn changes(items: &[(&str, Option<&str>)]) -> BTreeMap<String, Option<String>> {
        items
            .iter()
            .map(|(p, v)| (p.to_string(), v.map(str::to_string)))
            .collect()
    }

    #[test]
    fn list_skips_git_and_node_modules_and_sorts() {
        let d = TestDir::new();
        for p in [
            "gantry.yaml",
            "docs/b.md",
            "docs/a.md",
            ".git/HEAD",
            "node_modules/x/a.md",
            "docs/node_modules/y.md",
            ".github/ci.yml",
        ] {
            d.write(p, "x");
        }
        assert_eq!(
            list(&root(&d)).unwrap(),
            vec![".github/ci.yml", "docs/a.md", "docs/b.md", "gantry.yaml"]
        );
    }

    #[cfg(unix)]
    #[test]
    fn list_does_not_follow_a_folder_link() {
        let outside = TestDir::new();
        outside.write("secret.md", "x");
        let d = TestDir::new();
        d.write("a.md", "x");
        std::os::unix::fs::symlink(outside.path(), d.path().join("out")).unwrap();
        assert_eq!(list(&root(&d)).unwrap(), vec!["a.md"]);
    }

    #[test]
    fn reads_text_heads_bytes_and_stats() {
        let d = TestDir::new();
        d.write("a.md", "héllo");
        let r = root(&d);
        assert_eq!(read_text(&r, "a.md").unwrap().as_deref(), Some("héllo"));
        assert_eq!(read_text(&r, "missing.md").unwrap(), None);
        // Two bytes cut é in half: replaced, as TextDecoder replaces it.
        assert_eq!(
            read_head(&r, "a.md", 2).unwrap().as_deref(),
            Some("h\u{FFFD}")
        );
        assert_eq!(read_head(&r, "missing.md", 2).unwrap(), None);
        assert!(read_head(&r, "a.md", MAX_HEAD_BYTES + 1).is_err());
        assert_eq!(read_bytes(&r, "a.md").unwrap().unwrap(), "héllo".as_bytes());
        let s = stat(&r, "a.md").unwrap().unwrap();
        assert_eq!(s.size, 6);
        assert!(s.mtime > 0.0);
        assert_eq!(stat(&r, "missing.md").unwrap(), None);
        // A folder is not a file.
        d.write("dir/x.md", "x");
        assert_eq!(stat(&r, "dir").unwrap(), None);
        assert_eq!(read_text(&r, "dir").unwrap(), None);
    }

    /// w writes under content, with heads named by relative path (resolved, as Desktop keeps them).
    fn w(
        r: &Path,
        content: &str,
        ch: &[(&str, Option<&str>)],
        blobs: &[(&str, &str)],
        heads: &[&str],
    ) -> Result<Vec<String>, Refusal> {
        let b = bounds(r, content)?;
        let heads: HashSet<PathBuf> = heads.iter().map(|h| confine(r, h).unwrap()).collect();
        let blobs: BTreeMap<String, String> = blobs
            .iter()
            .map(|(p, d)| (p.to_string(), d.to_string()))
            .collect();
        write(r, &b, &changes(ch), &blobs, &heads, &|_| false)
    }

    #[test]
    fn every_read_and_write_is_confined() {
        let d = TestDir::new();
        let r = root(&d);
        for bad in ["../x", "/etc/hosts", "C:\\x", "\\\\?\\C:\\x"] {
            assert!(read_text(&r, bad).is_err(), "{bad}");
            assert!(read_head(&r, bad, 10).is_err(), "{bad}");
            assert!(read_bytes(&r, bad).is_err(), "{bad}");
            assert!(stat(&r, bad).is_err(), "{bad}");
            assert!(w(&r, ".", &[(bad, Some("x"))], &[], &[]).is_err(), "{bad}");
            assert!(w(&r, ".", &[], &[(bad, "eA==")], &[],).is_err(), "{bad}");
        }
    }

    #[test]
    fn nothing_in_a_git_folder_is_read_or_written_in_any_case() {
        let d = TestDir::new();
        d.write(".git/config", "[core]");
        d.write(".git/hooks/pre-commit", "#!/bin/sh");
        let r = root(&d);
        for bad in [
            ".git/config",
            ".GIT/config",
            ".Git/hooks/pre-commit",
            "docs/.git/x",
            ".git./config",
        ] {
            assert!(read_text(&r, bad).is_err(), "{bad}");
            assert!(stat(&r, bad).is_err(), "{bad}");
            assert!(
                w(&r, ".", &[(bad, Some("pwned"))], &[], &[]).is_err(),
                "{bad}"
            );
        }
        assert_eq!(d.read(".git/config"), "[core]");
    }

    #[cfg(unix)]
    #[test]
    fn a_link_into_the_git_folder_is_refused() {
        let d = TestDir::new();
        d.write(".git/hooks/pre-commit", "#!/bin/sh");
        d.write("docs/design/rulings/a.md", "x");
        std::os::unix::fs::symlink(
            d.path().join(".git/hooks"),
            d.path().join("docs/design/hooks"),
        )
        .unwrap();
        let r = root(&d);
        let err = w(
            &r,
            "docs/design",
            &[("docs/design/hooks/pre-commit", Some("pwned"))],
            &[],
            &[],
        )
        .unwrap_err();
        assert_eq!(err.name, "InvalidPathError");
        assert!(read_text(&r, "docs/design/hooks/pre-commit").is_err());
        assert_eq!(d.read(".git/hooks/pre-commit"), "#!/bin/sh");
    }

    #[test]
    fn writes_stay_under_the_content_directory() {
        let d = TestDir::new();
        d.write("gantry.yaml", "version: 1\n");
        d.write("docs/design/rulings/a.md", "x");
        let r = root(&d);
        for bad in [
            "gantry.yaml",
            "README.md",
            "docs/other.md",
            "docs/design-x/a.md",
            "src/main.rs",
        ] {
            let err = w(&r, "docs/design", &[(bad, Some("forged"))], &[], &[]).unwrap_err();
            assert_eq!(err.name, "OutsideContentError", "{bad}");
            assert!(
                w(&r, "docs/design", &[], &[(bad, "eA==")], &[]).is_err(),
                "{bad}"
            );
        }
        assert_eq!(d.read("gantry.yaml"), "version: 1\n");
        assert!(!d.path().join("README.md").exists());
        // With content ".", the whole project is content, .git aside.
        assert!(w(&r, ".", &[("README.md", Some("ok"))], &[], &[]).is_ok());
    }

    #[test]
    fn no_write_reaches_the_vendored_copy_of_a_base() {
        let d = TestDir::new();
        d.write("gantry.yaml", "version: 1\n");
        d.write(".gantry/base/suite/gantry.yaml", "version: 1\n");
        let r = root(&d);
        for bad in [
            ".gantry/base/suite/gantry.yaml",
            ".gantry/base/suite/new.md",
            ".GANTRY/Base/x.md",
        ] {
            let err = w(&r, ".", &[(bad, Some("forged"))], &[], &[]).unwrap_err();
            assert_eq!(err.name, "VendoredBaseError", "{bad}");
            assert!(w(&r, ".", &[], &[(bad, "eA==")], &[]).is_err(), "{bad}");
        }
        assert_eq!(d.read(".gantry/base/suite/gantry.yaml"), "version: 1\n");
        assert!(w(
            &r,
            ".",
            &[(".gantry/lint.baseline.json", Some("{}"))],
            &[],
            &[]
        )
        .is_ok());
    }

    #[cfg(unix)]
    #[test]
    fn no_command_reads_or_writes_through_a_link_that_points_out() {
        let outside = TestDir::new();
        outside.write("secret.txt", "secret");
        let d = TestDir::new();
        std::os::unix::fs::symlink(outside.path().join("secret.txt"), d.path().join("link.txt"))
            .unwrap();
        std::os::unix::fs::symlink(outside.path(), d.path().join("out")).unwrap();
        let r = root(&d);
        for bad in ["link.txt", "out/secret.txt"] {
            assert!(read_text(&r, bad).is_err());
            assert!(read_head(&r, bad, 3).is_err());
            assert!(read_bytes(&r, bad).is_err());
            assert!(stat(&r, bad).is_err());
        }
        assert!(w(&r, ".", &[("link.txt", Some("pwned"))], &[], &[]).is_err());
        assert!(w(&r, ".", &[("out/new.txt", Some("pwned"))], &[], &[]).is_err());
        assert!(w(&r, "out", &[("out/generated/secret.txt", None)], &[], &[]).is_err());
        assert_eq!(
            fs::read_to_string(outside.path().join("secret.txt")).unwrap(),
            "secret"
        );
        assert!(!outside.path().join("new.txt").exists());
    }

    #[cfg(unix)]
    #[test]
    fn list_leaves_out_a_file_link_that_points_out() {
        let outside = TestDir::new();
        outside.write("secret.md", "x");
        let d = TestDir::new();
        d.write("a.md", "x");
        d.write(".git/config", "x");
        std::os::unix::fs::symlink(outside.path().join("secret.md"), d.path().join("out.md"))
            .unwrap();
        std::os::unix::fs::symlink(d.path().join("a.md"), d.path().join("in.md")).unwrap();
        std::os::unix::fs::symlink(d.path().join(".git/config"), d.path().join("cfg.md")).unwrap();
        std::os::unix::fs::symlink("a.md", d.path().join(".gitignore")).unwrap();
        assert_eq!(list(&root(&d)).unwrap(), vec!["a.md", "in.md"]);
    }

    #[test]
    fn write_is_atomic_and_leaves_no_temporary_file() {
        let d = TestDir::new();
        d.write("docs/design/rulings/a.md", "old");
        let r = root(&d);
        let got = w(
            &r,
            "docs/design",
            &[
                ("docs/design/rulings/a.md", Some("new")),
                ("docs/design/defects/D-1.md", Some("made")),
            ],
            &[("docs/design/evidence/blobs/x.png", "iVBORw==")],
            &[],
        )
        .unwrap();
        assert_eq!(
            got,
            vec![
                "docs/design/defects/D-1.md",
                "docs/design/evidence/blobs/x.png",
                "docs/design/rulings/a.md"
            ]
        );
        assert_eq!(d.read("docs/design/rulings/a.md"), "new");
        assert_eq!(d.read("docs/design/defects/D-1.md"), "made");
        assert_eq!(
            fs::read(d.path().join("docs/design/evidence/blobs/x.png")).unwrap(),
            [0x89, b'P', b'N', b'G']
        );
        let names: Vec<String> = fs::read_dir(d.path().join("docs/design/rulings"))
            .unwrap()
            .map(|e| e.unwrap().file_name().into_string().unwrap())
            .collect();
        assert_eq!(names, vec!["a.md"]);
    }

    #[test]
    fn atomic_write_replaces_by_rename_and_cleans_up_on_failure() {
        let d = TestDir::new();
        d.write("a.md", "old");
        atomic_write(&d.path().join("a.md"), b"new").unwrap();
        assert_eq!(d.read("a.md"), "new");
        // The target is a folder: the rename fails, and the temporary file goes.
        d.write("dir/x.md", "x");
        assert!(atomic_write(&d.path().join("dir"), b"new").is_err());
        let left: Vec<String> = fs::read_dir(d.path())
            .unwrap()
            .map(|e| e.unwrap().file_name().into_string().unwrap())
            .filter(|n| n.contains(".gantry-tmp-"))
            .collect();
        assert!(left.is_empty(), "{left:?}");
    }

    #[test]
    fn temporary_names_differ() {
        let p = Path::new("/x/a.md");
        let a = temp_name(p);
        let b = temp_name(p);
        assert_ne!(a, b);
        assert!(a
            .file_name()
            .unwrap()
            .to_str()
            .unwrap()
            .starts_with("a.md.gantry-tmp-"));
        assert_eq!(a.parent(), p.parent());
    }

    #[test]
    fn deletion_outside_generated_is_refused_and_nothing_is_written() {
        let d = TestDir::new();
        d.write("docs/design/rulings/a.md", "keep");
        d.write("docs/design/generated/index.md", "gen");
        let r = root(&d);
        for content in ["docs/design", "."] {
            let err = w(
                &r,
                content,
                &[
                    ("docs/design/defects/D-9.md", Some("new")),
                    ("docs/design/rulings/a.md", None),
                ],
                &[],
                &[],
            )
            .unwrap_err();
            assert_eq!(err.name, "DeletionRefusedError");
            assert_eq!(d.read("docs/design/rulings/a.md"), "keep");
            assert!(!d.path().join("docs/design/defects/D-9.md").exists());
        }
        // A sibling whose name only begins like generated/ is not under it.
        let err = w(
            &r,
            "docs/design",
            &[("docs/design/generated-x/a.md", None)],
            &[],
            &[],
        )
        .unwrap_err();
        assert_eq!(err.name, "DeletionRefusedError");
        // Under generated/, the deletion happens; a missing file is no error.
        w(
            &r,
            "docs/design",
            &[
                ("docs/design/generated/index.md", None),
                ("docs/design/generated/gone.md", None),
            ],
            &[],
            &[],
        )
        .unwrap();
        assert!(!d.path().join("docs/design/generated/index.md").exists());
        // With content ".", generated/ is at the root.
        d.write("generated/x.md", "gen");
        w(&r, ".", &[("generated/x.md", None)], &[], &[]).unwrap();
        assert!(!d.path().join("generated/x.md").exists());
    }

    #[cfg(unix)]
    #[test]
    fn deleting_a_generated_link_removes_the_link_never_its_target() {
        let d = TestDir::new();
        d.write("docs/design/rulings/a.md", "keep");
        d.write("docs/design/generated/.keep", "");
        std::os::unix::fs::symlink(
            d.path().join("docs/design/rulings/a.md"),
            d.path().join("docs/design/generated/x.md"),
        )
        .unwrap();
        let r = root(&d);
        w(
            &r,
            "docs/design",
            &[("docs/design/generated/x.md", None)],
            &[],
            &[],
        )
        .unwrap();
        assert!(fs::symlink_metadata(d.path().join("docs/design/generated/x.md")).is_err());
        assert_eq!(d.read("docs/design/rulings/a.md"), "keep");
    }

    #[cfg(unix)]
    #[test]
    fn a_generated_folder_that_is_a_link_deletes_nothing() {
        let d = TestDir::new();
        d.write("docs/design/rulings/a.md", "keep");
        std::os::unix::fs::symlink(
            d.path().join("docs/design/rulings"),
            d.path().join("docs/design/generated"),
        )
        .unwrap();
        let r = root(&d);
        let err = w(
            &r,
            "docs/design",
            &[("docs/design/generated/a.md", None)],
            &[],
            &[],
        )
        .unwrap_err();
        assert_eq!(err.name, "DeletionRefusedError");
        assert_eq!(d.read("docs/design/rulings/a.md"), "keep");
    }

    #[test]
    fn content_must_be_a_clean_relative_path() {
        let d = TestDir::new();
        let r = root(&d);
        for bad in [
            "",
            "/",
            "..",
            "../docs",
            "/etc",
            "C:\\x",
            "docs/../..",
            ".git",
        ] {
            assert_eq!(
                bounds(&r, bad).err().map(|e| e.name),
                Some("InvalidPathError".to_string()),
                "{bad}"
            );
        }
    }

    #[test]
    fn a_partial_head_is_never_written() {
        let d = TestDir::new();
        d.write("docs/design/evidence/blobs/x.png", "bytes");
        let r = root(&d);
        let head = ["docs/design/evidence/blobs/x.png"];
        let err = w(
            &r,
            "docs/design",
            &[("docs/design/evidence/blobs/x.png", Some("trunc"))],
            &[],
            &head,
        )
        .unwrap_err();
        assert_eq!(err.name, "PartialWriteError");
        let err = w(
            &r,
            "docs/design",
            &[],
            &[("docs/design/evidence/blobs/x.png", "eA==")],
            &head,
        )
        .unwrap_err();
        assert_eq!(err.name, "PartialWriteError");
        assert_eq!(d.read("docs/design/evidence/blobs/x.png"), "bytes");
    }

    #[cfg(unix)]
    #[test]
    fn an_alias_of_a_partial_head_is_never_written() {
        let d = TestDir::new();
        d.write("docs/design/evidence/blobs/x.png", "bytes");
        std::os::unix::fs::symlink(
            d.path().join("docs/design/evidence/blobs/x.png"),
            d.path().join("docs/design/alias.png"),
        )
        .unwrap();
        let r = root(&d);
        let err = w(
            &r,
            "docs/design",
            &[("docs/design/alias.png", Some("trunc"))],
            &[],
            &["docs/design/evidence/blobs/x.png"],
        )
        .unwrap_err();
        assert_eq!(err.name, "PartialWriteError");
        assert_eq!(d.read("docs/design/evidence/blobs/x.png"), "bytes");
    }

    #[test]
    fn a_bad_blob_or_a_path_in_both_maps_is_refused() {
        let d = TestDir::new();
        let r = root(&d);
        assert!(w(&r, ".", &[], &[("a.png", "not base64!")], &[]).is_err());
        assert!(w(&r, ".", &[("a.png", Some("x"))], &[("a.png", "eA==")], &[]).is_err());
        assert!(!d.path().join("a.png").exists());
    }

    #[test]
    fn decode_base64_reads_standard_base64_only() {
        assert_eq!(decode_base64("").unwrap(), b"");
        assert_eq!(decode_base64("Zg==").unwrap(), b"f");
        assert_eq!(decode_base64("Zm8=").unwrap(), b"fo");
        assert_eq!(decode_base64("Zm9v").unwrap(), b"foo");
        assert_eq!(decode_base64("Zm9vYmFy").unwrap(), b"foobar");
        assert_eq!(decode_base64("+/+/").unwrap(), [0xfb, 0xff, 0xbf]);
        for bad in [
            "Zg", "Zg=", "Z===", "Zg==Zg==", "Zh==", "Zm9=", "Zm9v\n", "Zm-_", "====",
        ] {
            assert!(decode_base64(bad).is_none(), "{bad}");
        }
    }
}
