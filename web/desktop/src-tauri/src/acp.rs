// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! The agent panel's local agents: the user's own coding agent (Claude
//! Code, Codex, Gemini CLI, or any command that speaks the Agent Client
//! Protocol), run on their own sign-in in the open project's folder, and
//! given the `gantry` CLI the app carries as its MCP server. The app is
//! the ACP client: it sends the user's messages (session/prompt), passes the
//! agent's progress to the page (agent-update), and asks the user, in the
//! panel, before each tool call the agent asks permission for
//! (agent-permission). It offers no file system or terminal of its own, so
//! the agent works through its own tools and Gantry's.
//!
//! What runs is chosen only here: one of PRESETS, or the command line the
//! user typed in the panel's settings, kept in this app's config folder.
//! Nothing in a project names a command, so opening a cloned repository
//! cannot make the app run anything.

use std::collections::{BTreeMap, VecDeque};
use std::io::{BufRead, BufReader, Write};
use std::path::{Path, PathBuf};
use std::process::{Child, ChildStdin, Command, Stdio};
use std::sync::atomic::{AtomicU64, Ordering};
use std::sync::mpsc::{channel, RecvTimeoutError, Sender};
use std::sync::{Arc, Mutex};
use std::time::Duration;

use serde::Serialize;
use serde_json::{json, Value};

use crate::Refusal;

/// The ACP protocol version the app speaks.
pub const PROTOCOL_VERSION: u64 = 1;

/// How long an agent may take to answer initialize and session/new. The
/// first run of an npx adapter downloads it, so this is generous; Stop and
/// New chat end a start sooner.
const HANDSHAKE: Duration = Duration::from_secs(300);

/// An agent the panel offers: its id, its name, and the command line that
/// starts it speaking ACP on stdin and stdout.
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct Preset {
    pub id: &'static str,
    pub name: &'static str,
    pub command: &'static str,
    /// The program the user installs and signs in to, which the panel looks
    /// for to say whether the agent is on this computer.
    pub program: &'static str,
}

/// PRESETS are the agents most people have, as the ACP registry starts them.
pub const PRESETS: [Preset; 3] = [
    Preset {
        id: "claude",
        name: "Claude Code",
        command: "npx -y --package=@agentclientprotocol/claude-agent-acp -- claude-agent-acp",
        program: "claude",
    },
    Preset {
        id: "codex",
        name: "Codex",
        command: "npx -y --package=@agentclientprotocol/codex-acp -- codex-acp",
        program: "codex",
    },
    Preset {
        id: "gemini",
        name: "Gemini CLI",
        command: "gemini --acp",
        program: "gemini",
    },
];

/// The programs looked for: each preset's, and npx, which starts the
/// Claude Code and Codex adapters.
pub const LOOKED_FOR: [&str; 4] = ["claude", "codex", "gemini", "npx"];

/// How long the login shell may take to say which programs it finds.
const FIND_WITHIN: Duration = Duration::from_secs(8);

/// find_script is the line the login shell runs to print each of names it
/// finds, one to a line. The login shell only sets PATH; the loop runs in
/// /bin/sh, since a login shell may be fish, which has its own syntax.
pub fn find_script(names: &[&str]) -> String {
    format!(
        "exec /bin/sh -c 'for p in {}; do command -v \"$p\" >/dev/null 2>&1 && echo \"$p\"; done'",
        names.join(" ")
    )
}

/// found_in keeps the names among wanted that the shell printed.
pub fn found_in(out: &str, wanted: &[&str]) -> Vec<String> {
    let said: Vec<&str> = out.lines().map(str::trim).collect();
    wanted
        .iter()
        .filter(|w| said.contains(w))
        .map(|w| w.to_string())
        .collect()
}

/// on_path says which of names are files in one of the folders of path,
/// trying each of exts (Windows's PATHEXT) after the bare name.
pub fn on_path(names: &[&str], path: &std::ffi::OsStr, exts: &[String]) -> Vec<String> {
    let dirs: Vec<PathBuf> = std::env::split_paths(path).collect();
    names
        .iter()
        .filter(|n| {
            dirs.iter().any(|d| {
                d.join(n).is_file() || exts.iter().any(|e| d.join(format!("{n}{e}")).is_file())
            })
        })
        .map(|n| n.to_string())
        .collect()
}

/// find_programs says which of names the user's terminal would find: the
/// login shell's PATH (an app opened from the Finder has a bare one), or
/// the app's own on Windows. None when the shell did not start or answer
/// in time, so the panel does not take that for "not installed".
pub fn find_programs(names: &[&str]) -> Option<Vec<String>> {
    if cfg!(windows) {
        let exts: Vec<String> = std::env::var("PATHEXT")
            .unwrap_or_else(|_| ".COM;.EXE;.BAT;.CMD".into())
            .split(';')
            .filter(|e| !e.is_empty())
            .map(|e| e.to_ascii_lowercase())
            .collect();
        return Some(
            std::env::var_os("PATH")
                .map(|p| on_path(names, &p, &exts))
                .unwrap_or_default(),
        );
    }
    let user_shell = std::env::var("SHELL").ok();
    let sh = user_shell
        .as_deref()
        .filter(|s| s.starts_with('/'))
        .unwrap_or("/bin/sh");
    let script = find_script(names);
    run_finding(sh, &["-l", "-c", &script], FIND_WITHIN).map(|out| found_in(&out, names))
}

