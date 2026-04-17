// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { ADDRESS, ADMIN } from "./server";

// A draft invoice through the real server: begun from its customer's page, with a product's line, a line typed by hand
// and a discount, the state's sales tax worked out in the totals as the lines are typed, previewed as the customer will
// read it, saved at an address of its own, found on the list's Drafts and the customer's Invoices, changed, and deleted,
// with the customer's timeline and Activity saying each. One server serves every test in both browsers
// (e2e/global-setup.ts), so each browser bills a customer of its own, in a state of its own, from a product of its own.
// The one setting saved, tax by location, is saved alike by every test that needs it.

// Each browser's own state, at its rate, and what the draft's lines come to there: $620.00 taxed and $150.00 not, less
// 10%, which takes $62.00 off what is taxed, so the tax is on $558.00; then the second line at 3 rather than 2.
const OWN = {
  chromium: { code: "ME", state: "Maine", rate: "5.5", tax: "$30.69", total: "$723.69", changed: "$791.19" },
  firefox: { code: "RI", state: "Rhode Island", rate: "7", tax: "$39.06", total: "$732.06", changed: "$799.56" },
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

// ready lists this browser's state at its rate, where a try before this one may have left it listed at another, and adds
// the customer there and the product the draft bills, returning the customer's address.
async function ready(customer: string, product: string, sku: string): Promise<string> {
  const { code, rate } = own();
  const api = await asAdmin();
  expect((await api.patch("/api/v1/admin/settings/taxes", { data: { tax_by: "location" } })).status()).toBe(200);
  const listed = (await (await api.get("/api/v1/admin/taxes")).json()) as { regions: { id: number; region: string }[] };
  for (const r of listed.regions.filter((r) => r.region === code)) {
    expect((await api.delete(`/api/v1/admin/taxes/regions/${r.id}`)).status()).toBe(200);
  }
  const region = { country: "US", region: code, rate, registration: "", locals: [] };
  expect((await api.post("/api/v1/admin/taxes/regions", { data: region })).status()).toBe(201);
  const made = await api.post("/api/v1/admin/products", {
    data: { name: product, sku, kind: "product", unit: "", price: 62_000, taxable: true, description: "" },
  });
  expect(made.status()).toBe(201);
  const added = await api.post("/api/v1/admin/customers", {
    data: {
      name: customer,
      email: `${sku.toLowerCase()}@tidewater.example`,
      address_line1: "41 Harbor Road",
      city: "Seaport",
      region: code,
      postcode: "04101",
      country: "US",
    },
  });
  expect(added.status()).toBe(201);
  const { slug } = (await added.json()) as { slug: string };
  await api.dispose();
  return slug;
}

test("staff draft an invoice with a product, a line and a discount, taxed as the customer's state charges, and delete it", async ({
  page,
}) => {
  const { state, rate, tax, total, changed } = own();
  const customer = mine("Tidewater Surveying");
  const product = mine("Desktop workstation");
  const sku = mine("WS").replaceAll(" ", "-").toUpperCase();
  const title = mine("Office refit");
  const slug = await ready(customer, product, sku);

  // Begun from the customer's page, with the customer chosen and their state's tax waiting for a taxable line.
  await page.goto(`/admin/customers/${slug}`);
  await signIn(page);
  await expect(page.getByRole("heading", { level: 1, name: customer })).toBeVisible();
  await page.locator(".bc-head").getByRole("link", { name: "New invoice" }).click();
  await expect(page).toHaveURL(`/admin/invoices/new?customer=${slug}`);
  await expect(page.getByRole("heading", { level: 1, name: "New invoice" })).toBeVisible();
  // The rail's link is named for its overdue count too, while other tests leave invoices overdue on the shared server.
  await expect(page.locator(".bc-admin-rail").getByRole("link", { name: /^Invoices/ })).toHaveAttribute(
    "aria-current",
    "page",
  );
  await expect(page.getByRole("combobox", { name: "Customer", exact: true })).toHaveValue(slug);
  await expect(
    page.getByText(
      `Drag to reorder. Products bring their price, and whether they are taxable; ${customer}’s address sets the rate.`,
    ),
  ).toBeVisible();
  await page.getByRole("textbox", { name: "Title" }).fill(title);

  // The product fills the first line, with its price, taxed. It is found by its SKU, and chosen once the list shows only
  // what matches, which it does a moment after the search is typed in.
  const search = page.getByRole("searchbox", { name: "Find a product or service" });
  const offered = page.locator(".bc-admin-addmenu-list .dropdown-item");
  await page.getByRole("button", { name: "Add a line" }).click();
  await search.fill(sku);
  await expect(offered.filter({ hasNotText: sku })).toHaveCount(0);
  await offered.filter({ hasText: product }).click();
  const items = page.getByRole("textbox", { name: "Item" });
  await expect(items).toHaveCount(1);
  await expect(items.first()).toHaveValue(product);
  await expect(page.getByRole("textbox", { name: "Rate" }).first()).toHaveValue("620.00");
  await expect(page.getByRole("combobox", { name: "Tax", exact: true }).first()).toHaveValue("true");

  // A line typed by hand, not taxed. The menu opens again as it first did, with nothing searched for and the whole price
  // list, the product among it.
  await page.getByRole("button", { name: "Add a line" }).click();
  await expect(search).toHaveValue("");
  await expect(offered.filter({ hasText: product })).toBeVisible();
  await page.getByRole("button", { name: "Blank line" }).click();
  await expect(items).toHaveCount(2);
  await items.nth(1).fill("Installation");
  await page.getByRole("textbox", { name: "Quantity" }).nth(1).fill("2");
  await page.getByRole("textbox", { name: "Rate" }).nth(1).fill("75");
  await page.getByRole("combobox", { name: "Tax", exact: true }).nth(1).selectOption({ label: "Not taxable" });

  // A discount of 10% off both, which lowers what is taxed by the same share.
  await page.getByRole("button", { name: "Add a discount" }).click();
  await page.getByRole("textbox", { name: "How much is taken off" }).fill("10");
  const totals = page.locator(".bc-admin-totals");
  await expect(totals).toContainText("Subtotal$693.00");
  await expect(totals).toContainText(`${state} sales tax ${rate}%${tax}`);
  await expect(totals).toContainText(`Total${total}`);

  // Previewed as the customer will read it, in place of the form, the tax on what it is charged on.
  await page.getByRole("navigation", { name: "Edit or preview" }).getByRole("link", { name: "Preview" }).click();
  await expect(page).toHaveURL(`/admin/invoices/new?customer=${slug}&view=preview`);
  await expect(page.getByRole("heading", { level: 2, name: "Bill to" })).toBeHidden();
  const sheet = page.getByRole("article", { name: /^Invoice/ });
  await expect(sheet.locator(".bc-sheet-parties")).toContainText(customer);
  await expect(sheet.locator(".bc-sheet-parties")).toContainText(title);
  await expect(sheet.locator(".bc-lines tbody tr")).toHaveCount(3);
  await expect(sheet.locator(".bc-totals")).toContainText(`${state} sales tax ${rate}% on $558.00${tax}`);
  await expect(sheet.locator(".bc-totals")).toContainText(`Balance due${total}`);
  await page.getByRole("navigation", { name: "Edit or preview" }).getByRole("link", { name: "Edit" }).click();
  await expect(page.getByRole("heading", { level: 2, name: "Bill to" })).toBeVisible();
  await expect(sheet).toBeHidden();

  // Saved, it is a draft at an address of its own.
  await page.getByRole("button", { name: "Save draft" }).click();
  await expect(toast(page, "Draft saved.")).toBeVisible();
  await expect(page).toHaveURL(/\/admin\/invoices\/drafts\/\d+$/);
  const address = new URL(page.url()).pathname;
  await expect(page.getByRole("heading", { level: 1, name: "Draft invoice" })).toBeVisible();
  await expect(page.locator(".bc-head .bc-sub")).toHaveText(`${customer} · ${title} · no number until it is sent`);

  // On the list's Drafts, found by its customer, and opened from there.
  await page
    .locator(".bc-admin-rail")
    .getByRole("link", { name: /^Invoices/ })
    .click();
  await expect(page.getByRole("heading", { level: 1, name: "Invoices" })).toBeVisible();
  await page
    .getByRole("navigation", { name: "Invoices by status" })
    .getByRole("link", { name: /^Drafts/ })
    .click();
  await expect(page).toHaveURL("/admin/invoices?status=draft");
  await page.getByRole("searchbox", { name: "Find an invoice or a customer" }).fill(customer);
  await expect(page).toHaveURL(/q=/);
  const row = page.getByRole("row").filter({ hasText: title });
  await expect(row).toContainText(customer);
  await expect(row).toContainText(total);
  await expect(row).toContainText("Draft");
  await row.getByRole("link", { name: "No number yet" }).click();
  await expect(page).toHaveURL(address);

  // Changed: the second line at 3, which the totals say before it is saved again. The first save's toast may still be
  // showing, so the second save is known by the server's answer. The draft's address in the API is its page's.
  await page.getByRole("textbox", { name: "Quantity" }).nth(1).fill("3");
  await expect(totals).toContainText(`Total${changed}`);
  const saving = page.waitForResponse((r) => r.request().method() === "PUT" && r.url().endsWith(`/api/v1${address}`));
  await page.getByRole("button", { name: "Save draft" }).click();
  expect((await saving).status()).toBe(200);

  // On the customer's Invoices, counted on its tab.
  await page.locator(".bc-head .bc-sub").getByRole("link", { name: customer }).click();
  await expect(page).toHaveURL(`/admin/customers/${slug}`);
  await page.getByRole("link", { name: /^Invoices\s*1$/ }).click();
  const card = page.locator(".card").filter({ has: page.getByRole("heading", { name: "1 invoice this year" }) });
  await expect(card.getByRole("row").filter({ hasText: title })).toContainText(changed);

  // Deleted from its More, once it is asked, and gone from the list.
  await card.getByRole("row").filter({ hasText: title }).getByRole("link", { name: "No number yet" }).click();
  await expect(page).toHaveURL(address);
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Delete draft" }).click();
  const asking = page.getByRole("dialog", { name: "Delete this draft?" });
  await expect(asking).toContainText("It has no number yet, so no number is skipped.");
  await asking.getByRole("button", { name: "Delete draft" }).click();
  await expect(toast(page, "Draft deleted.")).toBeVisible();
  await expect(page).toHaveURL("/admin/invoices");
  // The list is read once it shows rows or, where no other test has an invoice left, how to begin.
  await expect(page.locator("tbody tr, .bc-empty").first()).toBeVisible();
  await expect(page.getByRole("row").filter({ hasText: title })).toHaveCount(0);

  // The customer's timeline says each, by what it was for and what it came to, and Activity has them about the customer.
  await page.goto(`/admin/customers/${slug}/notes`);
  const timeline = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Activity" }) });
  await expect(timeline).toContainText(`${ADMIN.name} drafted “${title}”, an invoice for ${total}`);
  await expect(timeline).toContainText(`${ADMIN.name} changed “${title}”, a draft invoice for ${changed}`);
  await expect(timeline).toContainText(`${ADMIN.name} deleted “${title}”, a draft invoice for ${changed}`);
  await timeline.getByRole("link", { name: "All activity" }).click();
  await expect(page).toHaveURL(`/admin/activity?customer=${slug}&when=any`);
  const entries = page.locator(".list-group-item-action");
  await expect(entries).toHaveCount(4);
  await expect(entries.nth(0)).toContainText(`${ADMIN.name} deleted a draft invoice for ${customer}`);
  await expect(entries.nth(1)).toContainText(`${ADMIN.name} changed a draft invoice for ${customer}`);
  await expect(entries.nth(1)).toContainText(`Was ${total}, now ${changed}`);
  await expect(entries.nth(2)).toContainText(`${ADMIN.name} drafted an invoice for ${customer}`);
  await expect(entries.nth(2)).toContainText(`“${title}”`);
});

test("a draft nobody has is the not-found page, at the address asked for", async ({ page }) => {
  await page.goto("/admin/invoices/drafts/999999");
  await signIn(page);
  await expect(page.getByRole("heading", { level: 1, name: "Page not found" })).toBeVisible();
  await expect(page).toHaveURL("/admin/invoices/drafts/999999");
});
