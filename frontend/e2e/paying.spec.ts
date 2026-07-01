// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { emailTitled, inbox } from "./mail";
import { ADDRESS, ADMIN } from "./server";

// Paying online through the real server, with the development stand-in's test cards and bank accounts, numbered as
// Stripe's are. A customer signed in to the portal pays an invoice on Pay, with the card fee on top: a card the bank
// declines says so, a card whose bank wants the payment approved opens the bank's window, and approved, the page after
// paying says what was paid, and where its receipt went. Whoever has an invoice's emailed link pays it there, without
// signing in, and keeps its receipt, and the payment's trail says it was paid from the link. Staff see the payment
// named by its card, and give it back to the card: part with the card fee kept, then the rest with the fee, after which
// the invoice is due again. A payment from a bank account is on its way until the bank answers, which the development
// server says when asked: cleared, the receipt comes and the invoice is paid; returned, the invoice is due again, and
// the customer is told. A card or bank account saved in Payment methods pays on Pay with nothing typed; a card is
// replaced through the bank's window, and removed. Staff charge a saved card for an invoice from its page, with the
// customer's agreement, and remove one from the customer's page, where they also ask a customer with none saved for a
// method, which emails the customer their Payment methods to add one at. A customer with account credit uses it on an
// invoice from Payments, whose page then says credit paid it. One server serves every test in both browsers
// (e2e/global-setup.ts), so each test's customer has an address no other test uses; every test sets the same 3% card
// fee, which no other spec reads. PayPal is offered beside a card and a bank account, with no fee, as BillCycle's own
// settings have it, which no test changes on that server.