/// login_path is the PATH the user's login shell sets (an app opened from
/// the Finder or the Dock has a bare one), so a program the app runs finds
/// what their terminal finds. None on Windows, where the app's PATH is the
/// user's, and when the shell did not answer in time.
pub fn login_path() -> Option<std::ffi::OsString> {
    if cfg!(windows) {
        return None;
    }
    let user_shell = std::env::var("SHELL").ok();
    let sh = user_shell
        .as_deref()
        .filter(|s| s.starts_with('/'))
        .unwrap_or("/bin/sh");
    let out = run_finding(
        sh,
        &["-l", "-c", "exec /bin/sh -c 'printf %s \"$PATH\"'"],
        FIND_WITHIN,
    )?;
    let path = out.trim();
    (!path.is_empty()).then(|| path.into())
}

/// run_finding runs program with args in a process group of its own and
/// returns what it printed, or None when it did not start or finish within
/// the time given. On a timeout it ends the whole group, so a command a
/// slow startup file started does not live on holding the output open.
fn run_finding(program: &str, args: &[&str], within: Duration) -> Option<String> {
    let mut cmd = Command::new(program);
    cmd.args(args)
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::null());
    #[cfg(unix)]
    {
        use std::os::unix::process::CommandExt;
        cmd.process_group(0);
    }
    let mut child = cmd.spawn().ok()?;
    let Some(mut stdout) = child.stdout.take() else {
        let _ = child.kill();
        let _ = child.wait();
        return None;
    };
    let (tx, rx) = channel();
    std::thread::spawn(move || {
        let mut out = String::new();
        let _ = std::io::Read::read_to_string(&mut stdout, &mut out);
        let _ = tx.send(out);
    });
    let out = rx.recv_timeout(within).ok();
    if out.is_none() {
        end_tree(child.id());
    }
    let _ = child.kill();
    let _ = child.wait();
    out
}

/// The id of the agent the user typed the command for.
pub const CUSTOM: &str = "custom";

/// The longest custom command line kept.
const MAX_COMMAND: usize = 1024;
/// The stderr lines kept, to say why an agent stopped.
const STDERR_LINES: usize = 20;

fn refusal(message: String) -> Refusal {
    Refusal::new("AgentError", message)
}

/// settings_file is where the custom command is kept.
pub fn settings_file() -> Option<PathBuf> {
    dirs::config_dir().map(|d| d.join("gantry").join("agent.json"))
}

/// load_custom is the custom command in file, or "" when there is none.
pub fn load_custom(file: Option<&Path>) -> String {
    file.and_then(|f| std::fs::read(f).ok())
        .and_then(|b| serde_json::from_slice::<Value>(&b).ok())
        .and_then(|v| v.get("custom").and_then(Value::as_str).map(str::to_string))
        .unwrap_or_default()
}

/// check_custom refuses a command line that is empty-but-not-cleared, too
/// long or spans lines.
pub fn check_custom(command: &str) -> Result<(), Refusal> {
    if command.len() > MAX_COMMAND || command.chars().any(char::is_control) {
        return Err(refusal(
            "The command must be one line, at most 1024 characters.".into(),
        ));
    }
    Ok(())
}

/// save_custom keeps command in file ("" clears it).
pub fn save_custom(file: Option<&Path>, command: &str) -> Result<(), Refusal> {
    check_custom(command)?;
    let file =
        file.ok_or_else(|| refusal("This system gives the app no settings folder.".into()))?;
    if let Some(dir) = file.parent() {
        std::fs::create_dir_all(dir)
            .map_err(|e| refusal(format!("Could not save the command: {e}")))?;
    }
    let text = serde_json::to_vec_pretty(&json!({ "custom": command.trim() }))
        .map_err(|e| refusal(format!("Could not save the command: {e}")))?;
    std::fs::write(file, text).map_err(|e| refusal(format!("Could not save the command: {e}")))
}

/// command_for is the command line agent_id names: a preset's, or custom.
pub fn command_for(agent_id: &str, custom: &str) -> Result<String, Refusal> {
    if agent_id == CUSTOM {
        if custom.trim().is_empty() {
            return Err(refusal(
                "No command is set for your own agent: type it in the agent's settings.".into(),
            ));
        }
        return Ok(custom.trim().to_string());
    }
    PRESETS
        .iter()
        .find(|p| p.id == agent_id)
        .map(|p| p.command.to_string())
        .ok_or_else(|| refusal(format!("{agent_id:?} is not an agent the panel knows.")))
}

/// shell is how command_line runs: through the user's login shell, so the
/// agent finds what their terminal finds (an app opened from the Finder
/// has a bare PATH), or cmd on Windows.
pub fn shell(command_line: &str, os: &str, user_shell: Option<&str>) -> (String, Vec<String>) {
    if os == "windows" {
        return (
            "cmd".into(),
            vec!["/D".into(), "/C".into(), command_line.into()],
        );
    }
    let sh = user_shell
        .filter(|s| s.starts_with('/'))
        .unwrap_or("/bin/sh");
    (
        sh.into(),
        vec!["-l".into(), "-c".into(), format!("exec {command_line}")],
    )
}

