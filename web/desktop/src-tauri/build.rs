// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// The app's commands are listed in its manifest, so each needs a
// permission (allow-<command>) that capabilities/default.json grants: a
// command left out of both cannot be called from the page.
fn main() {
    tauri_build::try_build(tauri_build::Attributes::new().app_manifest(
        tauri_build::AppManifest::new().commands(&[
            "open_dialog",
            "open_figma_node",
            "initialize_project",
            "studio_branch",
            "git_access_state",
            "git_access_set",
            "studio_path",
            "studio_publish",
            "studio_read",
            "studio_send",
            "studio_take",
            "open_recent",
            "recents",
            "list",
            "read_text",
            "read_head",
            "read_blob",
            "stat",
            "write",
            "git_head",
            "refresh",
            "set_watch_folder",
            "cli_run",
            "get_watch_folder",
            "clear_watch_folder",
            "set_badge",
            "agent_key_status",
            "agent_key_set",
            "agent_key_delete",
            "agent_request",
            "agent_audit",
            "acp_agents",
            "acp_set_custom",
            "acp_start",
            "acp_prompt",
            "acp_permission",
            "acp_cancel",
            "acp_stop",
            "cli_offer",
            "cli_install",
            "menu_commands",
            "menu_undo",
            "history_sync",
            "history_list",
            "history_texts",
            "history_clear",
            "git_look",
            "git_versions",
            "git_version_text",
        ]),
    ))
    .expect("failed to run tauri-build");
}
