// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// Shared shell: byte-identical in Starboard, Gantry and Airframe

import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { mkdtemp, rm, writeFile } from "node:fs/promises";
import { connect, createServer } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import { test } from "node:test";
import "../tests/scripts/browser-queue.test.mjs";
import { belongsToRunningGroup } from "./browser-processes.mjs";

const wrapper = fileURLToPath(new URL("./browser-gate.mjs", import.meta.url));
async function freePort() {
  const server = createServer();
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  const port = server.address().port;
  await new Promise((resolve) => server.close(resolve));
  return String(port);
}
function start(port, args, cwd, environment = {}) {
  const child = spawn(process.execPath, [wrapper, "--", ...args], {
    cwd, env: { ...process.env, UIJIG_BROWSER_RESOURCE_PORT: port, UIJIG_BROWSER_RESOURCE_OWNER: "", ...environment },
    stdio: ["pipe", "pipe", "pipe"],
  });
  const result = once(child, "close").then(([code, signal]) => ({ code, signal }));
  let output = "";
  const waiters = [];
  const read = (chunk) => {
    output += chunk;
    for (const [text, resolve] of waiters) if (output.includes(text)) resolve();
  };
  child.stdout.on("data", read);
  child.stderr.on("data", read);
  return { child, result, output: () => output, wait(text) {
    if (output.includes(text)) return Promise.resolve();
    return Promise.race([new Promise((resolve) => waiters.push([text, resolve])), result.then(() => {
      if (!output.includes(text)) throw new Error(`Missing ${text}: ${output}`);
    })]);
  } };
}
const held = [process.execPath, "-e", 'console.log("entered"); process.stdin.once("data", () => process.exit(0));'];

test("different checkouts wait for one shared resource without stopping its owner", { timeout: 10000 }, async (t) => {
  const port = await freePort();
  const directories = await Promise.all([mkdtemp(join(tmpdir(), "uijig-one-")), mkdtemp(join(tmpdir(), "uijig-two-"))]);
  t.after(() => Promise.all(directories.map((dir) => rm(dir, { recursive: true, force: true }))));
  const first = start(port, held, directories[0]);
  t.after(() => first.child.kill());
  await first.wait("entered");
  const second = start(port, held, directories[1]);
  t.after(() => second.child.kill());
  await second.wait("Waiting for UIJig browser resources");
  assert.equal(second.output().includes("entered"), false);
  assert.equal(first.child.exitCode, null);
  first.child.stdin.write("release\n");
  assert.equal((await first.result).code, 0);
  await second.wait("entered");
  second.child.stdin.write("release\n");
  assert.equal((await second.result).code, 0);
});

test("failure releases ownership and preserves the command exit status and arguments", { timeout: 10000 }, async () => {
  const port = await freePort();
  const failed = start(port, [process.execPath, "-e", 'process.exit(process.argv[1] === "a b;$" ? 7 : 8)', "a b;$"]);
  assert.equal((await failed.result).code, 7);
  const next = start(port, [process.execPath, "-e", 'console.log("next")']);
  assert.equal((await next.result).code, 0);
  assert.match(next.output(), /next/);
});

test("nested gates share ownership rather than deadlocking", { timeout: 10000 }, async () => {
  const gate = start(await freePort(), [process.execPath, wrapper, "--", process.execPath, "-e", 'console.log("nested")']);
  assert.equal((await gate.result).code, 0);
  assert.match(gate.output(), /nested/);
});

test("a mismatched inherited owner fails rather than waiting on its parent", { timeout: 10000 }, async (t) => {
  const port = await freePort();
  const owner = start(port, held);
  t.after(() => owner.child.kill());
  await owner.wait("entered");
  const nested = start(port, held, undefined, { UIJIG_BROWSER_RESOURCE_OWNER: "stale-owner" });
  t.after(() => nested.child.kill());
  assert.equal((await nested.result).code, 1);
  assert.match(nested.output(), /inherited browser resource/i);
  owner.child.stdin.write("release\n");
  await owner.result;
});

test("pnpm's native executable is executed directly rather than parsed as JavaScript", { timeout: 10000 }, async () => {
  const gate = start(await freePort(), ["pnpm", "-e", 'console.log("native entry point")'], undefined, { npm_execpath: process.execPath });
  assert.equal((await gate.result).code, 0);
  assert.match(gate.output(), /native entry point/);
});

