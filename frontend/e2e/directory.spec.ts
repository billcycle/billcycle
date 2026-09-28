// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { buildCompany, startCompany, type Company } from "./company";
import { ADMIN, home, OWN_SERVERS } from "./server";
import { startWithAdmin, type Started } from "./start";

// Directory sign-in through the real server and a company's directory on this computer (e2e/company.ts): an Admin
// turns it on, tests it with a directory account and saves it, and its people sign in on the same form, with the role
// their group gives, which the profile, Team, Activity and Server say. Somebody in none of the groups is turned away,
// and a directory that stops answering is said to on the sign-in page and on Server. Turning the directory on changes
// how everybody signs in, so each test has a server to itself, on a port no other test running at once has, and a
// directory of its own.

let program: { program: string; remove: () => void } | undefined;
let server: Started | undefined;
let company: Company | undefined;

test.beforeAll(() => {
  // Built once for the worker's tests: a first build takes a while.
  test.setTimeout(180_000);
  program = buildCompany();
});

test.beforeEach(async () => {
  [server, company] = await Promise.all([
    startWithAdmin(OWN_SERVERS + test.info().parallelIndex),
    startCompany(program!.program),
  ]);
});

test.afterEach(async () => {
  await Promise.all([server?.stop(), company?.stop()]);
});

test.afterAll(() => {
  program?.remove();
});

// at is path on the test's own server.
function at(path: string): string {
  return `${server!.address}${path}`;
}

// group is the DN of the directory's group that gives role.
function group(role: string): string {
  const line = company!.settings.directory_groups.split("\n").find((l) => l.startsWith(`${role}: `));
  return line!.slice(role.length + 2);
}

