// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// Shared shell: byte-identical in Starboard, Gantry and Airframe

import { randomUUID } from "node:crypto";
import { once } from "node:events";
import { mkdirSync, readFileSync, readdirSync, renameSync, rmSync, rmdirSync, writeFileSync } from "node:fs";
import { connect, createServer } from "node:net";
import { homedir } from "node:os";
import { join } from "node:path";

const ticketName = /^[0-9]{1,24}-[0-9a-f-]{36}\.json$/;
const identity = (token) => `uijig-waiter:${token}\n`;
const closeServer = (server) => new Promise((resolve, reject) => server.close((error) => error ? reject(error) : resolve()));

function readTicket(directory, name) {
  let ticket;
  try { ticket = JSON.parse(readFileSync(join(directory, name), "utf8")); }
  catch (error) {
    if (error.code === "ENOENT") return null;
    throw new Error(`Could not read browser queue entry ${join(directory, name)}: ${error.message}. Inspect its owner and directory permissions before removing the entry.`, { cause: error });
  }
  if (!ticket || ticket.version !== 1 || !Number.isInteger(ticket.pid) || ticket.pid < 1
      || !Number.isInteger(ticket.probePort) || ticket.probePort < 1 || ticket.probePort > 65535
      || typeof ticket.order !== "string" || !/^[0-9]{1,24}$/.test(ticket.order)
      || typeof ticket.token !== "string" || !/^[0-9a-f-]{36}$/.test(ticket.token)
      || name !== `${ticket.order}-${ticket.token}.json`) {
    throw new Error(`Invalid browser queue entry ${join(directory, name)}. Inspect its owner before removing the entry.`);
  }
  return { ...ticket, name };
}

function processIsGone(pid) {
  try { process.kill(pid, 0); return false; }
  catch (error) {
    if (error.code === "ESRCH") return true;
    if (error.code === "EPERM") return false;
    throw error;
  }
}

async function responds(ticket, signal, report) {
  return new Promise((resolve, reject) => {
    const socket = connect({ host: "127.0.0.1", port: ticket.probePort, signal });
    let text = "";
    let settled = false;
    const finish = (live, error) => {
      if (settled) return;
      settled = true;
      clearTimeout(observation);
      socket.destroy();
      error ? reject(error) : resolve(live);
    };
    // A stalled observation leaves the waiter in place; only identity or liveness proves it gone.
    const observation = setTimeout(() => finish(true), 1000);
    socket.on("data", (chunk) => { text += chunk; if (text.length > 128) finish(false); });
    socket.once("end", () => finish(text === identity(ticket.token)));
    socket.once("error", (error) => {
      if (error.code === "ECONNREFUSED") finish(false);
      else if (error.code === "ECONNRESET") {
        // Cleanup may reset an observation; it does not prove a live waiter gone.
        report(`Browser queue observation of PID ${ticket.pid} reset; its registration is kept for the next admission check. Inspect that waiter's logs if resets persist.`, error);
        finish(true);
      } else finish(true, error);
    });
  });
}

/**
 * Registers one same-user contender for a resource port, ordered by the OS monotonic clock.
 * @param {number} resourcePort Existing browser resource port, from 1 through 65535.
 * @param {{directory?: string, signal?: AbortSignal, report?: (message: string, cause: unknown) => void}} options
 * An isolated directory may be supplied by tests. Aborting stops probes, never another job.
 * A reset observation keeps the older registration and reports its cause for the next check.
 * @returns {Promise<{hasPriority(): Promise<boolean>, close(): Promise<void>}>} The admission check and idempotent cleanup.
 * @throws When registration, loopback access or an invalid queue entry prevents safe coordination.
 */
