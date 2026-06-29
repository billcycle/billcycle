// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { ADDRESS, ADMIN } from "./server";

// Autopay through the real server: its rules, set on Settings › Autopay & retries, which stay set. One server serves
// every test in both browsers (e2e/global-setup.ts), and these settings are one per install, so each browser saves a
// setting of its own, first put back to its default where a try before this one left it saved: Chromium adds a try to
// the days a declined charge is tried again, and Firefox reminds a card's customer sooner. The server is a development
// one, which takes payments through its stand-in, so the page has no warning that autopay charges nobody.

// Each browser's own setting: the default it starts from, put back by name, and how the page changes it and shows it.
const OWN = {
  chromium: {
    reset: { retry_days: "3,7,14" },
    change: async (page: Page) => {
      await page.getByRole("button", { name: "Add a try" }).click();
      await expect(page.getByRole("textbox", { name: "Retry 4" })).toBeFocused();
      await page.getByRole("textbox", { name: "Retry 4" }).fill("21");
      // The days worked out under it move with it: five tries in all.
      await expect(page.getByText("Days after the first try: 5 tries in all.")).toBeVisible();
      await expect(row(page, "As it plays out").locator(".badge")).toHaveCount(5);
    },
    changed: (page: Page) => expect(page.getByRole("textbox", { name: "Retry 4" })).toHaveValue("21"),
    words: "days a declined charge is tried again",
  },
  firefox: {
    reset: { expiry_reminder: 30 },
    change: (page: Page) =>
      page.getByRole("combobox", { name: "When to remind" }).selectOption({ label: "60 days before" }),
    changed: (page: Page) => expect(page.getByRole("combobox", { name: "When to remind" })).toHaveValue("60"),
    words: "reminder before a card expires",
  },
} as const;

function own(): (typeof OWN)[keyof typeof OWN] {
  return OWN[test.info().project.name as keyof typeof OWN];
}

// row is a setting's row, by its title.
const row = (page: Page, title: string) =>
  page.locator(".bc-set").filter({ has: page.getByRole("heading", { level: 3, name: title, exact: true }) });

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

const toast = (page: Page, text: string | RegExp) => page.locator(".toast").filter({ hasText: text });

test("staff set how autopay charges on Settings › Autopay & retries, and it stays set", async ({ page }) => {
  const mine = own();
  const api = await asAdmin();
  expect((await api.patch("/api/v1/admin/settings/autopay", { data: mine.reset })).status()).toBe(200);
  await api.dispose();

  await page.goto("/admin/settings/autopay");
  await signIn(page);
  await expect(page.getByRole("heading", { level: 2, name: "Autopay & retries" })).toBeVisible();
  await expect(page).toHaveTitle("Autopay & retries · BillCycle");
  await expect(
    page.getByRole("navigation", { name: "Settings" }).getByRole("link", { name: "Autopay & retries" }),
  ).toHaveAttribute("aria-current", "page");
  await expect(page.getByText("Neither Stripe nor PayPal is connected")).toHaveCount(0);
  await expect(page.getByRole("switch", { name: "Let staff turn on autopay with a support code" })).toBeChecked();
  // BillCycle's own words name the business, which the server the tests share may not have been given yet, and a PayPal
  // account, which the development server's stand-in for PayPal can save.
  await expect(page.getByRole("textbox", { name: "Autopay agreement" })).toHaveValue(
    /^You let .* charge this card(, bank account)? or PayPal account for each of your subscription invoices/,
  );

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
  await page.getByRole("searchbox", { name: "Find in activity" }).fill("autopay");
  await expect(page).toHaveURL(/q=/);
  const entry = page
    .locator(".list-group-item-action")
    .filter({ hasText: `${ADMIN.name} changed the ${mine.words}` })
    .first();
  await expect(entry).toBeVisible();
  // It opens beside the list, leading to the page it was made on.
  await entry.getByRole("link").first().click();
  await expect(page.getByRole("dialog").getByRole("link", { name: "Settings › Autopay & retries" })).toHaveAttribute(
    "href",
    "/admin/settings/autopay",
  );
});
