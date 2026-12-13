// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC
// Shared shell: byte-identical in Starboard, Gantry and Airframe

import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { randomUUID } from "node:crypto";
import { once } from "node:events";
import { mkdtemp, readdir, rm, writeFile } from "node:fs/promises";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { registerBrowserWaiter } from "../../scripts/browser-queue.mjs";

async function freePort() {
  const server = createServer();
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  const port = server.address().port;
  await new Promise((resolve) => server.close(resolve));
  return String(port);
}

test("registration failure preserves its cause and closes the probe", { timeout: 10000 }, async (t) => {
  const directory = await mkdtemp(join(tmpdir(), "uijig-bad-queue-"));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const file = join(directory, "not-a-directory");
  await writeFile(file, "occupied");
  const moduleUrl = new URL("../../scripts/browser-queue.mjs", import.meta.url).href;
  const source = `
    import assert from "node:assert/strict";
    import { registerBrowserWaiter } from ${JSON.stringify(moduleUrl)};
    try {
      await registerBrowserWaiter(43897, { directory: ${JSON.stringify(file)} });
      assert.fail("registration must fail");
    } catch (error) {
      assert.equal(error.cause?.code, "EEXIST");
      assert.match(error.message, /Check directory and loopback permissions/);
    }
    // An unclosed probe keeps the child alive and makes this guard fail.
    setTimeout(() => { console.error("probe leaked"); process.exit(1); }, 1000).unref();
  `;
  const child = spawn(process.execPath, ["--input-type=module", "-e", source], { stdio: ["ignore", "pipe", "pipe"] });
  t.after(() => child.kill());
  let output = "";
  child.stdout.on("data", (chunk) => { output += chunk; });
  child.stderr.on("data", (chunk) => { output += chunk; });
  const [code] = await once(child, "close");
  assert.equal(code, 0, output);
});


test("queue cleanup is idempotent and a live older identity retains priority", async (t) => {
  const directory = await mkdtemp(join(tmpdir(), "uijig-queue-"));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const port = Number(await freePort());
  const older = await registerBrowserWaiter(port, { directory });
  t.after(() => older.close());
  const later = await registerBrowserWaiter(port, { directory });
  t.after(() => later.close());
  assert.equal(await older.hasPriority(), true);
  assert.equal(await later.hasPriority(), false);
  await older.close();
  await older.close();
  assert.equal(await later.hasPriority(), true);
  assert.equal((await readdir(directory)).length, 1);
  await later.close();
  await assert.rejects(readdir(directory), { code: "ENOENT" });
});

test("PID reuse cannot preserve a stale waiter with the wrong nonce", async (t) => {
  const directory = await mkdtemp(join(tmpdir(), "uijig-stale-queue-"));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const responder = createServer((socket) => socket.end("another process identity\n"));
  responder.listen(0, "127.0.0.1");
  await once(responder, "listening");
  t.after(() => new Promise((resolve) => responder.close(resolve)));
  const token = randomUUID();
  await writeFile(join(directory, `1-${token}.json`), JSON.stringify({ version: 1, pid: process.pid, probePort: responder.address().port, order: "1", token }));
  const waiter = await registerBrowserWaiter(Number(await freePort()), { directory });
  t.after(() => waiter.close());
  assert.equal(await waiter.hasPriority(), true);
  assert.equal((await readdir(directory)).length, 1);
});

test("an unresponsive older identity keeps its place until cancellation", { timeout: 10000 }, async (t) => {
  const directory = await mkdtemp(join(tmpdir(), "uijig-slow-queue-"));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const sockets = new Set();
  const responder = createServer((socket) => { sockets.add(socket); socket.on("close", () => sockets.delete(socket)); });
  responder.listen(0, "127.0.0.1");
  await once(responder, "listening");
  t.after(async () => { for (const socket of sockets) socket.destroy(); await new Promise((resolve) => responder.close(resolve)); });
  const token = randomUUID();
  await writeFile(join(directory, `1-${token}.json`), JSON.stringify({ version: 1, pid: process.pid, probePort: responder.address().port, order: "1", token }));
  const controller = new AbortController();
  const waiter = await registerBrowserWaiter(Number(await freePort()), { directory, signal: controller.signal });
  t.after(() => waiter.close());
  assert.equal(await waiter.hasPriority(), false);
  assert.equal((await readdir(directory)).length, 2);
  const waiting = waiter.hasPriority();
  controller.abort();
  await assert.rejects(waiting, { name: "AbortError" });
  assert.equal((await readdir(directory)).length, 2);
});


