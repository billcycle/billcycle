// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { ADDRESS, ADMIN } from "./server";

// What customers owe, as staff chase it: a customer sent one invoice that is late and one that is not, on the
// customers' Owing and Overdue tabs with what they owe and how much of it is overdue, and their page saying where they
// stand. One server serves every test in both browsers (e2e/global-setup.ts), so the customer is the test's own and the
// lists are narrowed to them by their name; the figures that add up every customer are checked for their form alone.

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

// daysFrom is the day so many days after (or, less than none, before) a day, both written YYYY-MM-DD.
function daysFrom(day: string, days: number): string {
  const d = new Date(`${day}T12:00:00Z`);
  d.setUTCDate(d.getUTCDate() + days);
  return d.toISOString().slice(0, 10);
}

// sent drafts an invoice of one line to the customer, dated issued on terms days' terms, for cents, sends it to their
// email, and answers the number sending gave it.
async function sent(
  api: APIRequestContext,
  customer: { slug: string; email: string },
  title: string,
  issued: string,
  terms: number,
  cents: number,
): Promise<string> {
  const made = await api.post("/api/v1/admin/invoices", {
    data: {
      customer: customer.slug,
      send_to: [customer.email],
      title,
      issued_on: issued,
      terms_days: terms,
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
  const sending = await api.post(`/api/v1/admin/invoices/drafts/${id}/send`, {
    data: { to: [customer.email], subject: `New invoice: ${title}`, message: "Here it is." },
  });
  expect(sending.status()).toBe(200);
  return ((await sending.json()) as { number: string }).number;
}

// billedThisYear is what the Invoices tab says the customer was billed this year: both invoices, unless the late one
// was dated last year, as it is when today is in the first two months of one.
function billedThisYear(lateOn: string, today: string): string {
  return lateOn.slice(0, 4) === today.slice(0, 4) ? "$3,607.50" : "$2,407.50";
}

test("what a customer owes is on the customers' lists and their page, with how much of it is overdue", async ({
  page,
}) => {
  // Sixty days ago on fifteen days' terms is late, and today's on thirty days' is not, whatever midnight passing
  // meanwhile does to the business's today.
  const info = test.info();
  const name = `Juniper Florist ${info.project.name} ${info.workerIndex} ${info.retry}`;
  const email = `${name.replaceAll(" ", "-").toLowerCase()}@juniper.example`;
  const api = await asAdmin();
  const added = await api.post("/api/v1/admin/customers", { data: { name, email } });
  expect(added.status()).toBe(201);
  const customer = { slug: ((await added.json()) as { slug: string }).slug, email };
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const lateOn = daysFrom(today, -60);
  const late = await sent(api, customer, "Wedding flowers", lateOn, 15, 120_000);
  const due = await sent(api, customer, "Weekly arrangements", today, 30, 240_750);
  await api.dispose();

  // Under the title, how many customers there are and how many of them owe, and what.
  await page.goto("/admin/customers");
  await signIn(page);
  await expect(page.getByRole("heading", { level: 1, name: "Customers" })).toBeVisible();
  await expect(page.locator(".bc-head .bc-sub")).toHaveText(/^[\d,]+ customers? · [\d,]+ owes? \$[\d,]+\.\d\d/);

  // Owing, found by name: what they owe, with what of it is overdue under it in red, and the foot adding it up.
  const tabs = page.getByRole("navigation", { name: "Customers", exact: true });
  await tabs.getByRole("link", { name: /^Owing/ }).click();
  await expect(page).toHaveURL("/admin/customers?status=owing");
  await page.getByRole("searchbox", { name: "Find a customer, contact or email" }).fill(name);
  await expect(page).toHaveURL(/status=owing&q=|q=.*status=owing/);
  const row = page.getByRole("row").filter({ hasText: name });
  const balance = row.locator("td.bc-money");
  await expect(balance.locator(".d-block")).toHaveText("$3,607.50");
  await expect(balance.locator(".text-danger")).toHaveText("$1,200.00 overdue");
  const foot = page.locator("tfoot");
  await expect(foot).toContainText("1 customer owes");
  await expect(foot.locator(".bc-money")).toHaveText("$3,607.50");

  // Overdue keeps the words looked for, and has them, with the same figures; the foot is Owing's alone.
  await tabs.getByRole("link", { name: /^Overdue/ }).click();
  await expect(page).toHaveURL(/status=overdue/);
  await expect(balance.locator(".text-danger")).toHaveText("$1,200.00 overdue");
  await expect(page.locator("tfoot")).toHaveCount(0);

  // Their page: the balance, how many invoices are open, when the next falls due and what is overdue, and the balance
  // over the year beside it.
  await row.getByRole("link", { name, exact: true }).click();
  await expect(page).toHaveURL(`/admin/customers/${customer.slug}`);
  const standing = page.locator(".card").filter({ hasText: "Balance due" });
  await expect(standing.locator(".bc-figure")).toHaveText("$3,607.50");
  await expect(standing).toContainText(
    /2 open invoices · next due [A-Z][a-z]{2} \d{1,2}(, \d{4})? · \$1,200\.00 overdue/,
  );
  await expect(page.getByRole("img", { name: "The balance over the last twelve months" })).toBeVisible();
  // Send a statement, beside it, opens the window that emails it (e2e/statements.spec.ts), and the Invoices tab's
  // Statement opens it as a PDF.
  await expect(standing.getByRole("button", { name: "Send a statement" })).toBeVisible();
  const statement = await page.request.get(`/api/v1/admin/customers/${customer.slug}/statement`);
  expect(statement.status()).toBe(200);
  expect(statement.headers()["content-type"]).toBe("application/pdf");

  // Open invoices, the soonest due first, each with its status; a row opens its invoice.
  const open = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Open invoices" }) });
  const rows = open.locator("tbody tr");
  await expect(rows).toHaveCount(2);
  await expect(rows.nth(0)).toContainText(late);
  await expect(rows.nth(0)).toContainText("Wedding flowers");
  await expect(rows.nth(0)).toContainText("$1,200.00");
  await expect(rows.nth(0).locator(".bc-badge")).toHaveText("Overdue");
  await expect(rows.nth(1)).toContainText(due);
  await expect(rows.nth(1)).toContainText("$2,407.50");
  await expect(rows.nth(1).locator(".bc-badge")).toHaveText("Due");
  await rows.nth(1).getByRole("link", { name: due }).click();
  await expect(page).toHaveURL(`/admin/invoices/${due}`);
  await page.goBack();

  // All invoices leads to the Invoices tab, which says what they were billed this year and what is open.
  await open.getByRole("link", { name: "All invoices" }).click();
  await expect(page).toHaveURL(`/admin/customers/${customer.slug}/invoices`);
  await expect(page.locator(".card-header .bc-sub")).toHaveText(
    `${billedThisYear(lateOn, today)} billed · $3,607.50 open`,
  );

  // The invoices list says what every open invoice comes to.
  await page.goto("/admin/invoices");
  await expect(page.locator(".bc-head .bc-sub")).toHaveText(/^[\d,]+ invoices? this year · .+ outstanding$/);
});
