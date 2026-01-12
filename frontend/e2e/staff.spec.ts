// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Browser, type Page } from "@playwright/test";

import { ADDRESS, ADMIN } from "./server";

// Staff signing in to admin, the lock that five wrong passwords set, a person added to the team choosing their first
// password, and a temporary password that works once. One server serves every test in both browsers
// (e2e/global-setup.ts), so each test adds the people it uses, under usernames no other test has, and nothing here
// depends on what another test did.

let made = 0;

// username is one no other test uses, in either browser, on a retry included: each runs in a worker of its own.
function username(what: string): string {
  made += 1;
  return `${what}-${test.info().project.name}-${test.info().workerIndex}-${made}`;
}

// asAdmin is the API as the first Admin, signed in with their own password.
async function asAdmin(): Promise<APIRequestContext> {
  const api = await request.newContext({ baseURL: ADDRESS });
  const signedIn = await api.post("/api/v1/admin/sessions", {
    data: { username: ADMIN.username, password: ADMIN.password },
  });
  expect(signedIn.status()).toBe(201);
  return api;
}

interface Person {
  username: string;
  temporary: string;
}

// addPerson adds somebody to the team as an Admin does, and returns the temporary password they were given.
async function addPerson(admin: APIRequestContext, what: string, name: string): Promise<Person> {
  const u = username(what);
  const added = await admin.post("/api/v1/admin/team", {
    data: { name, username: u, email: `${u}@example.com`, role: "staff" },
  });
  expect(added.status()).toBe(201);
  return { username: u, temporary: ((await added.json()) as { temporary_password: string }).temporary_password };
}

// firstSignIn signs somebody in with their temporary password, from a browser of their own, and chooses their own
// password when one is given.
async function firstSignIn(person: Person, chosen?: string): Promise<void> {
  const api = await request.newContext({ baseURL: ADDRESS });
  const signedIn = await api.post("/api/v1/admin/sessions", {
    data: { username: person.username, password: person.temporary },
  });
  expect(signedIn.status()).toBe(201);
  if (chosen) {
    expect((await api.put("/api/v1/admin/first-password", { data: { password: chosen } })).status()).toBe(200);
  }
  await api.dispose();
}

