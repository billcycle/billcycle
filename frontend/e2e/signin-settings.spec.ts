// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { ADMIN, home, OWN_SERVERS } from "./server";
import { startWithAdmin, type Started } from "./start";

// Settings › Staff sign-in through the real server: an Admin sets how long a password must be, the lock that wrong
// passwords set, how long a reset link works, and how long a session lasts, and the pages that say them, and the server,
// go by them from then on. A person given a temporary password chooses one to the length saved, signs in with a cookie
// that lasts as long as a session does, and is locked after the wrong passwords saved. Staff sign-in changes how
// everybody signs in, which would upset every test signing in to the shared server meanwhile, so each test has a server
// to itself, with its first Admin, on a port no other test running at once has.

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

test("an Admin sets how staff sign in, and the pages that say it follow", async ({ page }) => {
  await page.goto(at("/admin/settings/signin"));
  await signIn(page, ADMIN.username, ADMIN.password);
  await expect(page).toHaveURL(at("/admin/settings/signin"));
  await expect(page).toHaveTitle("Staff sign-in · BillCycle");
  await expect(page.getByRole("heading", { level: 2, name: /^Local accounts/ })).toBeVisible();
  await expect(page.getByRole("heading", { level: 2, name: /^Sessions/ })).toBeVisible();

  await page.getByLabel("Least length").fill("16");
  await page.getByLabel("Wrong tries before a lock").fill("3");
  await page.getByLabel("Minutes locked").fill("60");
  await page.getByLabel("Reset links last").selectOption({ label: "1 hour" });
  await page.getByLabel("Sign out when unused for").selectOption({ label: "30 minutes" });
  await page.getByLabel("Sign out at the latest after").selectOption({ label: "8 hours" });
  // The lock's two boxes are one change, as they are one row.
  await expect(page.getByText("5 unsaved changes")).toBeVisible();
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("Saved.", { exact: true })).toBeVisible();

  // Saved, they are what the page opens with.
  await page.reload();
  await expect(page.getByLabel("Least length")).toHaveValue("16");
  await expect(page.getByLabel("Sign out at the latest after")).toHaveValue("8h");

  // The profile says them as saved.
  await page.goto(at("/admin/profile"));
  await expect(page.getByText("A session ends after 30 minutes unused, and after 8 hours at most.")).toBeVisible();
  await expect(
    page.getByText("At least 16 characters. Common and leaked passwords are refused; Staff sign-in sets the rules."),
  ).toBeVisible();
});

test("staff sign in to the rules saved: a longer password, a shorter session, and a quicker lock", async ({ page }) => {
  const admin = await staff();
  const saved = await admin.patch("/api/v1/admin/settings/signin", {
    data: { password_length: 16, lock_tries: 3, lock_minutes: 60, reset_link_lasts: "1h", session_lasts: "8h" },
  });
  expect(saved.status()).toBe(200);
  const added = await admin.post("/api/v1/admin/team", {
    data: { name: "Jules Carter", username: "jcarter", email: "jules@example.com", role: "staff" },
  });
  expect(added.status()).toBe(201);
  const temporary = ((await added.json()) as { temporary_password: string }).temporary_password;
  await admin.dispose();

  // Their first password is held to the length saved.
  await page.goto(at("/admin/sign-in"));
  await signIn(page, "jcarter", temporary);
  await expect(page.getByRole("heading", { level: 1, name: "Choose your password" })).toBeVisible();
  await page.getByLabel("New password").fill("copper-41-reed");
  await expect(page.getByText("At least 16 characters: 14 so far")).toBeVisible();
  const chosen = "meadow-copper-signal-48";
  await page.getByLabel("New password").fill(chosen);
  await expect(page.getByText("Strong")).toBeVisible();
  await page.getByLabel("Type it again").fill(chosen);
  await page.getByRole("button", { name: "Save and go on" }).click();
  await expect(page.getByRole("heading", { level: 1, name: home("Jules") })).toBeVisible();

  // Their session's cookie lasts as long as a session does now: eight hours.
  const [cookie] = (await page.context().cookies(at("/"))).filter((c) => c.name.endsWith("billcycle_admin"));
  const lasts = cookie!.expires - Date.now() / 1000;
  expect(lasts).toBeGreaterThan(8 * 3600 - 300);
  expect(lasts).toBeLessThanOrEqual(8 * 3600);

  // Signed out, three wrong passwords lock the account for an hour, as each answer says.
  await page.getByRole("button", { name: "Jules Carter" }).click();
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Staff sign-in" })).toBeVisible();
  for (let wrong = 1; wrong <= 2; wrong++) {
    await signIn(page, "jcarter", "not-their-password-at-all");
    await expect(page.getByRole("alert")).toContainText("That username and password do not match.");
    await expect(page.getByText("After 3 wrong tries in a row, the account is locked for an hour.")).toBeVisible();
  }
  await signIn(page, "jcarter", "not-their-password-at-all");
  await expect(page.getByRole("alert")).toContainText(
    "This account is locked for now. It was locked after 3 wrong passwords in a row.",
  );

  // A reset link works for the hour saved, which the page says.
  await page.goto(at("/admin/forgot"));
  await page.getByLabel("Username").fill("jcarter");
  await page.getByRole("button", { name: "Email me a reset link" }).click();
  await expect(page.getByText("It works once, within an hour.")).toBeVisible();
});
