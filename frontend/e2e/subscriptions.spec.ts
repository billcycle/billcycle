// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { ADDRESS, ADMIN } from "./server";

// Subscriptions as staff set them up: one made from a customer's Subscriptions tab, its next three runs worked out as
// it is filled in, scheduled; its page saying when it starts; its price changed, which its history says; found on the
// list and opened from it; and listed on the customer's page with what each invoice does. One server serves every test
// in both browsers (e2e/global-setup.ts), so the customer is the test's own: named for the browser, the worker, the try
// and the repeat, and called what no other spec's customer is.

async function signIn(page: Page): Promise<void> {
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

// asAdmin is the API, signed in as the Admin the setup made.
async function asAdmin(): Promise<APIRequestContext> {
  const api = await request.newContext({ baseURL: ADDRESS });
  expect(
    (
      await api.post("/api/v1/admin/sessions", { data: { username: ADMIN.username, password: ADMIN.password } })
    ).status(),
  ).toBe(201);
  return api;
}

// firstOf is the first of the month so many months after a day's, both written YYYY-MM-DD.
function firstOf(day: string, months: number): string {
  const [year, month] = day.split("-").map(Number);
  return new Date(Date.UTC(year!, month! - 1 + months, 1)).toISOString().slice(0, 10);
}

// longDay is a day as the pages write it in full, as January 1, 2027.
const longDay = (day: string) =>
  new Date(`${day}T12:00:00Z`).toLocaleDateString("en-US", {
    month: "long",
    day: "numeric",
    year: "numeric",
    timeZone: "UTC",
  });

const toast = (page: Page, text: string) => page.locator(".toast").filter({ hasText: text });
const card = (page: Page, title: string) =>
  page.locator(".card").filter({ has: page.getByRole("heading", { name: title, exact: true }) });

test("staff set up a subscription from a customer's page, change its price and find it on the list", async ({
  page,
}) => {
  const api = await asAdmin();
  const info = test.info();
  const name = `Lakeside Kennels ${info.project.name} ${info.workerIndex} ${info.retry} ${info.repeatEachIndex}`;
  const email = `${name.replaceAll(" ", "-").toLowerCase()}@example.com`;
  const added = await api.post("/api/v1/admin/customers", { data: { name, contact: "Nora Quill", email } });
  expect(added.status()).toBe(201);
  const slug = ((await added.json()) as { slug: string }).slug;
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  // A new subscription starts on the first of next month, and runs on that day of each month after it.
  const runs = [1, 2, 3].map((months) => firstOf(today, months));

  // The customer's tab says they have none, and its New subscription chooses them.
  await page.goto(`/admin/customers/${slug}/subscriptions`);
  await signIn(page);
  const theirs = card(page, "Subscriptions");
  await expect(theirs.getByRole("heading", { name: "No subscriptions", exact: true })).toBeVisible();
  await theirs.getByRole("link", { name: "New subscription" }).click();
  await expect(page).toHaveURL(`/admin/subscriptions/new?customer=${slug}`);
  await expect(page.getByRole("heading", { level: 1, name: "New subscription" })).toBeVisible();
  await expect(page.getByRole("combobox", { name: "Customer", exact: true })).toHaveValue(slug);

  // Filled in, its next three runs are worked out: each emailed to the customer's contact.
  await page.getByLabel("Name", { exact: true }).fill("Boarding software");
  await page.getByRole("textbox", { name: "Item" }).fill("Boarding software, {month} {year}");
  await page.getByRole("textbox", { name: "Rate" }).fill("79");
  await expect(card(page, "What each invoice bills")).toContainText(/Each invoice\s*\$79\.00/);
  const three = card(page, "The next three").getByRole("listitem");
  await expect(three).toHaveCount(3);
  for (const [i, day] of runs.entries()) {
    await expect(three.nth(i)).toContainText(longDay(day));
    await expect(three.nth(i)).toContainText("Emailed to Nora Quill, due");
    await expect(three.nth(i)).toContainText("$79.00");
  }
  await expect(page.getByText(`Issued and emailed to ${email} on the day.`)).toBeVisible();

  // Scheduled, its page says when it starts and what the first run makes.
  await page.getByRole("button", { name: "Save and schedule" }).click();
  await expect(toast(page, "Subscription scheduled")).toBeVisible();
  await expect(page).toHaveURL(/\/admin\/subscriptions\/\d+$/);
  const address = new URL(page.url()).pathname;
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Boarding software");
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Scheduled");
  await expect(page.locator(".alert-info")).toContainText(
    `Starts ${longDay(runs[0]!)}. Its first invoice is emailed to pay.`,
  );
  await expect(card(page, "What happens next")).toContainText("First run");
  await expect(card(page, "What happens next")).toContainText(longDay(runs[0]!));
  await expect(card(page, "Details")).toContainText("Month, on the 1st");
  await expect(card(page, "History")).toContainText(`${ADMIN.name} started it, $79.00 a month`);

  // Its price changed, the change is on its page and in its history.
  await card(page, "Details").getByRole("link", { name: "Edit" }).click();
  await expect(page).toHaveURL(`${address}/edit`);
  await expect(page.getByRole("textbox", { name: "Rate" })).toHaveValue("79.00");
  await page.getByRole("textbox", { name: "Rate" }).fill("85");
  await expect(card(page, "What each invoice bills")).toContainText(/Each invoice\s*\$85\.00/);
  await expect(card(page, "When changes apply")).toContainText("Changes apply from the next run");
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(toast(page, "Subscription saved")).toBeVisible();
  await expect(page).toHaveURL(address);
  await expect(page.getByText(`${name} · $85.00 a month · emailed to pay`)).toBeVisible();
  await expect(card(page, "History")).toContainText(`${ADMIN.name} changed it, from $79.00 to $85.00 a month`);

  // Found on the list by its customer, and opened from it.
  await page.getByRole("link", { name: "Subscriptions", exact: true }).first().click();
  await expect(page.getByRole("heading", { level: 1, name: "Subscriptions" })).toBeVisible();
  await page.getByRole("searchbox", { name: "Find a customer or a service" }).fill(name);
  await expect(page).toHaveURL(/q=/);
  const row = page.getByRole("row").filter({ hasText: name });
  await expect(row).toHaveCount(1);
  await expect(row).toContainText("Boarding software");
  await expect(row).toContainText("Every month, on the 1st");
  await expect(row).toContainText("$85.00");
  await expect(row).toContainText("Scheduled");
  await row.getByRole("link", { name }).click();
  await expect(page).toHaveURL(address);

  // The customer's tab lists it, with what each invoice does, and opens it.
  await page.goto(`/admin/customers/${slug}/subscriptions`);
  await expect(theirs).toContainText("Boarding software");
  await expect(theirs).toContainText("$85.00 a month, on the 1st");
  await expect(theirs).toContainText(`Each invoice emailed to ${email}`);
  await theirs.getByRole("link", { name: "Open: Boarding software" }).click();
  await expect(page).toHaveURL(address);
});
