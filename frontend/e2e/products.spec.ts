// SPDX-License-Identifier: Apache-2.0
import { expect, test, type Page } from "@playwright/test";

import { ADMIN } from "./server";

// The price list as staff keep it: a product added from New product, its price changed in its window, the same name
// kept from being added twice with the way to the one that has it, archiving and bringing back, and Activity leading
// to the product. One server serves every test in both browsers (e2e/global-setup.ts), so each product's name and SKU
// are the test's own.

// mine is a name no other test uses, in either browser, on a retry included.
function mine(what: string): string {
  return `${what} ${test.info().project.name} ${test.info().workerIndex} ${test.info().retry}`;
}

async function signIn(page: Page): Promise<void> {
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

test("staff add a product, change its price, are kept from adding it twice, archive it and bring it back", async ({
  page,
}) => {
  const name = mine("Website care");
  const sku = mine("CARE").replaceAll(" ", "-").toUpperCase();
  const address = `/admin/products/${sku.toLowerCase()}`;

  await page.goto("/admin/products");
  await signIn(page);
  await expect(page.getByRole("heading", { level: 1, name: "Products" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Products", exact: true }).first()).toHaveAttribute(
    "aria-current",
    "page",
  );

  // Added from New product, in the window over the list.
  await page.getByRole("link", { name: "New product" }).first().click();
  const adding = page.getByRole("dialog", { name: "New product" });
  await expect(adding).toBeVisible();
  await expect(page).toHaveURL("/admin/products/new");
  await adding.getByLabel("Name").fill(name);
  await adding.getByLabel("SKU").fill(sku);
  await adding.getByLabel("Kind").selectOption({ label: "Recurring" });
  await adding.getByLabel("Unit").fill("month");
  await expect(adding.getByText("Printed after the quantity: 1 month")).toBeVisible();
  await adding.getByLabel("Price").fill("79");
  await adding.getByLabel("Tax", { exact: true }).selectOption({ label: "Not taxable" });
  await adding.getByLabel("Description").fill("Updates, backups and security patches, and an hour of changes.");
  await adding.getByRole("button", { name: "Save product" }).click();
  await expect(page.getByRole("status").filter({ hasText: `Added ${name}.` })).toBeVisible();
  await expect(adding).toBeHidden();
  await expect(page).toHaveURL("/admin/products");

  // Found by its SKU, and opened from the list at an address of its own; its new price says the one it had.
  await page.getByRole("searchbox", { name: "Find a product or SKU" }).fill(sku);
  await expect(page).toHaveURL(/q=/);
  const row = page.getByRole("row").filter({ hasText: name });
  await expect(row).toContainText("Recurring");
  await expect(row).toContainText("$79.00per month");
  await row.getByRole("link", { name }).click();
  const editing = page.getByRole("dialog", { name: `Edit ${name}` });
  await expect(editing).toBeVisible();
  await expect(page).toHaveURL(new RegExp(`${address}\\?q=`));
  await expect(editing.getByLabel("Price")).toHaveValue("79.00");
  await editing.getByLabel("Price").fill("85");
  await expect(editing.getByText("Was $79.00")).toBeVisible();
  await editing.getByRole("button", { name: "Save product" }).click();
  await expect(page.getByRole("status").filter({ hasText: `Saved ${name}.` })).toBeVisible();
  await expect(editing).toBeHidden();
  await expect(row).toContainText("$85.00per month");

  // The same name again is refused, with the way to the product that has it, whose window takes the new one's place.
  await page.goto("/admin/products/new");
  await adding.getByLabel("Name").fill(name.toUpperCase());
  await adding.getByLabel("Price").fill("10");
  await adding.getByRole("button", { name: "Save product" }).click();
  await expect(adding.getByText("Another product is called that.")).toBeVisible();
  await adding.getByRole("link", { name: `Open ${name}` }).click();
  await expect(page).toHaveURL(address);
  await expect(editing).toBeVisible();
  await expect(editing.getByLabel("Price")).toHaveValue("85.00");

  // Archived from its window, off the list until Show archived, and brought back.
  await editing.getByRole("button", { name: "Archive" }).click();
  await expect(page.getByRole("status").filter({ hasText: `${name} is archived.` })).toBeVisible();
  await expect(page).toHaveURL("/admin/products");
  await page.getByRole("searchbox", { name: "Find a product or SKU" }).fill(sku);
  await expect(page.getByText(`No product matches “${sku}”.`)).toBeVisible();
  await page.getByLabel("Show archived").check();
  await expect(row).toContainText("Archived");
  await row.getByRole("link", { name }).click();
  const archived = page.getByRole("dialog", { name: `Edit ${name}` });
  await expect(archived.getByText("Archived on")).toBeVisible();
  await archived.getByRole("button", { name: "Bring back" }).click();
  await expect(page.getByRole("status").filter({ hasText: `${name} is back on the price list.` })).toBeVisible();
  await expect(archived.getByText("Archived on")).toBeHidden();
  await archived.getByRole("button", { name: "Cancel" }).click();
  await expect(archived).toBeHidden();

  // Activity says each change, and its price, and leads to the product.
  await page.goto(`/admin/activity?q=${encodeURIComponent(name)}`);
  await expect(page.getByText(`changed ${name}’s price`)).toBeVisible();
  await expect(page.getByText("Was $79.00, now $85.00")).toBeVisible();
  await page.getByRole("link", { name: `added the product ${name}` }).click();
  await expect(page).toHaveURL(address);
  await expect(editing).toBeVisible();
});

test("a product nobody has is the not-found page, at the address asked for", async ({ page }) => {
  await page.goto("/admin/products/nobody-has-this-one");
  await signIn(page);
  await expect(page.getByRole("heading", { level: 1, name: "Page not found" })).toBeVisible();
  await expect(page).toHaveURL("/admin/products/nobody-has-this-one");
});
