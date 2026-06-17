// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { inbox, newEmail } from "./mail";
import { ADMIN, OWN_SERVERS } from "./server";
import { startWithAdmin, type Started } from "./start";

// Credit notes through the real server: one issued on New credit note against an invoice and applied to it there and
// then, which the invoice then shows paid in part, emailed to the customer with its PDF; and one kept as account
// credit, which comes off the customer's next invoice as that is sent, as the customer's Credit tab then says; two
// refunded to the card the customer paid with on Pay, through the development stand-in for Stripe, one from its page
// and one as it is issued, which leave the invoice that payment paid paid; and one applied to an invoice that is then
// voided, which gives the credit note its share back, and which is then voided itself. Credit notes are numbered by a
// count of their own, from the first, so each test has a server to itself, with its first Admin, on a port no other
// test running at once has.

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

// payByCard signs the customer whose contact is at email in to the portal, with a link emailed to them, and pays all
// they owe on Pay with the stand-in's test Visa, as they would. It answers the payment's number.
//
// It waits for the sign-in link by its subject rather than for the next email to come: the invoice sent just before
// is emailed to the same address by the outbox's worker, and may arrive after the link was asked for.
async function payByCard(page: Page, email: string): Promise<string> {
  const links = () => inbox(email, server!.log).filter((m) => m.subject === "Sign-in link");
  const seen = links().length;
  const api = await request.newContext({ baseURL: server!.address });
  expect((await api.post("/api/v1/portal/sign-in-links", { data: { email } })).status()).toBe(200);
  await api.dispose();
  await expect
    .poll(() => links().length, { message: `a sign-in link to ${email}`, timeout: 15_000 })
    .toBeGreaterThan(seen);
  const mail = links().at(-1)!;
  const link = new RegExp(`${server!.address.replaceAll(".", "\\.")}/sign-in/link#[A-Za-z0-9_-]+`).exec(mail.text);
  expect(link, "a sign-in link in the email").not.toBeNull();
  await page.goto(link![0]);
  await expect(page).toHaveURL(at("/"));
  await page.goto(at("/pay"));
  await page.getByLabel("Card number").fill("4242 4242 4242 4242");
  await page.getByLabel("Expiry").fill("12 / 30");
  await page.getByLabel("Security code").fill("123");
  await page.getByLabel("ZIP code").fill("04101");
  await page.getByRole("button", { name: /^Pay / }).click();
  await expect(page).toHaveURL(/\/paid\/PAY-\d{4}-\d{4}$/);
  return page.url().split("/paid/")[1]!;
}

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
  await expect(page.getByRole("article")).toContainText("Credit applied−$150.00");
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
  await expect(page.getByRole("article")).toContainText("Credit applied−$30.00");
  await expect(page.getByText(`Account credit from ${note}`)).toBeVisible();

  // The credit is used up, so the tab says so, and the credit note says where it went.
  await page.goto(at(`/admin/customers/${slug}/credit`));
  await expect(page.getByText("No account credit")).toBeVisible();
  await expect(notes.locator("tbody tr")).toContainText(`Applied to ${invoice.number}`);
  await notes.getByRole("link", { name: note }).click();
  await expect(page.getByText(`the next invoice after it was issued.`)).toBeVisible();
  await api.dispose();
});

