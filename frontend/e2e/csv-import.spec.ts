// SPDX-License-Identifier: Apache-2.0
import { readFile } from "node:fs/promises";

import { expect, test, type Page } from "@playwright/test";

import { importSample, staff } from "./importing";
import { ADMIN, OWN_SERVERS } from "./server";
import { startWithAdmin, type Started } from "./start";

// Importing CSV files through the real server, beside the records BillCycle holds. An Admin downloads the sample CSV
// file of customers from Settings › Import & export, in the columns another system writes, and imports it beside the
// sample import file's customers: its columns matched to BillCycle's by their names, the customers BillCycle holds
// updated from their rows, a dry run that writes nothing, Done, and Undo, which removes the customers it added and puts
// back what it changed. Products come from Products' own Import CSV, which opens the same steps with products chosen.
//
// Each test has a server to itself, with its first Admin, on a port no other test running at once has, so that nothing
// it imports or undoes is seen by the tests that share a server.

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

// signIn opens path in admin and signs in there as the first Admin.
async function signIn(page: Page, path: string): Promise<void> {
  await page.goto(at(path));
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

// goesTo is each column of the matching table, with where its select sends it.
async function goesTo(page: Page): Promise<string[][]> {
  return page
    .locator("[data-test=csv-columns] tbody tr")
    .evaluateAll((trs) =>
      trs.map((tr) => [
        tr.querySelector(".fw-semibold")!.textContent!.trim(),
        tr.querySelector("select")!.selectedOptions[0]!.textContent!.trim(),
      ]),
    );
}

// accountManager is who Harbor & Pine Dental's page says manages its account.
async function accountManager(page: Page): Promise<string> {
  await page.goto(at("/admin/customers/harbor-pine-dental"));
  await expect(page).toHaveTitle("Harbor & Pine Dental · BillCycle");
  return page
    .locator("[data-test=custom-fields] dt", { hasText: "Account manager" })
    .evaluate((dt) => dt.nextElementSibling!.textContent!.trim());
}

test("an Admin imports customers from a CSV file beside those BillCycle holds, and undoes it", async ({ page }) => {
  // BillCycle holds the sample import file's customers, Harbor & Pine Dental's account managed by Priya Nair.
  const api = await staff(server!.address);
  await importSample(api);
  await api.dispose();

  await signIn(page, "/admin/settings/data");
  await expect(page).toHaveTitle("Import & export · BillCycle");
  const csv = page.locator("[data-test=csv]");
  await expect(csv).toContainText("Customers, invoices, payments or products, one kind to a file.");
  await expect(csv.locator("a[download]")).toHaveText(["customers", "invoices", "payments", "products"]);
  const download = page.waitForEvent("download");
  await csv.getByRole("link", { name: "customers", exact: true }).click();
  const sample = await download;
  expect(sample.suggestedFilename()).toBe("customers.csv");
  await csv.getByRole("link", { name: "Import a CSV file" }).click();

  // The first step: what the file holds, and the file.
  await expect(page).toHaveURL(at("/admin/settings/data/csv"));
  await expect(page).toHaveTitle("Import & export · BillCycle");
  const steps = page.locator("[data-test=csv-steps]");
  await expect(steps).toHaveAttribute("data-stage", "upload");
  await expect(page.getByLabel("What the file holds")).toHaveValue("customers");
  await expect(page.getByText("No file chosen yet")).toBeVisible();
  // The sign-in is recent, so the file goes as it is chosen.
  await page.locator('input[type="file"]').setInputFiles({
    name: "customers.csv",
    mimeType: "text/csv",
    buffer: await readFile(await sample.path()),
  });

  // The columns, matched by their names, as drawn; the fax number is not brought.
  await expect(steps).toHaveAttribute("data-stage", "counted", { timeout: 15_000 });
  await expect(page.locator("[data-test=file-name]")).toHaveText("customers.csv");
  await expect(page.getByText("40 rows, under a row of column names")).toBeVisible();
  await expect(page.locator("[data-test=matched]")).toHaveText(
    "10 of 11 columns matched BillCycle's by their names. Check each one. A column set to Don't bring is left out.",
  );
  expect(await goesTo(page)).toEqual([
    ["Company", "Name"],
    ["Contact", "Contact name"],
    ["Email", "Email"],
    ["City", "Town or city"],
    ["State", "State or region"],
    ["Terms", "Payment terms"],
    ["Currency", "Currency"],
    ["Language", "Language"],
    ["Client since", "Customer since"],
    ["Account manager", "Custom field: Account manager"],
    ["Fax", "Don't bring"],
  ]);
  await expect(page.getByRole("radio", { name: "Leave that customer as it is, and skip the row" })).toBeChecked();
  await page.getByRole("radio", { name: "Update that customer from the row" }).check();
  await page.getByRole("button", { name: "Do a dry run" }).click();

  // The dry run: what the file adds, and the customers BillCycle holds that it updates.
  await expect(steps).toHaveAttribute("data-stage", "ready", { timeout: 15_000 });
  await expect(page.getByRole("alert").first()).toHaveText("Ready, and nothing written yet.");
  await expect(page.locator(".row .border")).toHaveText(["New customers32", "Updated8"]);
  await page.getByRole("button", { name: "Import now" }).click();

  // Done: what it did, and what comes next.
  await expect(steps).toHaveAttribute("data-stage", "imported", { timeout: 30_000 });
  await expect(page.locator("[data-test=imported]")).toHaveText(
    /^Imported in .+\. 32 customers added and 8 updated\.$/,
  );
  await expect(page.locator(".list-group-item .fw-semibold")).toHaveText([
    "Check the customers",
    "Import their invoices",
    "Import another CSV file",
  ]);

  // The customers it added are BillCycle's, and those it held were updated from their rows.
  expect(await accountManager(page)).toBe("Alex Rivera");
  await page.goto(at("/admin/customers?q=Atlas"));
  await expect(page).toHaveTitle("Customers · BillCycle");
  await expect(page.getByRole("link", { name: "Atlas Fabrication" })).toBeVisible();

  // Undo, from Done, which the page opens at again: the customers it added go, and what it changed comes back.
  await page.goto(at("/admin/settings/data/csv"));
  await expect(page).toHaveTitle("Import & export · BillCycle");
  await expect(steps).toHaveAttribute("data-stage", "imported");
  await page.getByRole("button", { name: "Undo the import" }).click();
  await expect(page.locator(".toast", { hasText: "The import was undone." })).toBeVisible({ timeout: 30_000 });
  await expect(steps).toHaveAttribute("data-stage", "upload");
  expect(await accountManager(page)).toBe("Priya Nair");
  await page.goto(at("/admin/customers?q=Atlas"));
  await expect(page).toHaveTitle("Customers · BillCycle");
  await expect(page.getByText("No customer matches “Atlas”.")).toBeVisible();
});

test("an Admin imports products from Products' Import CSV", async ({ page }) => {
  await signIn(page, "/admin/products");
  await expect(page).toHaveTitle("Products · BillCycle");
  await expect(page.getByRole("heading", { name: "No products yet" })).toBeVisible();
  await expect(page.locator(".bc-empty").getByRole("link")).toHaveText(["New product", "Import CSV"]);
  await page.locator(".bc-empty").getByRole("link", { name: "Import CSV" }).click();

  // The steps begin with products chosen, and the address forgets it once the file is taken.
  await expect(page).toHaveURL(at("/admin/settings/data/csv?holds=products"));
  await expect(page).toHaveTitle("Import & export · BillCycle");
  const steps = page.locator("[data-test=csv-steps]");
  await expect(steps).toHaveAttribute("data-stage", "upload");
  await expect(page.getByLabel("What the file holds")).toHaveValue("products");
  const sample = await page.request.get(at("/api/v1/admin/import-samples/products.csv"));
  expect(sample.status()).toBe(200);
  await page.locator('input[type="file"]').setInputFiles({
    name: "products.csv",
    mimeType: "text/csv",
    buffer: await sample.body(),
  });
  await expect(steps).toHaveAttribute("data-stage", "counted", { timeout: 15_000 });
  await expect(page).toHaveURL(at("/admin/settings/data/csv"));
  await expect(page.getByText("12 rows, under a row of column names")).toBeVisible();
  expect(await goesTo(page)).toEqual([
    ["SKU", "SKU"],
    ["Product", "Name"],
    ["Type", "Kind"],
    ["Description", "Description"],
    ["Unit", "Unit"],
    ["Price", "Price"],
    ["Taxable", "Taxable"],
  ]);
  await expect(page.locator("[data-test=existing]")).toContainText("When a row's SKU or name is already a product's");
  await page.getByRole("button", { name: "Do a dry run" }).click();
  await expect(steps).toHaveAttribute("data-stage", "ready", { timeout: 15_000 });
  await expect(page.locator(".row .border")).toHaveText(["New products12"]);
  await page.getByRole("button", { name: "Import now" }).click();
  await expect(steps).toHaveAttribute("data-stage", "imported", { timeout: 30_000 });
  await expect(page.locator("[data-test=imported]")).toHaveText(/^Imported in .+\. 12 products added\.$/);

  // Check the products: the price list, with Import CSV beside New product.
  await page.locator(".list-group-item", { hasText: "Check the products" }).getByRole("link", { name: "Open" }).click();
  await expect(page).toHaveURL(at("/admin/products"));
  await expect(page).toHaveTitle("Products · BillCycle");
  await expect(page.locator(".bc-sub")).toHaveText(
    "12 products and services · their prices fill in invoice and quote lines",
  );
  await expect(page.locator(".bc-head").getByRole("link")).toHaveText(["Import CSV", "New product"]);
  await expect(page.getByRole("link", { name: "Managed IT, per seat" })).toBeVisible();
});