// mine is an address no other test uses, in either browser, on a retry included, and a name to go with it.
function mine(who: string): { email: string; name: string } {
  const info = test.info();
  const tag = `${info.project.name} ${info.workerIndex} ${info.retry}`;
  return { email: `${who}.${tag.replaceAll(" ", ".")}@harborpine.example`, name: `Harbor Pine ${who} ${tag}` };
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

// The customer owing added for each address, by slug, so that owingMore can send them another invoice.
const customers = new Map<string, string>();

// owing adds a customer whose contact is at email, sends them an invoice dated today for one line of cents, due in 30
// days, and charges cards 3% on top, as Settings › Payments sets it. It answers the invoice's number.
async function owing(who: { email: string; name: string }, title: string, cents: number): Promise<string> {
  const api = await staff();
  const added = await api.post("/api/v1/admin/customers", {
    data: { name: who.name, contact: "Dana Whitlock", email: who.email },
  });
  expect(added.status()).toBe(201);
  const { slug } = (await added.json()) as { slug: string };
  customers.set(who.email, slug);
  const number = await invoice(api, slug, who.email, title, cents);
  const fee = await api.patch("/api/v1/admin/settings/payments", {
    data: { card_fee: true, card_fee_percent: 3, card_fee_fixed: 0 },
  });
  expect(fee.status()).toBe(200);
  await api.dispose();
  return number;
}

// owingMore sends the customer owing added for who another invoice, as owing sent the first.
async function owingMore(who: { email: string }, title: string, cents: number): Promise<string> {
  const api = await staff();
  const number = await invoice(api, customers.get(who.email)!, who.email, title, cents);
  await api.dispose();
  return number;
}

// invoice sends the customer slug an invoice dated today for one line of cents, due in 30 days, to email. It answers
// the invoice's number.
async function invoice(
  api: APIRequestContext,
  slug: string,
  email: string,
  title: string,
  cents: number,
): Promise<string> {
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const made = await api.post("/api/v1/admin/invoices", {
    data: {
      customer: slug,
      send_to: [email],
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
  const { id } = (await made.json()) as { id: number };
  const sent = await api.post(`/api/v1/admin/invoices/drafts/${id}/send`, {
    data: { to: [email], subject: `New invoice: ${title}`, message: "Here is this month's invoice." },
  });
  expect(sent.status()).toBe(200);
  const { number } = (await sent.json()) as { number: string };
  return number;
}

// network is an address of a network of its own, for each link a test asks for: the server takes only so many sign-in
// links from one network, and every test runs on this machine, which the server trusts as its proxy (e2e/start.ts).
let networks = 0;
function network(): string {
  const info = test.info();
  return `10.${info.project.name === "firefox" ? 4 : 3}.${info.workerIndex % 250}.${(networks++ % 250) + 1}`;
}

// signIn signs the customer whose contact is at email in to the portal, with a link emailed to them, as they would.
async function signIn(page: Page, email: string): Promise<void> {
  const links = () => inbox(email).filter((m) => m.subject === "Sign-in link");
  const seen = links().length;
  const api = await request.newContext({ baseURL: ADDRESS, extraHTTPHeaders: { "X-Forwarded-For": network() } });
  expect((await api.post("/api/v1/portal/sign-in-links", { data: { email } })).status()).toBe(200);
  await api.dispose();
  await expect
    .poll(() => links().length, { message: `a sign-in link to ${email}`, timeout: 15_000 })
    .toBeGreaterThan(seen);
  const link = new RegExp(`${ADDRESS.replaceAll(".", "\\.")}/sign-in/link#[A-Za-z0-9_-]+`).exec(links().at(-1)!.text);
  expect(link, "a sign-in link in the email").not.toBeNull();
  await page.goto(link![0]);
  await expect(page).toHaveURL("/");
}

// card types a test card into the stand-in's card field, good until the end of 2030.
async function card(page: Page, number: string): Promise<void> {
  await page.getByLabel("Card number").fill(number);
  await page.getByLabel("Expiry").fill("12 / 30");
  await page.getByLabel("Security code").fill("123");
  await page.getByLabel("ZIP code").fill("04101");
}

// bankAccount types a bank account at Stripe's test bank into the stand-in's bank account field: 000123456789 clears,
// and 000222222227 is returned for want of money.
async function bankAccount(page: Page, account: string): Promise<void> {
  await page.locator("label.bc-paytab", { hasText: "US bank account" }).click();
  await expect(page.getByText("Type your routing and account numbers.")).toBeVisible();
  await page.getByLabel("Routing number").fill("110000000");
  await page.getByLabel("Account number").fill(account);
}

// bankAnswers has the stand-in's bank answer for the payment numbered number, as a bank would days later: "clear" or
// "return".
async function bankAnswers(number: string, kind: "clear" | "return"): Promise<void> {
  const api = await staff();
  expect((await api.post(`/api/v1/admin/dev/payments/${number}/events`, { data: { kind } })).status()).toBe(204);
  await api.dispose();
}

// pays pays all the customer owes on Pay by the card numbered number, which asks nothing more, and answers the
// payment's number from the page after paying.
async function pays(page: Page, number: string): Promise<string> {
  await page.goto("/pay");
  await expect(page.getByRole("heading", { name: "Pay invoices" })).toBeVisible();
  await card(page, number);
  await page.getByRole("button", { name: /^Pay / }).click();
  await expect(page).toHaveURL(/\/paid\/PAY-\d{4}-\d{4}$/);
  return page.url().split("/paid/")[1]!;
}

test("a customer pays an invoice by card on Pay, after a declined card and the bank's window", async ({ page }) => {
  const harbor = mine("pays");
  const invoice = await owing(harbor, "Patient portal integration", 95_000);
  await signIn(page, harbor.email);

  // Pay offers what is owed, with the card fee on top before anything is charged.
  await page.goto("/pay");
  await expect(page.getByRole("heading", { name: "Pay invoices" })).toBeVisible();
  await expect(page.getByText(invoice).first()).toBeVisible();
  const pay = page.getByRole("button", { name: "Pay $978.50" });
  await expect(pay).toBeVisible();

  // A card the bank declines is refused in plain words, and nothing is paid.
  await card(page, "4000 0000 0000 0002");
  await pay.click();
  await expect(page.getByText("Your card was declined.")).toBeVisible();
  await expect(page).toHaveURL("/pay");

  // A card whose bank wants the payment approved opens the bank's window; refused there, nothing is paid either, and
  // the same amount is still owed.
  await card(page, "4000 0025 0000 3155");
  await pay.click();
  const bank = page.getByRole("dialog", { name: "Approve this payment" });
  await expect(bank).toBeVisible();
  await bank.getByRole("button", { name: "Refuse" }).click();
  await expect(bank).toBeHidden();
  await expect(page.getByText("The payment wasn't approved.")).toBeVisible();
  await expect(page).toHaveURL("/pay");

  // Paid again with the same card, the bank's window opens again, and this time the payment is approved.
  await card(page, "4000 0025 0000 3155");
  await pay.click();
  await expect(bank).toBeVisible();
  await bank.getByRole("button", { name: "Approve" }).click();

  // Approved, the page after paying says what was paid, how, and where the receipt went.
  await expect(page).toHaveURL(/\/paid\/PAY-\d{4}-\d{4}$/);
  await expect(page.getByRole("heading", { name: "Payment received" })).toBeVisible();
  await expect(page.getByText("Thank you. Your invoice is paid.")).toBeVisible();
  await expect(page.getByText(/^Charged to Visa ••3155 · /)).toBeVisible();
  await expect(page.getByText(`${invoice} · Patient portal integration`)).toBeVisible();
  await expect(page.getByText(/^Receipt RCT-\d{4}-\d{4} is on its way to /)).toContainText(harbor.email);

  // The invoice is paid, in the portal and to staff, who see the payment named by its card.
  const number = page.url().split("/paid/")[1]!;
  await page.goto(`/invoices/${invoice}`);
  await expect(page.getByText("Visa ••3155").first()).toBeVisible();

  // The Invoices page has nothing left to pay, and lists the invoice under Paid with the card it was paid by.
  await page.goto("/invoices");
  await expect(page.getByText("All paid up: thank you.")).toBeVisible();
  await expect(page.getByText("No invoices to pay.")).toBeVisible();
  const paidCard = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Paid", exact: true }) });
  await expect(paidCard.getByText("1 invoice this year · $950.00")).toBeVisible();
  await expect(paidCard.getByRole("row").filter({ hasText: invoice })).toContainText("Visa ••3155");
  const api = await staff();
  const paid = (await (await api.get(`/api/v1/admin/payments/${number}`)).json()) as {
    amount: number;
    fee: number;
    card: string;
    last4: string;
    provider: string;
  };
  expect(paid).toMatchObject({ amount: 95_000, fee: 2_850, card: "visa", last4: "3155", provider: "dev" });
  await api.dispose();
});

test("whoever has an invoice's emailed link pays it by card without signing in, and keeps its receipt", async ({
  page,
}) => {
  const who = mine("link");
  const number = await owing(who, "Workstation replacements", 233730);
  const emails = () => inbox(who.email).filter((m) => m.subject === "New invoice: Workstation replacements");
  await expect
    .poll(() => emails().length, { message: `the invoice's email to ${who.email}`, timeout: 15_000 })
    .toBeGreaterThan(0);
  const link = new RegExp(`${ADDRESS.replaceAll(".", "\\.")}/i/[A-Za-z0-9_-]+`).exec(emails().at(-1)!.text);
  expect(link, "the invoice's link in the email").not.toBeNull();

  await page.goto(link![0]);
  await expect(page.getByText("Opened from your email link")).toBeVisible();
  await expect(page.getByText("Card (+3% fee), PayPal or US bank account (no fee).")).toBeVisible();
  await page.getByRole("button", { name: "Pay $2,337.30" }).click();
  await expect(page.getByText(`Paying ${number}`)).toBeVisible();
  await expect(page.getByText("Card processing fee, 3%")).toBeVisible();
  await card(page, "4242 4242 4242 4242");
  await page.getByRole("button", { name: "Pay $2,407.42" }).click();

  await expect(page.getByText("Paid. Thank you.")).toBeVisible();
  await expect(page.getByText(/^\$2,337\.30 by Visa ••4242 on .+\. A receipt is on its way to /)).toContainText(
    who.email,
  );
  const download = page.waitForEvent("download");
  await page.getByRole("link", { name: "Download receipt" }).click();
  expect((await download).suggestedFilename()).toMatch(/^RCT-\d{4}-\d{4} .+\.pdf$/);

  // The payment's trail says it was paid from the emailed link, not in the portal.
  const api = await staff();
  const listed = await api.get(`/api/v1/admin/payments?customer=${customers.get(who.email)}&when=any-time`);
  const [paid] = ((await listed.json()) as { items: { number: string }[] }).items;
  await api.dispose();
  await page.goto(`/admin/payments/${paid!.number}`);
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.locator(".bc-tl")).toContainText(`paid ${number} with Visa ••4242, from the emailed link`);
});

test("a customer pays an invoice from a bank account on Pay, which is on its way until the bank clears it", async ({
  page,
}) => {
  const harbor = mine("bank");
  const invoice = await owing(harbor, "Network refresh", 95_000);
  await signIn(page, harbor.email);

  // A bank account has no fee, and says it takes days to clear.
  await page.goto("/pay");
  await expect(page.getByRole("heading", { name: "Pay invoices" })).toBeVisible();
  await bankAccount(page, "000123456789");
  await expect(page.getByText("Bank account", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Pay $950.00" }).click();

  // The page after paying says the payment is on its way, from which bank, and when it should clear; no receipt yet.
  await expect(page).toHaveURL(/\/paid\/PAY-\d{4}-\d{4}$/);
  const number = page.url().split("/paid/")[1]!;
  await expect(page.getByRole("heading", { name: "Payment on its way" })).toBeVisible();
  await expect(page.getByText("Your bank payment has started.")).toBeVisible();
  await expect(page.getByText(/^From TEST BANK ••6789 · /)).toBeVisible();
  await expect(page.getByRole("note")).toContainText("A bank payment takes about four business days.");
  await expect(page.getByRole("link", { name: "Download receipt" })).toHaveCount(0);
  await emailTitled(harbor.email, "Payment received: pending until your bank clears it");

  // Until the bank answers, the invoice keeps all it owes, says the payment is clearing, and offers nothing to pay.
  await page.goto("/invoices");
  await expect(page.getByRole("row").filter({ hasText: invoice })).toContainText("Payment clearing");
  await page.goto(`/invoices/${invoice}`);
  await expect(
    page.getByText("A bank payment of $950.00 is clearing. Until the bank answers, nothing more is due."),
  ).toBeVisible();
  await expect(page.getByRole("link", { name: /^Pay / })).toHaveCount(0);

  // Cleared, the receipt comes, the invoice is paid, and the page after paying says the payment was received.
  await bankAnswers(number, "clear");
  await emailTitled(harbor.email, "Receipt for your payment");
  await page.goto("/invoices");
  await expect(page.getByText("All paid up: thank you.")).toBeVisible();
  await page.goto(`/paid/${number}`);
  await expect(page.getByRole("heading", { name: "Payment received" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Download receipt" })).toBeVisible();
});

test("whoever has an invoice's link pays it from a bank account, which the bank returns, and the invoice is due again", async ({
  page,
}) => {
  const who = mine("returned");
  const number = await owing(who, "Firewall renewal", 60_000);
  const emails = () => inbox(who.email).filter((m) => m.subject === "New invoice: Firewall renewal");
  await expect
    .poll(() => emails().length, { message: `the invoice's email to ${who.email}`, timeout: 15_000 })
    .toBeGreaterThan(0);
  const link = new RegExp(`${ADDRESS.replaceAll(".", "\\.")}/i/[A-Za-z0-9_-]+`).exec(emails().at(-1)!.text);
  expect(link, "the invoice's link in the email").not.toBeNull();

  await page.goto(link![0]);
  await page.getByRole("button", { name: "Pay $600.00" }).click();
  await expect(page.getByText(`Paying ${number}`)).toBeVisible();
  await bankAccount(page, "000222222227");
  await page.getByRole("button", { name: "Pay $600.00" }).click();

  // The page says the payment is on its way, and all of the invoice is clearing.
  await expect(page.getByText("Payment on its way.")).toBeVisible();
  await expect(
    page.getByText("A bank payment of $600.00 is clearing. Until the bank answers, nothing more is due."),
  ).toBeVisible();
  await expect(page.getByRole("button", { name: /^Pay / })).toHaveCount(0);

  // The bank returns it: the customer is told, and the invoice owes all of it again, to pay as before. Staff find the
  // payment clearing by the customer's name, which no other test's customer has.
  const api = await staff();
  const { items } = (await (
    await api.get(`/api/v1/admin/payments?show=pending&q=${encodeURIComponent(who.name)}`)
  ).json()) as {
    items: { number: string }[];
  };
  await api.dispose();
  expect(items).toHaveLength(1);
  await bankAnswers(items[0]!.number, "return");
  await emailTitled(who.email, "Your bank payment was returned");
  await page.reload();
  await expect(page.getByText("is clearing")).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Pay $600.00" })).toBeVisible();
});

test("staff give a card payment back to the card, part with the card fee kept, then the rest with the fee", async ({
  page,
}) => {
  const harbor = mine("refunded");
  const invoice = await owing(harbor, "Managed IT & website care", 95_000);
  await signIn(page, harbor.email);
  const number = await pays(page, "4242 4242 4242 4242");

  // Staff sign in on the payment's page, which says nothing has gone back, and what Stripe's stand-in keeps.
  await page.goto(`/admin/payments/${number}`);
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toContainText(number);
  const refunds = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Refunds" }) });
  await expect(refunds).toContainText(
    "Nothing refunded. Refund all or part, the card fee too; the stand-in keeps no fee of its own.",
  );

  // Part goes back to the card with the fee kept.
  await refunds.getByRole("button", { name: "Refund all or part" }).click();
  const dialog = page.getByRole("dialog", { name: "Refund a payment" });
  await expect(dialog).toBeVisible();
  await expect(dialog).toContainText("$950.00 and a $28.50 card fee, paid");
  await expect(dialog).toContainText("by Visa ••4242.");
  await expect(dialog.getByLabel("All of it, $978.50")).toBeChecked();
  await expect(dialog.getByLabel("Give back the card fee too")).toBeChecked();
  await expect(dialog).toContainText("The money goes back to Visa ••4242 in 5 to 10 days.");
  await dialog.getByLabel("Part of it").check();
  await dialog.getByLabel("Amount").fill("500");
  await dialog.getByLabel("Give back the card fee too").uncheck();
  await dialog.getByLabel("Why").selectOption({ label: "Service not delivered" });
  await dialog.getByRole("button", { name: "Refund $500.00" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Part refunded");
  await expect(page.locator(".alert-secondary")).toContainText("Service not delivered. The card fee was kept.");
  await expect(refunds).toContainText("to Visa ••4242 · by");
  await expect(refunds).toContainText("$478.50 can still be refunded.");

  // The rest goes back with the fee, from the head's Refund, and nothing more can.
  await page.locator(".bc-head").getByRole("button", { name: "Refund" }).click();
  await expect(dialog).toBeVisible();
  await expect(dialog).toContainText("$478.50 of it can still go back.");
  await expect(dialog.getByLabel("All of it, $478.50")).toBeChecked();
  await dialog.getByRole("button", { name: "Refund $478.50" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Refunded");
  await expect(page.locator(".bc-head").getByRole("button", { name: "Refund" })).toHaveCount(0);
  await expect(page.locator(".alert-secondary")).not.toContainText("The card fee was kept.");

  // The invoice owes all of it again.
  await page.goto(`/admin/invoices/${invoice}`);
  await expect(page.locator(".bc-head")).toContainText("Due");
});

test("a customer saves a card in Payment methods, pays with it, replaces it through the bank's window and removes it", async ({
  page,
}) => {
  const harbor = mine("saves");
  await owing(harbor, "Managed backups", 95_000);
  await signIn(page, harbor.email);

  // Payment methods is among the account's own places, and has nothing saved yet.
  await page.getByRole("navigation", { name: "Your account" }).getByRole("link", { name: "Payment methods" }).click();
  await expect(page).toHaveURL("/payment-methods");
  await expect(page.getByRole("heading", { name: "Payment methods", level: 1 })).toBeVisible();
  await expect(page.getByText("Nothing saved yet")).toBeVisible();

  // A card is saved in a window of its own, and nothing is charged.
  await page.getByRole("button", { name: "Add a card" }).click();
  const adding = page.getByRole("dialog", { name: "Add a card" });
  await expect(adding).toBeVisible();
  await expect(adding).toContainText("Nothing is charged now.");
  await card(page, "4242 4242 4242 4242");
  await adding.getByRole("button", { name: "Save card" }).click();
  await expect(adding).toBeHidden();
  await expect(page.getByText("Visa ••4242 is saved.")).toBeVisible();
  const saved = page.locator(".bc-method");
  await expect(saved).toHaveCount(1);
  await expect(saved).toContainText("Expires 12/30 · saved");

  // Pay offers it first, chosen, and pays with it, with nothing typed.
  await page.goto("/pay");
  const visa = page.locator("label.bc-method", { hasText: "Visa ••4242" });
  await expect(visa.getByRole("radio")).toBeChecked();
  await expect(page.getByText("Charged to Visa ••4242 now.")).toBeVisible();
  await page.getByRole("button", { name: "Pay $978.50" }).click();
  await expect(page).toHaveURL(/\/paid\/PAY-\d{4}-\d{4}$/);
  await expect(page.getByText(/^Charged to Visa ••4242 · /)).toBeVisible();

  // The card fee paid points to a bank account, which has none.
  await page.goto("/payment-methods");
  await expect(page.getByText("Skip the card fee with a bank account")).toBeVisible();
  await expect(page.getByText("You have paid $28.50 in card fees this year, 3% of each card payment.")).toBeVisible();

  // Replaced with a card whose bank wants it approved: the bank's window opens, and approved, the new card takes the
  // old one's place.
  await page.getByRole("button", { name: "Replace Visa ••4242" }).click();
  const replacing = page.getByRole("dialog", { name: "Replace Visa ••4242" });
  await expect(replacing).toContainText("Once the new one is saved, Visa ••4242 is removed.");
  await card(page, "4000 0025 0000 3155");
  await replacing.getByRole("button", { name: "Save card" }).click();
  const bank = page.getByRole("dialog", { name: "Approve this card" });
  await expect(bank).toBeVisible();
  await expect(replacing).toBeHidden();
  await bank.getByRole("button", { name: "Approve" }).click();
  await expect(bank).toBeHidden();
  await expect(page.getByText("Visa ••3155 is saved, in place of Visa ••4242.")).toBeVisible();
  await expect(saved).toHaveCount(1);
  await expect(saved).toContainText("Visa ••3155");

  // Removed, it is gone, and nothing is saved: the next invoice is paid with a card typed on Pay.
  await page.getByRole("button", { name: "Remove Visa ••3155" }).click();
  await expect(page.getByText("Visa ••3155 is removed.")).toBeVisible();
  await expect(page.getByText("Nothing saved yet")).toBeVisible();
  await owingMore(harbor, "Managed backups, January", 95_000);
  await page.goto("/pay");
  await expect(page.locator("label.bc-method")).toHaveText([/PayPal/, /Card or bank account/]);
  await expect(page.getByLabel("Card number")).toBeVisible();
});

test("a customer saves a bank account in Payment methods, and pays from it on Pay", async ({ page }) => {
  const harbor = mine("savesbank");
  await owing(harbor, "Network care", 95_000);
  await signIn(page, harbor.email);

  await page.goto("/payment-methods");
  await page.getByRole("button", { name: "Add a bank account" }).click();
  const adding = page.getByRole("dialog", { name: "Add a bank account" });
  await expect(adding).toBeVisible();
  await page.getByLabel("Routing number").fill("110000000");
  await page.getByLabel("Account number").fill("000123456789");
  await adding.getByRole("button", { name: "Save bank account" }).click();
  await expect(adding).toBeHidden();
  await expect(page.getByText("TEST BANK ••6789 is saved.")).toBeVisible();
  await expect(page.locator(".bc-method")).toContainText("US bank account · saved");

  // Pay offers it, chosen, with no fee, and the payment is on its way until the bank clears it.
  await page.goto("/pay");
  await expect(page.locator("label.bc-method", { hasText: "TEST BANK ••6789" }).getByRole("radio")).toBeChecked();
  await page.getByRole("button", { name: "Pay $950.00" }).click();
  await expect(page).toHaveURL(/\/paid\/PAY-\d{4}-\d{4}$/);
  const number = page.url().split("/paid/")[1]!;
  await expect(page.getByRole("heading", { name: "Payment on its way" })).toBeVisible();
  await expect(page.getByText(/^From TEST BANK ••6789 · /)).toBeVisible();
  await bankAnswers(number, "clear");
  await emailTitled(harbor.email, "Receipt for your payment");
});

test("staff charge a saved card for an invoice with the customer's agreement, after the bank declines another, and remove that one", async ({
  page,
}) => {
  const harbor = mine("charged");
  const invoice = await owing(harbor, "Managed IT, February", 95_000);
  await signIn(page, harbor.email);

  // The customer saves two cards in Payment methods: one that pays, then one whose bank has nothing in it to pay with.
  await page.goto("/payment-methods");
  for (const [number, name] of [
    ["4242 4242 4242 4242", "Visa ••4242"],
    ["4000 0000 0000 9995", "Visa ••9995"],
  ] as const) {
    await page.getByRole("button", { name: "Add a card" }).click();
    const adding = page.getByRole("dialog", { name: "Add a card" });
    await expect(adding).toBeVisible();
    await card(page, number);
    await adding.getByRole("button", { name: "Save card" }).click();
    await expect(adding).toBeHidden();
    await expect(page.getByText(`${name} is saved.`)).toBeVisible();
  }
  await expect(page.locator(".bc-method")).toHaveCount(2);

  // Staff sign in on the invoice's page, which offers to charge a saved card beside Record a payment.
  await page.goto(`/admin/invoices/${invoice}`);
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toContainText(invoice);
  await page.getByRole("button", { name: "Charge a saved card", exact: true }).click();

  // The window says why the cards may be charged, offers both, the newest chosen, with what is charged now, the card
  // fee on top, and waits for the tick that the customer agreed.
  const charging = page.getByRole("dialog", { name: "Charge a saved card" });
  await expect(charging).toBeVisible();
  await expect(charging).toContainText("One is charged for this invoice only with their agreement.");
  await expect(charging.getByLabel("Visa ••9995 · expires 12/30")).toBeChecked();
  await expect(charging.getByLabel("Visa ••4242 · expires 12/30")).not.toBeChecked();
  await expect(charging).toContainText("Card processing fee, 3%$28.50");
  const charge = charging.getByRole("button", { name: "Charge $978.50" });
  await expect(charge).toBeDisabled();
  await charging.getByLabel("Dana Whitlock agreed to this charge, by phone or in writing").check();

  // The one chosen is declined for want of money, which is said plainly, and nothing is charged.
  await charge.click();
  const said = charging.getByRole("alert");
  await expect(said).toHaveText(
    "The card was declined. The bank said there isn't enough money in it, and nothing was charged.",
  );

  // The other chosen, what the bank said goes, and it is charged: the window closes, says so, and the invoice is paid,
  // charged by whoever charged it.
  await charging.getByLabel("Visa ••4242 · expires 12/30").check();
  await expect(said).toHaveCount(0);
  await charge.click();
  await expect(charging).toBeHidden();
  await expect(page.getByText(/^PAY-\d{4}-\d{4} charged: \$978\.50 to Visa ••4242\.$/)).toBeVisible();
  await expect(page.locator(".bc-head")).toContainText("Paid");
  await expect(page.locator(".alert-success")).toContainText(
    new RegExp(`Charged by ${ADMIN.name} on .+: \\$950\\.00 and a \\$28\\.50 card fee, to Visa ••4242\\.`),
  );
  await emailTitled(harbor.email, "Receipt for your payment");

  // The customer's page lists both under Payment methods, who saved each and who keeps it; the one declined is
  // removed, there and in the portal.
  await page.goto(`/admin/customers/${customers.get(harbor.email)}/payment-methods`);
  const methods = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Payment methods" }) });
  await expect(methods.locator(".list-group-item")).toHaveCount(2);
  // Each is chipped by whether autopay charges it, which it does not while autopay is off.
  const declined = methods.locator(".list-group-item").first();
  await expect(declined).toContainText("Visa ••9995");
  await expect(declined).toContainText("Saved, not on autopay");
  await expect(declined).toContainText("Expires 12/30 · saved by Dana Whitlock in the portal · kept by the stand-in");
  await methods.getByRole("button", { name: "Remove Visa ••9995" }).click();
  await expect(page.getByText("Visa ••9995 is removed.")).toBeVisible();
  await expect(methods.locator(".list-group-item")).toHaveCount(1);
  await expect(methods).toContainText("Visa ••4242");
  await page.goto("/payment-methods");
  await expect(page.locator(".bc-method")).toHaveCount(1);
  await expect(page.locator(".bc-method")).toContainText("Visa ••4242");
});

test("staff ask a customer with nothing saved for a payment method, which emails them where to add one", async ({
  page,
}) => {
  const harbor = mine("asked");
  await owing(harbor, "Managed IT, March", 50_000);
  const slug = customers.get(harbor.email)!;

  // Staff sign in on the customer's Payment methods tab, where nothing is saved yet, and ask for a method, as drawn.
  await page.goto(`/admin/customers/${slug}/payment-methods`);
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
  const methods = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Payment methods" }) });
  await expect(methods).toContainText("Nothing saved yet.");
  await methods.getByRole("button", { name: "Ask for a method" }).click();
  await expect(page.getByText(`An email asking for a payment method is on its way to ${harbor.email}.`)).toBeVisible();

  // The email asks for any of the ways the customer can add, PayPal among them, with their Payment methods to add one
  // at, and says who asked; the customer's activity says so too.
  const asked = await emailTitled(harbor.email, "Please add a payment method");
  expect(asked.text).toContain("Please add a card, bank account or PayPal account to your");
  expect(asked.text).toContain(`${ADMIN.name} asked us to send this.`);
  const link = new RegExp(`${ADDRESS.replaceAll(".", "\\.")}/payment-methods\\b`).exec(asked.text);
  expect(link, "a link to Payment methods in the email").not.toBeNull();
  await page.goto(`/admin/customers/${slug}`);
  await expect(page.locator(".bc-tl")).toContainText(
    `${ADMIN.name} asked the contact to add a payment method, at ${harbor.email}`,
  );

  // Signed in, the customer follows it to Payment methods, which offers to add one.
  await signIn(page, harbor.email);
  await page.goto(link![0]);
  await expect(page.getByRole("heading", { name: "Payment methods", level: 1 })).toBeVisible();
  await expect(page.getByRole("button", { name: "Add a card" })).toBeVisible();
});

test("a customer uses their account credit on an invoice from Payments, whose page then says credit paid it", async ({
  page,
}) => {
  const who = mine("credit");
  const number = await owing(who, "Website care, December", 12_000);
  // A check of $150.00 comes for no invoice, and staff keep all of it as the customer's account credit.
  const api = await staff();
  const kept = await api.post("/api/v1/admin/payments", {
    data: {
      customer: customers.get(who.email),
      amount: 15_000,
      method: "check",
      reference: "2901",
      invoices: [],
      left_over: "credit",
    },
  });
  expect(kept.status()).toBe(201);
  const { number: check } = (await kept.json()) as { number: string };

  // Payments has the Credit card above the payments, offering the credit on the invoice, which it pays in full with
  // some left over; using it says so, and what is left comes off the next invoice.
  await signIn(page, who.email);
  await page.goto("/payments");
  const card = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Credit", exact: true }) });
  await expect(card).toContainText("Account credit$150.00");
  await expect(card).toContainText(`Left over from your payment ${check.replace(/^PAY/, "RCT")}, `);
  await expect(card).toContainText(`Use it on ${number}, due `);
  await expect(card).toContainText(
    ": $120.00 of it pays that in full, and $30.00 stays for a later invoice. Or keep it all for later.",
  );
  await card.getByRole("button", { name: `Use it on ${number}` }).click();
  await expect(
    page.locator(".toast").filter({ hasText: `${number} is paid in full from your account credit.` }),
  ).toBeVisible();
  await expect(card).toContainText("Account credit$30.00");
  await expect(card).toContainText("It comes off your next invoice on its own.");
  await expect(card.getByRole("button")).toHaveCount(0);

  // The invoice's page says credit paid it, with no receipt of its own, and so does the list of paid invoices.
  await page.goto(`/invoices/${number}`);
  const box = page.locator(".vstack > .card").first();
  await expect(box).toContainText(", from account credit");
  await expect(box.locator(".bc-row-line")).toHaveText(["Paid withAccount credit"]);
  await expect(box.getByRole("link", { name: "Download receipt" })).toHaveCount(0);
  await page.goto("/invoices");
  await expect(page.getByRole("row").filter({ hasText: number })).toContainText("Account credit");

  // Staff see the contact applied it.
  const read = await api.get(`/api/v1/admin/invoices/${number}`);
  const { payments } = (await read.json()) as { payments: { from_credit: boolean; applied_by: string }[] };
  expect(payments).toEqual([expect.objectContaining({ from_credit: true, applied_by: "Dana Whitlock" })]);

  // What is left comes off the next invoice as it is sent, which leaves Payments with no Credit card.
  await owingMore(who, "Hosting, January", 5_000);
  await api.dispose();
  await page.goto("/payments");
  await expect(page.getByRole("heading", { name: "Payments", exact: true, level: 2 })).toBeVisible();
  await expect(card).toHaveCount(0);
});
