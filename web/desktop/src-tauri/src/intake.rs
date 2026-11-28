// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! intake reads the files a capture brings in from outside the project:
//! those the user dropped onto the window, and those that settle in the
//! watch folder (watch.rs). The user's drop, or their choice of watch
//! folder, is what lets Rust read a path outside every opened root; the
//! page is sent each file's base name and bytes, never a path on the
//! machine. Only regular files are read, each to at most MAX_CAPTURE_BYTES,
//! the cap core.capture holds a file to.

use std::fs;
use std::io::Read;
use std::path::Path;

use serde::Serialize;

use crate::fsops::MAX_FILE_BYTES;

/// The most bytes one capture file may hold: core.capture's 64 MiB.
pub const MAX_CAPTURE_BYTES: u64 = MAX_FILE_BYTES;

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
    let meta = fs::metadata(path).map_err(|e| format!("could not be read: {e}"))?;
    if meta.is_dir() {
        return Err("is a folder; Gantry records files, so drop the files in it instead".into());
    }
    if !meta.is_file() {
        return Err("is not a regular file".into());
    }
    if meta.len() > MAX_CAPTURE_BYTES {
        return Err(too_big());
    }
    let f = fs::File::open(path).map_err(|e| format!("could not be read: {e}"))?;
    let mut buf = Vec::with_capacity(meta.len() as usize);
    // One byte past the cap tells a file that grew since its stat.
    f.take(MAX_CAPTURE_BYTES + 1)
        .read_to_end(&mut buf)
        .map_err(|e| format!("could not be read: {e}"))?;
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

/// read_dropped reads each path dropped onto the window, in order.
pub fn read_dropped<P: AsRef<Path>>(paths: &[P]) -> Dropped {
    let mut out = Dropped::default();
    for path in paths {
        let path = path.as_ref();
        let name = base_name(path);
        match read_capture(path) {
            Ok(bytes) => out.files.push(Incoming {
                name,
                base64: encode_base64(&bytes),
            }),
            Err(reason) => out.refused.push(Refused { name, reason }),
        }
    }
    out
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
    }
}
