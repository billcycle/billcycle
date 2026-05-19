// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { inbox, newEmail } from "./mail";
import { ADMIN, OWN_SERVERS } from "./server";
import { startWithAdmin, type Started } from "./start";

// Credit notes through the real server: one issued on New credit note against an invoice and applied to it there and
// then, which the invoice then shows paid in part, emailed to the customer with its PDF; and one kept as account
// credit, which comes off the customer's next invoice as that is sent, as the customer's Credit tab then says. Credit
// notes are numbered by a count of their own, from the first, so each test has a server to itself, with its first
// Admin, on a port no other test running at once has.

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

// customer adds a customer whose invoices go to email, and answers their slug.
async function customer(api: APIRequestContext, name: string, email: string): Promise<string> {
  const added = await api.post("/api/v1/admin/customers", { data: { name, email } });
  expect(added.status()).toBe(201);
  return ((await added.json()) as { slug: string }).slug;
}

// sent writes an invoice of one untaxed line to the customer, dated today, and sends it, and answers it as sent.
async function sent(
  api: APIRequestContext,
  slug: string,
  email: string,
  title: string,
  price: number,
): Promise<{ number: string; amount_credit: number; balance: number }> {
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const made = await api.post("/api/v1/admin/invoices", {
    data: {
      customer: slug,
      send_to: [email],
      title,
      issued_on: today,
      terms_days: 15,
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
          unit_price: price,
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
    data: { to: [email], subject: `New invoice: ${title}`, message: "Here it is." },
  });
  expect(sending.status()).toBe(200);
  return (await sending.json()) as { number: string; amount_credit: number; balance: number };
}

test("a credit note applied to an invoice as it is issued pays part of it, and is emailed with its PDF", async ({
  page,
}) => {
  const api = await staff();
  const email = `kestrel-${test.info().project.name}@creditnotes.example`;
  const slug = await customer(api, "Kestrel Law", email);
  const invoice = await sent(api, slug, email, "Contract review", 40_000);
  await newEmail(email, 0, server!.log);
  const year = invoice.number.split("-")[1];
  const note = `CN-${year}-0001`;

  // New credit note, from the invoice: it is applied to that invoice unless told otherwise, and emailed.
  await signIn(page);
  await page.goto(at(`/admin/credit-notes/new?customer=${slug}&invoice=${invoice.number}`));
  await expect(page.getByText(`It takes the number ${note} when issued.`)).toBeVisible();
  await page.getByLabel("Reason").fill("An hour billed twice");
  await page.getByLabel("Amount").fill("150.00");
  await expect(page.getByRole("radio", { name: `Apply it to ${invoice.number} now` })).toBeChecked();
  await expect(page.getByText("The balance goes from $400.00 to $250.00.")).toBeVisible();
  await page.getByRole("button", { name: "Issue credit note" }).click();
  await expect(toast(page, `Credit note ${note} issued.`)).toBeVisible();
  await expect(page).toHaveURL(at(`/admin/credit-notes/${note}`));
  await expect(page.getByText(`Applied in full to ${invoice.number} as it was issued.`)).toBeVisible();

  // The invoice owes the rest, and lists what the credit note paid with its payments, which leads to it.
  await page.goto(at(`/admin/invoices/${invoice.number}`));
  await expect(page.getByRole("article")).toContainText("Credit applied-$150.00");
  await expect(page.locator(".card").first().locator(".bc-figure")).toHaveText("$250.00");
  const paid = page.getByRole("link", { name: `$150.00 · ${note}` });
  await expect(paid).toBeVisible();
  await paid.click();
  await expect(page).toHaveURL(at(`/admin/credit-notes/${note}`));

  // Its PDF, as the page's PDF opens it.
  const pdf = await api.get(`/api/v1/admin/credit-notes/${note}/pdf`);
  expect(pdf.status()).toBe(200);
  expect(pdf.headers()["content-type"]).toBe("application/pdf");
  expect((await pdf.body()).subarray(0, 5).toString()).toBe("%PDF-");

  // The customer is emailed it, with its PDF, and told where it went.
  const told = await newEmail(email, 1, server!.log);
  expect(told.subject).toBe(`Credit note ${note}`);
  expect(told.attachments).toEqual([`${note} Kestrel Law.pdf`]);
  expect(told.text).toContain(`We have issued credit note ${note} to Kestrel Law. It is attached to this email.`);
  expect(told.text).toContain("Reason: An hour billed twice");
  expect(told.text).toContain(`It has been applied to ${invoice.number}, which now owes $250.00.`);
  expect(inbox(email, server!.log)).toHaveLength(2);
  await api.dispose();
});

test("a credit note kept as account credit comes off the customer's next invoice as it is sent", async ({ page }) => {
  const api = await staff();
  const email = `osprey-${test.info().project.name}@creditnotes.example`;
  const slug = await customer(api, "Osprey Marine", email);
  const issued = await api.post("/api/v1/admin/credit-notes", {
    data: {
      customer: slug,
      invoice: "",
      reason: "Mooring fee refunded",
      amount: 3_000,
      taxable: false,
      apply: false,
      email: false,
    },
  });
  expect(issued.status()).toBe(201);
  const { number: note } = (await issued.json()) as { number: string };

  // The customer's Credit tab holds it, from the credit note, which it lists too.
  await signIn(page);
  await page.goto(at(`/admin/customers/${slug}/credit`));
  const credit = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Credit", exact: true }) });
  await expect(credit.locator("tbody tr")).toContainText(note);
  await expect(credit.locator("tbody tr")).toContainText("Mooring fee refunded");
  await expect(credit.locator("tfoot")).toContainText("Account credit$30.00");
  const notes = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Credit notes" }) });
  await expect(notes.locator("tbody tr")).toContainText("Kept as account credit");

  // Their next invoice takes it as it is sent.
  const invoice = await sent(api, slug, email, "Winter storage", 10_000);
  expect(invoice.amount_credit).toBe(3_000);
  expect(invoice.balance).toBe(7_000);
  await page.goto(at(`/admin/invoices/${invoice.number}`));
  await expect(page.getByRole("article")).toContainText("Credit applied-$30.00");
  await expect(page.getByText(`Account credit from ${note}`)).toBeVisible();

  // The credit is used up, so the tab says so, and the credit note says where it went.
  await page.goto(at(`/admin/customers/${slug}/credit`));
  await expect(page.getByText("No account credit")).toBeVisible();
  await expect(notes.locator("tbody tr")).toContainText(`Applied to ${invoice.number}`);
  await notes.getByRole("link", { name: note }).click();
  await expect(page.getByText(`the next invoice after it was issued.`)).toBeVisible();
  await api.dispose();
});