/// mcp_servers is what session/new hands the agent: Gantry's own MCP
/// server, the CLI the app carries, on the project at root.
pub fn mcp_servers(cli: Option<&Path>, root: &Path) -> Value {
    match cli {
        Some(cli) => json!([{
            "name": "gantry",
            "command": cli.to_string_lossy(),
            "args": ["--dir", root.to_string_lossy(), "mcp"],
            "env": [],
        }]),
        None => json!([]),
    }
}

/// bundled_cli is the `gantry` CLI beside the app's executable, if it is there.
pub fn bundled_cli() -> Option<PathBuf> {
    let exe = std::env::current_exe().ok()?;
    let cli = exe
        .parent()?
        .join(crate::cli::exe_name(std::env::consts::OS));
    cli.is_file().then_some(cli)
}

/// What the agent sends that the page must hear of.
#[derive(Debug, Clone, PartialEq)]
pub enum Incoming {
    /// A session/update notification's update.
    Update(Value),
    /// A session/request_permission request, answered by permission_reply.
    Permission { id: Value, params: Value },
    /// The agent's output ended: it exited or closed stdout.
    Closed,
}

type Pending = Arc<Mutex<BTreeMap<u64, Sender<Result<Value, String>>>>>;

/// Conn is one JSON-RPC connection to an agent: newline-delimited messages
/// on its stdin and stdout.
pub struct Conn {
    writer: Mutex<Box<dyn Write + Send>>,
    pending: Pending,
    next: AtomicU64,
}

impl Conn {
    pub fn new(writer: Box<dyn Write + Send>) -> Arc<Self> {
        Arc::new(Self {
            writer: Mutex::new(writer),
            pending: Arc::default(),
            next: AtomicU64::new(1),
        })
    }

    fn send(&self, msg: &Value) -> Result<(), String> {
        let mut line = serde_json::to_vec(msg).map_err(|e| e.to_string())?;
        line.push(b'\n');
        let mut w = self.writer.lock().unwrap_or_else(|e| e.into_inner());
        w.write_all(&line)
            .and_then(|()| w.flush())
            .map_err(|e| e.to_string())
    }

    /// request sends method and waits for its answer.
    pub fn request(&self, method: &str, params: Value) -> Result<Value, String> {
        self.request_within(method, params, None)
    }

    /// request_within is request, giving up after limit when one is given.
    pub fn request_within(
        &self,
        method: &str,
        params: Value,
        limit: Option<Duration>,
    ) -> Result<Value, String> {
        let id = self.next.fetch_add(1, Ordering::Relaxed);
        let (tx, rx) = channel();
        self.pending
            .lock()
            .unwrap_or_else(|e| e.into_inner())
            .insert(id, tx);
        if let Err(e) =
            self.send(&json!({"jsonrpc": "2.0", "id": id, "method": method, "params": params}))
        {
            self.pending
                .lock()
                .unwrap_or_else(|e| e.into_inner())
                .remove(&id);
            return Err(format!("could not write to the agent: {e}"));
        }
        let stopped = || Err("the agent stopped before answering".to_string());
        match limit {
            None => rx.recv().unwrap_or_else(|_| stopped()),
            Some(limit) => match rx.recv_timeout(limit) {
                Ok(answer) => answer,
                Err(RecvTimeoutError::Timeout) => {
                    self.pending
                        .lock()
                        .unwrap_or_else(|e| e.into_inner())
                        .remove(&id);
                    Err(format!(
                        "it did not answer {method} within {} seconds",
                        limit.as_secs()
                    ))
                }
                Err(RecvTimeoutError::Disconnected) => stopped(),
            },
        }
    }

    pub fn notify(&self, method: &str, params: Value) -> Result<(), String> {
        self.send(&json!({"jsonrpc": "2.0", "method": method, "params": params}))
    }

    pub fn respond(&self, id: Value, result: Value) -> Result<(), String> {
        self.send(&json!({"jsonrpc": "2.0", "id": id, "result": result}))
    }

    fn respond_error(&self, id: Value, code: i64, message: &str) -> Result<(), String> {
        self.send(&json!({"jsonrpc": "2.0", "id": id, "error": {"code": code, "message": message}}))
    }

    /// fail_all answers every request in flight with why the agent stopped.
    fn fail_all(&self, why: &str) {
        let waiting = std::mem::take(&mut *self.pending.lock().unwrap_or_else(|e| e.into_inner()));
        for tx in waiting.into_values() {
            let _ = tx.send(Err(why.to_string()));
        }
    }

