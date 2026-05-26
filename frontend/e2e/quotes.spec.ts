// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { ADMIN, OWN_SERVERS } from "./server";
import { startWithAdmin, type Started } from "./start";

// Quotes through the real server: one written on New quote with a line billed once and one billed every month, which
// takes its number as it is first saved; found on the list and opened from there; copied into a new quote, which takes
// the next number; and deleted, which leaves its number unused. Quotes are numbered by a count of their own, from the
// first, so the test has a server to itself, with its first Admin, on a port no other test running at once has.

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

// staff is the admin API of the test's own server, signed in as its first Admin.
async function staff(): Promise<APIRequestContext> {
  const api = await request.newContext({ baseURL: server!.address });
  const signedIn = await api.post("/api/v1/admin/sessions", {
    data: { username: ADMIN.username, password: ADMIN.password },
  });
  expect(signedIn.status()).toBe(201);
  return api;
}

async function signIn(page: Page): Promise<void> {
  await page.goto(at("/admin"));
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Staff sign-in" })).toHaveCount(0);
}

const toast = (page: Page, text: string | RegExp) => page.locator(".toast").filter({ hasText: text });

// nextNumber is the number the next quote saved takes.
async function nextNumber(api: APIRequestContext): Promise<string> {
  const choices = await api.get("/api/v1/admin/quotes/choices");
  expect(choices.status()).toBe(200);
  return ((await choices.json()) as { next_number: string }).next_number;
}

test("a quote with lines billed once and every month is numbered as it is saved, listed, copied and deleted", async ({
  page,
}) => {
  const api = await staff();
  const added = await api.post("/api/v1/admin/customers", {
    data: { name: "Kestrel Law", email: `kestrel-${test.info().project.name}@quotes.example` },
  });
  expect(added.status()).toBe(201);
  const { slug } = (await added.json()) as { slug: string };
  const first = await nextNumber(api);
  expect(first).toMatch(/^QUO-\d{4}-0001$/);
  const year = first.split("-")[1];
  const second = `QUO-${year}-0002`;
  const title = "Website and hosting";

  // New quote, for the customer: a line billed once, typed on the line it starts with, and one billed every month.
  await signIn(page);
  await page.goto(at(`/admin/quotes/new?customer=${slug}`));
  await expect(page.getByText(`It takes the number ${first} when saved.`)).toBeVisible();
  await expect(page.getByRole("combobox", { name: "Customer", exact: true })).toHaveValue(slug);
  await page.getByRole("textbox", { name: "Title" }).fill(title);
  const items = page.getByRole("textbox", { name: "Item" });
  const rates = page.getByRole("textbox", { name: "Rate" });
  const billed = page.getByRole("combobox", { name: "Billed" });
  await expect(items).toHaveCount(1);
  await items.first().fill("Website build");
  await rates.first().fill("3600");
  await page.getByRole("button", { name: "Add a line" }).click();
  await page.getByRole("button", { name: "Blank line" }).click();
  await expect(items).toHaveCount(2);
  await items.nth(1).fill("Hosting");
  await rates.nth(1).fill("150");
  await billed.nth(1).selectOption({ label: "Every month" });
  const totals = page.locator(".bc-admin-totals");
  await expect(totals).toContainText("One-time total$3,600.00");
  await expect(totals).toContainText("Then every month$150.00");

  // Saved, it takes its number, and is a draft at an address of its own.
  await page.getByRole("button", { name: "Save draft" }).click();
  await expect(toast(page, "Draft saved.")).toBeVisible();
  await expect(page).toHaveURL(at(`/admin/quotes/${first}/edit`));
  await expect(page.getByRole("heading", { level: 1, name: first })).toBeVisible();
  await expect(page.locator(".bc-head .bc-sub")).toHaveText(`Kestrel Law · ${title}`);

  // On the list, with what it comes to once and every month, and opened from there.
  await page
    .locator(".bc-admin-rail")
    .getByRole("link", { name: /^Quotes/ })
    .click();
  await expect(page.getByRole("heading", { level: 1, name: "Quotes" })).toBeVisible();
  const row = page.locator("tbody tr").filter({ hasText: first });
  await expect(row).toContainText(title);
  await expect(row).toContainText("Kestrel Law");
  await expect(row).toContainText("$3,600.00");
  await expect(row).toContainText("$150.00");
  await expect(row).toContainText("Draft");
  await row.getByRole("link", { name: first }).click();
  await expect(page).toHaveURL(at(`/admin/quotes/${first}/edit`));
  await expect(items).toHaveCount(2);

  // Copied into a new quote, which is filled in from it and takes the next number when it is saved.
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("link", { name: "Copy into a new quote" }).click();
  await expect(page).toHaveURL(at(`/admin/quotes/new?from=${first}`));
  await expect(page.getByText(`It takes the number ${second} when saved.`)).toBeVisible();
  await expect(page.getByRole("textbox", { name: "Title" })).toHaveValue(title);
  await expect(items).toHaveCount(2);
  await expect(items.nth(0)).toHaveValue("Website build");
  await expect(items.nth(1)).toHaveValue("Hosting");
  await expect(billed.nth(1)).toHaveValue("true");
  await expect(totals).toContainText("Then every month$150.00");
  await page.getByRole("button", { name: "Save draft" }).click();
  // The first save's word may still be showing beside this one's.
  await expect(toast(page, "Draft saved.").last()).toBeVisible();
  await expect(page).toHaveURL(at(`/admin/quotes/${second}/edit`));

  // The first deleted, after its number is asked about: the list has the copy alone, and the first's number is not
  // given again.
  await page.goto(at(`/admin/quotes/${first}/edit`));
  await expect(items).toHaveCount(2);
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Delete draft" }).click();
  const confirm = page.locator(".modal.show");
  await expect(confirm.getByRole("heading", { name: `Delete ${first}?` })).toBeVisible();
  await confirm.getByRole("button", { name: "Delete draft" }).click();
  await expect(toast(page, `Deleted ${first}.`)).toBeVisible();
  await expect(page).toHaveURL(at("/admin/quotes"));
  await expect(page.locator("tbody tr").filter({ hasText: second })).toHaveCount(1);
  await expect(page.locator("tbody tr").filter({ hasText: first })).toHaveCount(0);
  expect(await nextNumber(api)).toBe(`QUO-${year}-0003`);
  expect((await api.get(`/api/v1/admin/quotes/${first}`)).status()).toBe(404);
  await api.dispose();
});
