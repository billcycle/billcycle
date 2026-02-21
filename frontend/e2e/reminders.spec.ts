// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { ADDRESS, ADMIN } from "./server";

// Reminders through the real server: when they go, set on Settings › Late fees, which stays set; and a customer left out
// of them, which their form, their page and the invoice editor say, and an invoice left out on its own. One server
// serves every test in both browsers (e2e/global-setup.ts), and these settings are one per install, so each browser
// saves a setting of its own, first put back to its default where a try before this one left it saved: Chromium how
// long before the due date the reminder goes, Firefox the last day after it. Neither turns off the reminder before the
// due date, which the customer form's help starts with; the days after it are whatever they are at the time.

// Each browser's own setting: the default it starts from, put back by name, and how the page changes it and shows it.
const OWN = {
  chromium: {
    reset: { remind_before_days: 3 },
    change: (page: Page) =>
      page.getByRole("combobox", { name: "How long before" }).selectOption({ label: "7 days before" }),
    changed: (page: Page) => expect(page.getByRole("combobox", { name: "How long before" })).toHaveValue("7"),
    words: "days before the due date for reminders",
  },
  firefox: {
    reset: { remind_after: "3,7,14" },
    change: (page: Page) => page.getByRole("textbox", { name: "Reminder after the due date 3" }).fill("30"),
    changed: (page: Page) =>
      expect(page.getByRole("textbox", { name: "Reminder after the due date 3" })).toHaveValue("30"),
    words: "days after the due date for reminders",
  },
} as const;

function own(): (typeof OWN)[keyof typeof OWN] {
  return OWN[test.info().project.name as keyof typeof OWN];
}

// mine is a name no other test uses, in either browser, on a retry included.
function mine(what: string): string {
  return `${what} ${test.info().project.name} ${test.info().workerIndex} ${test.info().retry}`;
}

async function asAdmin(): Promise<APIRequestContext> {
  const api = await request.newContext({ baseURL: ADDRESS });
  expect(
    (
      await api.post("/api/v1/admin/sessions", { data: { username: ADMIN.username, password: ADMIN.password } })
    ).status(),
  ).toBe(201);
  return api;
}

async function signIn(page: Page): Promise<void> {
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

const toast = (page: Page, text: string) => page.locator(".toast").filter({ hasText: text });
// fact is what a customer's details say beside a title.
const fact = (page: Page, title: string) =>
  page.locator("dt").filter({ hasText: title }).locator("xpath=following-sibling::dd[1]");

test("staff set when reminders go on Settings › Late fees, and it stays set", async ({ page }) => {
  const mine = own();
  const api = await asAdmin();
  expect((await api.patch("/api/v1/admin/settings/late-fees", { data: mine.reset })).status()).toBe(200);
  await api.dispose();

  await page.goto("/admin/settings/late-fees");
  await signIn(page);
  await expect(page.getByRole("heading", { level: 2, name: "Late fees" })).toBeVisible();
  await expect(page).toHaveTitle("Late fees · BillCycle");
  await expect(
    page.getByRole("navigation", { name: "Settings" }).getByRole("link", { name: "Late fees" }),
  ).toHaveAttribute("aria-current", "page");
  await expect(page.getByRole("switch", { name: "Remind before it is due" })).toBeChecked();

  await mine.change(page);
  await expect(page.locator(".bc-savebar")).toContainText("1 unsaved change");
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(toast(page, "Saved.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Save changes" })).toBeDisabled();
  await page.reload();
  await mine.changed(page);

  // Activity has the change, found by the section it is in, whose name it keeps: the other tests' entries fill more than
  // a page.
  await page.goto("/admin/activity");
  await page.getByRole("searchbox", { name: "Find in activity" }).fill("late_fees");
  await expect(page).toHaveURL(/q=/);
  await expect(
    page
      .locator(".list-group-item-action")
      .filter({ hasText: `${ADMIN.name} changed the ${mine.words}` })
      .first(),
  ).toBeVisible();
});

test("a customer left out of reminders leaves out their invoices, and an invoice can be left out alone", async ({
  page,
}) => {
  const name = mine("Osprey Marine");
  const api = await asAdmin();
  const added = await api.post("/api/v1/admin/customers", {
    data: { name, email: `${mine("billing").replaceAll(" ", "-")}@osprey.example` },
  });
  expect(added.status()).toBe(201);
  const { slug } = (await added.json()) as { slug: string };

  // Left out on their form, which says when reminders go as the settings stand.
  await page.goto(`/admin/customers/${slug}/edit`);
  await signIn(page);
  const theirs = page.getByRole("switch", { name: "Send payment reminders" });
  await expect(theirs).toBeChecked();
  await expect(
    page.getByText(/^Before the due date, and .+ days? after it, as Settings › Late fees sets them\.$/),
  ).toBeVisible();
  await expect(page.getByRole("link", { name: "Settings › Late fees" })).toHaveAttribute(
    "href",
    "/admin/settings/late-fees",
  );
  await theirs.uncheck();
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByRole("status")).toContainText(`Saved ${name}.`);
  await expect(fact(page, "Reminders")).toHaveText("Off");
  await expect(page.locator(".bc-tl")).toContainText(`${ADMIN.name} changed the reminders`);

  // Their new invoice is left out with them, and says so.
  await page.goto(`/admin/invoices/new?customer=${slug}`);
  const its = page.getByRole("switch", { name: "Send reminders" });
  await expect(its).not.toBeChecked();
  await expect(its).toBeDisabled();
  await expect(page.getByText(`${name} is left out of reminders, on their page.`)).toBeVisible();

  // Put back in, their invoices are reminded, unless one is left out on its own, which its draft keeps.
  await page.goto(`/admin/customers/${slug}/edit`);
  await theirs.check();
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByRole("status")).toContainText(`Saved ${name}.`);
  await expect(fact(page, "Reminders")).toHaveText("On");
  await page.goto(`/admin/invoices/new?customer=${slug}`);
  await expect(its).toBeChecked();
  await expect(its).toBeEnabled();
  await expect(page.getByText(`As set for ${name}.`)).toBeVisible();
  await its.uncheck();
  await page.getByRole("button", { name: "Save draft" }).click();
  await expect(page).toHaveURL(/\/admin\/invoices\/drafts\/\d+$/);
  await page.reload();
  await expect(its).not.toBeChecked();
  await expect(its).toBeEnabled();

  const draft = new URL(page.url()).pathname.replace(/^\/admin/, "");
  expect((await api.delete(`/api/v1/admin${draft}`)).status()).toBe(204);
  await api.dispose();
});
