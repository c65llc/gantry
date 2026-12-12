// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! The command line tools: Install Command Line Tools… (the Gantry menu on
//! macOS, Help elsewhere) puts the
//! `gantry` CLI that ships inside the app (tauri.conf.json's
//! `bundle.externalBin`, beside the app's own executable) on the user's
//! PATH, so that installing the app is all it takes to get the CLI too.
//!
//! - **macOS**: a symbolic link, `/usr/local/bin/gantry`, to the CLI in
//!   `Gantry.app/Contents/MacOS`. `/usr/local/bin` is on every shell's
//!   PATH (`/etc/paths`). Where the user cannot write there, macOS asks for
//!   an administrator's password (`osascript … with administrator
//!   privileges`) and only the link is made with it. Because it is a link,
//!   an update of the app updates the CLI too. An app run from the disk
//!   image or from where macOS moved it to check it (App Translocation)
//!   would leave the link pointing nowhere, so the app first asks to be
//!   moved to Applications.
//! - **Windows**: a copy, `%LOCALAPPDATA%\uijig\bin\gantry.exe`, and
//!   that folder added to the user's own PATH (no administrator needed).
//! - **Linux**: a copy, `~/.local/bin/gantry` (the AppImage is mounted
//!   somewhere new at every run, so a link would not last).
//!
//! A copy does not follow the app's updates by itself, so the app notes
//! where it installed one and that file's fingerprint
//! (`<config dir>/gantry/cli-installed`) and, at each launch, replaces that
//! copy if it is still the app's (the fingerprint matches) and differs from
//! the CLI it carries (refresh). A file at the target that the app did not
//! put there, or that has changed since, is replaced only when the user
//! says so.
//!
//! This is the one part of the app, beside the updater, that runs a
//! process: `osascript` on macOS and Windows PowerShell for the PATH, each
//! by its full system path, with every path passed as data (an AppleScript
//! string, an environment variable), never spliced into a command.

use std::ffi::{OsStr, OsString};
use std::path::{Path, PathBuf};

use tauri::{AppHandle, Emitter, Runtime};
use tauri_plugin_dialog::{DialogExt, MessageDialogButtons, MessageDialogKind};

/// Where the user installs again, as the dialogs say it.
const AGAIN: &str = if cfg!(target_os = "macos") {
    "Gantry → Install Command Line Tools…"
} else {
    "Help → Install Command Line Tools…"
};

/// The app's name, as the dialogs say it.
const APP: &str = "Gantry";

/// The CLI's name, as the user types it.
const CLI: &str = "gantry";

/// Where every release, and its CLI archives, can be downloaded by hand.
const RELEASES: &str = "https://github.com/c65llc/gantry/releases";

/// Where the macOS link goes.
const MAC_BIN: &str = "/usr/local/bin";

/// The folder, under %LOCALAPPDATA%, that holds the CLIs of every uijig
/// tool on Windows, so one PATH entry serves them all.
const WINDOWS_BIN: [&str; 2] = ["uijig", "bin"];

/// The file, in the app's config folder, naming the copy the app installed.
const RECORD: &str = "cli-installed";

/// How the CLI is put on PATH.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum Method {
    /// A symbolic link to the CLI inside the app (macOS).
    Link,
    /// A copy of it (Windows and Linux).
    Copy,
}

/// What installing does: put source (the CLI inside the app) at target.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Plan {
    pub method: Method,
    pub source: PathBuf,
    pub target: PathBuf,
}

impl Plan {
    /// dir is the folder the target is in, the one that must be on PATH.
    pub fn dir(&self) -> &Path {
        self.target.parent().unwrap_or(Path::new("/"))
    }
}

/// Why the CLI cannot be installed from this run of the app.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum Refuse {
    /// macOS: the app runs from the disk image or a translocated copy.
    NotInApplications,
    /// No home (Linux) or local data (Windows) folder to install into.
    NoFolder,
    /// This OS is not one the app is built for.
    Unsupported,
}

impl Refuse {
    pub fn message(&self) -> String {
        match self {
            Refuse::NotInApplications => format!(
                "{APP} is running from its disk image or from a temporary copy \
                 macOS made of it, so a `{CLI}` command installed now would stop \
                 working.\n\n\
                 Quit {APP}. In Finder, drag it into the Applications folder (if \
                 it is already there, drag it out to the Desktop and back in), \
                 open it from there, and choose {AGAIN} again."
            ),
            Refuse::NoFolder => format!(
                "{APP} could not find your home folder to install the `{CLI}` \
                 command into. Download the command line tools from {RELEASES} \
                 instead."
            ),
            Refuse::Unsupported => format!(
                "{APP} cannot install the `{CLI}` command on this system. Download \
                 the command line tools from {RELEASES} instead."
            ),
        }
    }
}

/// exe_name is the CLI's file name on os (as std::env::consts::OS names it).
pub fn exe_name(os: &str) -> String {
    if os == "windows" {
        format!("{CLI}.exe")
    } else {
        CLI.to_string()
    }
}

/// translocated is whether the app at exe runs from a disk image
/// (/Volumes/…) or from where Gatekeeper copied it (…/AppTranslocation/…).
pub fn translocated(exe: &Path) -> bool {
    let s = exe.to_string_lossy();
    s.starts_with("/Volumes/") || s.contains("/AppTranslocation/")
}