test("a dead registration is removed before admitting the next waiter", async (t) => {
  const directory = await mkdtemp(join(tmpdir(), "uijig-dead-queue-"));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const exited = spawn(process.execPath, ["-e", ""], { stdio: "ignore" });
  await once(exited, "close");
  const token = randomUUID();
  await writeFile(join(directory, `1-${token}.json`), JSON.stringify({ version: 1, pid: exited.pid, probePort: Number(await freePort()), order: "1", token }));
  const waiter = await registerBrowserWaiter(Number(await freePort()), { directory });
  t.after(() => waiter.close());
  assert.equal(await waiter.hasPriority(), true);
  assert.equal((await readdir(directory)).length, 1);
});

test("a failed replacement probe releases the resource-port collision", { timeout: 10000 }, async (t) => {
  const port = Number(await freePort());
  const moduleUrl = new URL("../../scripts/browser-queue.mjs", import.meta.url).href;
  const source = `
    import assert from "node:assert/strict";
    import { Server, createServer } from "node:net";
    import { once } from "node:events";
    const original = Server.prototype.listen;
    let probes = 0;
    Server.prototype.listen = function (...args) {
      if (args[0]?.port === 0) {
        if (++probes === 1) return original.call(this, { ...args[0], port: ${port} });
        queueMicrotask(() => this.emit("error", Object.assign(new Error("probe permission denied"), { code: "EACCES" })));
        return this;
      }
      return original.apply(this, args);
    };
    const { registerBrowserWaiter } = await import(${JSON.stringify(moduleUrl)});
    await assert.rejects(registerBrowserWaiter(${port}), (error) => error.cause?.code === "EACCES");
    Server.prototype.listen = original;
    const server = createServer();
    server.listen({ host: "127.0.0.1", port: ${port} });
    await once(server, "listening");
    await new Promise((resolve) => server.close(resolve));
  `;
  const child = spawn(process.execPath, ["--input-type=module", "-e", source], { stdio: ["ignore", "pipe", "pipe"] });
  t.after(() => child.kill());
  let output = "";
  child.stderr.on("data", (chunk) => { output += chunk; });
  const [code] = await once(child, "close");
  assert.equal(code, 0, output);
});


for (const [name, contents] of [["invalid JSON", "not-json"], ["unsupported version", JSON.stringify({ version: 2 })]]) {
  test(`an invalid peer entry names its file and recovery: ${name}`, async (t) => {
    const directory = await mkdtemp(join(tmpdir(), "uijig-invalid-queue-"));
    t.after(() => rm(directory, { recursive: true, force: true }));
    const token = randomUUID();
    const path = join(directory, `1-${token}.json`);
    await writeFile(path, contents);
    const waiter = await registerBrowserWaiter(Number(await freePort()), { directory });
    t.after(() => waiter.close());
    await assert.rejects(waiter.hasPriority(), (error) => {
      assert.ok(error.message.includes(path));
      assert.match(error.message, /Inspect its owner/);
      if (name === "invalid JSON") assert.ok(error.cause instanceof SyntaxError);
      return true;
    });
    assert.equal((await readdir(directory)).length, 2, "an invalid peer must not be silently deleted");
  });
}


test("a peer connection error leaves the registered waiter alive", { timeout: 10000 }, async (t) => {
  const directory = await mkdtemp(join(tmpdir(), "uijig-peer-error-"));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const moduleUrl = new URL("../../scripts/browser-queue.mjs", import.meta.url).href;
  const source = `
    import assert from "node:assert/strict";
    import net from "node:net";
    import { syncBuiltinESMExports } from "node:module";
    const create = net.createServer;
    net.createServer = (handler) => create((socket) => {
      handler(socket);
      queueMicrotask(() => socket.emit("error", Object.assign(new Error("peer disconnected"), { code: "ECONNRESET" })));
    });
    syncBuiltinESMExports();
    const { registerBrowserWaiter } = await import(${JSON.stringify(moduleUrl)});
    const errors = [];
    const options = { directory: ${JSON.stringify(directory)}, report: (message, cause) => errors.push({ message, cause }) };
    const older = await registerBrowserWaiter(43897, options);
    const later = await registerBrowserWaiter(43897, options);
    try {
      assert.equal(await later.hasPriority(), false);
      assert.equal(await older.hasPriority(), true);
      assert.equal(errors[0]?.cause.code, "ECONNRESET");
      assert.match(errors[0].message, /keeps its place/);
    } finally { await later.close(); await older.close(); }
  `;
  const child = spawn(process.execPath, ["--input-type=module", "-e", source], { stdio: ["ignore", "pipe", "pipe"] });
  t.after(() => child.kill());
  let output = "";
  child.stderr.on("data", (chunk) => { output += chunk; });
  const [code] = await once(child, "close");
  assert.equal(code, 0, output);
});


