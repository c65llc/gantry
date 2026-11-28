// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! The window may show only the app's own pages. Tauri lets a webview
//! navigate anywhere by default, so a link in a ruling, a rule's docs link
//! or the footer's would load a remote page in the app window: no way back,
//! unsaved state lost, and a network request the desktop app promises not
//! to make. The page shows outside links as text in the desktop app
//! (web/app's ExternalLink and Markdown); this guard refuses the rest.
//!
//! IPC was never at risk: the capability names no remote origin, so a
//! remote page would get no command. This guard keeps the page from leaving.

use tauri::plugin::TauriPlugin;
use tauri::{Runtime, Url};

/// allowed says the window may navigate to url: the app's own origin,
/// `tauri://localhost` (macOS, Linux) or `http(s)://tauri.localhost`
/// (Windows), and nothing else.
pub fn allowed(url: &Url) -> bool {
    match (url.scheme(), url.host_str()) {
        ("tauri", Some("localhost")) => true,
        ("http" | "https", Some("tauri.localhost")) => url.port().is_none(),
        _ => false,
    }
}

/// plugin is the guard, as a plugin so it covers every webview.
pub fn plugin<R: Runtime>() -> TauriPlugin<R> {
    tauri::plugin::Builder::new("navigation-guard")
        .on_navigation(|_, url| allowed(url))
        .build()
}

#[cfg(test)]
mod tests {
    use super::allowed;
    use tauri::Url;

    fn ok(s: &str) -> bool {
        allowed(&Url::parse(s).unwrap())
    }

    #[test]
    fn the_apps_own_origin_is_allowed() {
        assert!(ok("tauri://localhost/"));
        assert!(ok("tauri://localhost/index.html#/ruling/mobile-tab-bar"));
        assert!(ok("http://tauri.localhost/"));
        assert!(ok("https://tauri.localhost/app.js"));
    }

    #[test]
    fn anywhere_else_is_refused() {
        for url in [
            "https://gantry.c65llc.com/rules/ruling-cell-blank/",
            "https://github.com/c65llc/gantry",
            "http://localhost:4321/",
            "tauri://evil.example/",
            "http://tauri.localhost.evil.example/",
            "http://tauri.localhost:8080/",
            "https://evil.example/?u=tauri://localhost",
            "mailto:someone@example.com",
            "file:///etc/passwd",
            "javascript:alert(1)",
            "data:text/html,<p>x</p>",
            "about:blank",
        ] {
            assert!(!ok(url), "{url} must be refused");
        }
    }
}
