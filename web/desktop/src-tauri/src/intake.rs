// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! intake reads the files a capture brings in from outside the project:
//! those the user dropped onto the window, and those that settle in the
//! watch folder (watch.rs). The user's drop, or their choice of watch
//! folder, is what lets Rust read a path outside every opened root; the
//! page is sent each file's base name and bytes, never a path on the
//! machine. Only regular files are read, each to at most MAX_CAPTURE_BYTES,
//! the cap core.capture holds a file to, and one drop to at most
//! MAX_DROP_FILES files and MAX_DROP_BYTES in all. A dropped link is
//! followed (the user chose it); a link in the watch folder never is
//! (read_capture_nofollow), since anyone who can write there, a checkout's
//! own files included, could point one anywhere.

use std::fs;
use std::io::Read;
use std::path::Path;

use serde::Serialize;

use crate::fsops::MAX_FILE_BYTES;

/// The most bytes one capture file may hold: core.capture's 64 MiB.
pub const MAX_CAPTURE_BYTES: u64 = MAX_FILE_BYTES;

/// The most files one drop takes; the rest are refused.
pub const MAX_DROP_FILES: usize = 50;

/// The most bytes one drop takes in all; a file past it is refused.
pub const MAX_DROP_BYTES: u64 = 256 * 1024 * 1024;

/// The reason a dropped folder is refused with: the page knows a folder by it.
pub const FOLDER_REASON: &str =
    "is a folder; Gantry records files, so drop the files in it instead";

/// The event a drop onto the window is sent to that window as.
pub const CAPTURE_DROPPED: &str = "capture-dropped";

/// One file brought in: its base name, and its bytes as standard base64.
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct Incoming {
    pub name: String,
    pub base64: String,
}

/// One dropped thing that was not read, by its base name, and why.
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct Refused {
    pub name: String,
    pub reason: String,
}

/// The capture-dropped event's payload: what was read, and what was not.
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize)]
pub struct Dropped {
    pub files: Vec<Incoming>,
    pub refused: Vec<Refused>,
}

/// base_name is the last part of path, as the page may see it.
pub fn base_name(path: &Path) -> String {
    path.file_name().map_or_else(
        || "(unnamed)".to_string(),
        |n| n.to_string_lossy().into_owned(),
    )
}

/// read_capture reads the regular file at path (a link to one is
/// followed: the user chose it), refusing a folder, anything else that is
/// not a regular file, and a file over MAX_CAPTURE_BYTES, whether by its
/// size before the read or by what the read found.
pub fn read_capture(path: &Path) -> Result<Vec<u8>, String> {
    let meta = fs::metadata(path).map_err(unreadable)?;
    if meta.is_dir() {
        return Err(FOLDER_REASON.into());
    }
    if !meta.is_file() {
        return Err("is not a regular file".into());
    }
    if meta.len() > MAX_CAPTURE_BYTES {
        return Err(too_big());
    }
    let f = fs::File::open(path).map_err(unreadable)?;
    read_open(f, meta.len())
}

fn unreadable(e: std::io::Error) -> String {
    format!("could not be read: {e}")
}

const LINK_REASON: &str = "is a link; the watch folder takes only files saved in it";

/// read_capture_nofollow reads the regular file at path itself, never
/// what a link there points to: path must not be a link (a symbolic link,
/// or on Windows a junction: the name-surrogate reparse points, which
/// std's is_symlink names), and the file opened must be the one looked at,
/// so a link swapped in between is not followed either: on Unix the same
/// device and inode; on Windows the same size and times, the path still
/// no link once open. Other reparse points (a OneDrive file on demand) are
/// files like any other. The watch folder reads through it.
pub fn read_capture_nofollow(path: &Path) -> Result<Vec<u8>, String> {
    let before = fs::symlink_metadata(path).map_err(unreadable)?;
    if before.file_type().is_symlink() {
        return Err(LINK_REASON.into());
    }
    if !before.is_file() {
        return Err("is not a regular file".into());
    }
    if before.len() > MAX_CAPTURE_BYTES {
        return Err(too_big());
    }
    let f = fs::File::open(path).map_err(unreadable)?;
    let opened = f.metadata().map_err(unreadable)?;
    let still = fs::symlink_metadata(path).map_err(unreadable)?;
    if !opened.is_file() || still.file_type().is_symlink() || !same_file(&before, &opened) {
        return Err(LINK_REASON.into());
    }
    read_open(f, opened.len())
}