test("an idle accepted probe cannot block waiter cleanup", { timeout: 10000 }, async (t) => {
  const directory = await mkdtemp(join(tmpdir(), "uijig-idle-peer-"));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const moduleUrl = new URL("../../scripts/browser-queue.mjs", import.meta.url).href;
  const source = `
    import assert from "node:assert/strict";
    import { once } from "node:events";
    import { readFileSync, readdirSync } from "node:fs";
    import { connect } from "node:net";
    import { join } from "node:path";
    const { registerBrowserWaiter } = await import(${JSON.stringify(moduleUrl)});
    const directory = ${JSON.stringify(directory)};
    const waiter = await registerBrowserWaiter(43897, { directory });
    const ticket = JSON.parse(readFileSync(join(directory, readdirSync(directory)[0]), "utf8"));
    const peer = connect({ host: "127.0.0.1", port: ticket.probePort, allowHalfOpen: true });
    peer.on("error", () => {});
    await once(peer, "data");
    peer.pause();
    const guard = setTimeout(() => {
      console.error("idle peer blocked waiter cleanup");
      process.exitCode = 1;
      peer.destroy();
    }, 1000);
    try { await waiter.close(); }
    finally { clearTimeout(guard); peer.destroy(); }
    assert.equal(await waiter.close(), undefined);
  `;
  const child = spawn(process.execPath, ["--input-type=module", "-e", source], { stdio: ["ignore", "pipe", "pipe"] });
  t.after(() => child.kill());
  let output = "";
  child.stderr.on("data", (chunk) => { output += chunk; });
  const [code] = await once(child, "close");
  assert.equal(code, 0, output);
});


test("a reset observation preserves the older registration until its next check", { timeout: 10000 }, async (t) => {
  const directory = await mkdtemp(join(tmpdir(), "uijig-reset-observation-"));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const moduleUrl = new URL("../../scripts/browser-queue.mjs", import.meta.url).href;
  const source = `
    import assert from "node:assert/strict";
    import net from "node:net";
    import { syncBuiltinESMExports } from "node:module";
    const connect = net.connect;
    let reset = true;
    net.connect = (...args) => {
      const socket = connect(...args);
      if (reset) {
        reset = false;
        queueMicrotask(() => socket.emit("error", Object.assign(new Error("peer finished during observation"), { code: "ECONNRESET" })));
      }
      return socket;
    };
    syncBuiltinESMExports();
    const { registerBrowserWaiter } = await import(${JSON.stringify(moduleUrl)});
    const errors = [];
    const options = { directory: ${JSON.stringify(directory)}, report: (message, cause) => errors.push({ message, cause }) };
    const older = await registerBrowserWaiter(43897, options);
    const later = await registerBrowserWaiter(43897, options);
    try {
      assert.equal(await later.hasPriority(), false);
      assert.equal(await older.hasPriority(), true);
      assert.equal(errors[0]?.cause.code, "ECONNRESET");
      assert.match(errors[0].message, /registration is kept/);
      net.connect = connect; syncBuiltinESMExports();
      await older.close();
      assert.equal(await later.hasPriority(), true);
    } finally { await later.close(); await older.close(); }
  `;
  const child = spawn(process.execPath, ["--input-type=module", "-e", source], { stdio: ["ignore", "pipe", "pipe"] });
  t.after(() => child.kill());
  let output = "";
  child.stderr.on("data", (chunk) => { output += chunk; });
  const [code] = await once(child, "close");
  assert.equal(code, 0, output);
});