    /// read reads the agent's messages from reader until it ends, settling
    /// answers to requests, refusing requests the app does not serve, and
    /// handing the rest to on.
    pub fn read(&self, reader: impl BufRead, on: &dyn Fn(Incoming)) {
        for line in reader.lines() {
            let Ok(line) = line else { break };
            let Ok(msg) = serde_json::from_str::<Value>(&line) else {
                continue; // not a message: an agent's stray output
            };
            let method = msg.get("method").and_then(Value::as_str);
            let id = msg.get("id").cloned();
            match (method, id) {
                (None, Some(id)) => {
                    let Some(n) = id.as_u64() else { continue };
                    let tx = self
                        .pending
                        .lock()
                        .unwrap_or_else(|e| e.into_inner())
                        .remove(&n);
                    if let Some(tx) = tx {
                        let answer = match msg.get("error") {
                            Some(err) => Err(err
                                .get("message")
                                .and_then(Value::as_str)
                                .unwrap_or("the agent refused")
                                .to_string()),
                            None => Ok(msg.get("result").cloned().unwrap_or(Value::Null)),
                        };
                        let _ = tx.send(answer);
                    }
                }
                (Some("session/request_permission"), Some(id)) => on(Incoming::Permission {
                    id,
                    params: msg.get("params").cloned().unwrap_or(Value::Null),
                }),
                (Some(_), Some(id)) => {
                    // The app offers no file system or terminal, so it serves
                    // nothing else the agent asks for.
                    let _ = self.respond_error(id, -32601, "the client does not offer this method");
                }
                (Some("session/update"), None) => {
                    if let Some(update) = msg.get("params").and_then(|p| p.get("update")) {
                        on(Incoming::Update(update.clone()));
                    }
                }
                _ => {}
            }
        }
        self.fail_all("the agent stopped");
        on(Incoming::Closed);
    }
}

/// initialize_params says the app is a client with no file system or terminal.
pub fn initialize_params() -> Value {
    json!({
        "protocolVersion": PROTOCOL_VERSION,
        "clientCapabilities": {"fs": {"readTextFile": false, "writeTextFile": false}, "terminal": false},
        "clientInfo": {"name": "gantry", "version": env!("CARGO_PKG_VERSION")},
    })
}

/// permission_result is the answer to a permission request: the option the
/// user chose, or cancelled when they chose none.
pub fn permission_result(option_id: Option<&str>) -> Value {
    match option_id {
        Some(id) => json!({"outcome": {"outcome": "selected", "optionId": id}}),
        None => json!({"outcome": {"outcome": "cancelled"}}),
    }
}

/// A running agent, or one still starting (session_id empty).
struct Running {
    conn: Arc<Conn>,
    child: Child,
    session_id: String,
    generation: u64,
    stderr: Arc<Mutex<VecDeque<String>>>,
}

impl Drop for Running {
    fn drop(&mut self) {
        end_tree(self.child.id());
        let _ = self.child.kill();
        let _ = self.child.wait();
    }
}

/// end_tree ends the process pid leads and everything it started: a
/// preset's child is npx, or a shell, and the agent is its descendant.
/// On Unix the agent runs in its own process group (see start); on
/// Windows taskkill ends the tree.
pub fn end_tree(pid: u32) {
    #[cfg(unix)]
    let mut cmd = {
        let mut c = Command::new("kill");
        c.args(["-TERM", "--", &format!("-{pid}")]);
        c
    };
    #[cfg(windows)]
    let mut cmd = {
        use std::os::windows::process::CommandExt;
        const CREATE_NO_WINDOW: u32 = 0x0800_0000;
        let mut c = Command::new("taskkill");
        c.args(["/T", "/F", "/PID", &pid.to_string()])
            .creation_flags(CREATE_NO_WINDOW);
        c
    };
    let _ = cmd
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .status();
}

/// Acp is the panel's local agent: at most one runs.
pub struct Acp {
    running: Mutex<Option<Running>>,
    settings: Option<PathBuf>,
    /// Counts starts and stops, so what an agent it replaced says is dropped.
    generation: Arc<AtomicU64>,
    /// Settings' Git access, passed on to each agent (with_git_access).
    git: Option<Arc<tarmac_desktop::git_access::GitAccess>>,
}

/// What the panel lists: the presets, and the custom command if one is set.
#[derive(Debug, Clone, Serialize)]
pub struct Agents {
    pub presets: Vec<Preset>,
    pub custom: String,
    /// Which of LOOKED_FOR the user's terminal finds; None when it could not be asked.
    pub found: Option<Vec<String>>,
}

impl Acp {
    pub fn new(settings: Option<PathBuf>) -> Self {
        Self {
            running: Mutex::new(None),
            settings,
            generation: Arc::default(),
            git: None,
        }
    }

    /// with_git_access tells every agent started whether git is turned off
    /// in Settings (UIJIG_DENY_GIT, which the app's CLI honours when the
    /// agent runs it). The agent's own use of git is its own.
    pub fn with_git_access(mut self, git: Arc<tarmac_desktop::git_access::GitAccess>) -> Self {
        self.git = Some(git);
        self
    }

