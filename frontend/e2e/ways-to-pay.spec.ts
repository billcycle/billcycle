// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { inbox, type Email } from "./mail";
import { ADMIN, OWN_SERVERS } from "./server";
import { openSignInLink } from "./signin";
import { startWithAdmin, type Started } from "./start";

// An invoice with ways to pay of its own, through the real server: staff turn cards and part payments off for one draft
// on How they can pay, and send it. The invoice then says the ways left, its emailed link offers those alone, and the
// portal's Pay page, with it ticked beside an invoice that takes every way, offers only what both take, and no part. The
// card's fee and the part payments are settings every test paying on the shared server would be offered, so the test has
// a server to itself, with its first Admin, on a port no other test running at once has.

let server: Started | undefined;

test.beforeEach(async () => {
  server = await startWithAdmin(OWN_SERVERS + test.info().parallelIndex);
});

test.afterEach(async () => {
  await server?.stop();
});

const EMAIL = "office@harborpine.example";

// at is path on the test's own server.
function at(path: string): string {
  return `${server!.address}${path}`;
}

// email waits for the email to EMAIL with subject, which the outbox sends a moment after the page that queued it answers.
async function email(subject: string): Promise<Email> {
  const titled = () => inbox(EMAIL, server!.log).filter((m) => m.subject === subject);
  await expect
    .poll(() => titled().length, { message: `an email to ${EMAIL}: ${subject}`, timeout: 15_000 })
    .toBeGreaterThan(0);
  return titled().at(-1)!;
}

// draft writes Harbor Pine Dental a draft of one line, dated today and due in 30 days, and answers its ID.
async function draft(api: APIRequestContext, title: string, cents: number): Promise<number> {
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const made = await api.post("/api/v1/admin/invoices", {
    data: {
      customer: "harbor-pine-dental",
      send_to: [EMAIL],
      title,
      issued_on: today,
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
  return ((await made.json()) as { id: number }).id;
}

// signIn signs the customer in to the portal, with a link emailed to them.
async function signIn(page: Page, api: APIRequestContext): Promise<void> {
  expect((await api.post("/api/v1/portal/sign-in-links", { data: { email: EMAIL } })).status()).toBe(200);
  const mail = await email("Sign-in link");
  const link = new RegExp(`${server!.address.replaceAll(".", "\\.")}/sign-in/link#[A-Za-z0-9_-]+`).exec(mail.text);
  expect(link, "a sign-in link in the email").not.toBeNull();
  await openSignInLink(page, link![0]);
  await expect(page).toHaveURL(at("/"));
}

test("staff turn cards off for one invoice, and its customer is offered only what is left of the ways to pay", async ({
  page,
}) => {
  const api = await request.newContext({ baseURL: server!.address });
  const session = await api.post("/api/v1/admin/sessions", {
    data: { username: ADMIN.username, password: ADMIN.password },
  });
  expect(session.status()).toBe(201);
  const added = await api.post("/api/v1/admin/customers", {
    data: { name: "Harbor Pine Dental", contact: "Dana Whitlock", email: EMAIL },
  });
  expect(added.status()).toBe(201);
  const set = await api.patch("/api/v1/admin/settings/payments", {
    data: { card_fee: true, card_fee_percent: 3, card_fee_fixed: 0, part_payments: true, part_payment_least: 5000 },
  });
  expect(set.status()).toBe(200);
  const care = await draft(api, "Website care", 50_000);
  const sent = await api.post(`/api/v1/admin/invoices/drafts/${care}/send`, {
    data: { to: [EMAIL], subject: "New invoice: Website care", message: "Here is this month's invoice." },
  });
  expect(sent.status()).toBe(200);
  const open = await draft(api, "Workstation replacements", 60_000);

  // The draft takes every way to start, as Settings › Payments has it. Staff turn cards and part payments off, and send
  // it, which keeps the draft first.
  await page.goto(at(`/admin/invoices/drafts/${open}`));
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
  const ways = page.locator(".card").filter({ has: page.getByRole("heading", { name: "How they can pay" }) });
  await expect(ways.getByRole("checkbox", { checked: true })).toHaveCount(4);
  await ways.getByRole("checkbox", { name: "Card, with the 3% fee" }).uncheck();
  await ways.getByRole("switch", { name: "Allow part payments, at least $50.00" }).uncheck();
  await page.getByRole("button", { name: "Send", exact: true }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Send invoice" }).click();
  await expect(page).toHaveURL(/\/admin\/invoices\/[A-Z]+-\d{4}-\d{4}$/);
  const number = page.url().split("/invoices/")[1]!;
  await expect(page.locator(".bc-sheet-notes")).toContainText(": PayPal or bank account. ");

  // Its link offers those ways alone, all of it at once.
  const link = /https?:\/\/\S+\/i\/[A-Za-z0-9_-]+/.exec((await email("New invoice: Workstation replacements")).text);
  expect(link, "the invoice's link in the email").not.toBeNull();
  await page.goto(link![0]);
  await expect(page.getByText("PayPal or US bank account.")).toBeVisible();
  await page.getByRole("button", { name: "Pay $600.00" }).click();
  await expect(page.getByText("or pay from a bank account")).toBeVisible();
  await expect(page.locator(".bc-paytab")).toHaveText(["US bank account No fee"]);

  // On Pay, with both invoices ticked, only what both take is offered, and why; with the other alone, a card too, and a
  // part of it.
  await signIn(page, api);
  await page.goto(at("/pay"));
  await expect(page.getByText("2 invoices · $1,100.00 due")).toBeVisible();
  await expect(page.getByText(`${number} can't be paid by card.`)).toBeVisible();
  await expect(page.getByText(`${number} can't be paid in part.`)).toBeVisible();
  await expect(page.locator(".bc-paytab")).toHaveText(["US bank account No fee"]);
  await expect(page.getByRole("radio", { name: "Part of it" })).toHaveCount(0);
  await page.getByRole("checkbox", { name: `Pay ${number}` }).uncheck();
  await expect(page.locator(".bc-paytab")).toHaveText(["Card +3% fee", "US bank account No fee"]);
  await expect(page.getByRole("radio", { name: "Part of it" })).toBeVisible();
  await expect(page.getByText("can't be paid by card")).toHaveCount(0);
  await api.dispose();
});
