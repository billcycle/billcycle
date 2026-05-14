// SPDX-License-Identifier: Apache-2.0
import { readFileSync } from "node:fs";

import { expect } from "@playwright/test";

import { ADDRESS } from "./server";

// The email the server under test sends, read from its log, where a development server writes email rather than
// sending it (MAIL_SENDER=log). A test reads somebody's email here as they would read their inbox. e2e/global-setup.ts
// names the log; each test sends to addresses no other test uses, so nothing here is another test's. A test with a
// server to itself (e2e/start.ts) gives its own server's log instead.

export interface Email {
  to: string;
  subject: string;
  text: string;
  // attachments are the files it carried, by name.
  attachments: string[];
}

// The line the server logs an email with, as services/mail's LogSender writes it.
const WRITTEN = "email written to the log, not sent (MAIL_SENDER=log)";

// inbox is the email written to address so far, oldest first, in log.
export function inbox(address: string, log = process.env.E2E_SERVER_LOG): Email[] {
  if (!log) {
    throw new Error("E2E_SERVER_LOG names no log: these tests run against the server e2e/global-setup.ts starts");
  }
  return readFileSync(log, "utf8")
    .split("\n")
    .flatMap((line): Email[] => {
      // The log is JSON, a line to an entry, but for what the web framework prints itself as it starts; and the line
      // being written as the log is read may not have ended yet. Neither is an email.
      let entry: { msg?: string; to?: string; subject?: string; text?: string; attachments?: string[] };
      try {
        entry = JSON.parse(line) as typeof entry;
      } catch {
        return [];
      }
      return entry.msg === WRITTEN && entry.to === address
        ? [{ to: entry.to, subject: entry.subject ?? "", text: entry.text ?? "", attachments: entry.attachments ?? [] }]
        : [];
    });
}

// newEmail waits for an email to address in log beyond the seen it had already, and returns the newest. The outbox
// sends an email a moment after it is queued, not as the page that queued it answers.
export async function newEmail(address: string, seen = 0, log?: string): Promise<Email> {
  await expect
    .poll(() => inbox(address, log).length, { message: `an email to ${address}`, timeout: 15_000 })
    .toBeGreaterThan(seen);
  return inbox(address, log).at(-1)!;
}

// emailTitled waits for an email to address with subject, and returns the newest such: for a test whose other email to
// the same address, sent moments before, may still be on its way, so that counting what had come would miss it.
export async function emailTitled(address: string, subject: string): Promise<Email> {
  const titled = () => inbox(address).filter((m) => m.subject === subject);
  await expect
    .poll(() => titled().length, { message: `an email to ${address}: ${subject}`, timeout: 15_000 })
    .toBeGreaterThan(0);
  return titled().at(-1)!;
}

// resetLink is the link to choose a new password in a reset email, which leads back to the server under test.
export function resetLink(email: Email): string {
  const link = new RegExp(`${ADDRESS.replaceAll(".", "\\.")}/admin/reset#[A-Za-z0-9_-]+`).exec(email.text)?.[0];
  if (!link) {
    throw new Error(`there is no reset link in the email to ${email.to}:\n${email.text}`);
  }
  return link;
}