#[cfg(unix)]
fn same_file(a: &fs::Metadata, b: &fs::Metadata) -> bool {
    use std::os::unix::fs::MetadataExt;
    a.dev() == b.dev() && a.ino() == b.ino()
}

#[cfg(not(unix))]
fn same_file(a: &fs::Metadata, b: &fs::Metadata) -> bool {
    // std gives no file id on Windows (it is unstable there): the size and
    // the creation and modification times stand in for it.
    a.len() == b.len()
        && a.created().ok() == b.created().ok()
        && a.modified().ok() == b.modified().ok()
}

/// read_open reads an opened file of size bytes (as stat gave it), to at most MAX_CAPTURE_BYTES.
fn read_open(f: fs::File, size: u64) -> Result<Vec<u8>, String> {
    let mut buf = Vec::with_capacity(size.min(MAX_CAPTURE_BYTES) as usize);
    // One byte past the cap tells a file that grew since its stat.
    f.take(MAX_CAPTURE_BYTES + 1)
        .read_to_end(&mut buf)
        .map_err(unreadable)?;
    if buf.len() as u64 > MAX_CAPTURE_BYTES {
        return Err(too_big());
    }
    Ok(buf)
}

fn too_big() -> String {
    format!(
        "is over {} MiB, the most one capture takes",
        MAX_CAPTURE_BYTES / (1024 * 1024)
    )
}

/// read_dropped reads each path dropped onto the window, in order: at
/// most MAX_DROP_FILES files, and MAX_DROP_BYTES in all. A file past
/// either is refused, unread, and says why.
pub fn read_dropped<P: AsRef<Path>>(paths: &[P]) -> Dropped {
    read_dropped_within(paths, MAX_DROP_FILES, MAX_DROP_BYTES)
}

fn read_dropped_within<P: AsRef<Path>>(paths: &[P], max_files: usize, max_bytes: u64) -> Dropped {
    let mut out = Dropped::default();
    let mut total: u64 = 0;
    for path in paths {
        let path = path.as_ref();
        let name = base_name(path);
        if out.files.len() >= max_files {
            let reason =
                format!("is past the {max_files} files one drop takes; drop it again with fewer");
            out.refused.push(Refused { name, reason });
            continue;
        }
        let size = fs::metadata(path).map_or(0, |m| if m.is_file() { m.len() } else { 0 });
        if total + size > max_bytes {
            out.refused.push(Refused {
                name,
                reason: past_total(max_bytes),
            });
            continue;
        }
        match read_capture(path) {
            // The read, not the stat, counts: a file may have grown.
            Ok(bytes) if total + bytes.len() as u64 > max_bytes => {
                out.refused.push(Refused {
                    name,
                    reason: past_total(max_bytes),
                });
            }
            Ok(bytes) => {
                total += bytes.len() as u64;
                out.files.push(Incoming {
                    name,
                    base64: encode_base64(&bytes),
                });
            }
            Err(reason) => out.refused.push(Refused { name, reason }),
        }
    }
    out
}

fn past_total(max_bytes: u64) -> String {
    format!(
        "would take the drop past {} MiB, the most one drop takes; drop it again on its own",
        max_bytes / (1024 * 1024)
    )
}