    fn lock(&self) -> std::sync::MutexGuard<'_, Option<Running>> {
        self.running.lock().unwrap_or_else(|e| e.into_inner())
    }

    pub fn agents(&self) -> Agents {
        Agents {
            presets: PRESETS.to_vec(),
            custom: load_custom(self.settings.as_deref()),
            found: find_programs(&LOOKED_FOR),
        }
    }

    pub fn set_custom(&self, command: &str) -> Result<(), Refusal> {
        save_custom(self.settings.as_deref(), command)
    }

    /// start stops any agent running, starts agent_id in root and opens a
    /// session there, sending what it says to on.
    pub fn start(
        &self,
        agent_id: &str,
        root: &Path,
        on: Arc<dyn Fn(Incoming) + Send + Sync>,
    ) -> Result<(), Refusal> {
        self.stop();
        let generation = self.generation.fetch_add(1, Ordering::SeqCst) + 1;
        let line = command_for(agent_id, &load_custom(self.settings.as_deref()))?;
        let (program, args) = shell(
            &line,
            std::env::consts::OS,
            std::env::var("SHELL").ok().as_deref(),
        );
        let mut cmd = Command::new(program);
        cmd.args(args)
            .current_dir(root)
            .stdin(Stdio::piped())
            .stdout(Stdio::piped())
            .stderr(Stdio::piped());
        if let Some(git) = &self.git {
            git.apply(&mut cmd);
        }
        #[cfg(windows)]
        {
            use std::os::windows::process::CommandExt;
            const CREATE_NO_WINDOW: u32 = 0x0800_0000;
            cmd.creation_flags(CREATE_NO_WINDOW);
        }
        // Its own group, so stopping it ends what it started too.
        #[cfg(unix)]
        {
            use std::os::unix::process::CommandExt;
            cmd.process_group(0);
        }
        let mut child = cmd
            .spawn()
            .map_err(|e| refusal(format!("Could not start {line}: {e}.")))?;
        let stdin: ChildStdin = child
            .stdin
            .take()
            .ok_or_else(|| refusal("The agent has no input.".into()))?;
        let stdout = child
            .stdout
            .take()
            .ok_or_else(|| refusal("The agent has no output.".into()))?;
        let stderr_pipe = child.stderr.take();
        let conn = Conn::new(Box::new(stdin));
        let stderr: Arc<Mutex<VecDeque<String>>> = Arc::default();
        if let Some(pipe) = stderr_pipe {
            let tail = stderr.clone();
            std::thread::spawn(move || {
                for line in BufReader::new(pipe).lines().map_while(Result::ok) {
                    let mut t = tail.lock().unwrap_or_else(|e| e.into_inner());
                    if t.len() == STDERR_LINES {
                        t.pop_front();
                    }
                    t.push_back(line);
                }
            });
        }
        let reader = conn.clone();
        // Only the agent this start made reaches the page: a replaced one's
        // late updates or exit would land on its successor's chat.
        let current = self.generation.clone();
        std::thread::spawn(move || {
            reader.read(BufReader::new(stdout), &|m| {
                if current.load(Ordering::SeqCst) == generation {
                    on(m);
                }
            });
        });
        let why = |e: String, stderr: &Mutex<VecDeque<String>>| {
            let tail: Vec<String> = stderr
                .lock()
                .unwrap_or_else(|e| e.into_inner())
                .iter()
                .cloned()
                .collect();
            refusal(format!(
                "The agent did not start ({e}). Check that `{line}` runs in your terminal and that you are signed in to it.{}",
                if tail.is_empty() { String::new() } else { format!("\n\n{}", tail.join("\n")) }
            ))
        };
        // Kept from the first, so stop can end a start that hangs.
        *self.lock() = Some(Running {
            conn: conn.clone(),
            child,
            session_id: String::new(),
            generation,
            stderr: stderr.clone(),
        });
        let handshake = || -> Result<String, Refusal> {
            conn.request_within("initialize", initialize_params(), Some(HANDSHAKE))
                .map_err(|e| why(e, &stderr))?;
            let session = conn
                .request_within(
                    "session/new",
                    json!({"cwd": root.to_string_lossy(), "mcpServers": mcp_servers(bundled_cli().as_deref(), root)}),
                    Some(HANDSHAKE),
                )
                .map_err(|e| why(e, &stderr))?;
            session
                .get("sessionId")
                .and_then(Value::as_str)
                .filter(|id| !id.is_empty())
                .map(str::to_string)
                .ok_or_else(|| refusal("The agent opened no session.".into()))
        };
        let outcome = handshake();
        let mut guard = self.lock();
        let ours = guard.as_ref().is_some_and(|r| r.generation == generation);
        match outcome {
            Ok(id) if ours => {
                if let Some(r) = guard.as_mut() {
                    r.session_id = id;
                }
                Ok(())
            }
            Ok(_) => Err(refusal("The agent was stopped while it started.".into())),
            Err(e) => {
                if ours {
                    *guard = None; // dropping it ends the process
                }
                Err(e)
            }
        }
    }

    fn conn_and_session(&self) -> Result<(Arc<Conn>, String), Refusal> {
        let guard = self.lock();
        let r = guard
            .as_ref()
            .filter(|r| !r.session_id.is_empty())
            .ok_or_else(|| refusal("No agent is running: start one from the panel.".into()))?;
        Ok((r.conn.clone(), r.session_id.clone()))
    }

    /// prompt sends the user's message and waits for the turn to end,
    /// returning why it ended (end_turn, cancelled, refusal…).
    pub fn prompt(&self, text: &str) -> Result<String, Refusal> {
        let (conn, session) = self.conn_and_session()?;
        let res = conn
            .request(
                "session/prompt",
                json!({"sessionId": session, "prompt": [{"type": "text", "text": text}]}),
            )
            .map_err(|e| {
                let tail = self
                    .lock()
                    .as_ref()
                    .map(|r| {
                        r.stderr
                            .lock()
                            .unwrap_or_else(|e| e.into_inner())
                            .iter()
                            .cloned()
                            .collect::<Vec<_>>()
                            .join("\n")
                    })
                    .unwrap_or_default();
                refusal(if tail.is_empty() {
                    format!("The agent stopped: {e}.")
                } else {
                    format!("The agent stopped: {e}.\n\n{tail}")
                })
            })?;
        Ok(res
            .get("stopReason")
            .and_then(Value::as_str)
            .unwrap_or("end_turn")
            .to_string())
    }

    /// permission_reply answers the agent's permission request id.
    pub fn permission_reply(&self, id: Value, option_id: Option<&str>) -> Result<(), Refusal> {
        let (conn, _) = self.conn_and_session()?;
        conn.respond(id, permission_result(option_id))
            .map_err(|e| refusal(format!("Could not answer the agent: {e}")))
    }

    /// cancel asks the agent to stop its turn.
    pub fn cancel(&self) -> Result<(), Refusal> {
        let (conn, session) = self.conn_and_session()?;
        conn.notify("session/cancel", json!({"sessionId": session}))
            .map_err(|e| refusal(format!("Could not reach the agent: {e}")))
    }

    /// stop ends the agent, if one runs or is starting.
    pub fn stop(&self) {
        self.generation.fetch_add(1, Ordering::SeqCst);
        let old = self.lock().take();
        if let Some(r) = old {
            r.conn.fail_all("the agent was stopped");
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::testdir::TestDir;
    use std::io::Cursor;

    #[test]
    fn presets_and_custom_resolve_to_command_lines() {
        assert_eq!(command_for("gemini", "").unwrap(), "gemini --acp");
        assert!(command_for("claude", "")
            .unwrap()
            .contains("claude-agent-acp"));
        assert!(command_for("nope", "").is_err());
        assert!(command_for(CUSTOM, "  ").is_err());
        assert_eq!(
            command_for(CUSTOM, " my-agent acp ").unwrap(),
            "my-agent acp"
        );
    }

    #[test]
    fn the_panel_learns_which_agents_the_terminal_finds() {
        let script = find_script(&LOOKED_FOR);
        assert!(script.contains("claude codex gemini npx"));
        assert!(script.starts_with("exec /bin/sh -c '"));
        assert_eq!(
            found_in("npx\nclaude\nstray\n", &LOOKED_FOR),
            vec!["claude".to_string(), "npx".to_string()]
        );
        let dir = std::env::temp_dir().join(format!("acp-find-{}", std::process::id()));
        std::fs::create_dir_all(&dir).unwrap();
        std::fs::write(dir.join("codex"), "").unwrap();
        std::fs::write(dir.join("gemini.cmd"), "").unwrap();
        let path = std::env::join_paths([dir.clone()]).unwrap();
        assert_eq!(
            on_path(&LOOKED_FOR, &path, &[".cmd".into()]),
            vec!["codex".to_string(), "gemini".to_string()]
        );
        std::fs::remove_dir_all(dir).unwrap();
        for p in PRESETS {
            assert!(LOOKED_FOR.contains(&p.program));
        }
    }

    #[cfg(unix)]
    #[test]
    fn a_finding_that_hangs_ends_with_what_it_started() {
        let started = std::time::Instant::now();
        let out = run_finding(
            "/bin/sh",
            &["-c", "sleep 30 & echo sh; wait"],
            Duration::from_millis(500),
        );
        assert_eq!(out, None);
        assert!(started.elapsed() < Duration::from_secs(10));
        assert_eq!(
            run_finding("/bin/sh", &["-c", "echo sh"], Duration::from_secs(5)),
            Some("sh\n".to_string())
        );
    }

    #[cfg(unix)]
    #[test]
    fn the_login_shell_finds_what_is_on_its_path() {
        assert_eq!(
            find_programs(&["sh", "no-such-agent-here"]),
            Some(vec!["sh".to_string()])
        );
    }

    #[test]
    fn the_custom_command_is_kept_in_the_apps_own_settings() {
        let dir = TestDir::new();
        let file = dir.path().join("sub").join("agent.json");
        assert_eq!(load_custom(Some(&file)), "");
        save_custom(Some(&file), " goose acp ").unwrap();
        assert_eq!(load_custom(Some(&file)), "goose acp");
        assert!(save_custom(Some(&file), "a\nb").is_err());
        assert!(save_custom(Some(&file), &"x".repeat(MAX_COMMAND + 1)).is_err());
        assert!(save_custom(None, "x").is_err());
        let acp = Acp::new(Some(file));
        assert_eq!(acp.agents().custom, "goose acp");
        assert_eq!(acp.agents().presets.len(), PRESETS.len());
        acp.set_custom("").unwrap();
        assert_eq!(acp.agents().custom, "");
    }

    #[test]
    fn commands_run_through_the_login_shell_or_cmd() {
        assert_eq!(
            shell("gemini --acp", "macos", Some("/bin/zsh")),
            (
                "/bin/zsh".into(),
                vec!["-l".into(), "-c".into(), "exec gemini --acp".into()]
            )
        );
        assert_eq!(shell("x", "linux", Some("zsh")).0, "/bin/sh");
        assert_eq!(shell("x", "linux", None).0, "/bin/sh");
        assert_eq!(
            shell("x y", "windows", None),
            ("cmd".into(), vec!["/D".into(), "/C".into(), "x y".into()])
        );
    }

    #[test]
    fn the_agent_gets_gantrys_mcp_server_on_the_project() {
        let v = mcp_servers(Some(Path::new("/app/gantry")), Path::new("/p"));
        assert_eq!(
            v,
            json!([{"name": "gantry", "command": "/app/gantry", "args": ["--dir", "/p", "mcp"], "env": []}])
        );
        assert_eq!(mcp_servers(None, Path::new("/p")), json!([]));
    }

    #[test]
    fn initialize_offers_no_file_system_or_terminal() {
        let p = initialize_params();
        assert_eq!(p["protocolVersion"], 1);
        assert_eq!(p["clientCapabilities"]["terminal"], false);
        assert_eq!(p["clientCapabilities"]["fs"]["writeTextFile"], false);
        assert_eq!(
            permission_result(Some("allow")),
            json!({"outcome": {"outcome": "selected", "optionId": "allow"}})
        );
        assert_eq!(
            permission_result(None),
            json!({"outcome": {"outcome": "cancelled"}})
        );
    }

    /// Shared is a writer whose bytes the test can read back.
    #[derive(Clone, Default)]
    struct Shared(Arc<Mutex<Vec<u8>>>);

    impl Write for Shared {
        fn write(&mut self, buf: &[u8]) -> std::io::Result<usize> {
            self.0.lock().unwrap().extend_from_slice(buf);
            Ok(buf.len())
        }
        fn flush(&mut self) -> std::io::Result<()> {
            Ok(())
        }
    }

    impl Shared {
        fn lines(&self) -> Vec<Value> {
            String::from_utf8(self.0.lock().unwrap().clone())
                .unwrap()
                .lines()
                .map(|l| serde_json::from_str(l).unwrap())
                .collect()
        }
    }

    #[test]
    fn read_settles_answers_and_passes_on_updates_and_permissions() {
        let out = Shared::default();
        let conn = Conn::new(Box::new(out.clone()));
        let waiter = {
            let c = conn.clone();
            std::thread::spawn(move || c.request("session/prompt", json!({"x": 1})))
        };
        let failing = {
            let c = conn.clone();
            std::thread::spawn(move || c.request("session/new", json!({})))
        };
        // Wait until both requests are written, to know their ids.
        while out.lines().len() < 2 {
            std::thread::yield_now();
        }
        let sent = out.lines();
        let id_of = |m: &str| sent.iter().find(|v| v["method"] == m).unwrap()["id"].clone();
        let input = [
            "not json".to_string(),
            json!({"jsonrpc": "2.0", "method": "session/update", "params": {"sessionId": "s", "update": {"sessionUpdate": "agent_message_chunk", "content": {"type": "text", "text": "hi"}}}}).to_string(),
            json!({"jsonrpc": "2.0", "id": "p1", "method": "session/request_permission", "params": {"options": []}}).to_string(),
            json!({"jsonrpc": "2.0", "id": 9, "method": "fs/write_text_file", "params": {}}).to_string(),
            json!({"jsonrpc": "2.0", "id": id_of("session/prompt"), "result": {"stopReason": "end_turn"}}).to_string(),
            json!({"jsonrpc": "2.0", "id": id_of("session/new"), "error": {"code": 1, "message": "auth required"}}).to_string(),
        ]
        .join("\n");
        let seen = Mutex::new(Vec::new());
        conn.read(Cursor::new(input), &|m| seen.lock().unwrap().push(m));
        assert_eq!(
            waiter.join().unwrap().unwrap(),
            json!({"stopReason": "end_turn"})
        );
        assert_eq!(failing.join().unwrap().unwrap_err(), "auth required");
        let seen = seen.into_inner().unwrap();
        assert_eq!(seen.len(), 3);
        assert!(
            matches!(&seen[0], Incoming::Update(u) if u["sessionUpdate"] == "agent_message_chunk")
        );
        assert!(matches!(&seen[1], Incoming::Permission { id, .. } if id == "p1"));
        assert_eq!(seen[2], Incoming::Closed);
        let refused = out.lines().into_iter().find(|v| v["id"] == 9).unwrap();
        assert_eq!(refused["error"]["code"], -32601);
    }

    #[test]
    fn requests_in_flight_fail_when_the_agent_ends() {
        let conn = Conn::new(Box::new(Shared::default()));
        let c = conn.clone();
        let waiter = std::thread::spawn(move || c.request("session/prompt", json!({})));
        while conn.pending.lock().unwrap().is_empty() {
            std::thread::yield_now();
        }
        conn.read(Cursor::new(""), &|_| {});
        assert_eq!(waiter.join().unwrap().unwrap_err(), "the agent stopped");
    }

    #[test]
    fn without_a_running_agent_calls_say_so() {
        let acp = Acp::new(None);
        assert!(acp
            .prompt("hi")
            .unwrap_err()
            .message
            .contains("No agent is running"));
        assert!(acp.cancel().is_err());
        assert!(acp.permission_reply(json!(1), None).is_err());
        acp.stop();
    }

    #[cfg(unix)]
    #[test]
    fn a_fake_agent_starts_answers_a_prompt_and_stops() {
        // A shell script that speaks just enough ACP: it answers initialize,
        // session/new and session/prompt (ids 1, 2, 3) in order, sending an
        // update before the prompt's answer.
        let dir = TestDir::new();
        let script = dir.path().join("agent.sh");
        std::fs::write(
            &script,
            r#"read a; echo '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1}}'
read b; echo '{"jsonrpc":"2.0","id":2,"result":{"sessionId":"s1"}}'
read c; echo '{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s1","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"ok"}}}}'
echo '{"jsonrpc":"2.0","id":3,"result":{"stopReason":"end_turn"}}'
read d
"#,
        )
        .unwrap();
        let settings = dir.path().join("agent.json");
        save_custom(Some(&settings), &format!("sh {}", script.display())).unwrap();
        let acp = Acp::new(Some(settings));
        let seen: Arc<Mutex<Vec<Incoming>>> = Arc::default();
        let s = seen.clone();
        acp.start(
            CUSTOM,
            dir.path(),
            Arc::new(move |m| s.lock().unwrap().push(m)),
        )
        .unwrap();
        assert_eq!(acp.prompt("hello").unwrap(), "end_turn");
        assert!(seen
            .lock()
            .unwrap()
            .iter()
            .any(|m| matches!(m, Incoming::Update(u) if u["content"]["text"] == "ok")));
        acp.cancel().unwrap();
        acp.stop();
        assert!(acp.prompt("again").is_err());
    }

    #[cfg(unix)]
    #[test]
    fn stop_ends_a_start_that_hangs_and_drops_what_the_old_agent_says() {
        // An agent that reads initialize and never answers.
        let dir = TestDir::new();
        let settings = dir.path().join("agent.json");
        let script = dir.path().join("hang.sh");
        std::fs::write(&script, "read a\nsleep 30\n").unwrap();
        save_custom(Some(&settings), &format!("sh {}", script.display())).unwrap();
        let acp = Arc::new(Acp::new(Some(settings)));
        let seen: Arc<Mutex<Vec<Incoming>>> = Arc::default();
        let s = seen.clone();
        let a = acp.clone();
        let dir_path = dir.path().to_path_buf();
        let starting = std::thread::spawn(move || {
            a.start(
                CUSTOM,
                &dir_path,
                Arc::new(move |m| s.lock().unwrap().push(m)),
            )
        });
        std::thread::sleep(Duration::from_millis(300));
        acp.stop();
        let err = starting.join().unwrap().unwrap_err();
        assert!(
            err.message.contains("did not start") || err.message.contains("stopped"),
            "{}",
            err.message
        );
        assert!(acp.prompt("hi").is_err());
        std::thread::sleep(Duration::from_millis(100));
        assert!(
            seen.lock().unwrap().is_empty(),
            "the stopped agent's exit reached the page"
        );
    }

    #[cfg(unix)]
    #[test]
    fn stopping_an_agent_ends_what_it_started() {
        // The agent starts a background child that would outlive a plain kill,
        // writing its pid first.
        let dir = TestDir::new();
        let pidfile = dir.path().join("child.pid");
        let script = dir.path().join("agent.sh");
        std::fs::write(
            &script,
            format!(
                r#"sleep 30 & echo $! > {}
read a; echo '{{"jsonrpc":"2.0","id":1,"result":{{"protocolVersion":1}}}}'
read b; echo '{{"jsonrpc":"2.0","id":2,"result":{{"sessionId":"s1"}}}}'
wait
"#,
                pidfile.display()
            ),
        )
        .unwrap();
        let settings = dir.path().join("agent.json");
        save_custom(Some(&settings), &format!("sh {}", script.display())).unwrap();
        let acp = Acp::new(Some(settings));
        acp.start(CUSTOM, dir.path(), Arc::new(|_| {})).unwrap();
        let pid = std::fs::read_to_string(&pidfile)
            .unwrap()
            .trim()
            .to_string();
        // Alive and not a zombie (one nobody has reaped yet is gone too).
        let alive = |pid: &str| {
            Command::new("ps")
                .args(["-o", "stat=", "-p", pid])
                .output()
                .is_ok_and(|o| {
                    let stat = String::from_utf8_lossy(&o.stdout);
                    !stat.trim().is_empty() && !stat.trim().starts_with('Z')
                })
        };
        assert!(alive(&pid));
        acp.stop();
        for _ in 0..50 {
            if !alive(&pid) {
                return;
            }
            std::thread::sleep(Duration::from_millis(20));
        }
        panic!("the agent's child {pid} outlived stop");
    }

    #[cfg(unix)]
    #[test]
    fn an_agent_that_fails_to_start_says_why() {
        let dir = TestDir::new();
        let settings = dir.path().join("agent.json");
        save_custom(Some(&settings), "echo signed out >&2; exit 1").unwrap();
        let acp = Acp::new(Some(settings));
        let err = acp.start(CUSTOM, dir.path(), Arc::new(|_| {})).unwrap_err();
        assert!(
            err.message.contains("The agent did not start"),
            "{}",
            err.message
        );
    }
}
