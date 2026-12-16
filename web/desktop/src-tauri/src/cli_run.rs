// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! The desktop app's runs of the CLI it carries: `gantry sweep`, `gantry
//! doctor`, `gantry evidence pull` and `gantry evidence verify`, the
//! commands that run processes (a gate's commands, git and git-lfs), which
//! the page cannot. The page names an action, never a program or an
//! argument; Rust asks first in its own dialog, naming the command and the
//! folder, then runs the bundled CLI in the open project with no shell and
//! no input, and gives back what it printed. Every run's process is built
//! by cli_command alone.

use std::io::Read;
use std::path::{Path, PathBuf};
use std::process::{Command, Stdio};
use std::time::{Duration, Instant};

use serde::{Deserialize, Serialize};

use crate::Refusal;

/// The most of each stream a run gives back; the rest is cut.
pub const MAX_OUTPUT: usize = 1_000_000;
/// How long a run may take before it is stopped: a sweep's gates can be slow.
pub const TIMEOUT: Duration = Duration::from_secs(15 * 60);

/// An action the page may ask for: each is one fixed command.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Deserialize)]
#[serde(rename_all = "kebab-case")]
pub enum Action {
    Sweep,
    Doctor,
    EvidencePull,
    EvidenceVerify,
}

impl Action {
    /// args is the command's arguments after `gantry --dir <root>`.
    pub fn args(self) -> &'static [&'static str] {
        match self {
            Action::Sweep => &["sweep"],
            Action::Doctor => &["doctor"],
            Action::EvidencePull => &["evidence", "pull"],
            Action::EvidenceVerify => &["evidence", "verify"],
        }
    }

    /// command is the command as a person would type it.
    pub fn command(self) -> String {
        format!("gantry {}", self.args().join(" "))
    }

    /// why is what the command does, for the confirmation.
    fn why(self) -> &'static str {
        match self {
            Action::Sweep => "It runs the commands the project's gates name in gantry.yaml, as they would run in a terminal.",
            Action::Doctor => "It checks the project's setup and the tools it needs, and changes nothing.",
            Action::EvidencePull => "It runs git lfs to download the project's evidence frames from the repository's remote.",
            Action::EvidenceVerify => "It checks that every evidence frame the project records is present and matches its hash.",
        }
    }
}

/// What a run printed, and how it ended.
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct Ran {
    pub command: String,
    /// The exit code; None when the run was stopped or ended by a signal.
    pub code: Option<i32>,
    pub stdout: String,
    pub stderr: String,
    /// Whether either stream was cut at MAX_OUTPUT.
    pub truncated: bool,
    /// Whether the run was stopped at TIMEOUT.
    pub timed_out: bool,
}

/// cli_command is the process of action on the project at root, with the
/// CLI at exe: no shell, no input, the project as its folder. Every run is
/// built here, so a setting that applies to every run goes here once.
pub fn cli_command(exe: &Path, root: &Path, action: Action) -> Command {
    let mut cmd = Command::new(exe);
    cmd.arg("--dir")
        .arg(root)
        .args(action.args())
        .current_dir(root)
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .env("NO_COLOR", "1");
    cmd
}

/// confirm_text is the question Rust asks before running action on root.
pub fn confirm_text(action: Action, root: &Path) -> String {
    format!(
        "Run `{}` in {}?\n\n{}",
        action.command(),
        root.display(),
        action.why()
    )
}

/// bundled is the CLI the app carries, beside its own executable.
pub fn bundled(exe: &Path, os: &str) -> Option<PathBuf> {
    Some(exe.parent()?.join(crate::cli::exe_name(os)))
}

/// not_bundled says what to do when the app carries no CLI.
pub fn not_bundled(action: Action, path: &Path) -> Refusal {
    Refusal::new(
        "CliMissingError",
        format!(
            "This copy of Gantry does not carry its command line tool ({} is missing), so it cannot run `{}`. Reinstall Gantry from the release, or run `{}` in a terminal.",
            path.display(),
            action.command(),
            action.command()
        ),
    )
}

/// capture reads a stream to its end, keeping at most MAX_OUTPUT bytes.
fn capture(mut stream: impl Read) -> (String, bool) {
    let mut kept = Vec::new();
    let mut cut = false;
    let mut buf = [0u8; 8192];
    loop {
        match stream.read(&mut buf) {
            Ok(0) | Err(_) => break,
            Ok(n) => {
                let room = MAX_OUTPUT.saturating_sub(kept.len());
                if n > room {
                    cut = true;
                }
                kept.extend_from_slice(&buf[..n.min(room)]);
            }
        }
    }
    (String::from_utf8_lossy(&kept).into_owned(), cut)
}