async function signIn(page: Page, username: string, password: string): Promise<void> {
  await page.getByLabel("Username").fill(username);
  await page.getByLabel("Password", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

// dot is the side nav's dot beside a settings section.
const dot = (page: Page, section: string) =>
  page.locator(".bc-sidenav a").filter({ hasText: section }).locator(".bc-dot");

// health is a row of Settings › Server's Health, by its title.
const health = (page: Page, title: string) =>
  page.locator(".list-group-item").filter({ has: page.locator(".fw-semibold", { hasText: new RegExp(`^${title}$`) }) });

// directoryOn turns the directory on through the API, as the test's first Admin, signed in a moment ago.
async function directoryOn(): Promise<APIRequestContext> {
  const api = await request.newContext({ baseURL: server!.address });
  const signedIn = await api.post("/api/v1/admin/sessions", {
    data: { username: ADMIN.username, password: ADMIN.password },
  });
  expect(signedIn.status()).toBe(201);
  const saved = await api.patch("/api/v1/admin/settings/signin", { data: { directory: true, ...company!.settings } });
  expect(saved.status()).toBe(200);
  return api;
}

test("an Admin turns the directory on, tests it and saves it, and its people sign in with their group's role", async ({
  page,
}) => {
  const settings = company!.settings;
  await page.goto(at("/admin/settings/signin"));
  await signIn(page, ADMIN.username, ADMIN.password);
  await expect(page).toHaveURL(at("/admin/settings/signin"));
  // Off, Staff sign-in has no dot.
  await expect(dot(page, "Staff sign-in")).toHaveCount(0);

  await page.getByLabel("Use the directory").check();
  await page.getByLabel("Server", { exact: true }).fill(settings.directory_servers);
  await page.getByLabel("Choose the authority's certificate, in PEM").setInputFiles({
    name: "company.pem",
    mimeType: "application/x-pem-file",
    buffer: Buffer.from(settings.directory_ca),
  });
  await page.getByLabel("Bind DN").fill(settings.bind_dn);
  await page.getByPlaceholder("Bind password").fill(settings.bind_password);
  await page.getByLabel("Base DN").fill(settings.base_dn);
  await page.getByRole("button", { name: "Add a group" }).click();
  await page.getByLabel("Group DN").fill(group("admin"));
  await page.getByLabel("Role for billcycle-admins").selectOption({ label: "Admin" });

  // Tested with Farah's directory account, before anything is saved.
  const trying = page.locator('[data-test="directory-try"]');
  await trying.getByLabel("Your directory username").fill("farah");
  await trying.getByLabel("Password").fill(company!.password);
  await page.getByRole("button", { name: "Test with my account" }).click();
  const tested = page.locator('[data-test="directory-test"]');
  await expect(tested).toContainText(/The directory answered in (\d+ ms|under 1 ms), from 127\.0\.0\.1\./);
  await expect(tested).toContainText(
    "Found Farah Nasser (farah, farah@example.net) in billcycle-admins, so you would sign in as an Admin.",
  );

  // Saving asks the directory first, and says which server answered; Staff sign-in has a dot from then on.
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("Saved: the directory answered from 127.0.0.1.")).toBeVisible();
  await expect(dot(page, "Staff sign-in")).toHaveClass(/\bok\b/);

  // Farah signs in on the same form, and joins the team as an Admin.
  await page.locator(".bc-acct").click();
  await page.locator(".bc-acct-menu").getByRole("button", { name: "Sign out" }).click();
  await expect(page).toHaveURL(at("/admin/sign-in"));
  await signIn(page, "farah", company!.password);
  await expect(page.getByRole("heading", { level: 1, name: home("Farah") })).toBeVisible();

  await page.goto(at("/admin/profile"));
  await expect(page.getByText("Signed in with the directory")).toBeVisible();
  await expect(page.getByText("Directory account")).toBeVisible();
  await expect(page.getByText("Your role comes from the directory group billcycle-admins,")).toBeVisible();
  await expect(page.getByText("Your password is managed by the directory.")).toBeVisible();

  await page.goto(at("/admin/settings/team"));
  const farah = page.locator(".list-group-item").filter({ hasText: "Farah Nasser" });
  await expect(farah).toContainText("Directory");
  await expect(farah).toContainText("from the directory group billcycle-admins");

  // Activity says she joined from the directory, and that she signed in with it.
  await page.goto(at("/admin/activity"));
  const entries = page.locator(".list-group-item-action");
  await expect(entries.filter({ hasText: "Farah Nasser joined the team from the directory" })).toHaveCount(1);
  await entries.filter({ hasText: "Farah Nasser signed in" }).first().getByRole("link").click();
  await expect(page.getByRole("dialog").locator("dl")).toContainText("127.0.0.1 · signed in with the directory");

  // Server says which server answered, and how soon.
  await page.goto(at("/admin/settings/server"));
  await expect(health(page, "Directory")).toContainText(/127\.0\.0\.1 answered in (\d+ ms|under 1 ms)\.\s*Running/);
});

test("somebody in none of the groups is turned away, and a directory that stops answering is said to", async ({
  page,
}) => {
  await directoryOn();

  await page.goto(at("/admin/sign-in"));
  await signIn(page, "gustav", company!.password);
  await expect(page.getByRole("alert")).toContainText(
    "Your directory account is in no group that can use BillCycle. Ask an Admin.",
  );

  await company!.stop();
  await signIn(page, "kwame", company!.password);
  await expect(page.getByRole("alert")).toContainText("The directory is not answering. Try again in a while.");

  // A local Admin still gets in, and Server says the directory is failing, as the side nav does.
  await signIn(page, ADMIN.username, ADMIN.password);
  await expect(page.getByRole("heading", { level: 1, name: home(ADMIN.name.split(" ")[0]!) })).toBeVisible();
  await page.goto(at("/admin/settings/server"));
  await expect(health(page, "Directory")).toContainText(/127\.0\.0\.1 is not answering: .+\.\s*Failing/);
  await expect(dot(page, "Staff sign-in")).toHaveClass(/\bdanger\b/);
  await expect(dot(page, "Server")).toHaveClass(/\bdanger\b/);

  await page.goto(at("/admin/activity"));
  await expect(
    page
      .locator(".list-group-item-action")
      .filter({ hasText: "turned away Gustav Lind, who is in none of the directory groups that give a role" }),
  ).toHaveCount(1);
});