test("invalid port and missing executable fail with an actionable error", { timeout: 10000 }, async () => {
  const invalid = start("no-port", held);
  assert.equal((await invalid.result).code, 1);
  assert.match(invalid.output(), /UIJIG_BROWSER_RESOURCE_PORT/);
  const missing = start(await freePort(), ["uijig-command-that-does-not-exist"]);
  assert.equal((await missing.result).code, 1);
  assert.match(missing.output(), /ENOENT/);
});

test("interrupting a waiter leaves the running gate alone", { timeout: 10000 }, async (t) => {
  const port = await freePort();
  const owner = start(port, held);
  t.after(() => owner.child.kill());
  await owner.wait("entered");
  const waiter = start(port, held);
  t.after(() => waiter.child.kill());
  await waiter.wait("Waiting for UIJig browser resources");
  waiter.child.kill("SIGTERM");
  const stopped = await waiter.result;
  if (process.platform === "win32") assert.ok(stopped.code !== 0 || stopped.signal);
  else assert.equal(stopped.code, 143);
  assert.equal(owner.child.exitCode, null);
  owner.child.stdin.write("release\n");
  assert.equal((await owner.result).code, 0);
});

test("interruption keeps the lease until the child has finished cleaning up", { timeout: 10000, skip: process.platform === "win32" ? "Windows terminates immediately rather than delivering SIGTERM" : false }, async (t) => {
  const port = await freePort();
  const owner = start(port, [process.execPath, "-e", 'process.on("SIGTERM", () => console.log("cleaning")); console.log("entered"); process.stdin.once("data", () => process.exit(0));']);
  t.after(() => owner.child.kill());
  await owner.wait("entered");
  owner.child.kill("SIGTERM");
  await owner.wait("cleaning");
  const waiter = start(port, held);
  t.after(() => waiter.child.kill());
  await waiter.wait("Waiting for UIJig browser resources");
  assert.equal(waiter.output().includes("entered"), false);
  owner.child.stdin.write("release\n");
  assert.equal((await owner.result).code, 143);
  await waiter.wait("entered");
  waiter.child.stdin.write("release\n");
  assert.equal((await waiter.result).code, 0);
});

test("an interrupted package manager retains ownership through descendant cleanup", { timeout: 10000, skip: process.platform === "win32" ? "Windows does not deliver SIGTERM to process groups" : false }, async (t) => {
  const descendant = 'process.on("SIGTERM", () => { console.log("descendant cleaning"); setTimeout(() => { console.log("descendant finished"); process.exit(0); }, 500); }); console.log("entered"); process.stdin.resume();';
  const parent = `process.on("SIGTERM", () => process.exit(0)); require("node:child_process").spawn(process.execPath, ["-e", ${JSON.stringify(descendant)}], { stdio: "inherit" });`;
  const port = await freePort();
  const owner = start(port, [process.execPath, "-e", parent]);
  t.after(() => owner.child.kill());
  await owner.wait("entered");
  owner.child.kill("SIGTERM");
  await owner.wait("descendant cleaning");
  const next = start(port, [process.execPath, "-e", 'console.log("next entered")']);
  t.after(() => next.child.kill());
  assert.equal((await next.result).code, 0);
  assert.match(owner.output(), /descendant finished/, "the next gate must not enter during descendant cleanup");
  assert.equal((await owner.result).code, 143);
});


test("Linux process groups ignore exited zombies, not live descendants", () => {
  const stat = (state, group = 42) => `100 (node (worker)) ${state} 1 ${group} 42 0 0`;
  for (const state of ["R", "S", "D", "T", "t", "I"]) assert.equal(belongsToRunningGroup(stat(state), 42), true, state);
  for (const state of ["Z", "X"]) assert.equal(belongsToRunningGroup(stat(state), 42), false, state);
  assert.equal(belongsToRunningGroup(stat("S", 43), 42), false);
  assert.throws(() => belongsToRunningGroup("unreadable process state", 42), /process state/);
});

