// SPDX-License-Identifier: Apache-2.0
import { PORT } from "./server";
import { startWithAdmin } from "./start";

// Starts the server the tests share (e2e/start.ts), and returns what stops it. Its database starts with its first Admin
// (ADMIN), who has chosen their password, and with an address for email to be from, so that email is sent. The server
// writes its email to its log, and E2E_SERVER_LOG names the log for the tests to read it there (e2e/mail.ts).
export default async function startServer(): Promise<() => Promise<void>> {
  const server = await startWithAdmin(PORT);
  // Set here, they are in the environment of every test: the workers that run them start after this. E2E_DAY is the day
  // the run began, as UTC has it, for tests whose records must fall on days apart in both browsers: the business's own
  // today can move a day while the run goes on, as a test may change its time zone.
  process.env.E2E_SERVER_LOG = server.log;
  process.env.E2E_DAY = new Date().toISOString().slice(0, 10);
  return server.stop;
}
