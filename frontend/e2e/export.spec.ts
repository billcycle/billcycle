// SPDX-License-Identifier: Apache-2.0
import { readFile } from "node:fs/promises";

import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { ADDRESS, ADMIN } from "./server";

// Export through the real server: Customers, Invoices and Payments each save their list as it stands, its search and
// its tab, as a CSV of the list's columns, and Payments' Refunds tab its refunds. One server serves every test in both
// browsers (e2e/global-setup.ts), so the test's customers are its own, named for the browser, the worker and the try,
// and each list is searched for them before it is exported, so that the file holds the test's rows alone. The Refunds
// tab has no search and lists everybody's, so of its file only the test's own refund is read.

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

// mine is how the test's customers' names begin, and what a search for them types: the browser, the worker and the
// try, after a word no other spec's customers have.
function mine(): string {
  const info = test.info();
  return `Exported ${info.project.name} ${info.workerIndex} ${info.retry}`;
}

// addDays is the day n days after day, both as YYYY-MM-DD, counted on the calendar alone.
function addDays(day: string, n: number): string {
  const [year, month, date] = day.split("-").map(Number);
  return new Date(Date.UTC(year!, month! - 1, date! + n)).toISOString().slice(0, 10);
}

// thisDay is today where the browser is, as it names a file it saves: 2026-12-07.
function thisDay(): string {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

// customer adds a customer of the test's own, called after mine, with more of their details, and answers their slug,
// name and email.
async function customer(
  api: APIRequestContext,
  called: string,
  more: Record<string, unknown>,
): Promise<{ slug: string; name: string; email: string }> {
  const name = `${mine()} ${called}`;
  const email = `${name.replaceAll(" ", "-").toLowerCase()}@example.com`;
  const added = await api.post("/api/v1/admin/customers", { data: { name, email, ...more } });
  expect(added.status()).toBe(201);
  return { slug: ((await added.json()) as { slug: string }).slug, name, email };
}

// bill sends the customer an invoice dated issued of one line of cents, due 30 days later, and answers its number.
async function bill(
  api: APIRequestContext,
  to: { slug: string; email: string },
  issued: string,
  title: string,
  cents: number,
): Promise<string> {
  const made = await api.post("/api/v1/admin/invoices", {
    data: {
      customer: to.slug,
      send_to: [to.email],
      title,
      issued_on: issued,
      terms_days: 30,
      due_on: "",
      note: "",
      terms_text: "",
      lines: [
        {
          kind: "item",
          product: "",
          description: title,
          details: "",
          quantity: 1000,
          unit_price: cents,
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
    data: { to: [to.email], subject: title, message: "Here it is." },
  });
  expect(sent.status()).toBe(200);
  return ((await sent.json()) as { number: string }).number;
}

// exported clicks the head's Export, and answers the file the page gave: its name, and its lines.
async function exported(page: Page): Promise<{ name: string; lines: string[] }> {
  const downloading = page.waitForEvent("download");
  await page.locator(".bc-head").getByRole("button", { name: "Export" }).click();
  const file = await downloading;
  return { name: file.suggestedFilename(), lines: (await readFile((await file.path())!, "utf8")).split("\r\n") };
}

test("Customers, Invoices and Payments each export the list as it stands, and Refunds its refunds", async ({
  page,
}) => {
  // Harbor Pine Dental, with an address, paid its invoice by check; Kestrel Law, with only a name and an email, owes
  // its own.
  const api = await asAdmin();
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const harbor = await customer(api, "Harbor Pine Dental", {
    contact: "Dana Whitlock",
    phone: "(802) 555-0186",
    address_line1: "88 Church Street",
    city: "Burlington",
    region: "VT",
    postcode: "05401",
    country: "US",
    terms_days: 15,
  });
  const kestrel = await customer(api, "Kestrel Law", { terms_days: 30 });
  const firewall = await bill(api, harbor, today, "Firewall appliance", 100_000);
  const recorded = await api.post("/api/v1/admin/payments", {
    data: {
      customer: harbor.slug,
      amount: 100_000,
      received_on: today,
      method: "check",
      reference: "4471",
      invoices: [{ number: firewall, amount: 100_000 }],
      email_receipt: false,
    },
  });
  expect(recorded.status()).toBe(201);
  const check = ((await recorded.json()) as { number: string }).number;
  const retainer = await bill(api, kestrel, today, "IT support retainer", 50_000);
  const search = encodeURIComponent(mine());

  // Customers, searched for the test's own: each one's details, then the list's columns, by name.
  await page.goto(`/admin/customers?q=${search}`);
  await signIn(page);
  await expect(page.getByRole("heading", { level: 1, name: "Customers" })).toBeVisible();
  await expect(page.locator("tbody tr")).toHaveCount(2);
  let file = await exported(page);
  expect(file.name).toBe(`customers-${thisDay()}.csv`);
  expect(file.lines).toEqual([
    '\uFEFF"Customer","Contact","Email","Phone","Address","Address line 2","City","State or region","Postcode",' +
      '"Country","Currency","Terms (days)","Customer since","Subscription","Autopay","Portal","Balance","Overdue",' +
      '"Credit"',
    `"${harbor.name}","Dana Whitlock","${harbor.email}","(802) 555-0186","88 Church Street","","Burlington","VT",` +
      `"05401","United States","USD","15","${today}","","Off","Never signed in","0.00","0.00","0.00"`,
    `"${kestrel.name}","","${kestrel.email}","","","","","","","","USD","30","${today}","","Off","Never signed in",` +
      `"500.00","0.00","0.00"`,
    "",
  ]);

  // Invoices, searched for the test's customers: the paid one and the one owed.
  await page.goto(`/admin/invoices?q=${search}`);
  await expect(page.getByRole("heading", { level: 1, name: "Invoices" })).toBeVisible();
  await expect(page.locator("tbody tr")).toHaveCount(2);
  file = await exported(page);
  expect(file.name).toBe(`invoices-${thisDay()}.csv`);
  expect(file.lines[0]).toBe('\uFEFF"Invoice","Title","Customer","Issued","Due","Currency","Total","Balance","Status"');
  expect(file.lines.slice(1).toSorted()).toEqual(
    [
      "",
      `"${firewall}","Firewall appliance","${harbor.name}","${today}","${addDays(today, 30)}","USD","1000.00",` +
        `"0.00","Paid"`,
      `"${retainer}","IT support retainer","${kestrel.name}","${today}","${addDays(today, 30)}","USD","500.00",` +
        `"500.00","Due"`,
    ].toSorted(),
  );

  // Payments, searched for the test's customers: the check.
  await page.goto(`/admin/payments?q=${search}`);
  await expect(page.getByRole("heading", { level: 1, name: "Payments" })).toBeVisible();
  await expect(page.locator("tbody tr")).toHaveCount(1);
  file = await exported(page);
  expect(file.name).toBe(`payments-${thisDay()}.csv`);
  expect(file.lines).toEqual([
    '\uFEFF"Payment","Receipt","Customer","Date","How it came","Method","Currency","Amount","Fee","Status",' +
      '"Clears about","Why it failed"',
    `"${check}","${check.replace(/^PAY/, "RCT")}","${harbor.name}","${today}","Recorded by ${ADMIN.name}",` +
      `"Check 4471","USD","1000.00","0.00","Succeeded","",""`,
    "",
  ]);

  // $100.00 of the check goes back, and Refunds exports it among everybody's.
  const refunded = await api.post(`/api/v1/admin/payments/${check}/refunds`, {
    data: { amount: 10_000, fee: false, reason: "customer_asked", note: "", invoice: "" },
  });
  expect(refunded.ok()).toBe(true);
  await api.dispose();
  await page
    .getByRole("navigation", { name: "Payments by status" })
    .getByRole("link", { name: /^Refunds/ })
    .click();
  await expect(page).toHaveURL(/show=refunds/);
  await expect(page.locator("tbody tr").filter({ hasText: harbor.name })).toHaveCount(1);
  file = await exported(page);
  expect(file.name).toBe(`refunds-${thisDay()}.csv`);
  expect(file.lines[0]).toBe('\uFEFF"Refund of","Customer","Date","To","Currency","Amount","Why","By"');
  expect(file.lines).toContain(
    `"${check}","${harbor.name}","${today}","By hand","USD","100.00","Customer asked","${ADMIN.name}"`,
  );
});