test("a disconnected inherited peer does not kill the resource owner", { timeout: 10000 }, async (t) => {
  const port = await freePort();
  const directory = await mkdtemp(join(tmpdir(), "uijig-owner-peer-"));
  const preload = join(directory, "reset-peer.mjs");
  await writeFile(preload, `
    import net from "node:net";
    import { syncBuiltinESMExports } from "node:module";
    const create = net.createServer;
    net.createServer = (handler) => {
      const server = create((socket) => {
        handler(socket);
        if (server.address()?.port === Number(process.env.UIJIG_BROWSER_RESOURCE_PORT)) {
          queueMicrotask(() => socket.emit("error", Object.assign(new Error("inherited peer reset"), { code: "ECONNRESET" })));
        }
      });
      return server;
    };
    syncBuiltinESMExports();
  `);
  const owner = start(port, held, undefined, {
    NODE_OPTIONS: `${process.env.NODE_OPTIONS ?? ""} --import=${pathToFileURL(preload).href}`.trim(),
  });
  t.after(async () => {
    if (owner.child.exitCode === null) owner.child.kill();
    await owner.result;
    await rm(directory, { recursive: true, force: true });
  });
  await owner.wait("entered");
  const nested = start(port, [process.execPath, "-e", 'console.log("inherited command completed")'], undefined, {
    UIJIG_BROWSER_RESOURCE_OWNER: `${owner.child.pid}:${port}`,
  });
  t.after(() => { if (nested.child.exitCode === null) nested.child.kill(); });
  assert.equal((await nested.result).code, 0, nested.output());
  assert.equal(owner.child.exitCode, null, owner.output());
  assert.match(owner.output(), /inherited peer reset/);
  owner.child.stdin.write("release\n");
  assert.equal((await owner.result).code, 0);
});

test("an older waiter keeps priority when its next bind is delayed", { timeout: 10000 }, async (t) => {
  const port = await freePort();
  const directory = await mkdtemp(join(tmpdir(), "uijig-fair-"));
  const preload = join(directory, "delayed-bind.cjs");
  await writeFile(preload, `
    const { Server } = require("node:net");
    const listen = Server.prototype.listen;
    const attempts = new WeakMap();
    Server.prototype.listen = function (...args) {
      if (args[0]?.port === Number(process.env.UIJIG_BROWSER_RESOURCE_PORT)) {
        const count = (attempts.get(this) ?? 0) + 1;
        attempts.set(this, count);
        if (count <= 2) {
          setTimeout(() => listen.apply(this, args), 1000);
          return this;
        }
      }
      return listen.apply(this, args);
    };
  `);
  const gates = [];
  t.after(async () => {
    for (const gate of gates) if (gate.child.exitCode === null) gate.child.kill();
    await Promise.all(gates.map((gate) => gate.result));
    await rm(directory, { recursive: true, force: true });
  });
  const owner = start(port, held);
  gates.push(owner);
  await owner.wait("entered");
  const older = start(port, held, undefined, {
    NODE_OPTIONS: `${process.env.NODE_OPTIONS ?? ""} --import=${pathToFileURL(preload).href}`.trim(),
  });
  gates.push(older);
  await older.wait("Waiting for UIJig browser resources");
  const later = start(port, held);
  gates.push(later);
  await later.wait("Waiting for UIJig browser resources");
  owner.child.stdin.write("release\n");
  assert.equal((await owner.result).code, 0);
  const first = await Promise.race([
    older.wait("entered").then(() => "older"),
    later.wait("entered").then(() => "later"),
  ]);
  assert.equal(first, "older", "a later contender must not overtake a registered waiter");
  older.child.stdin.write("release\n");
  assert.equal((await older.result).code, 0);
  await later.wait("entered");
  later.child.stdin.write("release\n");
  assert.equal((await later.result).code, 0);
});



test("an idle resource peer cannot retain a completed command's lease", { timeout: 10000 }, async (t) => {
  const port = await freePort();
  const owner = start(port, held);
  t.after(async () => { if (owner.child.exitCode === null) owner.child.kill(); await owner.result; });
  await owner.wait("entered");
  const peer = connect({ host: "127.0.0.1", port: Number(port), allowHalfOpen: true });
  peer.on("error", () => {});
  t.after(() => peer.destroy());
  await once(peer, "data");
  peer.pause();
  let neededPeerCleanup = false;
  const guard = setTimeout(() => { neededPeerCleanup = true; peer.destroy(); }, 1000);
  try {
    owner.child.stdin.write("release\n");
    assert.equal((await owner.result).code, 0, owner.output());
    assert.equal(neededPeerCleanup, false, "an idle peer must not retain a completed command's lease");
  } finally { clearTimeout(guard); peer.destroy(); }
});
