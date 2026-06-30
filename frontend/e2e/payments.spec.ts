// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { emailTitled, inbox } from "./mail";
import { ADDRESS, ADMIN, OWN_SERVERS } from "./server";
import { startWithAdmin, type Started } from "./start";

// Payments recorded by hand, as staff record them: a check shared between a customer's open invoices on Record a
// payment, paying the oldest in full and part of the next, with its receipt emailed to the customer and opened from the
// email; a transfer recorded on an invoice's own page, which pays it; a check given back, part from its invoice's page
// and the rest from its own; a check for more than it was put to, the rest kept as account credit, which staff apply to
// an open invoice and the next invoice takes as it is sent; and a check for more than was owed, the rest marked to give
// back, listed under Refunds until it is refunded, and another kept as credit after all. One server serves every test
// in both browsers (e2e/global-setup.ts), so each test's customer is its own: named for the browser, the worker and the
// try, and called what no other spec's customer is, as another spec's test can run in the same worker. Payments' figures
// of the processing fees collected and what the providers kept, and its Provider filter, are about every payment, so
// their test has a server to itself, on a port no other test running at once has, where a customer pays by card and
// with PayPal through the development stand-ins, and staff record a check.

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

// literally is text as a regular expression that matches it and nothing else.
const literally = (text: string) => text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

// daysFrom is the day so many days after (or, less than none, before) a day, both written YYYY-MM-DD.
function daysFrom(day: string, days: number): string {
  const d = new Date(`${day}T12:00:00Z`);
  d.setUTCDate(d.getUTCDate() + days);
  return d.toISOString().slice(0, 10);
}

// customer adds a customer of the test's own, named for the browser, the worker and the try, and answers their slug,
// name and email.
async function customer(
  api: APIRequestContext,
  called: string,
): Promise<{ slug: string; name: string; email: string }> {
  const info = test.info();
  const name = `${called} ${info.project.name} ${info.workerIndex} ${info.retry}`;
  const email = `${name.replaceAll(" ", "-").toLowerCase()}@example.com`;
  const added = await api.post("/api/v1/admin/customers", { data: { name, email } });
  expect(added.status()).toBe(201);
  return { slug: ((await added.json()) as { slug: string }).slug, name, email };
}

