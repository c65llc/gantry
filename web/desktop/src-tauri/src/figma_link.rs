// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! A Figma citation may open a browser only through a validated node identity.
//! The page cannot choose a URL, executable or command-line options.

use crate::Refusal;
use std::process::{Command, Stdio};

fn figma_url(id: &str) -> Result<String, Refusal> {
    let invalid = || {
        Refusal::new(
            "InvalidFigmaNode",
            "Use a Figma file key and numeric node ID such as Key/1:2, then try again.".to_string(),
        )
    };
    let (key, node) = id.split_once('/').ok_or_else(invalid)?;
    let (first, second) = node.split_once(':').ok_or_else(invalid)?;
    if key.is_empty()
        || !key.bytes().all(|c| c.is_ascii_alphanumeric())
        || first.is_empty()
        || !first.bytes().all(|c| c.is_ascii_digit())
        || second.is_empty()
        || !second.bytes().all(|c| c.is_ascii_digit())
    {
        return Err(invalid());
    }
    Ok(format!(
        "https://www.figma.com/design/{key}?node-id={first}-{second}"
    ))
}

fn open_browser(url: &str) -> Result<(), Refusal> {
    let refusal = |cause: &str| {
        Refusal::new("BrowserOpenError", format!("Gantry could not open the Figma node: {cause}. Try again or open {url} in your browser."))
    };
    #[cfg(target_os = "macos")]
    let mut command = Command::new("/usr/bin/open");
    #[cfg(target_os = "windows")]
    let mut command = {
        let system = std::env::var_os("SystemRoot")
            .map(std::path::PathBuf::from)
            .filter(|path| path.is_absolute())
            .ok_or_else(|| refusal("Windows SystemRoot is missing or invalid"))?;
        let mut command = Command::new(system.join("System32").join("rundll32.exe"));
        command.arg("url.dll,FileProtocolHandler");
        command
    };
    #[cfg(not(any(target_os = "macos", target_os = "windows")))]
    let mut command = Command::new("/usr/bin/xdg-open");
    let status = command
        .arg(url)
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .status()
        .map_err(|error| refusal(&error.to_string()))?;
    if !status.success() {
        return Err(refusal(&status.to_string()));
    }
    Ok(())
}

/// Open a complete node identity in the system browser, keeping the app origin.
#[tauri::command]
pub async fn open_figma_node(id: String) -> Result<(), Refusal> {
    let url = figma_url(&id)?;
    tauri::async_runtime::spawn_blocking(move || open_browser(&url)).await.map_err(|error| {
        Refusal::new("BrowserOpenError", format!("Gantry could not start the browser task: {error}. Try opening the node in your browser manually."))
    })?
}

#[cfg(test)]
mod tests {
    use super::figma_url;

    #[test]
    fn only_complete_node_identities_become_fixed_host_urls() {
        assert_eq!(
            figma_url("Key/01:002").unwrap(),
            "https://www.figma.com/design/Key?node-id=01-002"
        );
        for invalid in [
            "https://figma.com/Key?node-id=1-2",
            "Key/1:2\n",
            "bad-key/1:2",
            "Key/1:2/3",
            "Key/1:2?x=3",
            "Key/",
            "Key/-1:2",
            "/1:2",
            "Key/1:",
            "Key/١:2",
        ] {
            assert_eq!(figma_url(invalid).unwrap_err().name, "InvalidFigmaNode");
        }
    }
}
