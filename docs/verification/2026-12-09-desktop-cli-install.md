# Verification: install the command line tools from the desktop app

- **Date:** 2026-12-09
- **Change:** PR #80, the tray menu's Install Command Line Tools…
- **Code:** `web/desktop/src-tauri/src/cli.rs`, `scripts/build-desktop-cli.sh`, `scripts/check-desktop-cli.sh`

## Verified

| Check | How | Result |
|-------|-----|--------|
| Install plan per OS (source beside the app's executable, target `/usr/local/bin/gantry`, `%LOCALAPPDATA%\uijig\bin\gantry.exe` or `~/.local/bin/gantry`) | `cli.rs` unit tests | pass |
| Refusal from a disk image or an App Translocation path | unit test | pass |
| PATH lookup (trailing separator, Windows case) | unit test | pass |
| Dialog text: what happens, warning before replacing a stranger's file, the PATH hint on Linux, failure text with next step | unit tests | pass |
| AppleScript quoting of paths with quotes, backslashes and `$(…)` | unit test | pass |
| Atomic copy (temporary name, then rename), mode 0755, no leftovers, failure leaves the old copy | unit test on Linux | pass |
| Link replacement, and same, ours (another copy of the app) or someone else's | unit test (Unix) | pass |
| The app's own copy is recognised by path and fingerprint; a copy the user replaced is not refreshed at launch | unit test | pass |
| Clippy with warnings as errors for Linux and Windows targets | `cargo clippy --all-targets` (Linux), cross-checked for `x86_64-pc-windows-gnu`; CI on macOS, Windows and Linux | pass |
| Each bundle carries the CLI at the build's version | `scripts/check-desktop-cli.sh` in CI's `desktop-bundle` legs: the macOS DMG mounted (CLI arm64), the NSIS setup listed and extracted with 7-Zip, the AppImage extracted; each CLI run with `version` | pass |

## Not verified

These need a person on each OS with a built app; nothing in CI can do them.

- **macOS:** the menu item end to end, including the administrator password prompt when `/usr/local/bin` is not writable, cancelling it, and the quarantine flag being cleared so the linked CLI runs from Terminal.
- **Windows:** the PATH change (registry value kept as `REG_EXPAND_SZ`, new terminals seeing the folder without a sign-out) and the launch refresh after an update while the CLI is not running.
- **Linux:** the copy into `~/.local/bin` from a real AppImage on a desktop, and the PATH hint when that folder is not on PATH.
