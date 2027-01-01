// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { ADDRESS, ADMIN } from "./server";

// Admin's search box through the real server. Opened from the bar's field, with Ctrl K and with /, it finds a customer
// by their name, an invoice by its number and a payment by its check's number or the invoice it paid, each chosen as it
// is found so that Enter opens it; with nothing typed it lists what was opened lately, the latest first, which a click
// opens; Escape closes it; and a name typed wrong finds nothing but the customer meant. On a phone the bar's icon opens
// it and its own button closes it. One server serves
// every test in both browsers (e2e/global-setup.ts), so each test's customer has a name no other test uses, and the test
// types it whole.

// mine is a name no other test uses, in either browser, on a retry included.
function mine(what: string): string {
  const info = test.info();
  return `${what} ${info.project.name} ${info.workerIndex} ${info.retry}`;
}

// staff is the admin API, signed in as the Admin every test shares.
async function staff(): Promise<APIRequestContext> {
  const api = await request.newContext({ baseURL: ADDRESS });
  const signedIn = await api.post("/api/v1/admin/sessions", {
    data: { username: ADMIN.username, password: ADMIN.password },
  });
  expect(signedIn.status()).toBe(201);
  return api;
}

// customerWithInvoice adds a customer called name, whose contact is at email, and sends them an invoice for $2,400.00;
// it returns the customer's slug and the invoice's number.
async function customerWithInvoice(name: string, email: string): Promise<{ slug: string; number: string }> {
  const api = await staff();
  const added = await api.post("/api/v1/admin/customers", { data: { name, contact: "Ines Duarte", email } });
  expect(added.status()).toBe(201);
  const { slug } = (await added.json()) as { slug: string };
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const made = await api.post("/api/v1/admin/invoices", {
    data: {
      customer: slug,
      send_to: [email],
      title: "Brand refresh",
      issued_on: today,
      terms_days: 30,
      due_on: "",
      note: "",
      terms_text: "",
      lines: [
        {
          kind: "item",
          product: "",
          description: "Brand refresh",
          details: "",
          quantity: 1000,
          unit_price: 240_000,
          taxable: false,
          discount_percent: 0,
          discount_amount: 0,
        },
      ],
    },
  });
  expect(made.status()).toBe(201);
  const { id } = (await made.json()) as { id: number };
  const sent = await api.post(`/api/v1/admin/invoices/drafts/${id}/send`, {
    data: { to: [email], subject: "New invoice: Brand refresh", message: "Here is your invoice." },
  });
  expect(sent.status()).toBe(200);
  const { number } = (await sent.json()) as { number: string };
  await api.dispose();
  return { slug, number };
}