/// plan is where the CLI beside exe (the app's executable) is installed on
/// os: home is the user's home folder, local_data Windows' %LOCALAPPDATA%.
pub fn plan(
    os: &str,
    exe: &Path,
    home: Option<&Path>,
    local_data: Option<&Path>,
) -> Result<Plan, Refuse> {
    let source = exe.parent().ok_or(Refuse::Unsupported)?.join(exe_name(os));
    match os {
        "macos" => {
            if translocated(exe) {
                return Err(Refuse::NotInApplications);
            }
            Ok(Plan {
                method: Method::Link,
                source,
                target: Path::new(MAC_BIN).join(CLI),
            })
        }
        "linux" => Ok(Plan {
            method: Method::Copy,
            source,
            target: home
                .ok_or(Refuse::NoFolder)?
                .join(".local")
                .join("bin")
                .join(CLI),
        }),
        "windows" => {
            let mut dir = local_data.ok_or(Refuse::NoFolder)?.to_path_buf();
            dir.extend(WINDOWS_BIN);
            Ok(Plan {
                method: Method::Copy,
                source,
                target: dir.join(exe_name(os)),
            })
        }
        _ => Err(Refuse::Unsupported),
    }
}

/// What is at the target now.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Existing {
    /// Nothing.
    None,
    /// What installing would put there: the link, or an identical copy.
    Same,
    /// An earlier install of the app's (a copy the record names, or a link
    /// into another copy of the app), which it replaces without asking.
    Ours,
    /// Something else, which it replaces only if the user says so.
    Other,
}

/// on_path is whether dir is one of path's folders (the PATH variable's
/// value), on os: Windows compares without regard to case, and a trailing
/// separator is ignored everywhere.
pub fn on_path(dir: &Path, path: Option<&OsStr>, os: &str) -> bool {
    let Some(path) = path else {
        return false;
    };
    let norm = |p: &Path| {
        let s = p.to_string_lossy();
        let s = s.trim_end_matches(['/', '\\']);
        if os == "windows" {
            s.to_lowercase()
        } else {
            s.to_string()
        }
    };
    let want = norm(dir);
    std::env::split_paths(path).any(|p| norm(&p) == want)
}

/// MACOS_PATHS and MACOS_PATHS_D are where macOS keeps the folders every
/// login shell puts on PATH (path_helper reads them). An app opened from
/// Finder or the Dock is not started by a shell, so its own PATH is only
/// /usr/bin:/bin:/usr/sbin:/sbin and says nothing about a terminal's.
const MACOS_PATHS: &str = "/etc/paths";
const MACOS_PATHS_D: &str = "/etc/paths.d";

/// system_paths is the folders listed in the paths file and in each file
/// of the paths.d folder, one per line, as path_helper reads them.
pub fn system_paths(paths: &Path, paths_d: &Path) -> Vec<PathBuf> {
    let mut files = vec![paths.to_path_buf()];
    if let Ok(entries) = std::fs::read_dir(paths_d) {
        let mut more: Vec<PathBuf> = entries.flatten().map(|e| e.path()).collect();
        more.sort();
        files.extend(more);
    }
    files
        .iter()
        .filter_map(|f| std::fs::read_to_string(f).ok())
        .flat_map(|text| {
            text.lines()
                .map(str::trim)
                .filter(|l| !l.is_empty() && !l.starts_with('#'))
                .map(PathBuf::from)
                .collect::<Vec<_>>()
        })
        .collect()
}

/// terminal_path is the PATH a new terminal window gets, as near as the app
/// can tell: its own PATH, plus on macOS the folders every login shell adds.
fn terminal_path(os: &str) -> Option<std::ffi::OsString> {
    let mut dirs: Vec<PathBuf> = std::env::var_os("PATH")
        .map(|p| std::env::split_paths(&p).collect())
        .unwrap_or_default();
    if os == "macos" {
        dirs.extend(system_paths(
            Path::new(MACOS_PATHS),
            Path::new(MACOS_PATHS_D),
        ));
    }
    std::env::join_paths(dirs).ok()
}

/// confirm is the question asked before installing plan on os, over what
/// is there now.
pub fn confirm(plan: &Plan, os: &str, existing: Existing) -> String {
    let what = match plan.method {
        Method::Link => format!(
            "This links {} to the `{CLI}` command inside {APP}, so updates of \
             {APP} update it too. macOS may ask for your password.",
            plan.target.display()
        ),
        Method::Copy => format!(
            "This copies the `{CLI}` command to {}{}. {APP} keeps that copy \
             up to date each time it opens.",
            plan.target.display(),
            if os == "windows" {
                " and adds its folder to your PATH"
            } else {
                ""
            }
        ),
    };
    let over = match existing {
        Existing::Other => format!(
            "\n\nThere is already a {} that {APP} did not install. Installing \
             replaces it.",
            plan.target.display()
        ),
        _ => String::new(),
    };
    format!("Install the `{CLI}` command so you can run it from any terminal?\n\n{what}{over}")
}

