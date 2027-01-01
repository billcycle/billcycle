// SPDX-License-Identifier: Apache-2.0
import { expect, test, type Page } from "@playwright/test";

import { ADMIN } from "./server";

// Customers as staff keep them: one added from the bar's New menu, the same one caught before it is added twice, a
// change, a note, archiving and bringing back, and finding it on the list. One server serves every test in both
// browsers (e2e/global-setup.ts), so each customer's name and email are the test's own.

// mine is a name no other test uses, in either browser, on a retry included.
function mine(what: string): string {
  return `${what} ${test.info().project.name} ${test.info().workerIndex} ${test.info().retry}`;
}

async function signIn(page: Page): Promise<void> {
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

test("staff add a customer, are told before adding it twice, change it, note it, archive it and bring it back", async ({
  page,
}) => {
  const name = mine("Harbor & Pine Dental");
  const email = `${mine("billing").replaceAll(" ", "-")}@harborpine.example`;

  await page.goto("/admin/customers");
  await signIn(page);
  await expect(page.getByRole("heading", { level: 1, name: "Customers" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Customers", exact: true }).first()).toHaveAttribute(
    "aria-current",
    "page",
  );

  // Added from the bar's New menu, with a second address for the invoices.
  await page.getByRole("button", { name: "New", exact: true }).click();
  await page.getByRole("link", { name: "Customer", exact: true }).click();
  await expect(page.getByRole("heading", { level: 1, name: "New customer" })).toBeVisible();
  await expect(page).toHaveTitle("New customer · BillCycle");
  await page.getByRole("textbox", { name: "Company name" }).fill(name);
  await page.getByLabel("Contact", { exact: true }).fill("Dana Whitfield");
  await page.getByRole("textbox", { name: "Email", exact: true }).fill(email);
  await page.getByLabel("Add a recipient").fill(`dana-${email}`);
  await page.getByLabel("Add a recipient").press("Enter");
  await expect(page.getByRole("button", { name: `Take off dana-${email}` })).toBeVisible();
  await page.getByLabel("City").fill("Portland");
  await page.getByLabel("State", { exact: true }).fill("maine");
  await page.getByRole("button", { name: "Save customer" }).click();

  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
  await expect(page.getByRole("status")).toContainText(`Added ${name}.`);
  await expect(page.getByText(`Dana Whitfield · ${email} · Portland, ME · customer since`)).toBeVisible();
  await expect(page.getByText(`dana-${email}`)).toBeVisible();
  await expect(page.locator(".bc-tl")).toContainText(`${ADMIN.name} added the customer`);
  const address = page.url();

  // The same name again is caught as it is typed, and Save waits.
  await page.goto("/admin/customers/new");
  await page.getByRole("textbox", { name: "Company name" }).fill(name.toUpperCase());
  await expect(page.getByRole("alert")).toContainText(`${name} is already a customer.`);
  await expect(page.getByText("A customer has this name.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Save customer" })).toBeDisabled();
  await page.getByRole("link", { name: "Open it" }).click();
  await expect(page).toHaveURL(address);

  // A change, said on the page and in what happened.
  await page.getByRole("link", { name: "Edit", exact: true }).first().click();
  await expect(page.getByRole("heading", { level: 1, name: `Edit ${name}` })).toBeVisible();
  await expect(page.getByRole("navigation", { name: "Breadcrumb" })).toContainText(`Customers${name}Edit`);
  await page.getByLabel("Contact", { exact: true }).fill("Riley Chen");
  // A new customer starts on the business's terms, Net 30 until Settings says otherwise.
  await expect(page.getByLabel("Payment terms")).toHaveValue("30");
  await page.getByLabel("Payment terms").selectOption({ label: "Net 15" });
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByRole("status")).toContainText(`Saved ${name}.`);
  await expect(page.getByText(`Riley Chen · ${email}`)).toBeVisible();
  await expect(page.locator(".bc-tl")).toContainText(`${ADMIN.name} changed the contact and terms`);

  // A note, pinned.
  await page.getByRole("link", { name: "Notes", exact: true }).click();
  await page.getByLabel("New note").fill("Call Dana before any on-site visit.");
  await page.getByRole("button", { name: "Add note" }).click();
  await expect(page.locator(".bc-note")).toHaveText("Call Dana before any on-site visit.");
  await page.getByRole("button", { name: "Pin", exact: true }).click();
  await expect(page.getByText("Pinned", { exact: true })).toBeVisible();
  await expect(page.locator(".bc-tl")).toContainText(
    `${ADMIN.name} pinned a note: “Call Dana before any on-site visit.”`,
  );

  // Archived from its form, and brought back from its page.
  await page.goto(`${address}/edit`);
  await page.getByRole("button", { name: "Archive customer" }).click();
  await expect(page).toHaveURL(address);
  await expect(page.getByRole("status").filter({ hasText: "Archived on" })).toContainText(
    `${name} is off the lists, with everything kept.`,
  );
  await page.getByRole("button", { name: "Bring back" }).click();
  await expect(page.getByText(`${name} is back on the lists.`)).toBeVisible();
  await expect(page.getByText("Archived on")).toBeHidden();

  // Found on the list by the words of its name.
  await page.goto("/admin/customers");
  await page.getByRole("searchbox", { name: "Find a customer, contact or email" }).fill(mine("Pine Dental"));
  await expect(page).toHaveURL(/q=/);
  await expect(page.getByRole("link", { name, exact: true })).toBeVisible();
  await expect(page.getByText(/1 customer of \d+ matches/)).toBeVisible();
});

test("a customer nobody has is the not-found page, at the address asked for", async ({ page }) => {
  await page.goto("/admin/customers/nobody-has-this-one");
  await signIn(page);
  await expect(page.getByRole("heading", { level: 1, name: "Page not found" })).toBeVisible();
  await expect(page).toHaveURL("/admin/customers/nobody-has-this-one");
});
