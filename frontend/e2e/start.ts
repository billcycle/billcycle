// SPDX-License-Identifier: Apache-2.0
import { execFileSync, spawn, type ChildProcess } from "node:child_process";
import { closeSync, existsSync, mkdtempSync, openSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";

import { ADMIN } from "./server";

// Starting a server for the tests to run against: the binary that make build makes, with the interface built into it
// (BILLCYCLE_BIN names another), on a database of its own in a folder that is thrown away afterwards. The tests share
// one, which global-setup.ts starts with its first Admin; a test of a new install starts another, with nobody, and a
// test that would upset the others starts one with its first Admin, to itself.

// Started is a server running for the tests: where it answers, where admin does, which is the same address unless it was
// given one of its own, the folder it runs in, the log it writes, and what stops it and throws the folder away.
export interface Started {
  address: string;
  admin: string;
  directory: string;
  log: string;
  stop: () => Promise<void>;
}

// binary is the server under test.
export function binary(): string {
  const built = process.env.BILLCYCLE_BIN ?? path.resolve(import.meta.dirname, "../../build/bin/billcycle");
  if (!existsSync(built)) {
    throw new Error(
      `there is no server at ${built} to test: build it first, with make build (BILLCYCLE_BIN names another)`,
    );
  }
  return built;
}

// adminAddress is where admin answers on a server with a listener for it on port. It is another name for this machine
// than the site's 127.0.0.1, as a browser keeps cookies by the name alone: by the same name the two would share theirs,
// which at two addresses they never do.
function adminAddress(port: number): string {
  return `http://localhost:${port}`;
}

// environment is all a server on port, running in directory, is given, with admin on adminPort when there is one. Only what any program needs is taken from the
// environment the tests run in: one of the server's own settings there would make it a different server from the one
// the tests are written for. It writes its email to its log, as a development server does.
export function environment(directory: string, port: number, adminPort?: number): NodeJS.ProcessEnv {
  const kept = Object.fromEntries(
    ["PATH", "HOME", "TMPDIR"].flatMap((name) => (process.env[name] ? [[name, process.env[name]]] : [])),
  );
  return {
    ...kept,
    APP_ENV: "development",
    ADDR: `127.0.0.1:${port}`,
    // The links in its email lead back to it.
    PUBLIC_URL: `http://127.0.0.1:${port}`,
    ...(adminPort && { ADMIN_ADDR: `127.0.0.1:${adminPort}`, ADMIN_PUBLIC_URL: adminAddress(adminPort) }),
    DB_DRIVER: "sqlite",
    DB_NAME: path.join(directory, "billcycle.db"),
    LOG_FORMAT: "json",
    LOG_LEVEL: "info",
    // It trusts this machine as its proxy, as a server behind one does, so that a test can ask from a network of its
    // own (X-Forwarded-For): every test runs here, and a server takes only so many sign-in links from one network.
    TRUSTED_PROXIES: "127.0.0.1",
  };
}

// start starts a server on port, once prepare has done to its folder what the command line does to a database before
// the server opens it, and returns it once it answers. A server that is already on the port would answer in place of
// this one, so that is refused. Given adminPort, admin has a listener and an address of its own there.
export async function start(port: number, prepare?: (directory: string) => void, adminPort?: number): Promise<Started> {
  const address = `http://127.0.0.1:${port}`;
  const admin = adminPort ? adminAddress(adminPort) : address;
  const server = binary();
  for (const at of new Set([address, admin])) {
    if (await answers(at)) {
      throw new Error(`something already answers at ${at}: stop it, or give the tests another port with E2E_PORT`);
    }
  }
  const directory = mkdtempSync(path.join(tmpdir(), "billcycle-e2e-"));
  try {
    prepare?.(directory);
  } catch (error) {
    rmSync(directory, { recursive: true, force: true });
    throw error;
  }
  const log = path.join(directory, "server.log");
  // The server writes its log to the file itself, so nothing here has to keep up with it.
  const out = openSync(log, "a");
  // Started in the folder, so that a .env where the tests are run from is not read.
  const running = spawn(server, [], {
    cwd: directory,
    env: environment(directory, port, adminPort),
    stdio: ["ignore", out, out],
  });
  closeSync(out);
  let exited = false;
  const stopped = new Promise<void>((resolve) =>
    running.once("exit", () => {
      exited = true;
      resolve();
    }),
  );
  const stop = async (): Promise<void> => {
    if (!exited) {
      running.kill("SIGTERM");
      const force = setTimeout(() => running.kill("SIGKILL"), 10_000);
      await stopped;
      clearTimeout(force);
    }
    rmSync(directory, { recursive: true, force: true });
  };
  try {
    await ready(address, running, () => exited);
    await ready(admin, running, () => exited);
  } catch (error) {
    const said = existsSync(log) ? readFileSync(log, "utf8").slice(-4000) : "";
    await stop();
    throw new Error(`the server did not start: ${String(error)}\n${said}`, { cause: error });
  }
  return { address, admin, directory, log, stop };
}

// startWithAdmin starts a server on port (start) whose database starts with its first Admin (ADMIN), who has chosen
// their password, and with an address for email to be from, so that email is sent.
export async function startWithAdmin(port: number, adminPort?: number): Promise<Started> {
  let temporary = "";
  const server = await start(
    port,
    (directory) => {
      temporary = addAdmin(directory, port);
    },
    adminPort,
  );
  try {
    await sendEmailFrom(server.admin, await chooseAdminPassword(server.admin, temporary));
  } catch (error) {
    const said = readFileSync(server.log, "utf8").slice(-4000);
    await server.stop();
    throw new Error(`the server did not start: ${String(error)}\n${said}`, { cause: error });
  }
  return server;
}

// addAdmin adds the first Admin on the command line, as somebody installing BillCycle does, and returns the temporary
// password it shows them. It runs before the server starts, on the database the server then opens.
function addAdmin(directory: string, port: number): string {
  const shown = execFileSync(
    binary(),
    ["admins", "add", ADMIN.username, "--name", ADMIN.name, "--email", ADMIN.email],
    {
      cwd: directory,
      env: environment(directory, port),
      encoding: "utf8",
    },
  );
  const temporary = /shown this once:\s+(\S+)/.exec(shown)?.[1];
  if (!temporary) {
    throw new Error(`billcycle admins add showed no temporary password:\n${shown}`);
  }
  return temporary;
}

// chooseAdminPassword signs the first Admin in with their temporary password and chooses their own, as their first
// sign-in does, and returns the session's cookie. It is carried by hand: there is no browser here to keep it.
async function chooseAdminPassword(address: string, temporary: string): Promise<string> {
  const signedIn = await fetch(`${address}/api/v1/admin/sessions`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ username: ADMIN.username, password: temporary }),
  });
  if (!signedIn.ok) {
    throw new Error(`the first Admin could not sign in: ${signedIn.status} ${await signedIn.text()}`);
  }
  const cookie = signedIn.headers
    .getSetCookie()
    .map((c) => c.split(";")[0])
    .join("; ");
  const chosen = await fetch(`${address}/api/v1/admin/first-password`, {
    method: "PUT",
    headers: { "Content-Type": "application/json", Cookie: cookie },
    body: JSON.stringify({ password: ADMIN.password }),
  });
  if (!chosen.ok) {
    throw new Error(`the first Admin could not choose a password: ${chosen.status} ${await chosen.text()}`);
  }
  return cookie;
}