export async function registerBrowserWaiter(resourcePort, options = {}) {
  if (!Number.isInteger(resourcePort) || resourcePort < 1 || resourcePort > 65535) throw new Error("Use a browser resource port from 1 through 65535.");
  const directory = options.directory ?? join(homedir(), ".cache", "uijig", "browser-queue-v1", String(resourcePort));
  const report = options.report ?? console.error;
  const token = randomUUID();
  const probes = [];
  const connections = new Map();
  const closeProbe = (server) => {
    // A half-open observer must not retain this waiter's process during cleanup.
    for (const socket of connections.get(server)) socket.destroy();
    return closeServer(server);
  };
  const openProbe = async () => {
    const sockets = new Set();
    const listener = createServer((socket) => {
      sockets.add(socket);
      socket.once("close", () => sockets.delete(socket));
      socket.on("error", (cause) => report("A browser queue peer disconnected; this waiter keeps its place. Inspect the connecting gate's error if it did not cancel.", cause));
      socket.end(identity(token));
    });
    connections.set(listener, sockets);
    probes.push(listener);
    const listening = once(listener, "listening");
    listener.listen({ host: "127.0.0.1", port: 0 });
    await listening;
    return listener;
  };
  let listener;
  let ticket;
  let path;
  let pending;
  try {
    options.signal?.throwIfAborted();
    listener = await openProbe();
    // Keep a colliding probe bound while choosing its replacement.
    if (listener.address().port === resourcePort) {
      const replacement = await openProbe();
      await closeProbe(listener);
      listener = replacement;
    }
    ticket = { version: 1, pid: process.pid, probePort: listener.address().port, token, order: process.hrtime.bigint().toString() };
    path = join(directory, `${ticket.order}-${token}.json`);
    pending = `${path}.pending`;
    for (;;) {
      options.signal?.throwIfAborted();
      mkdirSync(directory, { recursive: true, mode: 0o700 });
      try { writeFileSync(pending, JSON.stringify(ticket), { flag: "wx", mode: 0o600 }); }
      catch (error) { if (error.code === "ENOENT") continue; throw error; }
      renameSync(pending, path);
      break;
    }
  } catch (cause) {
    if (pending) {
      try { rmSync(pending, { force: true }); }
      catch (cleanupCause) { report(`Could not clean incomplete browser queue entry ${pending}. Inspect its directory permissions.`, cleanupCause); }
    }
    for (const probe of probes) {
      if (!probe.listening) continue;
      try { await closeProbe(probe); }
      catch (cleanupCause) { report("Could not close the failed browser queue probe. Inspect its process.", cleanupCause); }
    }
    throw new Error(`Could not register the browser queue in ${directory}: ${cause.message}. Check directory and loopback permissions, then run the gate again.`, { cause });
  }
  const remove = (name) => {
    try { rmSync(join(directory, name), { force: true }); }
    catch (cause) { report(`Could not clean browser queue entry ${join(directory, name)}; inspect it after its owner exits.`, cause); }
  };
  let isClosed = false;
  return {
    async hasPriority() {
      const entries = readdirSync(directory).filter((name) => ticketName.test(name)).map((name) => readTicket(directory, name)).filter(Boolean);
      const live = entries.filter((entry) => {
        if (!processIsGone(entry.pid)) return true;
        remove(entry.name);
        return false;
      }).sort((left, right) => BigInt(left.order) < BigInt(right.order) ? -1 : BigInt(left.order) > BigInt(right.order) ? 1 : left.token.localeCompare(right.token));
      if (!live.some((entry) => entry.token === token)) throw new Error(`Browser queue registration ${path} disappeared. Inspect the queue, then run the gate again.`);
      for (const entry of live) {
        if (entry.token === token) return true;
        if (await responds(entry, options.signal, report)) return false;
        remove(entry.name);
      }
      return false;
    },
    async close() {
      if (isClosed) return;
      isClosed = true;
      remove(`${ticket.order}-${token}.json`);
      try { await closeProbe(listener); }
      catch (cause) { report(`Could not close the browser queue probe for ${path}. Inspect its process.`, cause); }
      try { rmdirSync(directory); }
      catch (cause) { if (cause.code !== "ENOTEMPTY" && cause.code !== "ENOENT") report(`Could not remove empty browser queue directory ${directory}. Check its permissions.`, cause); }
    },
  };
}