async function signIn(page: Page): Promise<void> {
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

test("staff find a customer and an invoice from anywhere, and find them again among what they opened", async ({
  page,
}) => {
  const name = mine("Quillfeather Studio");
  const email = `${name.toLowerCase().replaceAll(" ", ".")}@quillfeather.example`;
  const { slug, number } = await customerWithInvoice(name, email);

  await page.goto("/admin/");
  await signIn(page);
  const box = page.getByRole("dialog", { name: "Search" });
  const field = box.getByRole("combobox", { name: "Search" });
  const option = (text: string) => box.getByRole("option").filter({ hasText: text }).first();

  // From the bar's field: the customer, by their name, chosen as soon as they are found, and opened with Enter.
  await page.getByRole("button", { name: "Search customers, invoices, quotes…" }).click();
  await expect(box).toBeVisible();
  await expect(field).toBeFocused();
  await field.fill(name);
  await expect(option(name)).toHaveAttribute("aria-selected", "true");
  await expect(option(name)).toContainText("Ines Duarte");
  await expect(option(name)).toContainText("$2,400.00 owed");
  await expect(box.getByRole("group", { name: "Invoices" })).toContainText(number);
  await expect(box.getByRole("group", { name: "Do something" })).toContainText(`New invoice for ${name}`);
  await field.press("Enter");
  await expect(page).toHaveURL(`/admin/customers/${slug}`);
  await expect(box).toBeHidden();
  // A page notes itself among what was opened lately once its record has loaded, and the box reads that list as it
  // opens, so the page's title is waited for before the box is opened again.
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();

  // Ctrl K: it opens empty, with the customer just opened first among what was opened lately; the invoice, by its
  // number, chosen and opened with Enter.
  await page.keyboard.press("Control+k");
  await expect(box).toBeVisible();
  await expect(field).toHaveValue("");
  await expect(box.getByRole("group", { name: "Opened lately" }).getByRole("option").first()).toContainText(name);
  await field.fill(number);
  await expect(option(number)).toHaveAttribute("aria-selected", "true");
  await expect(option(number)).toContainText(`${number} · Brand refresh`);
  await field.press("Enter");
  await expect(page).toHaveURL(`/admin/invoices/${number}`);
  await expect(box).toBeHidden();
  await expect(page.getByRole("heading", { level: 1, name: number })).toBeVisible();

  // /: the invoice is first among what was opened lately now, and the customer after it, which a click opens.
  await page.keyboard.press("/");
  await expect(box).toBeVisible();
  const lately = box.getByRole("group", { name: "Opened lately" }).getByRole("option");
  await expect(lately.nth(0)).toContainText(number);
  await expect(lately.nth(1)).toContainText(name);
  await lately.nth(1).click();
  await expect(page).toHaveURL(`/admin/customers/${slug}`);
  await expect(box).toBeHidden();

  // Escape closes it, and opening it again starts afresh.
  await page.keyboard.press("Control+k");
  await field.fill(name);
  await expect(option(name)).toBeVisible();
  await field.press("Escape");
  await expect(box).toBeHidden();

  // A name typed wrong finds nothing, and the box offers the customer meant, chosen.
  await page.keyboard.press("Control+k");
  await expect(field).toHaveValue("");
  const wrong = name.replace("Studio", "Studoi");
  await field.fill(wrong);
  await expect(box.getByRole("status")).toContainText(`Nothing matches “${wrong}”`);
  const meant = box.getByRole("group", { name: "Did you mean" }).getByRole("option");
  await expect(meant).toContainText(name);
  await expect(meant).toHaveAttribute("aria-selected", "true");
  await field.press("Enter");
  await expect(page).toHaveURL(`/admin/customers/${slug}`);
});

test("staff find a payment by its check's number or the invoice it paid, and find it again among what they opened", async ({
  page,
}) => {
  const name = mine("Larkspur Joinery");
  const email = `${name.toLowerCase().replaceAll(" ", ".")}@larkspur.example`;
  const { slug, number } = await customerWithInvoice(name, email);
  // A check for all of the invoice, whose number is the test's own.
  const reference = mine("Larkspur").replaceAll(" ", "-");
  const api = await staff();
  const recorded = await api.post("/api/v1/admin/payments", {
    data: { customer: slug, amount: 240_000, method: "check", reference, invoices: [{ number, amount: 240_000 }] },
  });
  expect(recorded.status()).toBe(201);
  const { number: paid } = (await recorded.json()) as { number: string };
  await api.dispose();

  await page.goto("/admin/");
  await signIn(page);
  await expect(page.getByRole("button", { name: "Search customers, invoices, quotes…" })).toBeVisible();
  const box = page.getByRole("dialog", { name: "Search" });
  const field = box.getByRole("combobox", { name: "Search" });
  const payments = box.getByRole("group", { name: "Payments" }).getByRole("option");

  // The check's number finds the payment, chosen, which Enter opens.
  await page.keyboard.press("Control+k");
  await field.fill(reference);
  await expect(payments.first()).toContainText(`${paid} · $2,400.00 for ${number}`);
  await expect(payments.first()).toContainText(`${name} · Check ${reference}`);
  await expect(payments.first()).toContainText("Succeeded");
  await expect(payments.first()).toHaveAttribute("aria-selected", "true");
  await field.press("Enter");
  await expect(page).toHaveURL(`/admin/payments/${paid}`);
  await expect(box).toBeHidden();
  // The page notes the payment among what was opened lately once it has loaded, so its title is waited for
  // before the box is opened again.
  await expect(page.getByRole("heading", { level: 1, name: paid })).toBeVisible();

  // It is first among what was opened lately; the invoice's number finds the invoice, paid today, and the payment
  // towards it.
  await page.keyboard.press("Control+k");
  await expect(box.getByRole("group", { name: "Opened lately" }).getByRole("option").first()).toContainText(paid);
  await field.fill(number);
  const invoice = box.getByRole("group", { name: "Invoices" }).getByRole("option").first();
  await expect(invoice).toContainText(`${number} · Brand refresh`);
  await expect(invoice).toContainText("Paid");
  await expect(invoice).toContainText("$2,400.00 · paid ");
  await expect(payments.first()).toContainText(paid);
});

test("on a phone the bar's icon opens the search box, and its own button closes it", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/admin/");
  await signIn(page);
  await expect(page.getByRole("button", { name: "Search customers, invoices, quotes…" })).toBeHidden();
  await page.getByRole("button", { name: "Search", exact: true }).click();
  const box = page.getByRole("dialog", { name: "Search" });
  await expect(box).toBeVisible();
  await expect(box.getByRole("combobox", { name: "Search" })).toBeFocused();
  await expect(box.getByRole("group", { name: "Create" })).toContainText("New invoice");
  await box.getByRole("button", { name: "Close" }).click();
  await expect(box).toBeHidden();
});