test("a credit note goes back to the card the customer paid with, from its page or as it is issued", async ({
  page,
}) => {
  const api = await staff();
  const email = `heron-${test.info().project.name}@creditnotes.example`;
  const slug = await customer(api, "Heron Bakery", email);
  const invoice = await sent(api, slug, email, "Menu boards", 40_000);
  const payment = await payByCard(page, email);
  const issued = await api.post("/api/v1/admin/credit-notes", {
    data: {
      customer: slug,
      invoice: "",
      reason: "Boards delivered late",
      amount: 5_000,
      taxable: false,
      apply: false,
      email: false,
    },
  });
  expect(issued.status()).toBe(201);
  const { number: kept } = (await issued.json()) as { number: string };

  // Kept as credit, it goes back from its page, through the payment its window names, to the card.
  await signIn(page);
  await page.goto(at(`/admin/credit-notes/${kept}`));
  await page.locator("[data-test=side]").getByRole("button", { name: "Refund it" }).click();
  const refunding = page.getByRole("dialog", { name: `Refund ${kept}?` });
  await expect(refunding).toContainText(`$50.00 goes back through ${payment}, paid `);
  await expect(refunding).toContainText("The money goes back to Visa ••4242 in 5 to 10 days.");
  await refunding.getByRole("button", { name: "Refund $50.00" }).click();
  await expect(toast(page, `$50.00 of ${kept} refunded.`)).toBeVisible();
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Refunded");
  await expect(page.locator("[data-test=refunded]")).toContainText("Refunded to Visa ••4242 on ");
  await expect(page.locator("[data-test=refunded]")).toContainText("Nothing is left to use.");
  await expect(page.locator(".bc-tl")).toContainText(`${ADMIN.name} refunded it to Visa ••4242`);

  // Refunded as it is issued, through the same payment, as New credit note says before it is.
  await page.goto(at(`/admin/credit-notes/new?customer=${slug}`));
  await page.getByLabel("Reason").fill("A board misspelled");
  await page.getByLabel("Amount").fill("30.00");
  await expect(page.getByText(`Through ${payment}, paid `)).toBeVisible();
  await page.getByRole("radio", { name: "Refund it" }).check();
  await expect(page.locator("[data-test=when-issued]")).toContainText("Refunded to Visa ••4242$30.00");
  await page.getByRole("button", { name: "Issue credit note" }).click();
  await expect(toast(page, /Credit note CN-\d{4}-0002 issued\./)).toBeVisible();
  await expect(page.locator("[data-test=refunded]")).toContainText("Refunded to Visa ••4242 on ");

  // The invoice the payment paid stays paid; Credit notes counts what went back, and the Refunds tab lists each
  // refund by its credit note.
  await page.goto(at(`/admin/invoices/${invoice.number}`));
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Paid");
  await page.goto(at("/admin/credit-notes"));
  await expect(page.locator(".bc-kpi").filter({ hasText: "Refunded" })).toContainText("$80.00");
  await page.goto(at("/admin/payments?show=refunds"));
  await expect(page.locator("tbody tr").filter({ hasText: kept })).toContainText("$50.00");
  await expect(page.locator("tbody tr").filter({ hasText: /CN-\d{4}-0002/ })).toContainText("$30.00");
  await api.dispose();
});

test("an invoice voided gives a credit note its share back, and the credit note voided takes back what is left", async ({
  page,
}) => {
  const api = await staff();
  const email = `plover-${test.info().project.name}@creditnotes.example`;
  const slug = await customer(api, "Plover Studio", email);
  const invoice = await sent(api, slug, email, "Logo refresh", 20_000);
  const issued = await api.post("/api/v1/admin/credit-notes", {
    data: {
      customer: slug,
      invoice: invoice.number,
      reason: "Two rounds of changes left out",
      amount: 5_000,
      taxable: false,
      apply: true,
      email: false,
    },
  });
  expect(issued.status()).toBe(201);
  const { number: note } = (await issued.json()) as { number: string };

  // Only the credit note paid any of the invoice, so it can be voided, which gives the credit note its share back.
  await signIn(page);
  await page.goto(at(`/admin/invoices/${invoice.number}`));
  await page.getByRole("button", { name: "More" }).click();
  await page.locator(".bc-head .dropdown-menu").getByRole("button", { name: "Void invoice" }).click();
  const voiding = page.getByRole("dialog", { name: `Void ${invoice.number}?` });
  await voiding.getByRole("textbox", { name: "Why" }).fill("Billed to the wrong studio.");
  await voiding.getByRole("textbox", { name: `Type ${invoice.number} to confirm` }).fill(invoice.number);
  await voiding.getByRole("button", { name: "Void invoice" }).click();
  await expect(toast(page, `${invoice.number} is void.`)).toBeVisible();

  // The credit note is open again, all of it kept as credit, and says why.
  await page.goto(at(`/admin/credit-notes/${note}`));
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Open");
  await expect(page.locator("[data-test=kept]")).toContainText("$50.00 comes off Plover Studio's next invoice");
  await expect(page.locator(".bc-tl")).toContainText(
    `${ADMIN.name} voided ${invoice.number}, which gave $50.00 back to it`,
  );

  // Voided, its number typed, it takes back what is left, and is sent no more.
  await page.locator("[data-test=side]").getByRole("button", { name: "Void" }).click();
  const voidingNote = page.getByRole("dialog", { name: `Void ${note}?` });
  const confirm = voidingNote.getByRole("button", { name: "Void credit note" });
  await expect(confirm).toBeDisabled();
  await voidingNote.getByRole("textbox", { name: `Type ${note} to confirm` }).fill(note);
  await confirm.click();
  await expect(toast(page, `${note} is void.`)).toBeVisible();
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Void");
  await expect(page.locator("[data-test=void]")).toContainText(`Void. ${ADMIN.name} voided it on `);
  await expect(page.locator("[data-test=void]")).toContainText("taking back the $50.00 left of it.");
  await expect(page.locator(".bc-head").getByRole("button", { name: "Send" })).toHaveCount(0);

  // The customer holds no credit.
  await page.goto(at(`/admin/customers/${slug}/credit`));
  await expect(page.getByText("No account credit")).toBeVisible();
  await api.dispose();
});
