// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// Shared shell: byte-identical in Starboard, Gantry and Airframe

import { spawn } from "node:child_process";
import { registerBrowserWaiter } from "./browser-queue.mjs";
import { hasRunningGroup } from "./browser-processes.mjs";
import { once } from "node:events";
import { connect, createServer } from "node:net";
import { constants } from "node:os";
import { setTimeout } from "node:timers/promises";

const port = Number(process.env.UIJIG_BROWSER_RESOURCE_PORT ?? 43897);
const command = process.argv.slice(2);
if (command[0] === "--") command.shift();
// pnpm may expose a native executable (pnpm 12) or a JavaScript entry point.
// Both avoid asking a Windows shell to execute pnpm.cmd.
if (command[0] === "pnpm" && process.env.npm_execpath) {
  const entry = process.env.npm_execpath;
  command.splice(0, 1, ...(/\.[cm]?js$/i.test(entry) ? [process.execPath, entry] : [entry]));
}
const cancellation = new AbortController();
let child;
let interrupted;
for (const signal of ["SIGINT", "SIGTERM"]) process.on(signal, () => {
  interrupted = signal;
  cancellation.abort();
  if (child?.pid) {
    try {
      // The full gate (Make, pnpm and browsers) shares this process group.
      if (process.platform === "win32") child.kill(signal);
      else process.kill(-child.pid, signal);
    } catch (error) { if (error.code !== "ESRCH") console.error(error.message); }
  }
});

async function inheritedOwnership() {
  const owner = process.env.UIJIG_BROWSER_RESOURCE_OWNER;
  if (!owner) return false;
  return new Promise((resolve, reject) => {
    const socket = connect({ host: "127.0.0.1", port, signal: cancellation.signal });
    const finish = (error) => { socket.destroy(); error ? reject(error) : resolve(true); };
    let message = "";
    socket.on("data", (chunk) => { message += chunk; });
    // A timeout falling back to acquisition could wait forever on our own
    // parent. Wait for its reply; reject a mismatched live owner explicitly.
    socket.once("end", () => finish(message === `uijig-browser:${owner}\n` ? null : new Error("The inherited browser resource does not match; unset UIJIG_BROWSER_RESOURCE_OWNER and retry")));
    socket.once("error", (error) => { socket.destroy(); error.code === "ECONNREFUSED" ? resolve(false) : reject(error); });
  });
}

async function acquire() {
  const owner = `${process.pid}:${port}`;
  const sockets = new Set();
  const server = createServer((socket) => {
    sockets.add(socket);
    socket.once("close", () => sockets.delete(socket));
    socket.on("error", (cause) => console.error("A browser gate peer disconnected; the running command keeps its lease. Inspect the connecting gate if it did not cancel.", cause));
    socket.end(`uijig-browser:${owner}\n`);
  });
  let announced = false;
  const queue = await registerBrowserWaiter(port, { signal: cancellation.signal });
  try {
    while (!cancellation.signal.aborted) {
      if (await queue.hasPriority()) {
        try {
          const listening = once(server, "listening");
          server.listen({ host: "127.0.0.1", port, exclusive: true });
          await listening;
          return { server, owner, queue, sockets };
        } catch (error) {
          if (error.code !== "EADDRINUSE") throw error;
        }
      }
      if (!announced) {
        console.error(`Waiting for UIJig browser resources on 127.0.0.1:${port}; let the owning gate finish. No process will be stopped.`);
        announced = true;
      }
      await setTimeout(250, undefined, { signal: cancellation.signal });
    }
    throw cancellation.signal.reason;
  } catch (error) {
    await queue.close();
    throw error;
  }
}

async function waitForDescendants(pid) {
  if (process.platform === "win32") return;
  while (await hasRunningGroup(pid)) {
    await setTimeout(25);
  }
}

async function main() {
  if (!Number.isInteger(port) || port < 1 || port > 65535) throw new Error("Set UIJIG_BROWSER_RESOURCE_PORT to a shared port from 1 to 65535.");
  if (!command.length) throw new Error("Name a command: node scripts/browser-gate.mjs -- make web-e2e.");
  const lease = await inheritedOwnership() ? null : await acquire();
  try {
    if (cancellation.signal.aborted) return;
    child = spawn(command[0], command.slice(1), {
      stdio: "inherit", detached: process.platform !== "win32",
      env: { ...process.env, UIJIG_BROWSER_RESOURCE_OWNER: lease?.owner ?? process.env.UIJIG_BROWSER_RESOURCE_OWNER },
    });
    const [code, signal] = await once(child, "close");
    // Make/pnpm may exit before a grandchild finishes handling the signal.
    // The lease belongs to the whole command group, not just its first PID.
    if (interrupted) await waitForDescendants(child.pid);
    process.exitCode = code ?? 128 + (constants.signals[signal] ?? 1);
  } finally {
    if (lease) {
      for (const socket of lease.sockets) socket.destroy();
      await new Promise((resolve) => lease.server.close(resolve));
      await lease.queue.close();
    }
  }
}

try { await main(); }
catch (error) {
  if (!interrupted) console.error(`Browser gate could not run: ${error.message}. Check the command and local loopback permissions, then run it again.`);
  process.exitCode = 1;
}
if (interrupted) process.exitCode = 128 + constants.signals[interrupted];