/// installed is what is said once plan is done, or when it was already
/// done (already). on_path is whether its folder is on the PATH a new
/// terminal gets (terminal_path).
pub fn installed(plan: &Plan, os: &str, on_path: bool, already: bool) -> String {
    let is = if already { "is already" } else { "is" };
    let next = format!("Open a new terminal window and run `{CLI} version` to check it.");
    if on_path || os == "windows" {
        // Windows: the folder was just added to the user's PATH.
        return format!(
            "The `{CLI}` command {is} installed at {}.\n\n{next}",
            plan.target.display()
        );
    }
    // zsh, macOS's shell, reads ~/.zprofile at login, not ~/.profile.
    let profile = if os == "macos" {
        "~/.zprofile"
    } else {
        "~/.profile"
    };
    format!(
        "The `{CLI}` command {is} installed at {}, but {} is not on your PATH \
         yet.\n\nAdd it in your shell's profile (for example, \
         export PATH=\"{}:$PATH\" in {profile}), then open a new terminal \
         window and run `{CLI} version`.",
        plan.target.display(),
        plan.dir().display(),
        plan.dir().display()
    )
}

/// failed says what failed, why, and what to do next.
pub fn failed(error: &str) -> String {
    format!(
        "Could not install the `{CLI}` command: {error}\n\n\
         Try again from {AGAIN}, or download the command line tools from \
         {RELEASES}."
    )
}

/// not_bundled is what is said when the app carries no CLI at source.
pub fn not_bundled(source: &Path) -> String {
    format!(
        "This copy of {APP} has no `{CLI}` command inside it (looked for {}). \
         Download the command line tools from {RELEASES}, or install the \
         newest {APP}, which includes them.",
        source.display()
    )
}

/// applescript_string is s as an AppleScript string literal.
#[cfg(any(unix, test))]
pub fn applescript_string(s: &str) -> String {
    let mut out = String::with_capacity(s.len() + 2);
    out.push('"');
    for c in s.chars() {
        match c {
            '\\' => out.push_str("\\\\"),
            '"' => out.push_str("\\\""),
            _ => out.push(c),
        }
    }
    out.push('"');
    out
}

/// admin_script is the AppleScript that makes plan's link as an
/// administrator: the folder if it is missing, then the link, replacing
/// what is there. The paths are quoted twice over: as AppleScript strings,
/// then for the shell (`quoted form of`).
#[cfg(any(unix, test))]
pub fn admin_script(plan: &Plan) -> String {
    let dir = applescript_string(&plan.dir().to_string_lossy());
    let source = applescript_string(&plan.source.to_string_lossy());
    let target = applescript_string(&plan.target.to_string_lossy());
    let prompt = applescript_string(&format!(
        "{APP} wants to install the {CLI} command in {MAC_BIN}."
    ));
    format!(
        "do shell script \"/bin/mkdir -p \" & quoted form of {dir} & \
         \" && /bin/ln -sfn \" & quoted form of {source} & \" \" & quoted form of {target} \
         with prompt {prompt} with administrator privileges"
    )
}