async function signIn(page: Page, user: string, password: string): Promise<void> {
  await page.getByLabel("Username").fill(user);
  await page.getByLabel("Password", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

// browserOf opens a browser of somebody else's beside the test's own, as the configuration's would be.
async function browserOf(browser: Browser): Promise<Page> {
  const context = await browser.newContext({ baseURL: ADDRESS, locale: "en-US" });
  return context.newPage();
}

// row is a person's row on Settings › Team, found by their username.
function row(page: Page, user: string) {
  return page.getByRole("listitem").filter({ has: page.getByText(user, { exact: true }) });
}

test("staff sign in, are brought back to the page they asked for, and sign out", async ({ page }) => {
  await page.goto("/admin/settings/team");
  await expect(page.getByRole("heading", { level: 1, name: "Staff sign-in" })).toBeVisible();
  await signIn(page, ADMIN.username, ADMIN.password);
  await expect(page).toHaveURL("/admin/settings/team");
  await expect(page.getByRole("heading", { level: 1, name: "Settings" })).toBeVisible();
  await expect(page).toHaveTitle("Team · BillCycle");

  await page.getByRole("button", { name: ADMIN.name }).click();
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Staff sign-in" })).toBeVisible();
  // The session is over on the server too: admin's pages send nobody to sign in.
  await page.goto("/admin/profile");
  await expect(page.getByRole("heading", { level: 1, name: "Staff sign-in" })).toBeVisible();
});

test("a wrong password says so, and the fifth in a row locks the account until an Admin unlocks it", async ({
  page,
  browser,
}) => {
  const person = await addPerson(await asAdmin(), "lock", "Sky Lock");
  const theirs = "harbor-lantern-quiet-62";
  await firstSignIn(person, theirs);

  await page.goto("/admin/sign-in");
  for (let wrong = 1; wrong <= 4; wrong++) {
    await signIn(page, person.username, "not-their-password-at-all");
    await expect(page.getByRole("alert")).toContainText("That username and password do not match.");
    await expect(page.getByLabel("Password", { exact: true })).toHaveValue("");
  }
  await signIn(page, person.username, "not-their-password-at-all");
  await expect(page.getByRole("alert")).toContainText("This account is locked for now.");
  await expect(page.getByRole("button", { name: "Sign in" })).toBeDisabled();

  // An Admin sees the lock on the team, and lifts it.
  const admin = await browserOf(browser);
  await admin.goto("/admin/settings/team");
  await signIn(admin, ADMIN.username, ADMIN.password);
  await expect(row(admin, person.username)).toContainText("Locked until");
  await row(admin, person.username).getByRole("button", { name: "Unlock" }).click();
  await expect(row(admin, person.username)).not.toContainText("Locked until");
  await admin.context().close();

  // Their own password signs them in again.
  await page.reload();
  await signIn(page, person.username, theirs);
  await expect(page.getByRole("heading", { level: 1, name: "Your profile" })).toBeVisible();
});

test("an Admin adds a person, who signs in with the temporary password and chooses their own", async ({
  page,
  browser,
}) => {
  await page.goto("/admin/settings/team");
  await signIn(page, ADMIN.username, ADMIN.password);
  await page.getByRole("button", { name: "Add a person" }).click();
  const adding = page.getByRole("dialog", { name: "Add a person" });
  const u = username("new");
  await adding.getByLabel("Name", { exact: true }).fill("Jules Carter");
  await adding.getByLabel("Username", { exact: true }).fill(u);
  await adding.getByLabel("Email", { exact: true }).fill(`${u}@example.com`);
  await adding.getByLabel("Role", { exact: true }).selectOption("billing");
  await adding.getByRole("button", { name: "Add and make a temporary password" }).click();

  // The temporary password is shown once, to be given in person.
  const shown = page.getByRole("dialog", { name: "Jules Carter's temporary password" });
  await expect(shown).toContainText(`Jules signs in as ${u} and chooses a new password.`);
  const temporary = (await shown.getByText(/^[a-z]+-[a-z]+-\d+-[a-z]+$/).textContent())?.trim() ?? "";
  await shown.getByRole("button", { name: "Done" }).click();
  await expect(shown).toBeHidden();
  await expect(row(page, u)).toContainText("has a temporary password to sign in with");

  // Their first sign-in, in a browser of their own.
  const them = await browserOf(browser);
  await them.goto("/admin/");
  await signIn(them, u, temporary);
  await expect(them).toHaveURL("/admin/password");
  await expect(them.getByRole("heading", { level: 1, name: "Choose your password" })).toBeVisible();
  await expect(them.getByText(`${ADMIN.name} set a temporary password for you.`)).toBeVisible();
  // Nothing else opens until they have chosen one.
  await them.goto("/admin/profile");
  await expect(them).toHaveURL("/admin/password");

  // The rules are ticked off as it is typed, the server's two included: the temporary password is not allowed.
  await them.getByLabel("New password").fill(temporary);
  await expect(them.getByText("Not allowed")).toBeVisible();
  const chosen = "meadow-copper-signal-48";
  await them.getByLabel("New password").fill(chosen);
  await expect(them.getByText("Strong")).toBeVisible();
  await them.getByLabel("Type it again").fill(chosen);
  await them.getByRole("button", { name: "Save and go on" }).click();
  await expect(them.getByRole("heading", { level: 1, name: "Your profile" })).toBeVisible();
  await them.context().close();

  // The team says they have signed in.
  await page.reload();
  await expect(row(page, u)).toContainText("last signed in today");
});

test("a temporary password works once: used again, the page says who can set a new one", async ({ page }) => {
  const person = await addPerson(await asAdmin(), "once", "Dana Once");
  // They sign in with it, and go without choosing a password.
  await firstSignIn(person);

  await page.goto("/admin/sign-in");
  await signIn(page, person.username, person.temporary);
  await expect(page.getByRole("heading", { level: 1, name: "This temporary password has expired" })).toBeVisible();
  await expect(
    page.getByText(`Ask ${ADMIN.name}, or another Admin, to set a new one in Settings › Team.`),
  ).toBeVisible();
  await page.getByRole("button", { name: "Back to sign-in" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Staff sign-in" })).toBeVisible();
});
