// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// Shared shell: byte-identical in Starboard, Gantry and Airframe

import { readdir, readFile } from "node:fs/promises";

// Linux /proc/<pid>/stat puts state, parent PID and group after the command.
// Commands can contain spaces and parentheses, so split after the final ') '.
export function belongsToRunningGroup(stat, group) {
  const boundary = stat.lastIndexOf(") ");
  const fields = stat.slice(boundary + 2).trim().split(/\s+/);
  if (boundary < 0 || fields.length < 3 || !/^\d+$/.test(fields[2])) throw new Error("Cannot inspect Linux process state; check /proc access and retry the gate");
  return Number(fields[2]) === group && fields[0] !== "Z" && fields[0] !== "X";
}

export async function hasRunningGroup(group) {
  if (process.platform !== "linux") {
    try { process.kill(-group, 0); return true; }
    catch (error) { if (error.code === "ESRCH") return false; throw error; }
  }
  // Container PID 1 may never reap orphaned zombies. They hold no resources
  // and must not keep every subsequent browser gate waiting indefinitely.
  for (const pid of await readdir("/proc")) {
    if (!/^\d+$/.test(pid)) continue;
    try {
      if (belongsToRunningGroup(await readFile(`/proc/${pid}/stat`, "utf8"), group)) return true;
    } catch (error) {
      // A process can exit between listing /proc and reading its state.
      if (error.code !== "ENOENT" && error.code !== "ESRCH") throw error;
    }
  }
  return false;
}
