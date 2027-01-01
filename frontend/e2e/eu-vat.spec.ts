// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type Page } from "@playwright/test";

import { ADMIN, OWN_SERVERS } from "./server";
import { startWithAdmin, type Started } from "./start";

// VAT in the European Union through the real server: turned on with the business's VAT number, a country's rate changed
// from New Year's Day, a customer in another country billed at their own country's rate, under that number, and a
// business there, which accounts for its VAT itself by its own number. Both invoices are headed Tax invoice, and count
// in Reports › Tax collected once they are sent, as Settings › Taxes is set to. How tax is charged is one setting per
// install, so the test has a server to itself, with its first Admin, on a port no other test running at once has.

let server: Started | undefined;

test.beforeEach(async () => {
  server = await startWithAdmin(OWN_SERVERS + test.info().parallelIndex);
  const api = await request.newContext({ baseURL: server.address });
  const signedIn = await api.post("/api/v1/admin/sessions", {
    data: { username: ADMIN.username, password: ADMIN.password },
  });
  expect(signedIn.status()).toBe(201);
  expect((await api.patch("/api/v1/admin/settings/taxes", { data: { tax_by: "location" } })).status()).toBe(200);
  await api.dispose();
});

test.afterEach(async () => {
  await server?.stop();
});

// open signs in at a page of admin.
async function open(page: Page, path: string): Promise<void> {
  await page.goto(`${server!.address}${path}`);
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

const toast = (page: Page, text: string) => page.locator(".toast").filter({ hasText: text });

// addCustomer adds a customer in a country, with a Tax ID when they have one, whose tax the form says as from while the
// address is typed.
async function addCustomer(
  page: Page,
  name: string,
  country: string,
  city: string,
  from: string,
  taxId = "",
): Promise<void> {
  await page.goto(`${server!.address}/admin/customers/new`);
  await page.getByRole("textbox", { name: "Company name" }).fill(name);
  await page.getByRole("textbox", { name: "Email", exact: true }).fill(`office@${name.split(" ")[0]}.example`);
  await page.getByLabel("Country").selectOption(country);
  await page.getByLabel("City").fill(city);
  await page.getByRole("textbox", { name: "Tax ID" }).fill(taxId);
  await expect(page.locator("label").filter({ hasText: "From the customer’s address" })).toHaveText(
    `From the customer’s address: ${from}`,
  );
  await page.getByRole("button", { name: "Save customer" }).click();
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
}

// preview opens the preview of a new invoice to a customer for 1,000 of something taxable, and answers its sheet.
async function preview(page: Page, name: string) {
  await page.goto(`${server!.address}/admin/invoices/new`);
  await page.getByRole("combobox", { name: "Customer", exact: true }).selectOption({ label: name });
  await page.getByRole("textbox", { name: "Item" }).fill("Showroom display");
  await page.getByRole("textbox", { name: "Rate" }).fill("1000");
  await page.getByRole("combobox", { name: "Tax", exact: true }).selectOption({ label: "Taxable" });
  await expect(page.locator(".bc-admin-totals")).toContainText("VAT");
  await page.getByRole("navigation", { name: "Edit or preview" }).getByRole("link", { name: "Preview" }).click();
  return page.getByRole("article", { name: /^Tax invoice/ });
}

// send sends the invoice previewed.
async function send(page: Page, name: string): Promise<void> {
  await page.locator(".bc-head").getByRole("button", { name: "Send", exact: true }).click();
  await page
    .getByRole("dialog", { name: `Send the invoice to ${name}` })
    .getByRole("button", { name: "Send invoice" })
    .click();
  await expect(page.locator(".bc-sheet-stamp")).toHaveText("Due");
  await expect(page.locator(".bc-sheet-word")).toHaveText("Tax invoice");
}

test("staff turn EU VAT on, and a customer in the European Union is billed their own country's rate", async ({
  page,
}) => {
  await open(page, "/admin/settings/taxes");
  const section = page.locator("section.card").filter({ has: page.getByRole("heading", { name: "EU VAT" }) });
  await expect(section).toContainText("Off: no customer is in the EU.");

  // Turned on, it needs the number it is charged under, which is kept as it is written on a document.
  await section.getByRole("switch", { name: "Charge EU VAT" }).check();
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(section.locator(".invalid-feedback")).toBeVisible();
  const number = section.getByRole("textbox", { name: "Your VAT number" });
  await number.fill("de 123 456 789");
  await expect(section.getByRole("radio", { name: "The rate of your own country, Germany" })).not.toBeChecked();
  await page.getByRole("switch", { name: "Use “Tax invoice” as the heading" }).check();
  await page.getByRole("radio", { name: "When the invoice is issued" }).check();
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(number).toHaveValue("DE123456789");
  const year = page.locator(".bc-set").filter({ has: page.getByRole("heading", { name: "Tax charged" }) });
  await expect(year).toContainText("$0.00 on invoices issued this year");

  // A country's rate changes from New Year's Day, and goes back to the standard one.
  const germany = section.locator("tbody tr").filter({ hasText: "Germany" });
  await germany.getByRole("button", { name: "Change Germany" }).click();
  const change = page.getByRole("dialog", { name: "Change Germany VAT" });
  await change.getByLabel("New rate").fill("21");
  await change.getByRole("button", { name: /^Change from Jan 1, \d{4}$/ }).click();
  await expect(toast(page, "Germany VAT changes to 21% on Jan 1,")).toBeVisible();
  await expect(germany).toContainText(/21% from Jan 1, \d{4}/);
  await germany.getByRole("button", { name: "Change Germany" }).click();
  await change.getByRole("button", { name: "Use the standard 19%" }).click();
  await expect(toast(page, "Germany VAT is back at its standard rate, 19%.")).toBeVisible();
  await expect(germany).not.toContainText("from Jan 1");

  // A customer in another country pays its rate, under the business's number.
  await addCustomer(page, "Atelier Bleu", "FR", "Rennes", "VAT 20%");
  const sheet = await preview(page, "Atelier Bleu");
  await expect(sheet).toContainText("VAT number DE123456789");
  await expect(sheet).toContainText("VAT 20% on $1,000.00");
  await expect(sheet).toContainText("$1,200.00");
  await send(page, "Atelier Bleu");

  // A business there pays none, and its invoice says why, with both numbers.
  await addCustomer(page, "Imprimerie Duval", "FR", "Rennes", "VAT reverse charge", "FR12345678901");
  const reversed = await preview(page, "Imprimerie Duval");
  await expect(reversed).toContainText("VAT number DE123456789");
  await expect(reversed).toContainText("VAT number FR12345678901");
  await expect(reversed).toContainText("The customer accounts for the VAT, so none is charged.");
  await expect(reversed).toContainText("VAT reverse charge on $1,000.00");
  await expect(reversed.locator(".bc-totals")).toContainText("Total$1,000.00");
  await send(page, "Imprimerie Duval");

  // Nothing is paid, and both count: the VAT charged on the first, and what the second leaves to its customer.
  await page.goto(`${server!.address}/admin/reports/tax`);
  await expect(page.locator(".bc-kpis")).toContainText("Tax charged$200.00On invoices issued this year");
  await expect(page.locator("[data-test=by-rate] tbody tr").filter({ hasText: "France VAT" })).toContainText("$200.00");
  await expect(page.locator("[data-test=reversed] tbody tr")).toContainText("$1,000.00");
  await expect(page.locator("[data-test=by-quarter] tfoot")).toContainText("$2,000.00");
});
