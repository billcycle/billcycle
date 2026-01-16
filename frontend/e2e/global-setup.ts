// SPDX-License-Identifier: Apache-2.0
import { execFileSync, spawn, type ChildProcess } from "node:child_process";
import { closeSync, existsSync, mkdtempSync, openSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";

import { ADDRESS, ADMIN, PORT } from "./server";

// Starts the server the tests run against, and returns what stops it. It is the binary that make build makes, with the
// interface built into it (BILLCYCLE_BIN names another), on a database of its own in a folder that is thrown away
// afterwards. The database starts with its first Admin (ADMIN), who has chosen their password, and with an address for
// email to be from, so that email is sent. The server writes its email to its log, as a development server does, and
// E2E_SERVER_LOG names the log for the tests to read it there (e2e/mail.ts).
export default async function startServer(): Promise<() => Promise<void>> {
  const binary = process.env.BILLCYCLE_BIN ?? path.resolve(import.meta.dirname, "../../build/bin/billcycle");
  if (!existsSync(binary)) {
    throw new Error(
      `there is no server at ${binary} to test: build it first, with make build (BILLCYCLE_BIN names another)`,
    );
  }
  // A server that is already there would answer in place of this one.
  if (await answers(ADDRESS)) {
    throw new Error(`something already answers at ${ADDRESS}: stop it, or give the tests another port with E2E_PORT`);
  }

  const directory = mkdtempSync(path.join(tmpdir(), "billcycle-e2e-"));
  let temporary: string;
  try {
    temporary = addAdmin(binary, directory);
  } catch (error) {
    rmSync(directory, { recursive: true, force: true });
    throw error;
  }
  const log = path.join(directory, "server.log");
  // The server writes its log to the file itself, so nothing here has to keep up with it.
  const out = openSync(log, "a");
  // Started in the folder, so that a .env where the tests are run from is not read.
  const server = spawn(binary, [], { cwd: directory, env: environment(directory), stdio: ["ignore", out, out] });
  closeSync(out);
  let exited = false;
  const stopped = new Promise<void>((resolve) =>
    server.once("exit", () => {
      exited = true;
      resolve();
    }),
  );

  const stop = async (): Promise<void> => {
    if (!exited) {
      server.kill("SIGTERM");
      const force = setTimeout(() => server.kill("SIGKILL"), 10_000);
      await stopped;
      clearTimeout(force);
    }
    rmSync(directory, { recursive: true, force: true });
  };

  try {
    await ready(server, () => exited);
    await sendEmailFrom(await chooseAdminPassword(temporary));
  } catch (error) {
    const said = existsSync(log) ? readFileSync(log, "utf8").slice(-4000) : "";
    await stop();
    throw new Error(`the server did not start: ${String(error)}\n${said}`, { cause: error });
  }
  // Set here, it is in the environment of every test: the workers that run them start after this.
  process.env.E2E_SERVER_LOG = log;
  return stop;
}

// environment is all the server is given. Only what any program needs is taken from the environment the tests run in:
// one of the server's own settings there would make it a different server from the one the tests are written for.
function environment(directory: string): NodeJS.ProcessEnv {
  const kept = Object.fromEntries(
    ["PATH", "HOME", "TMPDIR"].flatMap((name) => (process.env[name] ? [[name, process.env[name]]] : [])),
  );
  return {
    ...kept,
    APP_ENV: "development",
    ADDR: `127.0.0.1:${PORT}`,
    // The links in its email lead back to it.
    PUBLIC_URL: ADDRESS,
    DB_DRIVER: "sqlite",
    DB_NAME: path.join(directory, "billcycle.db"),
    LOG_FORMAT: "json",
    LOG_LEVEL: "info",
  };
}

// addAdmin adds the first Admin on the command line, as somebody installing BillCycle does, and returns the temporary
// password it shows them. It runs before the server starts, on the database the server then opens.
function addAdmin(binary: string, directory: string): string {
  const shown = execFileSync(binary, ["admins", "add", ADMIN.username, "--name", ADMIN.name, "--email", ADMIN.email], {
    cwd: directory,
    env: environment(directory),
    encoding: "utf8",
  });
  const temporary = /shown this once:\s+(\S+)/.exec(shown)?.[1];
  if (!temporary) {
    throw new Error(`billcycle admins add showed no temporary password:\n${shown}`);
  }
  return temporary;
}

// chooseAdminPassword signs the first Admin in with their temporary password and chooses their own, as their first
// sign-in does, and returns the session's cookie. It is carried by hand: there is no browser here to keep it.
async function chooseAdminPassword(temporary: string): Promise<string> {
  const signedIn = await fetch(`${ADDRESS}/api/v1/admin/sessions`, {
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
  const chosen = await fetch(`${ADDRESS}/api/v1/admin/first-password`, {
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
async function sendEmailFrom(cookie: string): Promise<void> {
  const saved = await fetch(`${ADDRESS}/api/v1/admin/settings/mail`, {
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
async function ready(server: ChildProcess, exited: () => boolean): Promise<void> {
  const giveUp = Date.now() + 30_000;
  for (;;) {
    if (exited()) {
      throw new Error(`it stopped, with exit code ${server.exitCode ?? server.signalCode}`);
    }
    if (await answers(ADDRESS)) {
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
