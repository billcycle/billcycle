// SPDX-License-Identifier: Apache-2.0
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";

import { ADDRESS, ADMIN, PORT } from "./server";
import { binary, environment, start } from "./start";

// Starts the server the tests share (e2e/start.ts), and returns what stops it. Its database starts with its first Admin
// (ADMIN), who has chosen their password, and with an address for email to be from, so that email is sent. The server
// writes its email to its log, and E2E_SERVER_LOG names the log for the tests to read it there (e2e/mail.ts).
export default async function startServer(): Promise<() => Promise<void>> {
  let temporary = "";
  const server = await start(PORT, (directory) => {
    temporary = addAdmin(directory);
  });
  try {
    await sendEmailFrom(await chooseAdminPassword(temporary));
  } catch (error) {
    const said = readFileSync(server.log, "utf8").slice(-4000);
    await server.stop();
    throw new Error(`the server did not start: ${String(error)}\n${said}`, { cause: error });
  }
  // Set here, they are in the environment of every test: the workers that run them start after this. E2E_DAY is the day
  // the run began, as UTC has it, for tests whose records must fall on days apart in both browsers: the business's own
  // today can move a day while the run goes on, as a test may change its time zone.
  process.env.E2E_SERVER_LOG = server.log;
  process.env.E2E_DAY = new Date().toISOString().slice(0, 10);
  return server.stop;
}

// addAdmin adds the first Admin on the command line, as somebody installing BillCycle does, and returns the temporary
// password it shows them. It runs before the server starts, on the database the server then opens.
function addAdmin(directory: string): string {
  const shown = execFileSync(
    binary(),
    ["admins", "add", ADMIN.username, "--name", ADMIN.name, "--email", ADMIN.email],
    {
      cwd: directory,
      env: environment(directory, PORT),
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
