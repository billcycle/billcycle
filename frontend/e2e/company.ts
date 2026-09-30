// SPDX-License-Identifier: Apache-2.0
import { execFileSync, spawn } from "node:child_process";
import { once } from "node:events";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { createInterface } from "node:readline";

// A company's directory on this computer (testsupport/company), for the tests of directory sign-in. Its people are
// farah, whom the billcycle-admins group makes an Admin; kwame, whom billcycle-billing makes Billing; and gustav, who is
// in neither. Everybody's password is the same.

// Directory is Staff sign-in's directory settings, as the company's directory says them.
export interface Directory {
  directory_servers: string;
  directory_ca: string;
  bind_dn: string;
  bind_password: string;
  base_dn: string;
  directory_groups: string;
}

// Company is a directory running: its settings, its people's password, and what stops it.
export interface Company {
  settings: Directory;
  password: string;
  stop: () => Promise<void>;
}

// buildCompany builds the program once, for the tests that a worker runs, and returns where it is and what throws it
// away. It is the Go module's, so it is built from the repository's root, with the Go the server is built with.
export function buildCompany(): { program: string; remove: () => void } {
  const folder = mkdtempSync(path.join(tmpdir(), "billcycle-company-"));
  const program = path.join(folder, "company");
  execFileSync("go", ["build", "-o", program, "./testsupport/company"], {
    cwd: path.resolve(import.meta.dirname, "../.."),
    stdio: ["ignore", "ignore", "inherit"],
  });
  return { program, remove: () => rmSync(folder, { recursive: true, force: true }) };
}

// startCompany starts the directory that program is, and returns it once it says how to ask it. It lasts as long as
// its input does, which stop ends: a directory that has stopped is one that is not answering.
export async function startCompany(program: string): Promise<Company> {
  const running = spawn(program, [], { stdio: ["pipe", "pipe", "inherit"] });
  const exited = once(running, "exit");
  const said = once(createInterface(running.stdout), "line") as Promise<[string]>;
  const [line] = await Promise.race([
    said,
    exited.then(() => {
      throw new Error("the company's directory did not start");
    }),
  ]);
  const { password, ...settings } = JSON.parse(line) as Directory & { password: string };
  return {
    settings,
    password,
    stop: async () => {
      if (running.exitCode === null && running.signalCode === null) {
        running.stdin.end();
        await exited;
      }
    },
  };
}
