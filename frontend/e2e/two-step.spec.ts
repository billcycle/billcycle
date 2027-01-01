// SPDX-License-Identifier: Apache-2.0
import { createHmac } from "node:crypto";

import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { ADMIN, home, OWN_SERVERS } from "./server";
import { startWithAdmin, type Started } from "./start";

// Two-step sign-in through the real server: an Admin turns it on for all staff, everybody sets it up at their next
// sign-in, with an authenticator app this test plays, from the key the page shows, and from then on signs in with the
// app's code after the password, or with a backup code, once. An Admin resets the two-step sign-in of somebody who lost
// their phone, who sets it up again; and wrong codes lock an account as wrong passwords do. Two-step sign-in changes how
// everybody signs in, so each test has a server to itself, with its first Admin, on a port no other test running at
// once has; the tests that sign in through the API on the shared server have it off.

let server: Started | undefined;

test.beforeEach(async () => {
  server = await startWithAdmin(OWN_SERVERS + test.info().parallelIndex);
});

test.afterEach(async () => {
  await server?.stop();
});

// at is path on the test's own server.
function at(path: string): string {
  return `${server!.address}${path}`;
}

// base32 reads a key as the page shows it, in groups of four (RFC 4648, without padding).
function base32(key: string): Buffer {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
  const out: number[] = [];
  let bits = 0;
  let value = 0;
  for (const c of key.replace(/\s+/g, "").toUpperCase()) {
    value = (value << 5) | alphabet.indexOf(c);
    bits += 5;
    if (bits >= 8) {
      bits -= 8;
      out.push((value >> bits) & 0xff);
      value &= (1 << bits) - 1;
    }
  }
  return Buffer.from(out);
}

// codeFor is the code an authenticator app given key shows at a moment, as an app does it (RFC 6238): HMAC-SHA-1 of
// the 30-second step, cut to six digits, typed with the space the app shows.
function codeFor(key: string, at = Date.now()): string {
  const step = Buffer.alloc(8);
  step.writeBigUInt64BE(BigInt(Math.floor(at / 30_000)));
  const mac = createHmac("sha1", base32(key)).update(step).digest();
  const offset = mac[mac.length - 1]! & 0x0f;
  const code = String((mac.readUInt32BE(offset) & 0x7fffffff) % 1_000_000).padStart(6, "0");
  return `${code.slice(0, 3)} ${code.slice(3)}`;
}

// nextCode is the app's code for the step after now's: one step either side works, and a code of a step taken already,
// as setting up or the last sign-in took, does not.
const nextCode = (key: string) => codeFor(key, Date.now() + 30_000);

// wrongCode is six digits that are none of the codes that work now.
function wrongCode(key: string): string {
  const working = new Set([-30_000, 0, 30_000].map((d) => codeFor(key, Date.now() + d).replace(" ", "")));
  let code = 123456;
  while (working.has(String(code))) {
    code++;
  }
  return String(code);
}

// staff is the admin API of the test's own server, signed in as its first Admin a moment ago, which Staff sign-in's
// changes ask for.
async function staff(): Promise<APIRequestContext> {
  const api = await request.newContext({ baseURL: server!.address });
  const signedIn = await api.post("/api/v1/admin/sessions", {
    data: { username: ADMIN.username, password: ADMIN.password },
  });
  expect(signedIn.status()).toBe(201);
  return api;
}

