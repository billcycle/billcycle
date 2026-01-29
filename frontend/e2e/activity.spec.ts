// SPDX-License-Identifier: Apache-2.0
import { readFile } from "node:fs/promises";

import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { ADDRESS, ADMIN } from "./server";

// Activity as staff read it: what they did today, found by its words, filtered by who and what, an entry opened beside
// the list with each value before and after, an entry about a customer leading to the customer and back, and the CSV.
// One server serves every test in both browsers (e2e/global-setup.ts), and other tests add to the trail as this one
// reads it, so what it looks for is its own: a person and a customer under names no other test uses.

// mine is a name no other test uses, in either browser, on a retry included.
function mine(what: string): string {
  return `${what} ${test.info().project.name} ${test.info().workerIndex} ${test.info().retry}`;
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

async function signIn(page: Page): Promise<void> {
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

test("staff find what was done, open it, follow it to the customer and back, and export it", async ({ page }) => {
  // Somebody added to the team and given another role, and a customer added: three entries of the Admin's own.
  const person = mine("Avery Lindqvist");
  const customer = mine("Thornbury Glass Works");
  const admin = await asAdmin();
  const username = person.toLowerCase().replaceAll(" ", "-");
  const added = await admin.post("/api/v1/admin/team", {
    data: { name: person, username, email: `${username}@example.com`, role: "staff" },
  });
  expect(added.status()).toBe(201);
  const { id } = ((await added.json()) as { member: { id: number } }).member;
  expect((await admin.patch(`/api/v1/admin/team/${id}`, { data: { role: "billing" } })).status()).toBe(200);
  const made = await admin.post("/api/v1/admin/customers", {
    data: { name: customer, email: `${username}@thornbury.example` },
  });
  expect(made.status()).toBe(201);
  const { slug } = (await made.json()) as { slug: string };
  await admin.dispose();

  await page.goto("/admin/activity");
  await signIn(page);
  await expect(page.getByRole("heading", { level: 1, name: "Activity" })).toBeVisible();
  await expect(page).toHaveTitle("Activity · BillCycle");
  await expect(page.locator(".bc-admin-rail").getByRole("link", { name: "Activity", exact: true })).toHaveAttribute(
    "aria-current",
    "page",
  );
  await expect(page.locator(".list-group-item.bg-body-tertiary").first()).toHaveText("Today");

  // Found by its words, in the page's address, and said over the list.
  await page.getByRole("searchbox", { name: "Find in activity" }).fill(person);
  await expect(page).toHaveURL(/q=/);
  await expect(page.getByText(`2 entries with “${person}” in the last 30 days`)).toBeVisible();
  const entries = page.locator(".list-group-item-action");
  await expect(entries).toHaveCount(2);
  await expect(entries.nth(0)).toContainText(`${ADMIN.name} changed ${person}’s role from Staff to Billing`);
  await expect(entries.nth(1)).toContainText(`${ADMIN.name} added ${person} to the team`);
  await expect(entries.nth(1)).toContainText("As Staff");

  // Who and What narrow it, and Clear lets it all back.
  await page.getByLabel("Who").selectOption({ label: ADMIN.name });
  await page.getByLabel("What").selectOption({ label: "Settings" });
  await expect(
    page.getByText(`2 entries by ${ADMIN.name} in settings with “${person}” in the last 30 days`),
  ).toBeVisible();

  // The role change opens beside the list, with the role before and after, and Escape closes it.
  await entries.nth(0).getByRole("link").click();
  const opened = page.getByRole("dialog");
  await expect(opened.getByRole("heading", { name: `Changed ${person}’s role from Staff to Billing` })).toBeVisible();
  await expect(opened.locator("dl")).toContainText(`${ADMIN.name} · Admin`);
  await expect(opened.getByRole("link", { name: "Settings › Team" })).toHaveAttribute("href", "/admin/settings/team");
  await expect(opened.locator("table tbody tr")).toHaveText(["RoleStaffBilling"]);
  await expect(opened).toContainText("Entries cannot be edited or deleted, by anyone.");
  await expect(page).toHaveURL(/entry=\d+/);
  // Escape is the panel's once it has opened and taken the focus, as it is for somebody who reads it first.
  await expect(opened).toHaveClass(/\bshow\b/);
  await page.keyboard.press("Escape");
  await expect(opened).toBeHidden();
  await expect(page).not.toHaveURL(/entry=/);

  // An entry about a customer leads to them, and their Notes lead back to everything about them.
  await page.getByRole("link", { name: "Clear" }).click();
  await expect(page).toHaveURL("/admin/activity");
  await page.getByRole("searchbox", { name: "Find in activity" }).fill(customer);
  await page
    .locator(".list-group-item-action")
    .filter({ hasText: `added ${customer}` })
    .click();
  await expect(page).toHaveURL(`/admin/customers/${slug}`);
  await page.getByRole("link", { name: "Notes", exact: true }).click();
  await page.getByRole("link", { name: "All activity" }).click();
  await expect(page).toHaveURL(`/admin/activity?customer=${slug}&when=any`);
  await expect(page.getByText(`1 entry about ${customer}`)).toBeVisible();

  // The CSV has what the filters choose, in the page's words.
  const downloading = page.waitForEvent("download");
  await page.getByRole("button", { name: "Export CSV" }).click();
  const file = await downloading;
  expect(file.suggestedFilename()).toMatch(/^activity-\d{4}-\d{2}-\d{2}\.csv$/);
  const lines = (await readFile((await file.path())!, "utf8")).split("\r\n");
  expect(lines[0]).toBe('\uFEFF"Day","Time","Who","What","Detail","Area","From"');
  expect(lines).toHaveLength(3);
  expect(lines[1]).toContain(`"${ADMIN.name}","Added ${customer}","","Customers"`);
});