// drafted drafts an invoice of one line to the customer, dated issued on terms days' terms, for cents, and answers its
// id.
async function drafted(
  api: APIRequestContext,
  to: { slug: string; email: string },
  title: string,
  issued: string,
  terms: number,
  cents: number,
): Promise<number> {
  const made = await api.post("/api/v1/admin/invoices", {
    data: {
      customer: to.slug,
      send_to: [to.email],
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
  return ((await made.json()) as { id: number }).id;
}

// sent drafts an invoice as drafted does, sends it to the customer's email, and answers the number sending gave it.
async function sent(
  api: APIRequestContext,
  to: { slug: string; email: string },
  title: string,
  issued: string,
  terms: number,
  cents: number,
): Promise<string> {
  const id = await drafted(api, to, title, issued, terms, cents);
  const sending = await api.post(`/api/v1/admin/invoices/drafts/${id}/send`, {
    data: { to: [to.email], subject: `New invoice: ${title}`, message: "Here it is." },
  });
  expect(sending.status()).toBe(200);
  return ((await sending.json()) as { number: string }).number;
}

test("a check recorded on Record a payment pays a customer's oldest invoice in full and part of the next", async ({
  page,
}) => {
  // Sixty days ago on fifteen days' terms is late, and today's on thirty days' is not.
  const api = await asAdmin();
  const osprey = await customer(api, "Osprey Charters");
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const late = await sent(api, osprey, "Charter booking pages", daysFrom(today, -60), 15, 120_000);
  const due = await sent(api, osprey, "Website care", today, 30, 240_750);
  await api.dispose();

  // The customer page and search open it with the customer chosen.
  await page.goto(`/admin/payments/new?customer=${osprey.slug}`);
  await signIn(page);
  await expect(page.getByRole("heading", { level: 1, name: "Record a payment" })).toBeVisible();
  await expect(page.locator(".bc-head .bc-sub")).toHaveText(`From ${osprey.name}`);
  const open = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Open invoices" }) });
  await expect(open).toContainText(`${osprey.name}: 2 invoices, $3,607.50 owed`);

  // The amount is shared out the oldest first: all the late invoice owes, and the rest to the next.
  await page.getByLabel("Amount received").fill("1500.00");
  await expect(page.getByLabel(`Apply to ${late}`)).toHaveValue("1200.00");
  await expect(page.getByLabel(`Apply to ${due}`)).toHaveValue("300.00");
  await page.getByLabel("How").selectOption({ label: "Check" });
  await page.getByLabel("Reference").fill("3134");
  await expect(page.locator(".card").filter({ hasText: "What is still owed" })).toContainText(
    "$2,107.50 is still owed after this.",
  );
  // The receipt is emailed to where their invoices go, unless turned off.
  await expect(page.getByLabel(`Email a receipt to ${osprey.email}`)).toBeChecked();
  await page.getByRole("button", { name: "Record $1,500.00" }).click();

  // The payment's page: its number, from whom, when and how, and what it paid.
  await expect(page).toHaveURL(/\/admin\/payments\/PAY-\d{4}-\d{4,}$/);
  const number = decodeURIComponent(page.url().split("/").pop()!);
  await expect(page.getByRole("heading", { level: 1 })).toContainText(number);
  await expect(page.locator(".bc-head .bc-sub")).toContainText(`${osprey.name} ·`);
  await expect(page.locator(".bc-head .bc-sub")).toContainText(`Recorded by ${ADMIN.name}`);
  await expect(page.locator(".card").filter({ has: page.getByRole("heading", { name: "Details" }) })).toContainText(
    "3134",
  );
  const paid = page.locator(".card").filter({ has: page.getByRole("heading", { name: "What it paid" }) });
  await expect(paid.getByRole("row").filter({ hasText: late })).toContainText("$1,200.00");
  await expect(paid.getByRole("row").filter({ hasText: due })).toContainText("$300.00");

  // Its receipt, numbered as the payment, reaches the customer with its PDF; once it has gone, the payment's details
  // say where, and its trail says so. The invoices' own emails may still be on their way, so the receipt's is found by
  // its subject. The file is named as Settings › Invoices & quotes names PDFs, which the invoicing test in Firefox
  // saves with " invoice" before ".pdf" while the tests run.
  const receipt = number.replace(/^PAY/, "RCT");
  const mail = await emailTitled(osprey.email, "Receipt for your payment");
  expect(mail.attachments).toHaveLength(1);
  expect(mail.attachments[0]).toMatch(new RegExp(`^${literally(`${receipt} ${osprey.name}`)}( invoice)?\\.pdf$`));
  const details = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Details" }) });
  await expect(async () => {
    await page.reload();
    await expect(details).toContainText(`${receipt}, emailed to ${osprey.email}`, { timeout: 1_000 });
  }).toPass();
  await expect(page.locator(".bc-tl")).toContainText(`Receipt ${receipt} emailed to ${osprey.email}`);

  // The email's link opens the receipt's PDF in the browser's place, without signing in. A headless browser saves a
  // PDF rather than showing it, so the test stands a page in for it, and asks for the PDF itself.
  const link = new RegExp(`${ADDRESS.replaceAll(".", "\\.")}/r/[A-Za-z0-9_-]+`).exec(mail.text)?.[0];
  expect(link, mail.text).toBeTruthy();
  await page.route("**/api/v1/receipt-links/*/pdf", (route) =>
    route.fulfill({ contentType: "text/html", body: "<h1>The receipt</h1>" }),
  );
  await page.goto(link!);
  await expect(page.getByRole("heading", { name: "The receipt" })).toBeVisible();
  expect(page.url()).toMatch(/\/api\/v1\/receipt-links\/[A-Za-z0-9_-]+\/pdf$/);
  await page.unrouteAll();
  const pdf = await page.request.get(page.url());
  expect(pdf.headers()["content-type"]).toBe("application/pdf");
  expect((await pdf.body()).subarray(0, 5).toString()).toBe("%PDF-");

  // The late invoice is paid in full, by the check, which its Payments card lists.
  await page.goto(`/admin/invoices/${late}`);
  await expect(page.locator(".bc-head")).toContainText("Paid");
  const box = page
    .locator(".card")
    .filter({ has: page.locator(".bc-figure") })
    .first();
  await expect(box).toContainText("Paid in full");
  await expect(box.locator(".bc-figure")).toHaveText("$1,200.00");
  await expect(page.getByRole("alert").or(page.locator(".alert-success"))).toContainText("Paid by Check 3134");
  const payments = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Payments" }) });
  await expect(payments).toContainText("$1,200.00");
  await expect(page.getByRole("button", { name: "Send", exact: true })).toHaveCount(0);

  // The next is part paid, owing what is left.
  await page.goto(`/admin/invoices/${due}`);
  await expect(page.locator(".bc-head")).toContainText("Part paid");
  const owing = page
    .locator(".card")
    .filter({ has: page.locator(".bc-figure") })
    .first();
  await expect(owing).toContainText("Balance due");
  await expect(owing.locator(".bc-figure")).toHaveText("$2,107.50");

  // The customer's page has it alone open, by what is left of it rather than what it came to, Part paid.
  await page.goto(`/admin/customers/${osprey.slug}`);
  await expect(page.locator(".card").filter({ hasText: "Balance due" }).locator(".bc-figure")).toHaveText("$2,107.50");
  const stillOpen = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Open invoices" }) });
  await expect(stillOpen.locator("tbody tr")).toHaveCount(1);
  await expect(stillOpen.locator("tbody tr")).toContainText(due);
  await expect(stillOpen.locator("tbody td.bc-money")).toHaveText("$2,107.50");
  await expect(stillOpen.locator("tbody .bc-badge")).toHaveText("Part paid");

  // Payments lists it, found by its reference.
  await page.goto("/admin/payments");
  await page.getByRole("searchbox").fill("3134");
  await expect(page.getByRole("row").filter({ hasText: number })).toContainText(osprey.name);
});

test("a transfer recorded on an invoice's page pays it, and its link then says so", async ({ page }) => {
  const api = await asAdmin();
  const harbor = await customer(api, "Harbor Dental");
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const number = await sent(api, harbor, "Managed IT", today, 30, 95_000);
  await api.dispose();

  await page.goto(`/admin/invoices/${number}`);
  await signIn(page);
  await expect(page.getByRole("heading", { level: 1 })).toContainText(number);
  await expect(page.getByText("No payments yet.")).toBeVisible();

  // The window starts with the balance, today and a check; a transfer of all of it pays it.
  await page.getByRole("button", { name: "Record a payment" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Record a payment" });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByLabel("Amount")).toHaveValue("950.00");
  await expect(dialog).toContainText("Balance $950.00");
  await dialog.getByLabel("How").selectOption({ label: "Bank transfer" });
  await dialog.getByRole("button", { name: "Record $950.00" }).click();
  await expect(dialog).toBeHidden();

  // Paid: the box, the history and the Payments card say so, and it can no longer be voided or sent again.
  await expect(page.locator(".bc-head")).toContainText("Paid");
  const box = page
    .locator(".card")
    .filter({ has: page.locator(".bc-figure") })
    .first();
  await expect(box).toContainText("Paid in full");
  await expect(box).toContainText("by Bank transfer");
  await expect(page.locator(".card").filter({ has: page.getByRole("heading", { name: "History" }) })).toContainText(
    "Paid $950.00 by Bank transfer",
  );
  await expect(page.getByRole("button", { name: "More" })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Send", exact: true })).toHaveCount(0);

  // The customer's link opens it stamped Paid, with thanks.
  // The box shows the link without its scheme.
  const link = (await box.locator(".bc-code .user-select-all").textContent())!.trim();
  await page.goto(`http://${link}`);
  await expect(page.getByRole("heading", { name: "Paid. Thank you." })).toBeVisible();
  await expect(page.getByText("$950.00, paid in full on")).toBeVisible();
});

test("a check given back from its invoice's page and its own owes the invoice again, until it can be voided", async ({
  page,
}) => {
  const api = await asAdmin();
  const saltmarsh = await customer(api, "Saltmarsh Notary");
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const invoice = await sent(api, saltmarsh, "Contract review", today, 30, 60_000);
  const recorded = await api.post("/api/v1/admin/payments", {
    data: {
      customer: saltmarsh.slug,
      amount: 60_000,
      received_on: today,
      method: "check",
      reference: "5521",
      invoices: [{ number: invoice, amount: 60_000 }],
      email_receipt: false,
    },
  });
  expect(recorded.status()).toBe(201);
  const { number } = (await recorded.json()) as { number: string };
  await api.dispose();

  // Paid in full by the one check, the invoice offers Refund beside its receipt: part of it goes back from there.
  await page.goto(`/admin/invoices/${invoice}`);
  await signIn(page);
  await expect(page.locator(".bc-head")).toContainText("Paid");
  const box = page
    .locator(".card")
    .filter({ has: page.locator(".bc-figure") })
    .first();
  await box.getByRole("button", { name: "Refund" }).click();
  const dialog = page.getByRole("dialog", { name: "Refund a payment" });
  await expect(dialog).toBeVisible();
  await expect(dialog).toContainText("$600.00, paid");
  await expect(dialog).toContainText("by Check 5521.");
  await expect(dialog).toContainText("The invoice becomes due again unless you also void it.");
  await expect(dialog.getByLabel("All of it, $600.00")).toBeChecked();
  await dialog.getByLabel("Part of it").check();
  await dialog.getByLabel("Amount").fill("200");
  await dialog.getByLabel("Why").selectOption({ label: "Billed by mistake" });
  await dialog.getByRole("button", { name: "Refund $200.00" }).click();
  await expect(dialog).toBeHidden();

  // The invoice owes what went back, says so in its history, and its Payments card says what still pays it.
  await expect(page.locator(".bc-head")).toContainText("Part paid");
  await expect(box).toContainText("Balance due");
  await expect(box.locator(".bc-figure")).toHaveText("$200.00");
  await expect(page.locator(".card").filter({ has: page.getByRole("heading", { name: "History" }) })).toContainText(
    `Refunded $200.00 of ${number}`,
  );
  const payments = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Payments" }) });
  await expect(payments).toContainText(`$400.00 · ${number}`);
  await expect(payments).toContainText("Part refunded");

  // The payment's page says what went back and why, and gives back the rest, for another reason, written.
  await page.goto(`/admin/payments/${number}`);
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Part refunded");
  await expect(page.locator(".alert-secondary")).toContainText("$200.00 refunded on");
  await expect(page.locator(".alert-secondary")).toContainText("Billed by mistake.");
  const refunds = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Refunds" }) });
  await expect(refunds).toContainText("$400.00 can still be refunded.");
  await page.locator(".bc-head").getByRole("button", { name: "Refund" }).click();
  await expect(dialog).toBeVisible();
  await expect(dialog).toContainText("$400.00 of it can still go back.");
  await expect(dialog.getByLabel("All of it, $400.00")).toBeChecked();
  await dialog.getByLabel("Why").selectOption({ label: "Other" });
  await dialog.getByLabel("Note").fill("Closed the account");
  await dialog.getByRole("button", { name: "Refund $400.00" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Refunded");
  await expect(page.locator(".bc-head").getByRole("button", { name: "Refund" })).toHaveCount(0);
  await expect(refunds).not.toContainText("can still be refunded");
  await expect(page.locator(".bc-tl")).toContainText(`${ADMIN.name} refunded $400.00: Closed the account`);

  // With all of its money gone back, the invoice owes all of it again, and can be voided.
  await page.goto(`/admin/invoices/${invoice}`);
  await expect(page.locator(".bc-head")).toContainText("Due");
  await expect(box.locator(".bc-figure")).toHaveText("$600.00");
  await expect(page.getByRole("button", { name: "More" })).toBeVisible();
});

test("a check for more than it is put to keeps the rest as credit, applied to one invoice and taken by the next", async ({
  page,
}) => {
  const api = await asAdmin();
  const puffin = await customer(api, "Puffin Kayak Tours");
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const build = await sent(api, puffin, "Kayak booking site", today, 30, 40_000);
  const care = await sent(api, puffin, "Site care, December", today, 30, 15_000);
  const hosting = await drafted(api, puffin, "Hosting, January", today, 30, 12_000);
  await api.dispose();

  // A check for $700.00 is put to the booking site alone, the care invoice left out of it: what the one invoice does
  // not take is kept as account credit, the choice the page starts with.
  await page.goto(`/admin/payments/new?customer=${puffin.slug}`);
  await signIn(page);
  await page.getByLabel("Amount received").fill("700.00");
  await page.getByLabel(`Include ${care}`).uncheck();
  await expect(page.getByLabel(`Apply to ${build}`)).toHaveValue("400.00");
  await expect(page.getByLabel("Keep $300.00 as account credit")).toBeChecked();
  await page.getByLabel("How").selectOption({ label: "Check" });
  await page.getByRole("button", { name: "Record $700.00" }).click();

  // Its page says what went to the invoice and what was kept.
  await expect(page).toHaveURL(/\/admin\/payments\/PAY-\d{4}-\d{4,}$/);
  const number = decodeURIComponent(page.url().split("/").pop()!);
  await expect(page.locator(".bc-row-line").filter({ hasText: "Toward invoices" })).toContainText("$400.00");
  await expect(page.locator(".bc-row-line").filter({ hasText: "Account credit" })).toContainText("$300.00");

  // The customers list says it in green under what they owe, and their Credit tab lists the check that holds it.
  await page.goto("/admin/customers");
  await page.getByRole("searchbox", { name: "Find a customer, contact or email" }).fill(puffin.name);
  await expect(page.getByRole("row").filter({ hasText: puffin.name }).locator(".text-success")).toHaveText(
    "$300.00 credit",
  );
  await page.goto(`/admin/customers/${puffin.slug}/credit`);
  const held = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Credit", exact: true }) });
  await expect(held.getByRole("row").filter({ hasText: number })).toContainText("$300.00");
  await expect(held.locator("tfoot")).toHaveText("Account credit$300.00");

  // On the care invoice's page, its Credit card applies it: all the invoice owes, which pays it.
  await page.goto(`/admin/invoices/${care}`);
  const card = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Credit", exact: true }) });
  await expect(card).toContainText("$300.00");
  await expect(card).toContainText(`From ${number}.`);
  await card.getByRole("button", { name: "Apply to this invoice" }).click();
  const dialog = page.getByRole("dialog", { name: "Apply account credit" });
  await expect(dialog).toContainText(`${puffin.name} has $300.00 of credit from ${number}.`);
  await expect(dialog.getByLabel(`Apply to ${care}`)).toHaveValue("150.00");
  await dialog.getByRole("button", { name: "Apply $150.00" }).click();
  await expect(dialog).toBeHidden();
  await expect(
    page.locator(".toast").filter({ hasText: `$150.00 of account credit applied to ${care}.` }),
  ).toBeVisible();
  await expect(page.locator(".bc-head")).toContainText("Paid");
  const history = page.locator(".card").filter({ has: page.getByRole("heading", { name: "History" }) });
  await expect(history).toContainText(`Paid $150.00 from account credit, applied by ${ADMIN.name}`);

  // The hosting draft takes what is left as it is sent, which pays it in full; its preview says so before it goes, and
  // so does the email, which asks for nothing.
  await page.goto(`/admin/invoices/drafts/${hosting}?view=preview`);
  const ready = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Ready to send" }) });
  await expect(ready).toContainText("Paid in full from account credit when it is sent");
  const mail = page.locator(".card").filter({ has: page.getByRole("heading", { name: "The email" }) });
  await expect(mail).toContainText("Paid from your account credit");
  await page.locator(".bc-head").getByRole("button", { name: "Send", exact: true }).click();
  // Another test may send an invoice while the window is open, which moves the number on: the window then writes the
  // new one in, and it is sent again.
  await expect(async () => {
    const answered = page.waitForResponse(
      (r) => r.request().method() === "POST" && r.url().endsWith(`/api/v1/admin/invoices/drafts/${hosting}/send`),
    );
    await page.getByRole("dialog").getByRole("button", { name: "Send invoice" }).click();
    expect((await answered).status()).toBe(200);
  }).toPass({ timeout: 20_000 });
  await expect(page).toHaveURL(/\/admin\/invoices\/[^/]+$/);
  await expect(page.locator(".bc-head")).toContainText("Paid");
  await expect(history).toContainText("Paid $120.00 from account credit as it was sent");
  const email = await emailTitled(puffin.email, "New invoice: Hosting, January");
  expect(email.text).toContain("Paid from your account credit");

  // $30.00 is left for the invoice after.
  await page.goto(`/admin/customers/${puffin.slug}/credit`);
  await expect(held.locator("tfoot")).toHaveText("Account credit$30.00");
});

test("a check for more than was owed marks the rest to give back, listed under Refunds until it is refunded", async ({
  page,
}) => {
  const api = await asAdmin();
  const tern = await customer(api, "Tern Island Ferries");
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const timetable = await sent(api, tern, "Ferry timetable pages", today, 30, 50_000);

  // A second check, $40.00 that no invoice was owed, marked to give back as it was recorded.
  const recorded = await api.post("/api/v1/admin/payments", {
    data: {
      customer: tern.slug,
      amount: 4_000,
      received_on: today,
      method: "check",
      reference: "7781",
      invoices: [],
      left_over: "give_back",
      email_receipt: false,
    },
  });
  expect(recorded.status()).toBe(201);
  const second = ((await recorded.json()) as { number: string }).number;
  await api.dispose();

  // A check for $575.00 pays the $500.00 invoice, and the $75.00 the invoice does not take is marked to give back.
  await page.goto(`/admin/payments/new?customer=${tern.slug}`);
  await signIn(page);
  await page.getByLabel("Amount received").fill("575.00");
  await expect(page.getByLabel(`Apply to ${timetable}`)).toHaveValue("500.00");
  await expect(page.getByLabel("Keep $75.00 as account credit")).toBeChecked();
  await page.getByLabel("Mark $75.00 to give back").check();
  await page.getByLabel("How").selectOption({ label: "Check" });
  await page.getByRole("button", { name: "Record $575.00" }).click();

  // Its page says so among the money, and over the page, with what to do about it.
  await expect(page).toHaveURL(/\/admin\/payments\/PAY-\d{4}-\d{4,}$/);
  const number = decodeURIComponent(page.url().split("/").pop()!);
  await expect(page.locator(".bc-row-line").filter({ hasText: "To give back" })).toContainText("$75.00");
  const waiting = page.locator(".alert-warning");
  await expect(waiting).toContainText("$75.00 to give back. It is listed under Refunds until it is returned");

  // Refunds lists both checks under what is to give back, and a row opens its payment.
  await page.goto("/admin/payments?show=refunds");
  const toGiveBack = page.locator(".card").filter({ has: page.getByRole("heading", { name: /to give back$/ }) });
  await expect(toGiveBack.getByRole("row").filter({ hasText: number })).toContainText("$75.00");
  await expect(toGiveBack.getByRole("row").filter({ hasText: second })).toContainText("$40.00");
  await toGiveBack.getByRole("row").filter({ hasText: number }).getByRole("link", { name: number }).click();
  await expect(page).toHaveURL(new RegExp(`/admin/payments/${literally(number)}$`));

  // Refund $75.00 opens the refund window at that much, which comes off what no invoice took: the invoice stays paid.
  await waiting.getByRole("button", { name: "Refund $75.00" }).click();
  const dialog = page.getByRole("dialog", { name: "Refund a payment" });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByLabel("Part of it")).toBeChecked();
  await expect(dialog.getByLabel("Amount")).toHaveValue("75.00");
  await expect(dialog).not.toContainText("due again");
  await dialog.getByRole("button", { name: "Refund $75.00" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Part refunded");
  await expect(waiting).toHaveCount(0);
  await page.goto(`/admin/invoices/${timetable}`);
  await expect(page.locator(".bc-head")).toContainText("Paid");

  // The second check is kept as account credit after all, which the customer's Credit tab then lists.
  await page.goto(`/admin/payments/${second}`);
  await waiting.getByRole("button", { name: "Keep as account credit" }).click();
  await expect(
    page.locator(".toast").filter({ hasText: `$40.00 is kept as ${tern.name}’s account credit.` }),
  ).toBeVisible();
  await expect(waiting).toHaveCount(0);
  await expect(page.locator(".bc-row-line").filter({ hasText: "Account credit" })).toContainText("$40.00");
  await expect(page.locator(".bc-tl")).toContainText(`${ADMIN.name} kept $40.00 as account credit`);

  // Neither waits under Refunds now, once the tab has been read.
  await page.goto("/admin/payments?show=refunds");
  await expect(page.getByRole("heading", { name: /refunded this year$/ })).toBeVisible();
  await expect(toGiveBack.getByRole("row").filter({ hasText: number })).toHaveCount(0);
  await expect(toGiveBack.getByRole("row").filter({ hasText: second })).toHaveCount(0);
  await page.goto(`/admin/customers/${tern.slug}/credit`);
  const held = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Credit", exact: true }) });
  await expect(held.locator("tfoot")).toHaveText("Account credit$40.00");
});

test.describe("on a server of its own", () => {
  let own: Started | undefined;

  test.beforeEach(async () => {
    own = await startWithAdmin(OWN_SERVERS + test.info().parallelIndex);
  });

  test.afterEach(async () => {
    await own?.stop();
  });

  const at = (path: string) => `${own!.address}${path}`;

  // inPortal signs the customer at email in to the portal of the test's own server, with a link emailed to them, as
  // they would.
  async function inPortal(page: Page, email: string): Promise<void> {
    const links = () => inbox(email, own!.log).filter((m) => m.subject === "Sign-in link");
    const seen = links().length;
    const api = await request.newContext({ baseURL: own!.address });
    expect((await api.post("/api/v1/portal/sign-in-links", { data: { email } })).status()).toBe(200);
    await api.dispose();
    await expect
      .poll(() => links().length, { message: `a sign-in link to ${email}`, timeout: 15_000 })
      .toBeGreaterThan(seen);
    const link = new RegExp(`${literally(own!.address)}/sign-in/link#[A-Za-z0-9_-]+`).exec(links().at(-1)!.text);
    expect(link, "a sign-in link in the email").not.toBeNull();
    await page.goto(link![0]);
    await expect(page).toHaveURL(at("/"));
  }

  // paid is the number of the payment the page after paying names.
  async function paid(page: Page): Promise<string> {
    await expect(page).toHaveURL(/\/paid\/PAY-\d{4}-\d{4}$/);
    return page.url().split("/paid/")[1]!;
  }

  test("Payments adds up the fees collected and what the providers kept, narrows by provider, and a PayPal payment says what PayPal kept", async ({
    page,
  }) => {
    const api = await request.newContext({ baseURL: own!.address });
    expect(
      (
        await api.post("/api/v1/admin/sessions", { data: { username: ADMIN.username, password: ADMIN.password } })
      ).status(),
    ).toBe(201);
    // A card costs 3% more and PayPal 3.5%, as Settings › Payments sets them.
    const fees = await api.patch("/api/v1/admin/settings/payments", {
      data: {
        card_fee: true,
        card_fee_percent: 3,
        card_fee_fixed: 0,
        paypal_fee: true,
        paypal_fee_percent: 3.5,
        paypal_fee_fixed: 0,
      },
    });
    expect(fees.status()).toBe(200);
    const heron = await customer(api, "Blue Heron Inn");
    const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };

    // The customer pays $950.00 by card, $28.50 on top, through the stand-in for Stripe, which keeps nothing of it.
    await sent(api, heron, "Room booking pages", today, 30, 95_000);
    await inPortal(page, heron.email);
    await page.goto(at("/pay"));
    await page.getByLabel("Card number").fill("4242 4242 4242 4242");
    await page.getByLabel("Expiry").fill("12 / 30");
    await page.getByLabel("Security code").fill("123");
    await page.getByLabel("ZIP code").fill("04101");
    await page.getByRole("button", { name: "Pay $978.50" }).click();
    const byCard = await paid(page);

    // Then $260.00 with PayPal, $9.10 on top, approved on the stand-in's page; the stand-in keeps 3.49% and 49¢ of the
    // $269.10, as PayPal would: $9.88.
    await sent(api, heron, "Front desk tablets", today, 30, 26_000);
    await page.goto(at("/pay"));
    await page.getByRole("radio", { name: "PayPal" }).check();
    await page.getByRole("button", { name: "Pay with PayPal" }).click();
    await expect(page).toHaveURL(/\/stand-in\/paypal\/[A-Z0-9]{17}$/);
    await page.getByRole("button", { name: "Approve" }).click();
    const byPayPal = await paid(page);

    // And staff record a check for a third.
    const keys = await sent(api, heron, "Key cards", today, 30, 7_500);
    const recorded = await api.post("/api/v1/admin/payments", {
      data: {
        customer: heron.slug,
        amount: 7_500,
        received_on: today,
        method: "check",
        reference: "5120",
        invoices: [{ number: keys, amount: 7_500 }],
        left_over: "",
        email_receipt: false,
      },
    });
    expect(recorded.status()).toBe(201);
    const byHand = ((await recorded.json()) as { number: string }).number;
    await api.dispose();

    // Payments says the fees collected this year, on cards and on PayPal, and what the providers kept, each by name.
    await page.goto(at("/admin/payments"));
    await signIn(page);
    const figure = (label: string) => page.locator(".bc-kpi").filter({ hasText: label });
    await expect(figure("Processing fees collected").locator(".val")).toHaveText("$37.60");
    await expect(figure("Processing fees collected").locator(".sub")).toHaveText(
      "This year: $28.50 on cards, $9.10 on PayPal",
    );
    await expect(figure("What the providers kept").locator(".val")).toHaveText("$9.88");
    await expect(figure("What the providers kept").locator(".sub")).toHaveText(
      "This year: Stripe stand-in $0.00, PayPal stand-in $9.88",
    );

    // Its Provider filter offers the stand-ins, and narrows the list to what came through each, or was recorded by hand.
    const provider = page.getByLabel("Provider");
    await expect(provider.locator("option")).toHaveText([
      "Any provider",
      "Stripe stand-in",
      "PayPal stand-in",
      "By hand",
    ]);
    const rows = page.locator("tbody tr");
    await expect(rows).toHaveCount(3);
    for (const [name, number, query] of [
      ["PayPal stand-in", byPayPal, "dev_paypal"],
      ["By hand", byHand, "by-hand"],
      ["Stripe stand-in", byCard, "dev"],
    ] as const) {
      await provider.selectOption({ label: name });
      await expect(page).toHaveURL(at(`/admin/payments?provider=${query}`));
      await expect(rows).toHaveCount(1);
      await expect(rows).toContainText(number);
    }

    // The PayPal payment's money says what the PayPal stand-in kept, and what the business keeps after it; the card
    // payment's, through the stand-in for Stripe, says nothing was kept.
    const money = page.locator(".card").filter({ has: page.getByRole("heading", { name: "The money" }) });
    await page.goto(at(`/admin/payments/${byPayPal}`));
    await expect(money.locator(".bc-row-line").filter({ hasText: "What the PayPal stand-in kept" })).toContainText(
      "−$9.88",
    );
    await expect(money.locator(".bc-row-line").last()).toContainText("$259.22");
    await page.goto(at(`/admin/payments/${byCard}`));
    await expect(money.locator(".bc-row-line").last()).toContainText("$978.50");
    await expect(money.locator("[data-test=provider-kept]")).toHaveCount(0);
  });
});