/// run runs cmd (cli_command's), stopping it after timeout, and gives what it printed.
pub fn run(mut cmd: Command, command: String, timeout: Duration) -> Result<Ran, Refusal> {
    let mut child = cmd.spawn().map_err(|e| {
        Refusal::new(
            "CliRunError",
            format!("Gantry could not start `{command}`: {e}. Run it in a terminal to see why."),
        )
    })?;
    let out = child
        .stdout
        .take()
        .map(|s| std::thread::spawn(move || capture(s)));
    let err = child
        .stderr
        .take()
        .map(|s| std::thread::spawn(move || capture(s)));
    let started = Instant::now();
    let mut timed_out = false;
    let status = loop {
        match child.try_wait() {
            Ok(Some(status)) => break Some(status),
            Ok(None) if started.elapsed() >= timeout => {
                timed_out = true;
                let _ = child.kill();
                break child.wait().ok();
            }
            Ok(None) => std::thread::sleep(Duration::from_millis(50)),
            Err(_) => break None,
        }
    };
    let join = |h: Option<std::thread::JoinHandle<(String, bool)>>| {
        h.and_then(|h| h.join().ok()).unwrap_or_default()
    };
    let (stdout, cut_out) = join(out);
    let (stderr, cut_err) = join(err);
    Ok(Ran {
        command,
        code: if timed_out {
            None
        } else {
            status.and_then(|s| s.code())
        },
        stdout,
        stderr,
        truncated: cut_out || cut_err,
        timed_out,
    })
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::testdir::TestDir;

    #[test]
    fn should_map_each_action_to_one_fixed_command() {
        let parsed: Vec<Action> =
            serde_json::from_str(r#"["sweep","doctor","evidence-pull","evidence-verify"]"#)
                .unwrap();
        let commands: Vec<String> = parsed.iter().map(|a| a.command()).collect();
        assert_eq!(
            commands,
            [
                "gantry sweep",
                "gantry doctor",
                "gantry evidence pull",
                "gantry evidence verify"
            ]
        );
        for bad in [r#""rm""#, r#""sweep --gate x""#, r#""Sweep""#, "1"] {
            assert!(serde_json::from_str::<Action>(bad).is_err(), "{bad}");
        }
    }

    #[test]
    fn should_build_the_run_with_no_shell_in_the_project() {
        let root = Path::new("/p/proj");
        let cmd = cli_command(Path::new("/app/gantry"), root, Action::EvidencePull);
        assert_eq!(cmd.get_program(), "/app/gantry");
        let args: Vec<_> = cmd
            .get_args()
            .map(|a| a.to_string_lossy().into_owned())
            .collect();
        assert_eq!(args, ["--dir", "/p/proj", "evidence", "pull"]);
        assert_eq!(cmd.get_current_dir(), Some(root));
    }

    #[test]
    fn should_name_the_command_and_the_folder_when_asking() {
        let text = confirm_text(Action::Sweep, Path::new("/p/proj"));
        assert!(text.starts_with("Run `gantry sweep` in /p/proj?"), "{text}");
        assert!(text.contains("gates"), "{text}");
    }

    #[test]
    fn should_say_what_to_do_when_the_cli_is_missing() {
        let r = not_bundled(Action::Doctor, Path::new("/app/gantry"));
        assert_eq!(r.name, "CliMissingError");
        assert!(
            r.message.contains("run `gantry doctor` in a terminal"),
            "{}",
            r.message
        );
        assert_eq!(
            bundled(Path::new("/app/Gantry"), "windows"),
            Some(PathBuf::from("/app/gantry.exe"))
        );
    }

    #[cfg(unix)]
    fn script(dir: &TestDir, body: &str) -> PathBuf {
        use std::os::unix::fs::PermissionsExt;
        dir.write("fake-gantry", &format!("#!/bin/sh\n{body}\n"));
        let path = dir.path().join("fake-gantry");
        std::fs::set_permissions(&path, std::fs::Permissions::from_mode(0o755)).unwrap();
        path
    }

    #[cfg(unix)]
    #[test]
    fn should_give_back_what_the_run_printed_and_its_exit_code() {
        let dir = TestDir::new();
        let exe = script(
            &dir,
            r#"echo "args: $*"; echo "pwd: $(pwd)"; echo oops >&2; exit 3"#,
        );
        let root = std::fs::canonicalize(dir.path()).unwrap();
        let ran = run(
            cli_command(&exe, &root, Action::Doctor),
            "gantry doctor".into(),
            TIMEOUT,
        )
        .unwrap();
        assert_eq!(ran.code, Some(3));
        assert_eq!(
            ran.stdout,
            format!(
                "args: --dir {} doctor\npwd: {}\n",
                root.display(),
                root.display()
            )
        );
        assert_eq!(ran.stderr, "oops\n");
        assert!(!ran.truncated && !ran.timed_out);
    }

    #[cfg(unix)]
    #[test]
    fn should_cut_long_output_and_stop_a_run_that_takes_too_long() {
        let dir = TestDir::new();
        let root = std::fs::canonicalize(dir.path()).unwrap();
        let big = script(
            &dir,
            &format!("head -c {} /dev/zero | tr '\\0' x", MAX_OUTPUT + 10),
        );
        let ran = run(
            cli_command(&big, &root, Action::Sweep),
            "gantry sweep".into(),
            TIMEOUT,
        )
        .unwrap();
        assert_eq!(ran.stdout.len(), MAX_OUTPUT);
        assert!(ran.truncated);
        let dir2 = TestDir::new();
        let slow = script(&dir2, "sleep 5");
        let ran = run(
            cli_command(&slow, &root, Action::Sweep),
            "gantry sweep".into(),
            Duration::from_millis(200),
        )
        .unwrap();
        assert!(ran.timed_out);
        assert_eq!(ran.code, None);
    }

    #[test]
    fn should_say_what_to_do_when_the_run_cannot_start() {
        let err = run(
            cli_command(
                Path::new("/nonexistent/gantry"),
                Path::new("/"),
                Action::Doctor,
            ),
            "gantry doctor".into(),
            TIMEOUT,
        )
        .unwrap_err();
        assert_eq!(err.name, "CliRunError");
        assert!(
            err.message.contains("Run it in a terminal"),
            "{}",
            err.message
        );
    }

    #[test]
    fn should_allow_cli_run_only_from_the_main_window() {
        use std::collections::BTreeMap;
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
            .resolve_access("cli_run", "main", "main", &Origin::Local)
            .is_some());
        assert!(authority
            .resolve_access("cli_run", "other", "other", &Origin::Local)
            .is_none());
        let remote = Origin::Remote {
            url: "https://example.invalid".parse().unwrap(),
        };
        assert!(authority
            .resolve_access("cli_run", "main", "main", &remote)
            .is_none());
    }
}
