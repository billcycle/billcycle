// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type Page } from "@playwright/test";

import { ADDRESS, ADMIN } from "./server";

// Admin's home, where signing in lands, and the page somebody is shown at an address their role does not open. One
// server serves every test in both browsers (e2e/global-setup.ts). No test names the business, so its step on Home's
// setup list is always left to do; each test adds the people it uses, under usernames no other test has.

async function signIn(page: Page, user: string, password: string): Promise<void> {
  await page.getByLabel("Username").fill(user);
  await page.getByLabel("Password", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

// The rail drawn beside the page, rather than its copy in the phone's menu.
const rail = (page: Page) => page.locator(".bc-admin-rail");

test("signing in lands on Home, where an Admin sees what is left to set up", async ({ page }) => {
  await page.goto("/admin/sign-in");
  await signIn(page, ADMIN.username, ADMIN.password);
  await expect(page).toHaveURL("/admin/");
  await expect(page.getByRole("heading", { level: 1, name: "Welcome to BillCycle" })).toBeVisible();
  await expect(rail(page).getByRole("link", { name: "Home", exact: true })).toHaveAttribute("aria-current", "page");
  // The bar ends with the heading, as the drawing's does, where the tab says Home.
  await expect(page.getByRole("navigation", { name: "Breadcrumb" })).toHaveText("Welcome to BillCycle");
  await expect(page).toHaveTitle("Home · BillCycle");
  // Under Settings, which BillCycle this is; the business's name joins it once it has one, which no test gives.
  await expect(rail(page).locator(".bc-rail-foot p")).toHaveText(/^BillCycle \S+$/);
  // The colour mode is in the account menu, where admin has room for its three choices.
  await page.locator(".bc-acct").click();
  const colour = page.locator(".bc-acct-menu").getByRole("group", { name: "Colour" });
  await colour.getByRole("button", { name: "Dark" }).click();
  await expect(page.locator("html")).toHaveAttribute("data-bs-theme", "dark");

  await expect(page.getByRole("heading", { level: 2, name: "Set up BillCycle" })).toBeVisible();
  const step = (name: string) => page.locator(".list-group-item").filter({ hasText: name });
  // The setup gave an address to send from, and the server writes email to its log: mail is set up.
  await expect(step("Sending mail")).toContainText("From billing@example.com");
  await expect(step("Sending mail")).toContainText("Done");
  await expect(page.locator(".bc-kpi").first()).toContainText("$0.00");

  await step("Your business").getByRole("link", { name: "Fill in" }).click();
  await expect(page).toHaveURL("/admin/settings/general");
});

test("a role that does not open a page is told so, where it asked, and can go home or sign out", async ({ page }) => {
  // Somebody on Staff, which opens neither settings nor records, with a password of their own.
  const admin = await request.newContext({ baseURL: ADDRESS });
  expect(
    (
      await admin.post("/api/v1/admin/sessions", { data: { username: ADMIN.username, password: ADMIN.password } })
    ).status(),
  ).toBe(201);
  const username = `staff-${test.info().project.name}-${test.info().workerIndex}-${test.info().retry}`;
  const added = await admin.post("/api/v1/admin/team", {
    data: { name: "Jamie Cole", username, email: `${username}@example.com`, role: "staff" },
  });
  expect(added.status()).toBe(201);
  const temporary = ((await added.json()) as { temporary_password: string }).temporary_password;
  await admin.dispose();
  const password = "harbor-quill-orbit-48";
  const first = await request.newContext({ baseURL: ADDRESS });
  expect((await first.post("/api/v1/admin/sessions", { data: { username, password: temporary } })).status()).toBe(201);
  expect((await first.put("/api/v1/admin/first-password", { data: { password } })).status()).toBe(200);
  await first.dispose();

  await page.goto("/admin/settings/team");
  await signIn(page, username, password);
  await expect(page.getByRole("heading", { level: 1, name: "You can't open this page" })).toBeVisible();
  await expect(page).toHaveURL("/admin/settings/team");
  await expect(page.getByText("You're signed in as Jamie Cole.")).toContainText("Staff can see customers");

  // Home opens for every role, without the setup list, which only somebody who may finish it sees.
  await page.getByRole("link", { name: "Go to the home page" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Welcome to BillCycle" })).toBeVisible();
  await expect(page.getByRole("heading", { level: 2, name: "Set up BillCycle" })).toHaveCount(0);
  await expect(rail(page).getByRole("link", { name: "Settings" })).toHaveCount(0);

  await page.goto("/admin/emails");
  await expect(page.getByRole("heading", { level: 1, name: "You can't open this page" })).toBeVisible();
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page).toHaveURL("/admin/sign-in");
});