// sendEmailFrom saves the address email is from, as the first Admin does on Settings › Sending mail. Without one, email
// waits in the outbox, and a test waiting for a reset link would wait for nothing.
async function sendEmailFrom(address: string, cookie: string): Promise<void> {
  const saved = await fetch(`${address}/api/v1/admin/settings/mail`, {
    method: "PATCH",
    headers: { "Content-Type": "application/json", Cookie: cookie },
    body: JSON.stringify({ from_address: "billing@example.com" }),
  });
  if (!saved.ok) {
    throw new Error(`the address email is from could not be saved: ${saved.status} ${await saved.text()}`);
  }
}

// ready waits for the server to answer, which takes a moment after it is started, and gives up at once if it stops,
// which it does when it cannot listen on its port or its configuration is refused.
async function ready(address: string, server: ChildProcess, exited: () => boolean): Promise<void> {
  const giveUp = Date.now() + 30_000;
  for (;;) {
    if (exited()) {
      throw new Error(`it stopped, with exit code ${server.exitCode ?? server.signalCode}`);
    }
    if (await answers(address)) {
      return;
    }
    if (Date.now() > giveUp) {
      throw new Error("nothing answered at /health in thirty seconds");
    }
    await new Promise((resolve) => setTimeout(resolve, 100));
  }
}

// answers says whether a server answers at address, and is well.
async function answers(address: string): Promise<boolean> {
  try {
    return (await fetch(`${address}/health`, { signal: AbortSignal.timeout(2_000) })).ok;
  } catch {
    // Not listening yet.
    return false;
  }
}