async function signIn(page: Page, username: string, password: string): Promise<void> {
  await page.getByLabel("Username").fill(username);
  await page.getByLabel("Password", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

// signOut signs out from the menu by the person's name in the bar, whose Sign out is not the profile's, which signs out
// another browser.
async function signOut(page: Page, name: string): Promise<void> {
  await page.locator(".bc-acct").filter({ hasText: name }).click();
  await page.locator(".bc-acct-menu").getByRole("button", { name: "Sign out" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Staff sign-in" })).toBeVisible();
}

// setUp sets two-step sign-in up on the page that asks for it at sign-in, with the app this test plays, and answers
// the key the page showed and the backup codes it gave.
async function setUp(page: Page): Promise<{ key: string; codes: string[] }> {
  await expect(page).toHaveURL(at("/admin/two-step"));
  await expect(page.getByRole("heading", { level: 1, name: "Set up two-step sign-in" })).toBeVisible();
  await expect(page.getByRole("img", { name: "QR code for your authenticator app" })).toBeVisible();
  const key = (await page.locator('[data-test="two-step-key"]').textContent())!.trim();
  expect(key).toMatch(/^([A-Z2-7]{4} )+[A-Z2-7]{1,4}$/);
  const codes = await page.locator(".bc-work-codes li").allTextContents();
  expect(codes).toHaveLength(10);
  await page.getByLabel("The 6-digit code").fill(codeFor(key));
  await page.getByRole("button", { name: "Finish" }).click();
  await expect(page.getByText("Two-step sign-in is set up.")).toBeVisible();
  return { key, codes };
}

test("an Admin turns two-step sign-in on, sets it up, and signs in with a code and with a backup code", async ({
  page,
}) => {
  await page.goto(at("/admin/settings/signin"));
  await signIn(page, ADMIN.username, ADMIN.password);
  await expect(page).toHaveURL(at("/admin/settings/signin"));
  await expect(page.getByRole("heading", { level: 2, name: /^Two-step sign-in/ })).toBeVisible();
  await page.getByLabel("Two-step sign-in for all staff").check();
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("Saved.", { exact: true })).toBeVisible();
  await page.reload();
  await expect(page.getByText("0 of 1 staff")).toBeVisible();

  // This session was opened before it was turned on, so it goes on; the profile offers to set it up now.
  await page.goto(at("/admin/profile"));
  const card = page.locator('[data-test="profile-two-step"]');
  await expect(card).toContainText("You have not set it up yet");
  await expect(card.getByRole("link", { name: "Set up now" })).toBeVisible();

  // The next sign-in sets it up, and goes on to admin.
  await signOut(page, ADMIN.name);
  await signIn(page, ADMIN.username, ADMIN.password);
  const { key, codes } = await setUp(page);
  await expect(page.getByRole("heading", { level: 1, name: home("Robin") })).toBeVisible();

  // From then on the password leads to the code.
  await signOut(page, ADMIN.name);
  await page.goto(at("/admin/settings/team"));
  await signIn(page, ADMIN.username, ADMIN.password);
  await expect(page.getByRole("heading", { level: 2, name: "Type your code" })).toBeVisible();
  await expect(page).toHaveURL(/\/admin\/sign-in\?next=/);
  await page.getByLabel("6-digit code").fill(nextCode(key));
  await page.getByRole("button", { name: "Verify" }).click();
  await expect(page).toHaveURL(at("/admin/settings/team"));
  await expect(page.locator(".bc-set-two").filter({ hasText: "Set up" })).toHaveCount(1);

  // A backup code works in its place, once, and the page says how many are left.
  await signOut(page, ADMIN.name);
  await signIn(page, ADMIN.username, ADMIN.password);
  await page.getByRole("button", { name: "Use a backup code" }).click();
  await page.getByLabel("Backup code").fill(codes[0]!);
  await page.getByRole("button", { name: "Verify" }).click();
  await expect(page.getByText("Signed in with a backup code.")).toBeVisible();
  await expect(page.getByText("9 are left, each works once.")).toBeVisible();
  await page.goto(at("/admin/profile"));
  await expect(card).toContainText("Each sign-in asks for a code from your authenticator app");
  await expect(card).toContainText("9 left, each works once");

  // Used, it works no more.
  await signOut(page, ADMIN.name);
  await signIn(page, ADMIN.username, ADMIN.password);
  await page.getByRole("button", { name: "Use a backup code" }).click();
  await page.getByLabel("Backup code").fill(codes[0]!);
  await page.getByRole("button", { name: "Verify" }).click();
  await expect(page.getByRole("alert")).toContainText("That is not one of your backup codes.");

  // Activity says who turned it on, and who set it up.
  await page.getByLabel("Backup code").fill(codes[1]!);
  await page.getByRole("button", { name: "Verify" }).click();
  await page.goto(at("/admin/activity"));
  const entries = page.locator(".list-group-item-action");
  await expect(entries.filter({ hasText: "Robin Hale turned on two-step sign-in for all staff" })).toHaveCount(1);
  await expect(entries.filter({ hasText: "Robin Hale set up two-step sign-in" })).toHaveCount(1);
});

test("an Admin resets two-step sign-in for a lost phone, and wrong codes lock the account", async ({
  page,
  browser,
}) => {
  test.slow();
  const admin = await staff();
  expect((await admin.patch("/api/v1/admin/settings/signin", { data: { two_step: true } })).status()).toBe(200);
  const added = await admin.post("/api/v1/admin/team", {
    data: { name: "Jules Carter", username: "jcarter", email: "jules@example.com", role: "staff" },
  });
  expect(added.status()).toBe(201);
  const temporary = ((await added.json()) as { temporary_password: string }).temporary_password;
  await admin.dispose();

  // Jules chooses a password, then sets two-step sign-in up: nothing else opens until both are done.
  await page.goto(at("/admin/sign-in"));
  await signIn(page, "jcarter", temporary);
  await expect(page.getByRole("heading", { level: 1, name: "Choose your password" })).toBeVisible();
  const chosen = "meadow-copper-signal-48";
  await page.getByLabel("New password").fill(chosen);
  await page.getByLabel("Type it again").fill(chosen);
  await page.getByRole("button", { name: "Save and go on" }).click();
  await setUp(page);
  await expect(page.getByRole("heading", { level: 1, name: home("Jules") })).toBeVisible();

  // The Admin, in a browser of their own, sets theirs up, and resets Jules's on Team, once asked whether to.
  const robin = await browser.newPage();
  await robin.goto(at("/admin/settings/team"));
  await signIn(robin, ADMIN.username, ADMIN.password);
  await expect(robin).toHaveURL(at("/admin/two-step"));
  const robinsKey = (await robin.locator('[data-test="two-step-key"]').textContent())!.trim();
  await robin.getByLabel("The 6-digit code").fill(codeFor(robinsKey));
  await robin.getByRole("button", { name: "Finish" }).click();
  await robin.goto(at("/admin/settings/team"));
  const row = robin.locator(".list-group-item").filter({ hasText: "Jules Carter" });
  await expect(row.locator(".bc-set-two")).toContainText("Set up");
  await row.getByRole("button", { name: "Reset two-step" }).click();
  const asked = robin.getByRole("dialog");
  await expect(asked.getByRole("heading", { name: "Reset Jules Carter's two-step sign-in?" })).toBeVisible();
  await asked.getByRole("button", { name: "Reset two-step" }).click();
  await expect(
    robin.getByText("Jules Carter's two-step sign-in was reset, and they were signed out of one browser."),
  ).toBeVisible();
  await expect(row.locator(".bc-set-two")).toContainText("Not yet");
  await robin.goto(at("/admin/activity"));
  await expect(
    robin.locator(".list-group-item-action").filter({ hasText: "Robin Hale reset Jules Carter’s two-step sign-in" }),
  ).toHaveCount(1);
  await robin.close();

  // Signed out everywhere, Jules signs in, and sets it up again, with a new key.
  await page.reload();
  await expect(page.getByRole("heading", { level: 1, name: "Staff sign-in" })).toBeVisible();
  await signIn(page, "jcarter", chosen);
  const { key } = await setUp(page);
  await expect(page.getByRole("heading", { level: 1, name: home("Jules") })).toBeVisible();

  // Wrong codes count towards the account's lock, as wrong passwords do, and lock it at the fifth.
  await signOut(page, "Jules Carter");
  await signIn(page, "jcarter", chosen);
  await expect(page.getByRole("heading", { level: 2, name: "Type your code" })).toBeVisible();
  for (let wrong = 1; wrong <= 4; wrong++) {
    await page.getByLabel("6-digit code").fill(wrongCode(key));
    await page.getByRole("button", { name: "Verify" }).click();
    await expect(page.getByRole("alert")).toContainText("That code is not right.");
    await expect(page.getByText("After 5 wrong tries in a row, the account is locked for 15 minutes.")).toBeVisible();
  }
  await page.getByLabel("6-digit code").fill(wrongCode(key));
  await page.getByRole("button", { name: "Verify" }).click();
  await expect(page.getByRole("alert")).toContainText(
    "This account is locked for now. It was locked after 5 wrong tries in a row.",
  );
  await expect(page.getByLabel("6-digit code")).toBeDisabled();
  await expect(page.getByRole("button", { name: "Verify" })).toBeDisabled();

  // Locked, not even the right password goes on to the code until the lock lifts.
  const api = await request.newContext({ baseURL: server!.address });
  expect((await api.post("/api/v1/admin/sessions", { data: { username: "jcarter", password: chosen } })).status()).toBe(
    423,
  );
  await api.dispose();
});
