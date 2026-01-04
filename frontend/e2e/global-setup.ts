// SPDX-License-Identifier: Apache-2.0
import { spawn, type ChildProcess } from "node:child_process";
import { closeSync, existsSync, mkdtempSync, openSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";

import { ADDRESS, PORT } from "./server";

// Starts the server the tests run against, and returns what stops it. It is the binary that make build makes, with the
// interface built into it (BILLCYCLE_BIN names another), on a database of its own in a folder that is thrown away
// afterwards.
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
  } catch (error) {
    const said = existsSync(log) ? readFileSync(log, "utf8").slice(-4000) : "";
    await stop();
    throw new Error(`the server did not start: ${String(error)}\n${said}`, { cause: error });
  }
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
    DB_DRIVER: "sqlite",
    DB_NAME: path.join(directory, "billcycle.db"),
    LOG_FORMAT: "json",
    LOG_LEVEL: "info",
  };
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
