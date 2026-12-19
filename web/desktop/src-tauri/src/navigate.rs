// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

//! The window may show only the app's own pages. Tauri lets a webview
//! navigate anywhere by default, so a link in a ruling, a rule's docs link
//! or the footer's would load a remote page in the app window: no way back,
//! unsaved state lost, and a network request the desktop app promises not
//! to make. The page shows general outside links as text in the desktop app.
//! Valid Figma references open through figma_link in the system browser.
//! This guard refuses external navigation in the app window.
//!
//! IPC was never at risk: the capability names no remote origin, so a
//! remote page would get no command. This guard keeps the page from leaving.
//!
//! In a debug build run by `tauri dev`, the page comes from the dev server
//! instead (Tauri's own, on 127.0.0.1:1430, when the config names none), so
//! that server's origin is the app's too (dev_url).

use tauri::plugin::TauriPlugin;
use tauri::{Manager, Runtime, Url};

/// allowed says the window may navigate to url: the app's own origin,
/// `tauri://localhost` (macOS, Linux) or `http(s)://tauri.localhost`
/// (Windows), or dev's origin (dev_url), and nothing else.
pub fn allowed(url: &Url, dev: Option<&Url>) -> bool {
    let own = match (url.scheme(), url.host_str()) {
        ("tauri", Some("localhost")) => true,
        ("http" | "https", Some("tauri.localhost")) => url.port().is_none(),
        _ => false,
    };
    own || dev.is_some_and(|d| d.origin() == url.origin())
}

/// dev_url is the dev server's address, the configured one in a debug
/// build and none in a release build, which serves the page itself.
pub fn dev_url(configured: Option<&Url>) -> Option<Url> {
    if cfg!(debug_assertions) {
        configured.cloned()
    } else {
        None
    }
}

/// plugin is the guard, as a plugin so it covers every webview.
pub fn plugin<R: Runtime>() -> TauriPlugin<R> {
    tauri::plugin::Builder::new("navigation-guard")
        .on_navigation(|webview, url| {
            let dev = dev_url(webview.app_handle().config().build.dev_url.as_ref());
            let ok = allowed(url, dev.as_ref());
            if !ok {
                eprintln!("gantry: refused to leave the app for {url}");
            }
            ok
        })
        .build()
}

#[cfg(test)]
mod tests {
    use super::{allowed, dev_url};
    use tauri::Url;

    fn ok(s: &str) -> bool {
        allowed(&Url::parse(s).unwrap(), None)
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
            "https://gantry.uijig.com/rules/ruling-cell-blank/",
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

    #[test]
    fn the_dev_servers_origin_is_allowed_and_nothing_else_beside_it() {
        let dev = Url::parse("http://127.0.0.1:1430/").unwrap();
        let with_dev = |s: &str| allowed(&Url::parse(s).unwrap(), Some(&dev));
        assert!(with_dev("http://127.0.0.1:1430/"));
        assert!(with_dev("http://127.0.0.1:1430/app/index.html#/ledger"));
        assert!(with_dev("tauri://localhost/"));
        for url in [
            "http://127.0.0.1:1431/",
            "http://localhost:1430/",
            "https://127.0.0.1:1430/",
            "https://gantry.uijig.com/",
        ] {
            assert!(!with_dev(url), "{url} must be refused");
        }
        // Without a dev server, as in every release build, the dev origin is refused.
        assert!(!ok("http://127.0.0.1:1430/"));
    }

    #[test]
    fn a_release_build_has_no_dev_server() {
        let dev = Url::parse("http://127.0.0.1:1430/").unwrap();
        assert_eq!(dev_url(Some(&dev)).is_some(), cfg!(debug_assertions));
        assert_eq!(dev_url(None), None);
    }
}