/// The PowerShell that adds the folder in UIJIG_CLI_DIR to the user's PATH
/// if it is not there: the registry value is read and written unexpanded
/// (as REG_EXPAND_SZ, so entries such as %USERPROFILE%\bin keep their
/// form), then setting and clearing a variable of the user's through .NET
/// tells running programs (Explorer, so new terminals) the environment
/// changed.
pub const WINDOWS_ADD_TO_PATH: &str = r#"$ErrorActionPreference = 'Stop'
$dir = $env:UIJIG_CLI_DIR
$key = Get-Item -Path 'HKCU:\Environment'
$old = $key.GetValue('Path', '', 'DoNotExpandEnvironmentNames')
$parts = @($old -split ';' | Where-Object { $_ -ne '' })
$want = $dir.TrimEnd('\')
$have = $parts | Where-Object { [Environment]::ExpandEnvironmentVariables($_).TrimEnd('\') -ieq $want }
if (-not $have) {
  $new = (@($parts) + $dir) -join ';'
  Set-ItemProperty -Path 'HKCU:\Environment' -Name 'Path' -Value $new -Type ExpandString
  [Environment]::SetEnvironmentVariable('UIJIG_PATH_CHANGED', '1', 'User')
  [Environment]::SetEnvironmentVariable('UIJIG_PATH_CHANGED', $null, 'User')
}
"#;

/// record_file is where the app notes the copy it installed.
pub fn record_file() -> Option<PathBuf> {
    dirs::config_dir().map(|d| d.join(CLI).join(RECORD))
}

/// fingerprint is file's content as FNV-1a 64 (a fixed algorithm, so the
/// record reads the same after the app is rebuilt), or None if it cannot
/// be read.
pub fn fingerprint(file: &Path) -> Option<String> {
    let bytes = std::fs::read(file).ok()?;
    let mut hash: u64 = 0xcbf2_9ce4_8422_2325;
    for b in bytes {
        hash ^= u64::from(b);
        hash = hash.wrapping_mul(0x0000_0100_0000_01b3);
    }
    Some(format!(
        "fnv1a64:{hash:016x}:{}",
        std::fs::metadata(file).ok()?.len()
    ))
}

/// recorded is whether the record names target and target is still the
/// very file the app put there (its fingerprint), so a copy the user has
/// since replaced is never taken for the app's own.
pub fn recorded(record: Option<&Path>, target: &Path) -> bool {
    let Some(text) = record.and_then(|r| std::fs::read_to_string(r).ok()) else {
        return false;
    };
    let mut lines = text.lines();
    let (Some(path), Some(print)) = (lines.next(), lines.next()) else {
        return false;
    };
    Path::new(path) == target && fingerprint(target).is_some_and(|f| f == print)
}

/// write_record notes in record that the app installed target, as it is now.
pub fn write_record(record: &Path, target: &Path) -> std::io::Result<()> {
    let print = fingerprint(target).ok_or_else(|| {
        std::io::Error::new(
            std::io::ErrorKind::NotFound,
            "the installed copy cannot be read",
        )
    })?;
    if let Some(dir) = record.parent() {
        std::fs::create_dir_all(dir)?;
    }
    std::fs::write(record, format!("{}\n{print}\n", target.to_string_lossy()))
}

/// same_bytes is whether a and b are files with the same content.
pub fn same_bytes(a: &Path, b: &Path) -> bool {
    match (std::fs::metadata(a), std::fs::metadata(b)) {
        (Ok(ma), Ok(mb)) if ma.is_file() && mb.is_file() && ma.len() == mb.len() => {
            matches!((std::fs::read(a), std::fs::read(b)), (Ok(x), Ok(y)) if x == y)
        }
        _ => false,
    }
}

/// existing is what is at plan's target now; record is the app's note of
/// the copy it installed.
pub fn existing(plan: &Plan, record: Option<&Path>) -> Existing {
    let Ok(meta) = std::fs::symlink_metadata(&plan.target) else {
        return Existing::None;
    };
    match plan.method {
        Method::Link => {
            let Ok(to) = std::fs::read_link(&plan.target) else {
                return Existing::Other;
            };
            if to == plan.source {
                Existing::Same
            } else if to.ends_with(Path::new("Contents/MacOS").join(CLI))
                && to.to_string_lossy().contains(&format!("{APP}.app/"))
            {
                Existing::Ours
            } else {
                Existing::Other
            }
        }
        Method::Copy => {
            if !meta.is_file() {
                Existing::Other
            } else if same_bytes(&plan.source, &plan.target) {
                Existing::Same
            } else if recorded(record, &plan.target) {
                Existing::Ours
            } else {
                Existing::Other
            }
        }
    }
}

/// copy puts a copy of source at target: written beside it under a
/// temporary name, made executable, then renamed over it, so a failure
/// never leaves half a file at target.
pub fn copy(source: &Path, target: &Path) -> std::io::Result<()> {
    let dir = target.parent().unwrap_or(Path::new("."));
    std::fs::create_dir_all(dir)?;
    let mut tmp_name = OsString::from(".");
    tmp_name.push(target.file_name().unwrap_or(OsStr::new(CLI)));
    tmp_name.push(".installing");
    let tmp = dir.join(tmp_name);
    let result = (|| {
        std::fs::copy(source, &tmp)?;
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            std::fs::set_permissions(&tmp, std::fs::Permissions::from_mode(0o755))?;
        }
        std::fs::rename(&tmp, target)
    })();
    if result.is_err() {
        let _ = std::fs::remove_file(&tmp);
    }
    result
}

/// link makes target a symbolic link to source, replacing what is there,
/// as the user (no administrator). PermissionDenied says to ask for one.
#[cfg(unix)]
pub fn link(source: &Path, target: &Path) -> std::io::Result<()> {
    let dir = target.parent().unwrap_or(Path::new("/"));
    std::fs::create_dir_all(dir)?;
    let mut tmp_name = OsString::from(".");
    tmp_name.push(target.file_name().unwrap_or(OsStr::new(CLI)));
    tmp_name.push(".installing");
    let tmp = dir.join(tmp_name);
    let _ = std::fs::remove_file(&tmp);
    std::os::unix::fs::symlink(source, &tmp)?;
    std::fs::rename(&tmp, target).inspect_err(|_| {
        let _ = std::fs::remove_file(&tmp);
    })
}

fn note_installed(target: &Path) {
    let Some(file) = record_file() else {
        return;
    };
    if let Err(e) = write_record(&file, target) {
        eprintln!("{CLI}: could not note the installed command line tools: {e}");
    }
}

/// The error a process the app ran ended with, or None if it succeeded.
/// cancelled is whether the user cancelled macOS's password prompt.
struct Ran {
    ok: bool,
    // Only macOS asks for a password, which the user can cancel.
    #[cfg_attr(not(unix), allow(dead_code))]
    cancelled: bool,
    error: String,
}

fn run(cmd: &mut std::process::Command) -> Ran {
    match cmd.output() {
        Ok(out) => {
            let stderr = String::from_utf8_lossy(&out.stderr).trim().to_string();
            Ran {
                ok: out.status.success(),
                // osascript: "User canceled. (-128)".
                cancelled: stderr.contains("(-128)"),
                error: if stderr.is_empty() {
                    format!("it ended with {}", out.status)
                } else {
                    stderr
                },
            }
        }
        Err(e) => Ran {
            ok: false,
            cancelled: false,
            error: e.to_string(),
        },
    }
}

/// do_install carries out plan. Ok(false) is a cancelled password prompt.
fn do_install(plan: &Plan) -> Result<bool, String> {
    match plan.method {
        Method::Link => {
            #[cfg(unix)]
            {
                match link(&plan.source, &plan.target) {
                    Ok(()) => {}
                    Err(e) if e.kind() == std::io::ErrorKind::PermissionDenied => {
                        let ran = run(std::process::Command::new("/usr/bin/osascript")
                            .arg("-e")
                            .arg(admin_script(plan)));
                        if ran.cancelled {
                            return Ok(false);
                        }
                        if !ran.ok {
                            return Err(ran.error);
                        }
                    }
                    Err(e) => return Err(e.to_string()),
                }
                // A CLI copied out of a downloaded disk image keeps the
                // quarantine flag, which would stop it in a terminal; the
                // app itself has already been let through.
                let _ = std::process::Command::new("/usr/bin/xattr")
                    .args(["-d", "com.apple.quarantine"])
                    .arg(&plan.source)
                    .output();
                Ok(true)
            }
            #[cfg(not(unix))]
            {
                Err("links are made only on macOS".to_string())
            }
        }
        Method::Copy => {
            copy(&plan.source, &plan.target).map_err(|e| e.to_string())?;
            note_installed(&plan.target);
            if cfg!(windows) {
                add_to_windows_path(plan.dir())?;
            }
            Ok(true)
        }
    }
}

fn add_to_windows_path(dir: &Path) -> Result<(), String> {
    let root = std::env::var_os("SystemRoot").unwrap_or_else(|| OsString::from(r"C:\Windows"));
    let ps = Path::new(&root)
        .join("System32")
        .join("WindowsPowerShell")
        .join("v1.0")
        .join("powershell.exe");
    let mut cmd = std::process::Command::new(ps);
    cmd.args([
        "-NoProfile",
        "-NonInteractive",
        "-ExecutionPolicy",
        "Bypass",
        "-Command",
        WINDOWS_ADD_TO_PATH,
    ])
    .env("UIJIG_CLI_DIR", dir);
    #[cfg(windows)]
    {
        use std::os::windows::process::CommandExt;
        const CREATE_NO_WINDOW: u32 = 0x0800_0000;
        cmd.creation_flags(CREATE_NO_WINDOW);
    }
    let ran = run(&mut cmd);
    if ran.ok {
        Ok(())
    } else {
        Err(format!(
            "the command was copied to {}, but adding that folder to your PATH failed: {}",
            dir.display(),
            ran.error
        ))
    }
}

fn plan_here() -> Result<Plan, Refuse> {
    let exe = std::env::current_exe().map_err(|_| Refuse::Unsupported)?;
    plan(
        std::env::consts::OS,
        &exe,
        dirs::home_dir().as_deref(),
        dirs::data_local_dir().as_deref(),
    )
}

fn tell<R: Runtime>(app: &AppHandle<R>, kind: MessageDialogKind, text: impl Into<String>) {
    app.dialog()
        .message(text)
        .title(format!("{APP} Command Line Tools"))
        .kind(kind)
        .show(|_| {});
}

/// CLI_CHANGED is the event the page hears once the CLI is installed, so
/// the start screen's offer to install it goes away.
pub const CLI_CHANGED: &str = "cli-changed";

/// offer is whether the start screen offers to install the CLI: when the
/// app can install it (it carries the CLI, on a system it installs on) and
/// it is not in place yet. An app running from its disk image or a
/// temporary copy offers too, as the menu item does, and says what to do.
pub fn offer(plan: Result<&Plan, &Refuse>, bundled: bool, existing: Existing) -> bool {
    match plan {
        Err(Refuse::NotInApplications) => true,
        Err(_) => false,
        Ok(_) => bundled && existing != Existing::Same,
    }
}

/// cli_offer is offer for this app, for the page.
#[tauri::command]
pub fn cli_offer() -> bool {
    match plan_here() {
        Ok(plan) => {
            let existing = existing(&plan, record_file().as_deref());
            offer(Ok(&plan), plan.source.is_file(), existing)
        }
        Err(why) => offer(Err(&why), false, Existing::None),
    }
}

/// cli_install is the start screen's Install Command Line Tools…: the same
/// as the menu's.
#[tauri::command]
pub fn cli_install<R: Runtime>(app: AppHandle<R>) {
    install(&app);
}

/// install is the menu's Install Command Line Tools…: it says why it cannot,
/// or asks, then installs on a thread of its own and says how it went.
pub fn install<R: Runtime>(app: &AppHandle<R>) {
    let plan = match plan_here() {
        Ok(p) => p,
        Err(why) => return tell(app, MessageDialogKind::Info, why.message()),
    };
    if !plan.source.is_file() {
        return tell(app, MessageDialogKind::Warning, not_bundled(&plan.source));
    }
    let existing = existing(&plan, record_file().as_deref());
    let os = std::env::consts::OS;
    if existing == Existing::Same && os != "windows" {
        // Nothing to do, but say so rather than ask to install it again.
        let on = on_path(plan.dir(), terminal_path(os).as_deref(), os);
        return tell(app, MessageDialogKind::Info, installed(&plan, os, on, true));
    }
    let app = app.clone();
    app.dialog()
        .message(confirm(&plan, std::env::consts::OS, existing))
        .title(format!("{APP} Command Line Tools"))
        .kind(MessageDialogKind::Info)
        .buttons(MessageDialogButtons::OkCancelCustom(
            "Install".to_string(),
            "Cancel".to_string(),
        ))
        .show(move |yes| {
            if !yes {
                return;
            }
            std::thread::spawn(move || match do_install(&plan) {
                Ok(true) => {
                    let os = std::env::consts::OS;
                    let on = on_path(plan.dir(), terminal_path(os).as_deref(), os);
                    let _ = app.emit(CLI_CHANGED, ());
                    tell(
                        &app,
                        MessageDialogKind::Info,
                        installed(&plan, os, on, false),
                    );
                }
                Ok(false) => {}
                Err(e) => {
                    eprintln!("{CLI}: could not install the command line tools: {e}");
                    tell(&app, MessageDialogKind::Error, failed(&e));
                }
            });
        });
}

/// needs_refresh is whether a copy the app installed (the record names
/// plan's target, and it is there) differs from the CLI the app carries.
pub fn needs_refresh(plan: &Plan, record: Option<&Path>) -> bool {
    plan.method == Method::Copy
        && recorded(record, &plan.target)
        && plan.source.is_file()
        && plan.target.is_file()
        && !same_bytes(&plan.source, &plan.target)
}

/// refresh, at launch and on a thread of its own, replaces the copy of the
/// CLI the app installed when it differs from the one the app now carries
/// (the app was updated). A link (macOS) needs nothing. A failure, such as
/// the CLI running at that moment on Windows, is only logged: the next
/// launch tries again.
pub fn refresh() {
    std::thread::spawn(|| {
        let Ok(plan) = plan_here() else {
            return;
        };
        if needs_refresh(&plan, record_file().as_deref()) {
            match copy(&plan.source, &plan.target) {
                Ok(()) => note_installed(&plan.target),
                Err(e) => eprintln!(
                    "{CLI}: could not update the command line tools at {}: {e}",
                    plan.target.display()
                ),
            }
        }
    });
}

#[cfg(test)]
mod tests {
    use super::*;

    fn temp(name: &str) -> PathBuf {
        let dir =
            std::env::temp_dir().join(format!("{CLI}-cli-test-{name}-{}", std::process::id()));
        let _ = std::fs::remove_dir_all(&dir);
        std::fs::create_dir_all(&dir).unwrap();
        dir
    }

    #[test]
    fn macos_links_usr_local_bin_to_the_cli_inside_the_app() {
        let exe = Path::new("/Applications/Gantry.app/Contents/MacOS/gantry-desktop");
        let p = plan("macos", exe, Some(Path::new("/Users/u")), None).unwrap();
        assert_eq!(p.method, Method::Link);
        assert_eq!(
            p.source,
            Path::new("/Applications/Gantry.app/Contents/MacOS/gantry")
        );
        assert_eq!(p.target, Path::new("/usr/local/bin/gantry"));
        assert_eq!(p.dir(), Path::new("/usr/local/bin"));
    }

    #[test]
    fn macos_refuses_to_link_into_a_disk_image_or_a_translocated_app() {
        for exe in [
            "/Volumes/Gantry/Gantry.app/Contents/MacOS/gantry-desktop",
            "/private/var/folders/x/AppTranslocation/ABC/d/Gantry.app/Contents/MacOS/gantry-desktop",
        ] {
            assert_eq!(
                plan("macos", Path::new(exe), None, None),
                Err(Refuse::NotInApplications),
                "{exe}"
            );
        }
        assert!(Refuse::NotInApplications
            .message()
            .contains("In Finder, drag it into the Applications folder"));
    }

    #[test]
    fn linux_copies_into_the_users_local_bin() {
        let exe = Path::new("/tmp/.mount_Gantry1/usr/bin/gantry-desktop");
        let p = plan("linux", exe, Some(Path::new("/home/u")), None).unwrap();
        assert_eq!(p.method, Method::Copy);
        assert_eq!(p.source, Path::new("/tmp/.mount_Gantry1/usr/bin/gantry"));
        assert_eq!(p.target, Path::new("/home/u/.local/bin/gantry"));
        assert_eq!(plan("linux", exe, None, None), Err(Refuse::NoFolder));
    }

    #[test]
    fn windows_copies_into_the_suites_bin_under_local_app_data() {
        let exe = Path::new("C:/Users/u/AppData/Local/Gantry/gantry-desktop.exe");
        let p = plan(
            "windows",
            exe,
            None,
            Some(Path::new("C:/Users/u/AppData/Local")),
        )
        .unwrap();
        assert_eq!(p.method, Method::Copy);
        assert_eq!(
            p.source,
            Path::new("C:/Users/u/AppData/Local/Gantry/gantry.exe")
        );
        assert_eq!(
            p.target,
            Path::new("C:/Users/u/AppData/Local/uijig/bin/gantry.exe")
        );
        assert_eq!(plan("windows", exe, None, None), Err(Refuse::NoFolder));
        assert_eq!(plan("freebsd", exe, None, None), Err(Refuse::Unsupported));
    }

    #[test]
    fn on_path_finds_the_folder_ignoring_a_trailing_slash_and_windows_case() {
        let path = std::env::join_paths(["/usr/bin", "/home/u/.local/bin/"]).unwrap();
        assert!(on_path(
            Path::new("/home/u/.local/bin"),
            Some(&path),
            "linux"
        ));
        assert!(!on_path(Path::new("/usr/local/bin"), Some(&path), "linux"));
        assert!(!on_path(Path::new("/usr/bin"), None, "linux"));
        let path = std::env::join_paths(["/A/Uijig/Bin"]).unwrap();
        assert!(on_path(Path::new("/a/uijig/bin"), Some(&path), "windows"));
        assert!(!on_path(Path::new("/a/uijig/bin"), Some(&path), "linux"));
    }

    #[test]
    fn the_question_says_what_happens_and_warns_before_replacing_a_stranger() {
        let link = Plan {
            method: Method::Link,
            source: "/Applications/Gantry.app/Contents/MacOS/gantry".into(),
            target: "/usr/local/bin/gantry".into(),
        };
        let q = confirm(&link, "macos", Existing::None);
        assert!(q.contains("links /usr/local/bin/gantry"), "{q}");
        assert!(q.contains("password"), "{q}");
        assert!(!q.contains("replaces"), "{q}");
        let q = confirm(&link, "macos", Existing::Other);
        assert!(
            q.contains("did not install. Installing replaces it."),
            "{q}"
        );
        assert!(!confirm(&link, "macos", Existing::Ours).contains("replaces"));

        let win = Plan {
            method: Method::Copy,
            source: "C:/S/gantry.exe".into(),
            target: "C:/L/uijig/bin/gantry.exe".into(),
        };
        let q = confirm(&win, "windows", Existing::None);
        assert!(q.contains("adds its folder to your PATH"), "{q}");
        assert!(q.contains("keeps that copy up to date"), "{q}");
        let linux = Plan {
            method: Method::Copy,
            source: "/m/gantry".into(),
            target: "/home/u/.local/bin/gantry".into(),
        };
        assert!(!confirm(&linux, "linux", Existing::None).contains("PATH"));
    }

    #[test]
    fn done_says_how_to_start_and_how_to_fix_path_when_it_must() {
        let linux = Plan {
            method: Method::Copy,
            source: "/m/gantry".into(),
            target: "/home/u/.local/bin/gantry".into(),
        };
        let ok = installed(&linux, "linux", true, false);
        assert!(ok.contains("run `gantry version`"), "{ok}");
        assert!(!ok.contains("not on your PATH"), "{ok}");
        let off = installed(&linux, "linux", false, false);
        assert!(
            off.contains("/home/u/.local/bin is not on your PATH"),
            "{off}"
        );
        assert!(
            off.contains("export PATH=\"/home/u/.local/bin:$PATH\""),
            "{off}"
        );
        assert!(off.contains("in ~/.profile"), "{off}");
        // Windows: the folder was just put on the user's PATH.
        assert!(!installed(&linux, "windows", false, false).contains("not on your PATH"));
        // macOS: zsh reads ~/.zprofile, and a second install says so.
        let mac = Plan {
            method: Method::Link,
            source: "/a/x".into(),
            target: "/opt/bin/x".into(),
        };
        let again = installed(&mac, "macos", false, true);
        assert!(again.contains("is already installed"), "{again}");
        assert!(again.contains("in ~/.zprofile"), "{again}");
        assert!(!again.contains("~/.profile"), "{again}");
        let f = failed("Permission denied");
        assert!(
            f.starts_with("Could not install the `gantry` command: Permission denied"),
            "{f}"
        );
        assert!(f.contains(RELEASES), "{f}");
        assert!(not_bundled(Path::new("/x/gantry")).contains(RELEASES));
    }

    #[test]
    fn the_admin_script_quotes_every_path_for_applescript_and_the_shell() {
        assert_eq!(applescript_string(r#"a"b\c"#), r#""a\"b\\c""#);
        let p = Plan {
            method: Method::Link,
            source: r#"/Applications/My "S" $(x).app/Contents/MacOS/gantry"#.into(),
            target: "/usr/local/bin/gantry".into(),
        };
        let s = admin_script(&p);
        assert!(
            s.starts_with(r#"do shell script "/bin/mkdir -p " & quoted form of "/usr/local/bin""#),
            "{s}"
        );
        assert!(
            s.contains(r#"quoted form of "/Applications/My \"S\" $(x).app/Contents/MacOS/gantry""#),
            "{s}"
        );
        assert!(s.contains("with administrator privileges"), "{s}");
    }

    #[test]
    fn the_windows_path_script_takes_the_folder_as_data() {
        assert!(WINDOWS_ADD_TO_PATH.contains("$env:UIJIG_CLI_DIR"));
        assert!(WINDOWS_ADD_TO_PATH.contains("-Type ExpandString"));
        assert!(WINDOWS_ADD_TO_PATH.contains("DoNotExpandEnvironmentNames"));
    }

    #[test]
    fn a_copy_replaces_the_target_whole_and_is_executable() {
        let dir = temp("copy");
        let source = dir.join("src");
        std::fs::write(&source, b"new").unwrap();
        let target = dir.join("bin").join(CLI);
        copy(&source, &target).unwrap();
        assert_eq!(std::fs::read(&target).unwrap(), b"new");
        std::fs::write(&source, b"newer").unwrap();
        copy(&source, &target).unwrap();
        assert_eq!(std::fs::read(&target).unwrap(), b"newer");
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            let mode = std::fs::metadata(&target).unwrap().permissions().mode();
            assert_eq!(mode & 0o777, 0o755);
        }
        let leftovers: Vec<_> = std::fs::read_dir(dir.join("bin"))
            .unwrap()
            .map(|e| e.unwrap().file_name())
            .collect();
        assert_eq!(leftovers, [OsString::from(CLI)]);
        assert!(copy(&dir.join("missing"), &target).is_err());
        assert_eq!(std::fs::read(&target).unwrap(), b"newer");
        std::fs::remove_dir_all(dir).unwrap();
    }

    #[test]
    fn a_copy_is_the_same_ours_by_the_record_or_someone_elses() {
        let dir = temp("existing");
        let source = dir.join("src");
        std::fs::write(&source, b"v2").unwrap();
        let p = Plan {
            method: Method::Copy,
            source: source.clone(),
            target: dir.join(CLI),
        };
        let record = dir.join(RECORD);
        assert_eq!(existing(&p, Some(&record)), Existing::None);
        std::fs::write(&p.target, b"v1").unwrap();
        assert_eq!(existing(&p, Some(&record)), Existing::Other);
        assert!(!needs_refresh(&p, Some(&record)));
        write_record(&record, &p.target).unwrap();
        assert_eq!(existing(&p, Some(&record)), Existing::Ours);
        assert!(needs_refresh(&p, Some(&record)));
        // The user replaces the app's copy with one of their own: it is no
        // longer the app's, and launch leaves it alone.
        std::fs::write(&p.target, b"v3, theirs").unwrap();
        assert_eq!(existing(&p, Some(&record)), Existing::Other);
        assert!(!needs_refresh(&p, Some(&record)));
        // A record without a fingerprint (or for another path) is no one's.
        std::fs::write(&record, p.target.to_string_lossy().as_bytes()).unwrap();
        assert_eq!(existing(&p, Some(&record)), Existing::Other);
        write_record(&record, &p.target).unwrap();
        assert_eq!(existing(&p, Some(&record)), Existing::Ours);
        std::fs::write(&p.target, b"v2").unwrap();
        assert_eq!(existing(&p, Some(&record)), Existing::Same);
        assert!(!needs_refresh(&p, Some(&record)));
        assert!(!needs_refresh(&p, None));
        std::fs::remove_dir_all(dir).unwrap();
    }

    #[cfg(unix)]
    #[test]
    fn a_link_is_the_same_ours_from_another_copy_of_the_app_or_someone_elses() {
        let dir = temp("link");
        let p = Plan {
            method: Method::Link,
            source: dir.join("Gantry.app/Contents/MacOS").join(CLI),
            target: dir.join("bin").join(CLI),
        };
        assert_eq!(existing(&p, None), Existing::None);
        link(&p.source, &p.target).unwrap();
        assert_eq!(std::fs::read_link(&p.target).unwrap(), p.source);
        assert_eq!(existing(&p, None), Existing::Same);
        let elsewhere = Path::new("/Users/u/Downloads/Gantry.app/Contents/MacOS").join(CLI);
        link(&elsewhere, &p.target).unwrap();
        assert_eq!(existing(&p, None), Existing::Ours);
        link(Path::new("/opt/homebrew/bin/gantry"), &p.target).unwrap();
        assert_eq!(existing(&p, None), Existing::Other);
        std::fs::remove_file(&p.target).unwrap();
        std::fs::write(&p.target, b"a file").unwrap();
        assert_eq!(existing(&p, None), Existing::Other);
        std::fs::remove_dir_all(dir).unwrap();
    }

    #[test]
    fn the_cli_is_named_for_its_os() {
        assert_eq!(exe_name("windows"), "gantry.exe");
        assert_eq!(exe_name("macos"), "gantry");
        assert_eq!(exe_name("linux"), "gantry");
    }

    #[test]
    fn system_paths_reads_etc_paths_then_paths_d_as_path_helper_does() {
        let dir = temp("system-paths");
        let paths = dir.join("paths");
        let paths_d = dir.join("paths.d");
        std::fs::create_dir_all(&paths_d).unwrap();
        std::fs::write(&paths, "/usr/local/bin\n/usr/bin\n\n# note\n/bin\n").unwrap();
        std::fs::write(paths_d.join("20-b"), "/opt/b\n").unwrap();
        std::fs::write(paths_d.join("10-a"), "/opt/a\n").unwrap();
        let got = system_paths(&paths, &paths_d);
        let want: Vec<PathBuf> = ["/usr/local/bin", "/usr/bin", "/bin", "/opt/a", "/opt/b"]
            .iter()
            .map(PathBuf::from)
            .collect();
        assert_eq!(got, want);
        // An app opened from Finder has only the minimal PATH, yet a new
        // terminal has /usr/local/bin: the check must count /etc/paths.
        let gui = std::env::join_paths(["/usr/bin", "/bin", "/usr/sbin", "/sbin"]).unwrap();
        assert!(!on_path(Path::new("/usr/local/bin"), Some(&gui), "macos"));
        let mut all: Vec<PathBuf> = std::env::split_paths(&gui).collect();
        all.extend(got);
        let term = std::env::join_paths(all).unwrap();
        assert!(on_path(Path::new("/usr/local/bin"), Some(&term), "macos"));
        assert!(system_paths(&dir.join("none"), &dir.join("none.d")).is_empty());
    }

    #[test]
    fn the_start_screen_offers_the_cli_until_it_is_in_place() {
        let plan = Plan {
            method: Method::Link,
            source: "/a/x".into(),
            target: "/opt/bin/x".into(),
        };
        assert!(offer(Ok(&plan), true, Existing::None));
        assert!(offer(Ok(&plan), true, Existing::Ours));
        assert!(offer(Ok(&plan), true, Existing::Other));
        assert!(!offer(Ok(&plan), true, Existing::Same));
        // A build without the CLI (a dev build) has nothing to offer.
        assert!(!offer(Ok(&plan), false, Existing::None));
        // From the disk image it offers, and the menu's answer says to move the app.
        assert!(offer(
            Err(&Refuse::NotInApplications),
            false,
            Existing::None
        ));
        assert!(!offer(Err(&Refuse::Unsupported), false, Existing::None));
        assert!(!offer(Err(&Refuse::NoFolder), false, Existing::None));
    }
}