/// encode_base64 is data as standard base64 (RFC 4648, with padding), the
/// form fsops::decode_base64 reads. Written here, as no base64 crate is
/// among the allowed dependencies.
pub fn encode_base64(data: &[u8]) -> String {
    const ALPHABET: &[u8; 64] = b"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
    let mut out = String::with_capacity(data.len().div_ceil(3) * 4);
    for chunk in data.chunks(3) {
        let b = [
            chunk[0],
            chunk.get(1).copied().unwrap_or(0),
            chunk.get(2).copied().unwrap_or(0),
        ];
        let n = (u32::from(b[0]) << 16) | (u32::from(b[1]) << 8) | u32::from(b[2]);
        for (i, shift) in [18, 12, 6, 0].into_iter().enumerate() {
            if i <= chunk.len() {
                out.push(ALPHABET[((n >> shift) & 63) as usize] as char);
            } else {
                out.push('=');
            }
        }
    }
    out
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::fsops::decode_base64;
    use crate::testdir::TestDir;

    #[test]
    fn base64_matches_rfc_4648_and_round_trips() {
        for (raw, want) in [
            ("", ""),
            ("f", "Zg=="),
            ("fo", "Zm8="),
            ("foo", "Zm9v"),
            ("foob", "Zm9vYg=="),
            ("fooba", "Zm9vYmE="),
            ("foobar", "Zm9vYmFy"),
        ] {
            assert_eq!(encode_base64(raw.as_bytes()), want);
        }
        let all: Vec<u8> = (0..=255).collect();
        assert_eq!(decode_base64(&encode_base64(&all)).unwrap(), all);
    }

    #[test]
    fn a_drop_reads_files_by_base_name_and_refuses_folders() {
        let d = TestDir::new();
        d.write("shots/one.png", "PNG1");
        d.write("shots/notes.txt", "hello");
        d.write("shots/inner/x.png", "x");
        let dropped = read_dropped(&[
            d.path().join("shots/one.png"),
            d.path().join("shots/inner"),
            d.path().join("shots/notes.txt"),
            d.path().join("shots/missing.png"),
        ]);
        assert_eq!(
            dropped.files,
            [
                Incoming {
                    name: "one.png".into(),
                    base64: encode_base64(b"PNG1")
                },
                Incoming {
                    name: "notes.txt".into(),
                    base64: encode_base64(b"hello")
                },
            ]
        );
        let refused: Vec<(&str, &str)> = dropped
            .refused
            .iter()
            .map(|r| (r.name.as_str(), r.reason.as_str()))
            .collect();
        assert_eq!(refused.len(), 2);
        assert_eq!(refused[0].0, "inner");
        assert!(refused[0].1.starts_with("is a folder"), "{}", refused[0].1);
        assert_eq!(refused[1].0, "missing.png");
        assert!(refused[1].1.starts_with("could not be read"));
        // No path on the machine reaches the page.
        let json = serde_json::to_string(&dropped).unwrap();
        assert!(!json.contains(&*d.path().to_string_lossy()), "{json}");
    }

    #[cfg(unix)]
    #[test]
    fn a_link_to_a_folder_is_refused_and_a_link_to_a_file_is_read() {
        let d = TestDir::new();
        d.write("real/a.png", "A");
        std::os::unix::fs::symlink(d.path().join("real"), d.path().join("dir-link")).unwrap();
        std::os::unix::fs::symlink(d.path().join("real/a.png"), d.path().join("file-link.png"))
            .unwrap();
        let dropped = read_dropped(&[d.path().join("dir-link"), d.path().join("file-link.png")]);
        assert_eq!(dropped.refused.len(), 1);
        assert_eq!(dropped.refused[0].name, "dir-link");
        assert!(dropped.refused[0].reason.starts_with("is a folder"));
        assert_eq!(dropped.files[0].name, "file-link.png");
        assert_eq!(dropped.files[0].base64, encode_base64(b"A"));
    }

    #[test]
    fn a_drop_takes_at_most_its_file_count_and_total_bytes() {
        let d = TestDir::new();
        for i in 0..5 {
            d.write(&format!("f{i}.png"), "12345");
        }
        let paths: Vec<_> = (0..5).map(|i| d.path().join(format!("f{i}.png"))).collect();
        // Three files at most: the fourth and fifth are refused, unread.
        let by_count = read_dropped_within(&paths, 3, 1000);
        assert_eq!(by_count.files.len(), 3);
        assert_eq!(by_count.refused.len(), 2);
        assert!(
            by_count.refused[0].reason.contains("past the 3 files"),
            "{:?}",
            by_count.refused
        );
        // Twelve bytes at most: two five-byte files, then refusals.
        let by_bytes = read_dropped_within(&paths, 50, 12);
        assert_eq!(by_bytes.files.len(), 2);
        assert_eq!(by_bytes.refused.len(), 3);
        assert!(by_bytes.refused[0]
            .reason
            .starts_with("would take the drop past"));
        // A folder counts for nothing.
        d.write("dir/x", "x");
        let mixed = read_dropped_within(&[d.path().join("dir"), paths[0].clone()], 1, 5);
        assert_eq!(mixed.files.len(), 1);
        assert_eq!(mixed.refused[0].reason, FOLDER_REASON);
        assert_eq!((MAX_DROP_FILES, MAX_DROP_BYTES), (50, 256 * 1024 * 1024));
    }

    #[cfg(unix)]
    #[test]
    fn the_watch_folder_read_never_follows_a_link() {
        let d = TestDir::new();
        d.write("outside/secret", "SECRET");
        d.write("captures/real.png", "PNG");
        std::os::unix::fs::symlink(
            d.path().join("outside/secret"),
            d.path().join("captures/id.png"),
        )
        .unwrap();
        std::os::unix::fs::symlink(d.path().join("outside"), d.path().join("captures/dir"))
            .unwrap();
        assert_eq!(
            read_capture_nofollow(&d.path().join("captures/real.png")).unwrap(),
            b"PNG"
        );
        for link in ["captures/id.png", "captures/dir"] {
            let err = read_capture_nofollow(&d.path().join(link)).unwrap_err();
            assert!(err.starts_with("is a link"), "{link}: {err}");
        }
        assert!(read_capture_nofollow(&d.path().join("captures"))
            .unwrap_err()
            .contains("not a regular file"));
    }

    #[cfg(windows)]
    #[test]
    fn the_watch_folder_read_never_follows_a_link_on_windows() {
        let d = TestDir::new();
        d.write("outside/secret", "SECRET");
        d.write("captures/real.png", "PNG");
        std::os::windows::fs::symlink_file(
            d.path().join("outside/secret"),
            d.path().join("captures/id.png"),
        )
        .expect("creating a symbolic link (CI runs as an administrator)");
        std::os::windows::fs::symlink_dir(d.path().join("outside"), d.path().join("captures/dir"))
            .unwrap();
        assert_eq!(
            read_capture_nofollow(&d.path().join("captures/real.png")).unwrap(),
            b"PNG"
        );
        for link in ["captures/id.png", "captures/dir"] {
            let err = read_capture_nofollow(&d.path().join(link)).unwrap_err();
            assert!(err.starts_with("is a link"), "{link}: {err}");
        }
    }

    // std can create a symbolic link but not a junction (that takes
    // DeviceIoControl, so a crate or unsafe FFI, and neither is allowed here).
    // `mklink /J` makes one with no privilege, and runs through std's own
    // process API. A junction is a name-surrogate reparse point, so std's
    // is_symlink() names it, and the read refuses it as it does a symlink.
    #[cfg(windows)]
    #[test]
    fn a_junction_in_the_watch_folder_is_refused_on_windows() {
        let d = TestDir::new();
        d.write("outside/secret.png", "SECRET");
        d.write("captures/real.png", "PNG");
        // cmd.exe reads a / in mklink's arguments as a switch: join by part.
        let junction = d.path().join("captures").join("jct");
        let made = std::process::Command::new("cmd")
            .args(["/C", "mklink", "/J"])
            .arg(&junction)
            .arg(d.path().join("outside"))
            .output()
            .expect("running cmd.exe");
        assert!(
            made.status.success(),
            "mklink /J failed: {}{}",
            String::from_utf8_lossy(&made.stdout),
            String::from_utf8_lossy(&made.stderr)
        );
        assert!(fs::symlink_metadata(&junction)
            .unwrap()
            .file_type()
            .is_symlink());
        assert_eq!(
            read_capture_nofollow(&d.path().join("captures/real.png")).unwrap(),
            b"PNG"
        );
        let err = read_capture_nofollow(&junction).unwrap_err();
        assert!(err.starts_with("is a link"), "{err}");
    }

    #[test]
    fn a_file_over_the_cap_is_refused_and_one_at_it_is_read() {
        let d = TestDir::new();
        let at = d.path().join("at.bin");
        let over = d.path().join("over.bin");
        let f = fs::File::create(&at).unwrap();
        f.set_len(MAX_CAPTURE_BYTES).unwrap();
        let f = fs::File::create(&over).unwrap();
        f.set_len(MAX_CAPTURE_BYTES + 1).unwrap();
        assert_eq!(read_capture(&at).unwrap().len() as u64, MAX_CAPTURE_BYTES);
        let err = read_capture(&over).unwrap_err();
        assert!(err.contains("over 64 MiB"), "{err}");
        assert!(read_capture_nofollow(&over)
            .unwrap_err()
            .contains("over 64 MiB"));
    }
}
