// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { inbox, type Email } from "./mail";
import { pdfText } from "./pdf";
import { ADMIN, OWN_SERVERS } from "./server";
import { openSignInLink } from "./signin";
import { startWithAdmin, type Started } from "./start";

// Paying with PayPal through the real server, with the development stand-in for PayPal and the page it draws in place
// of PayPal's own, where PayPal's button sends whoever pays, and which sends them back as PayPal does, with PayPal's
// query on the address the server gave it. A customer signed in to the portal pays two invoices on Pay with PayPal's
// fee on top, said before PayPal opens, and the page after paying says from which PayPal account; the receipt emailed
// to them names the account and the fee. One who leaves PayPal's page, or whom PayPal declines, is charged nothing and
// offered PayPal again; a payment PayPal holds back is paid once PayPal completes it, which the development server
// says when asked. Whoever has an invoice's emailed link pays it with PayPal without signing in. Staff find PayPal's
// capture on Payment events, from PayPal's stand-in. Staff give back part of a PayPal payment through PayPal, PayPal's
// fee with it, and refund a credit note to one, each to the PayPal account it came from, and PayPal's word of each
// finds it recorded; a payment its payer disputes with PayPal, which the development server has the stand-in do, is
// disputed, and Home tells of it; and once PayPal decides the dispute, lost, the money is recorded gone back to the
// payer and the invoice owed again, and won, the payment stands as it was. A customer saves their PayPal account on
// Payment methods through PayPal's page, pays with it on Pay without PayPal's page, and removes it; one the payer takes
// the business off at PayPal, which the development server has the stand-in do, is no longer listed, and Payment events
// says PayPal's word of each. PayPal's fee is a setting every test paying on the shared server would be offered, so
// each test has a server to itself, with its first Admin, on a port no other test running at once has.

let server: Started | undefined;

test.beforeEach(async () => {
  server = await startWithAdmin(OWN_SERVERS + test.info().parallelIndex);
});

test.afterEach(async () => {
  await server?.stop();
});

// The customer's billing contact, the one each test bills.
const EMAIL = "office@harborpine.example";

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

// titled is the email to EMAIL with subject so far, oldest first.
function titled(subject: string): Email[] {
  return inbox(EMAIL, server!.log).filter((m) => m.subject === subject);
}

// email waits for an email to EMAIL with subject beyond the seen it had already, and returns the newest: the outbox
// sends a moment after the page that queued it answers, and other email to EMAIL may come between.
async function email(subject: string, seen = 0): Promise<Email> {
  await expect
    .poll(() => titled(subject).length, { message: `an email to ${EMAIL}: ${subject}`, timeout: 15_000 })
    .toBeGreaterThan(seen);
  return titled(subject).at(-1)!;
}

// owing adds Harbor Pine Dental, whose contact is at EMAIL, sends them an invoice dated today for each of bills, one
// line of its cents, due in 30 days, and has PayPal payments cost 3.5% more, as Settings › Payments sets it. It answers
// the invoices' numbers.
async function owing(...bills: { title: string; cents: number }[]): Promise<string[]> {
  const api = await staff();
  const added = await api.post("/api/v1/admin/customers", {
    data: { name: "Harbor Pine Dental", contact: "Dana Whitlock", email: EMAIL },
  });
  expect(added.status()).toBe(201);
  const { slug } = (await added.json()) as { slug: string };
  const fee = await api.patch("/api/v1/admin/settings/payments", {
    data: { paypal_fee: true, paypal_fee_percent: 3.5, paypal_fee_fixed: 0 },
  });
  expect(fee.status()).toBe(200);
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const numbers: string[] = [];
  for (const { title, cents } of bills) {
    const made = await api.post("/api/v1/admin/invoices", {
      data: {
        customer: slug,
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
    const { id } = (await made.json()) as { id: number };
    const sent = await api.post(`/api/v1/admin/invoices/drafts/${id}/send`, {
      data: { to: [EMAIL], subject: `New invoice: ${title}`, message: "Here is this month's invoice." },
    });
    expect(sent.status()).toBe(200);
    numbers.push(((await sent.json()) as { number: string }).number);
  }
  await api.dispose();
  return numbers;
}

// signIn signs the customer in to the portal, with a link emailed to them, as they would.
async function signIn(page: Page): Promise<void> {
  const seen = titled("Sign-in link").length;
  const api = await request.newContext({ baseURL: server!.address });
  expect((await api.post("/api/v1/portal/sign-in-links", { data: { email: EMAIL } })).status()).toBe(200);
  await api.dispose();
  const mail = await email("Sign-in link", seen);
  const link = new RegExp(`${server!.address.replaceAll(".", "\\.")}/sign-in/link#[A-Za-z0-9_-]+`).exec(mail.text);
  expect(link, "a sign-in link in the email").not.toBeNull();
  await openSignInLink(page, link![0]);
  await expect(page).toHaveURL(at("/"));
}

// asStaff opens path in admin, signed in there as the server's first Admin.
async function asStaff(page: Page, path: string): Promise<void> {
  await page.goto(at(path));
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

// events are the server's payment events as "type status", the latest first.
async function events(api: APIRequestContext): Promise<string[]> {
  const { items } = (await (await api.get("/api/v1/admin/payment-events")).json()) as {
    items: { type: string; status: string }[];
  };
  return items.map((e) => `${e.type} ${e.status}`);
}

// payPal chooses PayPal on Pay, whose own button stands in place of Pay, and presses it.
async function payPal(page: Page): Promise<void> {
  await page.getByRole("radio", { name: "PayPal" }).check();
  await page.getByRole("button", { name: "Pay with PayPal" }).click();
}

// fee is the summary's line of PayPal's fee, on Pay and on the page after paying, which says it as Pay did.
function fee(page: Page) {
  return page.locator(".bc-row-line", { hasText: "PayPal processing fee" });
}

// atPayPal waits for the stand-in's page, where PayPal's button leaves for, to say what it asks for (asks, as the
// sentence starts), and answers the order's token, which PayPal names it by in the page's address.
async function atPayPal(page: Page, asks: string): Promise<string> {
  await expect(page).toHaveURL(/\/stand-in\/paypal\/[A-Z0-9]{17}$/);
  await expect(page.getByRole("heading", { level: 1, name: "Pay with PayPal" })).toBeVisible();
  await expect(page.getByText(asks)).toBeVisible();
  return page.url().split("/stand-in/paypal/")[1]!;
}

// paidWithPayPal has the customer sign in and pay what they owe on Pay with PayPal, approved on PayPal's page, which
// asks for what asks says: the payment's number, from the page after paying.
async function paidWithPayPal(page: Page, asks: string): Promise<string> {
  await signIn(page);
  await page.goto(at("/pay"));
  await payPal(page);
  await atPayPal(page, asks);
  await page.getByRole("button", { name: "Approve" }).click();
  await expect(page).toHaveURL(/\/paid\/PAY-\d{4}-\d{4}$/);
  return page.url().split("/paid/")[1]!;
}

// refunds is the Refunds card of a payment's page.
function refunds(page: Page) {
  return page.locator(".card").filter({ has: page.getByRole("heading", { name: "Refunds" }) });
}

test("a customer pays two invoices with PayPal on Pay, with PayPal's fee on top, and the receipt names both", async ({
  page,
}) => {
  const [first, second] = await owing(
    { title: "Patient portal integration", cents: 95_000 },
    { title: "Workstation replacements", cents: 120_000 },
  );
  await signIn(page);

  // Pay offers PayPal beside a card or bank account, with its fee. Chosen, the summary adds the fee before PayPal
  // opens, the line under the ways says PayPal's button opens PayPal, and its button stands in place of Pay.
  await page.goto(at("/pay"));
  await expect(page.getByRole("heading", { name: "Pay invoices" })).toBeVisible();
  await expect(page.locator("label.bc-method", { hasText: "PayPal" })).toContainText("Pay from your PayPal account");
  await expect(page.locator("label.bc-method", { hasText: "PayPal" })).toContainText("+3.5% fee");
  await page.getByRole("radio", { name: "PayPal" }).check();
  await expect(page.getByText("PayPal's button opens PayPal, where you sign in and confirm.")).toBeVisible();
  await expect(fee(page)).toHaveText("PayPal processing fee, 3.5%$75.25");
  await expect(page.getByText("PayPal charges $2,225.25.")).toBeVisible();
  await expect(page.getByRole("button", { name: /^Pay \$/ })).toHaveCount(0);
  await page.getByRole("button", { name: "Pay with PayPal" }).click();

  // PayPal's page says what it asks for, for both invoices; approved there, it sends the customer back, the payment
  // is taken, and the page after paying says what was paid, from which PayPal account, and where the receipt went.
  await atPayPal(page, "You are asked for $2,225.25, for Invoices ");
  await expect(page.getByText(/^You are asked for/)).toContainText(first!);
  await expect(page.getByText(/^You are asked for/)).toContainText(second!);
  await page.getByRole("button", { name: "Approve" }).click();
  await expect(page).toHaveURL(/\/paid\/PAY-\d{4}-\d{4}$/);
  await expect(page.getByRole("heading", { name: "Payment received" })).toBeVisible();
  await expect(page.getByText("Thank you. Your invoices are paid.")).toBeVisible();
  await expect(page.getByText(/^Paid with PayPal, payer@paypal\.example · /)).toBeVisible();
  await expect(fee(page)).toHaveText("PayPal processing fee, 3.5%$75.25");
  await expect(page.getByText(/^Receipt RCT-\d{4}-\d{4} is on its way to office@harborpine\.example\.$/)).toBeVisible();

  // The receipt emailed says it was paid with PayPal, and the receipt it leads to names the PayPal account and fee.
  const receipt = await email("Receipt for your payment");
  expect(receipt.text).toContain("Method: PayPal");
  expect(receipt.text).toContain("$2,225.25");
  const token = /\/r\/([A-Za-z0-9_-]+)/.exec(receipt.text)?.[1];
  expect(token, `a link to the receipt in the email:\n${receipt.text}`).toBeTruthy();
  const api = await request.newContext({ baseURL: server!.address });
  const pdf = await api.get(`/api/v1/receipt-links/${token}/pdf`);
  expect(pdf.status()).toBe(200);
  const said = pdfText(await pdf.body());
  expect(said).toContain("PayPal processing fee, 3.5%");
  expect(said).toContain("from the PayPal account payer@paypal.example.");
  await api.dispose();

  // Staff find PayPal's word of it on Payment events, from PayPal's stand-in, once it has come.
  const admin = await staff();
  await expect
    .poll(
      async () =>
        ((await (await admin.get("/api/v1/admin/payment-events")).json()) as { items: { type: string }[] }).items.map(
          (e) => e.type,
        ),
      { message: "PayPal's event of the capture", timeout: 15_000 },
    )
    .toEqual(["PAYMENT.CAPTURE.COMPLETED"]);
  await admin.dispose();
  await asStaff(page, "/admin/payment-events");
  await expect(page.getByRole("heading", { level: 1, name: "Payment events" })).toBeVisible();
  const rows = page.locator("tbody tr");
  await expect(rows).toHaveCount(1);
  await expect(rows.first()).toContainText("PayPal stand-in");
  await expect(rows.first()).toContainText("PAYMENT.CAPTURE.COMPLETED");
  await expect(rows.first()).toContainText("A PayPal payment went through");
  await expect(rows.first()).toContainText("Harbor Pine Dental · PayPal · $2,225.25");
  await expect(rows.first()).toContainText("Processed");
});

test("leaving PayPal's page, or PayPal declining the payment, charges nothing, and PayPal is offered again", async ({
  page,
}) => {
  const [number] = await owing({ title: "Network refresh", cents: 95_000 });
  await signIn(page);
  await page.goto(at("/pay"));
  await payPal(page);

  // Left at PayPal's page, PayPal sends them back: nothing was charged, and PayPal is chosen to try again.
  await atPayPal(page, `You are asked for $983.25, for Invoice ${number}.`);
  await page.getByRole("button", { name: "Cancel" }).click();
  await expect(page.getByRole("status").filter({ hasText: "You left PayPal" })).toHaveText(
    "You left PayPal before paying. Nothing was charged.",
  );
  await expect(page.getByRole("radio", { name: "PayPal" })).toBeChecked();

  // Approved, then declined by PayPal as it is taken: said plainly, with the other ways to pay, and nothing is paid.
  await page.getByRole("button", { name: "Pay with PayPal" }).click();
  await atPayPal(page, `You are asked for $983.25, for Invoice ${number}.`);
  await page.getByRole("button", { name: "Decline" }).click();
  await expect(page.getByRole("alert").filter({ hasText: "PayPal declined" })).toHaveText(
    "PayPal declined the payment. Nothing was charged. Pay with PayPal again to choose another way to pay in PayPal, " +
      "or pay by card or bank account.",
  );
  await expect(page.getByRole("radio", { name: "PayPal" })).toBeChecked();
  await expect(page.getByRole("button", { name: "Pay with PayPal" })).toBeEnabled();
  await page.goto(at("/invoices"));
  await expect(page.getByRole("row").filter({ hasText: number! })).toContainText("$950.00");
  expect(titled("Receipt for your payment")).toHaveLength(0);
});

test("a payment PayPal holds back is paid once PayPal completes it, with its receipt", async ({ page }) => {
  const [number] = await owing({ title: "Managed backups, January", cents: 60_000 });
  await signIn(page);
  await page.goto(at("/pay"));
  await payPal(page);

  // Approved, PayPal holds the payment back as it is taken: the customer is told PayPal is finishing it, and that
  // nothing more is needed of them.
  const token = await atPayPal(page, `You are asked for $621.00, for Invoice ${number}.`);
  await page.getByRole("button", { name: "Leave pending" }).click();
  await expect(page.getByRole("status").filter({ hasText: "PayPal is still finishing" })).toHaveText(
    "PayPal is still finishing this payment. Nothing more is needed: the receipt comes by email once it goes through.",
  );
  expect(titled("Receipt for your payment")).toHaveLength(0);

  // PayPal completes it later, which the development server has it do: the receipt comes, and the invoice is paid.
  const api = await staff();
  const completed = await api.post(`/api/v1/admin/dev/paypal/${token}/events`, { data: { kind: "complete" } });
  expect(completed.status()).toBe(204);
  await api.dispose();
  await email("Receipt for your payment");
  await page.goto(at("/invoices"));
  await expect(page.getByText("All paid up: thank you.")).toBeVisible();
});

test("whoever has an invoice's emailed link pays it with PayPal without signing in, and it says it is paid", async ({
  page,
}) => {
  const [number] = await owing({ title: "Firewall renewal", cents: 60_000 });
  const sent = await email("New invoice: Firewall renewal");
  const link = new RegExp(`${server!.address.replaceAll(".", "\\.")}/i/[A-Za-z0-9_-]+`).exec(sent.text)?.[0];
  expect(link, "the invoice's link in the email").toBeTruthy();

  // Under Pay, the ways it can be paid, PayPal's with its fee; paying, PayPal's button comes first, with what its fee
  // comes to before PayPal opens.
  await page.goto(link!);
  await expect(page.getByText("Opened from your email link")).toBeVisible();
  await expect(page.getByText("Card, PayPal (+3.5% fee) or US bank account (no fee).")).toBeVisible();
  await page.getByRole("button", { name: "Pay $600.00" }).click();
  await expect(page.getByText(`Paying ${number}`)).toBeVisible();
  await expect(page.getByText("PayPal processing fee, 3.5%: $21.00, so $621.00 in all")).toBeVisible();
  await page.getByRole("button", { name: "Pay with PayPal" }).click();

  // Approved on PayPal's page, PayPal sends them back to the link, which says it is paid, with PayPal, naming no
  // account, as anybody the link was forwarded to reads it, and where the receipt went.
  await atPayPal(page, `You are asked for $621.00, for Invoice ${number}.`);
  await page.getByRole("button", { name: "Approve" }).click();
  await expect(page.getByText("Paid. Thank you.")).toBeVisible();
  await expect(page.getByText(/^\$600\.00 with PayPal on .+\. A receipt is on its way to /)).toContainText(EMAIL);
  await expect(page.getByRole("link", { name: "Download receipt" })).toBeVisible();
  await email("Receipt for your payment");

  // Staff find it on Payments by the way it was paid. Its page says it was paid with PayPal, from which PayPal account,
  // and names PayPal's capture, by which the list finds it too.
  await asStaff(page, "/admin/payments");
  await page.getByRole("combobox", { name: "Method" }).selectOption("PayPal");
  await expect(page).toHaveURL(/[?&]method=paypal\b/);
  const rows = page.locator("tbody tr");
  await expect(rows).toHaveCount(1);
  await expect(rows.first()).toContainText("PayPal");
  await expect(rows.first()).toContainText("$600.00$21.00");
  await rows.first().getByRole("link").first().click();
  await expect(page.getByText("Paid online with PayPal").first()).toBeVisible();
  await expect(page.locator(".bc-label", { hasText: "Paid with PayPal" })).toBeVisible();
  await expect(page.locator(".bc-row-line", { hasText: "PayPal processing fee, 3.5%" })).toContainText("$21.00");
  const details = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Details" }) });
  await expect(details).toContainText("Paid from payer@paypal.example");
  await expect(details.locator("dt", { hasText: "PayPal stand-in capture" })).toBeVisible();
  const capture = (await details.locator(".bc-code span").textContent())!.trim();
  expect(capture).toMatch(/^[A-Z0-9]{17}$/);
  await page.goto(at(`/admin/payments?q=${capture}`));
  await expect(rows).toHaveCount(1);
  await expect(page.getByText(`1 payment matches “${capture}”`)).toBeVisible();
});

test("staff give back part of a PayPal payment through PayPal, PayPal's fee with it, and PayPal's word of it agrees", async ({
  page,
}) => {
  const [invoice] = await owing({ title: "Network refresh", cents: 95_000 });
  const number = await paidWithPayPal(page, `You are asked for $983.25, for Invoice ${invoice}.`);

  // Its page says a refund goes back through PayPal, to the account it came from, the PayPal fee too if staff choose,
  // and its window asks how much, offering the fee.
  await asStaff(page, `/admin/payments/${number}`);
  await expect(refunds(page)).toContainText(
    "Nothing refunded. A refund, all or part and the PayPal fee too, goes back through PayPal to " +
      "payer@paypal.example. The PayPal stand-in keeps its own fee either way.",
  );
  await page.locator(".bc-head").getByRole("button", { name: "Refund through PayPal" }).click();
  const dialog = page.getByRole("dialog", { name: "Refund a payment" });
  await expect(dialog).toContainText("$950.00 and a $33.25 PayPal fee, paid ");
  await expect(dialog).toContainText("The money goes back to payer@paypal.example through PayPal.");
  await expect(dialog.getByLabel("All of it, $983.25")).toBeChecked();
  await dialog.getByLabel("Part of it").check();
  await dialog.getByLabel("Amount").fill("200");
  await expect(dialog.getByLabel("Give back the PayPal fee too")).toBeChecked();
  await dialog.getByRole("button", { name: "Refund $200.00" }).click();
  await expect(dialog).toBeHidden();

  // The page says what went back, its share of the fee with it, to PayPal, and what can still go back.
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Part refunded");
  await expect(page.locator(".alert-secondary")).toContainText("$200.00 refunded on");
  await expect(page.locator(".alert-secondary")).not.toContainText("fee was kept");
  await expect(refunds(page).locator(".list-group-item")).toHaveCount(1);
  await expect(refunds(page)).toContainText(`to PayPal · by ${ADMIN.name} · Customer asked`);
  await expect(refunds(page)).toContainText("$783.25 can still be refunded.");

  // PayPal's word of the refund comes, and finds it recorded: it is processed, and the payment still has the one.
  const api = await staff();
  await expect
    .poll(() => events(api), { message: "PayPal's event of the refund", timeout: 15_000 })
    .toEqual(["PAYMENT.CAPTURE.REFUNDED processed", "PAYMENT.CAPTURE.COMPLETED processed"]);
  await api.dispose();
  await page.reload();
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Part refunded");
  await expect(refunds(page).locator(".list-group-item")).toHaveCount(1);
});

test("a credit note goes back through PayPal to the account that paid, from its page", async ({ page }) => {
  const [invoice] = await owing({ title: "Patient portal integration", cents: 60_000 });
  const number = await paidWithPayPal(page, `You are asked for $621.00, for Invoice ${invoice}.`);
  const api = await staff();
  const { items } = (await (await api.get("/api/v1/admin/customers")).json()) as { items: { slug: string }[] };
  const issued = await api.post("/api/v1/admin/credit-notes", {
    data: {
      customer: items[0]!.slug,
      invoice: "",
      reason: "Portal went live late",
      amount: 5_000,
      taxable: false,
      apply: false,
      email: false,
    },
  });
  expect(issued.status()).toBe(201);
  const { number: note } = (await issued.json()) as { number: string };

  // Kept as credit, it goes back from its page, through the PayPal payment its window names, to the account it came
  // from.
  await asStaff(page, `/admin/credit-notes/${note}`);
  await page.locator("[data-test=side]").getByRole("button", { name: "Refund it" }).click();
  const refunding = page.getByRole("dialog", { name: `Refund ${note}?` });
  await expect(refunding).toContainText(`$50.00 goes back through ${number}, paid `);
  await expect(refunding).toContainText(" by PayPal.");
  await expect(refunding).toContainText("The money goes back to payer@paypal.example through PayPal.");
  await refunding.getByRole("button", { name: "Refund $50.00" }).click();
  await expect(page.locator(".toast").filter({ hasText: `$50.00 of ${note} refunded.` })).toBeVisible();
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Refunded");
  await expect(page.locator("[data-test=refunded]")).toContainText("Refunded to PayPal on ");
  await expect(page.locator(".bc-tl")).toContainText(`${ADMIN.name} refunded it to PayPal`);

  // PayPal's word of it finds it recorded: the credit note's history says PayPal confirmed it, and the payment it went
  // back through has the one refund.
  await expect
    .poll(() => events(api), { message: "PayPal's event of the refund", timeout: 15_000 })
    .toEqual(["PAYMENT.CAPTURE.REFUNDED processed", "PAYMENT.CAPTURE.COMPLETED processed"]);
  await api.dispose();
  await page.reload();
  await expect(page.locator(".bc-tl")).toContainText("PayPal stand-in confirmed the refund: PAYMENT.CAPTURE.REFUNDED");
  await page.goto(at(`/admin/payments/${number}`));
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Part refunded");
  await expect(refunds(page).locator(".list-group-item")).toHaveCount(1);
  await expect(refunds(page)).toContainText(`to PayPal · by ${ADMIN.name}`);
});

test("a payment its payer disputes with PayPal is disputed, Home tells of it, and none of it can be refunded", async ({
  page,
}) => {
  const [invoice] = await owing({ title: "Managed backups, January", cents: 60_000 });
  const number = await paidWithPayPal(page, `You are asked for $621.00, for Invoice ${invoice}.`);

  // The payer disputes it with PayPal, which the development server has the stand-in do, and PayPal's word of the
  // dispute is processed.
  const api = await staff();
  const disputed = await api.post(`/api/v1/admin/dev/payments/${number}/events`, { data: { kind: "dispute" } });
  expect(disputed.status()).toBe(204);
  await expect
    .poll(() => events(api), { message: "PayPal's event of the dispute", timeout: 15_000 })
    .toEqual(["CUSTOMER.DISPUTE.CREATED processed", "PAYMENT.CAPTURE.COMPLETED processed"]);
  await api.dispose();

  // Home tells of it, all the payer paid, leading to the payment, which says the payer asks PayPal for it back and
  // offers no refund.
  await asStaff(page, "/admin");
  const dispute = page.locator(".list-group-item").filter({ hasText: "Harbor Pine Dental disputed a payment" });
  await expect(dispute).toContainText(`${number} · $621.00 · disputed today`);
  await dispute.getByRole("link", { name: "Open" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toContainText(number);
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Disputed");
  await expect(page.locator(".alert-danger")).toHaveText(
    "Disputed. The payer is asking PayPal for this payment back, and none of it can be refunded while PayPal " +
      "decides. The PayPal stand-in asks for no answer.",
  );
  await expect(page.locator(".bc-head").getByRole("button", { name: /^Refund/ })).toHaveCount(0);

  // Payment events says it in plain words.
  await page.goto(at("/admin/payment-events"));
  const rows = page.locator("tbody tr");
  await expect(rows).toHaveCount(2);
  await expect(rows.first()).toContainText("A customer disputed a PayPal payment");
  await expect(rows.first()).toContainText("Harbor Pine Dental · $621.00");
  await expect(rows.first()).toContainText("Processed");
});

// decided has the payer of payment number dispute it with PayPal, and PayPal decide the dispute as kind says, which the
// development server has the stand-in do: PayPal tells of the dispute, then of it under review and resolved, and each
// of its words is processed, the newest first on Payment events.
async function decided(number: string, kind: "dispute_won" | "dispute_lost"): Promise<void> {
  const api = await staff();
  for (const simulated of ["dispute", kind]) {
    const done = await api.post(`/api/v1/admin/dev/payments/${number}/events`, { data: { kind: simulated } });
    expect(done.status()).toBe(204);
  }
  await expect
    .poll(() => events(api), { message: "PayPal's events of the dispute", timeout: 15_000 })
    .toEqual([
      "CUSTOMER.DISPUTE.RESOLVED processed",
      "CUSTOMER.DISPUTE.UPDATED processed",
      "CUSTOMER.DISPUTE.CREATED processed",
      "PAYMENT.CAPTURE.COMPLETED processed",
    ]);
  await api.dispose();
}

test("a dispute PayPal decides for the payer gives them the payment back, and its invoice is owed again", async ({
  page,
}) => {
  const [invoice] = await owing({ title: "Managed backups, January", cents: 60_000 });
  const number = await paidWithPayPal(page, `You are asked for $621.00, for Invoice ${invoice}.`);
  await decided(number, "dispute_lost");

  // Home tells of the money gone back, all the payer paid, PayPal's fee with it, leading to the payment, refunded for
  // the dispute lost by PayPal's stand-in, and disputed no more.
  await asStaff(page, "/admin");
  const lost = page
    .locator(".list-group-item")
    .filter({ hasText: "A disputed payment went back to Harbor Pine Dental" });
  await expect(lost).toContainText(new RegExp(`${number} · \\$621\\.00 · lost [A-Z][a-z]{2} \\d{1,2}`));
  await expect(page.locator(".list-group-item").filter({ hasText: "disputed a payment" })).toHaveCount(0);
  await lost.getByRole("link", { name: "Open" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toContainText(number);
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Refunded");
  await expect(page.locator(".alert-danger")).toHaveCount(0);
  await expect(refunds(page).locator(".list-group-item")).toHaveCount(1);
  await expect(refunds(page)).toContainText("Dispute lost");
  await expect(refunds(page)).toContainText("PayPal stand-in");

  // With all of its money gone back, the invoice owes all of it again.
  await page.goto(at(`/admin/invoices/${invoice}`));
  await expect(page.locator(".bc-head")).toContainText("Due");
});

test("a dispute PayPal decides for the business leaves the payment as it was, which says so, to refund", async ({
  page,
}) => {
  const [invoice] = await owing({ title: "Managed backups, January", cents: 60_000 });
  const number = await paidWithPayPal(page, `You are asked for $621.00, for Invoice ${invoice}.`);
  await decided(number, "dispute_won");

  // The payment stands as it came in, its history saying PayPal's stand-in won the dispute, and offers its refund
  // again; the invoice it paid stays paid.
  await asStaff(page, `/admin/payments/${number}`);
  await expect(page.getByRole("heading", { level: 1 })).toContainText(number);
  await expect(page.locator(".bc-tl")).toContainText("PayPal stand-in said the dispute was won");
  await expect(page.getByRole("heading", { level: 1 })).not.toContainText("Disputed");
  await expect(page.locator(".alert-danger")).toHaveCount(0);
  await expect(page.locator(".bc-head").getByRole("button", { name: /^Refund/ })).toBeVisible();
  await page.goto(at(`/admin/invoices/${invoice}`));
  await expect(page.locator(".bc-head")).toContainText("Paid");
});

// savePayPal has the signed-in customer save their PayPal account, as payer, on Payment methods: its window says what
// PayPal's page asks, PayPal's button goes there, and approved there, PayPal sends them back, and the account is listed.
async function savePayPal(page: Page, payer: string): Promise<void> {
  await page.goto(at("/payment-methods"));
  await expect(page.getByRole("heading", { level: 1, name: "Payment methods" })).toBeVisible();
  await page.getByRole("button", { name: "Add a PayPal account" }).click();
  const window = page.getByRole("dialog", { name: "Add a PayPal account" });
  await expect(window).toContainText(
    "PayPal opens. Sign in there, and agree that your PayPal account may be charged. Nothing is charged now.",
  );
  await window.getByRole("button", { name: "Save with PayPal" }).click();
  await expect(page).toHaveURL(/\/stand-in\/paypal\/STDEV[A-Z0-9]{12}$/);
  await expect(page.getByRole("heading", { level: 1, name: "Save with PayPal" })).toBeVisible();
  await expect(
    page.getByText("You are asked to let this PayPal account be charged when you pay. Nothing is charged now."),
  ).toBeVisible();
  await page.getByLabel("PayPal account").fill(payer);
  await page.getByRole("button", { name: "Approve" }).click();
  await expect(page).toHaveURL(at("/payment-methods"));
  await expect(page.getByText("Your PayPal account is saved.")).toBeVisible();
}

test("a customer saves their PayPal account, pays with it without PayPal's page, and removes it", async ({ page }) => {
  const [number] = await owing({ title: "Website care, January", cents: 40_000 });
  await signIn(page);

  // Saved through PayPal's page, it is listed by its address, with nothing to replace it by, and no other is offered.
  await savePayPal(page, EMAIL);
  const row = page.locator(".bc-method", { hasText: EMAIL });
  await expect(row).toContainText("PayPal");
  await expect(row).toContainText(`${EMAIL} · saved`);
  await expect(row.getByRole("button", { name: /^Replace/ })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Add a PayPal account" })).toHaveCount(0);

  // Pay offers it first, chosen, with PayPal's fee, and Pay charges it at once: the page after paying follows, with no
  // page of PayPal's between.
  await page.goto(at("/pay"));
  const saved = page.locator("label.bc-method").filter({ hasText: EMAIL });
  await expect(saved).toContainText("+3.5% fee");
  await expect(saved.getByRole("radio")).toBeChecked();
  await expect(fee(page)).toHaveText("PayPal processing fee, 3.5%$14.00");
  await expect(page.getByText("Charged to your PayPal account now.")).toBeVisible();
  await page.getByRole("button", { name: "Pay $414.00" }).click();
  await expect(page).toHaveURL(/\/paid\/PAY-\d{4}-\d{4}$/);
  await expect(page.getByText(`Paid with PayPal, ${EMAIL} · `)).toBeVisible();
  await expect(fee(page)).toHaveText("PayPal processing fee, 3.5%$14.00");

  // The Invoices page has nothing left to pay, and lists the invoice under Paid, paid with PayPal.
  await page.goto(at("/invoices"));
  await expect(page.getByText("All paid up: thank you.")).toBeVisible();
  const paidCard = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Paid", exact: true }) });
  await expect(paidCard.getByRole("row").filter({ hasText: number! })).toContainText("PayPal");

  // Removed on Payment methods, it is gone, at PayPal too, and another can be added.
  await page.goto(at("/payment-methods"));
  await page.getByRole("button", { name: "Remove PayPal" }).click();
  await expect(page.getByText("Your PayPal account is removed.")).toBeVisible();
  await expect(row).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Add a PayPal account" })).toBeVisible();
});

test("a PayPal account the payer takes the business off at PayPal is no longer listed", async ({ page }) => {
  await owing({ title: "Website care, January", cents: 40_000 });
  await signIn(page);
  await savePayPal(page, EMAIL);
  const methods = (await (await page.request.get(at("/api/v1/portal/payment-methods"))).json()) as {
    saved: { id: number; method: string }[];
  };
  expect(methods.saved.map((m) => m.method)).toEqual(["paypal"]);
  const api = await staff();
  await expect
    .poll(() => events(api), { message: "PayPal's event of the account saved", timeout: 15_000 })
    .toEqual(["VAULT.PAYMENT-TOKEN.CREATED processed"]);

  // The payer takes the business off their PayPal account, which the development server has the stand-in do: PayPal
  // says so, and Payment methods no longer lists it.
  const removed = await api.post(`/api/v1/admin/dev/payment-methods/${methods.saved[0]!.id}/events`, {
    data: { kind: "remove" },
  });
  expect(removed.status()).toBe(204);
  await expect
    .poll(() => events(api), { message: "PayPal's event of the account removed", timeout: 15_000 })
    .toEqual(["VAULT.PAYMENT-TOKEN.DELETED processed", "VAULT.PAYMENT-TOKEN.CREATED processed"]);
  await api.dispose();
  await page.reload();
  await expect(page.getByRole("heading", { level: 1, name: "Payment methods" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Add a PayPal account" })).toBeVisible();
  await expect(page.locator(".bc-method", { hasText: EMAIL })).toHaveCount(0);

  // Payment events says PayPal's word of each in plain words, by the account's address.
  await asStaff(page, "/admin/payment-events");
  const rows = page.locator("tbody tr");
  await expect(rows).toHaveCount(2);
  await expect(rows.first()).toContainText("A saved PayPal account was removed");
  await expect(rows.first()).toContainText(`Harbor Pine Dental · PayPal · ${EMAIL}`);
  await expect(rows.first()).toContainText("Processed");
  await expect(rows.last()).toContainText("A PayPal account was saved");
  await expect(rows.last()).toContainText(`Harbor Pine Dental · PayPal · ${EMAIL}`);
});

// subscribed adds Harbor Pine Dental, whose contact is at EMAIL, with a subscription, Website care, $95.00 a month,
// that starts today and emails its invoices, and has PayPal payments cost 3.5% more, as Settings › Payments sets it.
// It answers the subscription's ID.
async function subscribed(api: APIRequestContext): Promise<number> {
  const added = await api.post("/api/v1/admin/customers", {
    data: { name: "Harbor Pine Dental", contact: "Dana Whitlock", email: EMAIL },
  });
  expect(added.status()).toBe(201);
  const { slug } = (await added.json()) as { slug: string };
  const fee = await api.patch("/api/v1/admin/settings/payments", {
    data: { paypal_fee: true, paypal_fee_percent: 3.5, paypal_fee_fixed: 0 },
  });
  expect(fee.status()).toBe(200);
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const made = await api.post("/api/v1/admin/subscriptions", {
    data: {
      customer: slug,
      name: "Website care",
      lines: [{ description: "Website care, {month} {year}", quantity: 1000, unit_price: 9500 }],
      every_count: 1,
      every_unit: "months",
      on_day: 1,
      starts_on: today,
      terms_days: 15,
      ends: "never",
      send_itself: true,
    },
  });
  expect(made.status()).toBe(201);
  return ((await made.json()) as { id: number }).id;
}

test("autopay turned on with PayPal from a subscription charges it with PayPal's fee, and pauses once PayPal removes it", async ({
  page,
}) => {
  const api = await staff();
  const id = await subscribed(api);
  await signIn(page);

  // Turning autopay on from the subscription offers PayPal; chosen, PayPal's button saves the account at PayPal's
  // page, which sends the customer back to the subscription, and autopay is on with it.
  await page.goto(at(`/subscriptions/${id}`));
  const autopay = page.locator('[data-test="autopay"]');
  await autopay.getByRole("button", { name: "Turn on autopay" }).click();
  const turning = page.getByRole("dialog", { name: "Pay Website care automatically" });
  await turning.getByRole("radio", { name: "PayPal" }).check();
  await expect(turning).toContainText("A 3.5% processing fee is added to each PayPal payment.");
  await expect(turning.getByRole("button", { name: "Turn on autopay" })).toHaveCount(0);
  await turning.getByRole("button", { name: "Save with PayPal" }).click();
  await expect(page).toHaveURL(/\/stand-in\/paypal\/STDEV[A-Z0-9]{12}$/);
  await expect(page.getByRole("heading", { level: 1, name: "Save with PayPal" })).toBeVisible();
  await page.getByLabel("PayPal account").fill(EMAIL);
  await page.getByRole("button", { name: "Approve" }).click();
  await expect(page).toHaveURL(at(`/subscriptions/${id}`));
  await expect(autopay).toContainText("Autopay is on");
  await expect(autopay).toContainText("PayPal pays each invoice of this subscription.");
  const on = await email("Autopay is on for your subscription");
  expect(on.text).toContain("Charges: PayPal");
  expect(on.text).toContain("A 3.5% processing fee is added to each PayPal payment.");
  const methods = (await (await page.request.get(at("/api/v1/portal/payment-methods"))).json()) as {
    saved: { id: number; method: string }[];
  };
  expect(methods.saved.map((m) => m.method)).toEqual(["paypal"]);

  // The day's runs issue its invoice, which autopay charges the day it is issued, through PayPal, with PayPal's fee:
  // the receipt emailed names PayPal, and the receipt it leads to the fee.
  expect((await api.post("/api/v1/admin/dev/subscriptions/runs")).status()).toBe(200);
  let number = "";
  await expect
    .poll(async () => {
      const read = (await (await api.get(`/api/v1/admin/subscriptions/${id}`)).json()) as {
        invoices: { number: string | null }[];
      };
      number = read.invoices[0]?.number ?? "";
      return number;
    })
    .toBeTruthy();
  expect((await api.post("/api/v1/admin/dev/autopay")).status()).toBe(200);
  let paidBy = "";
  await expect
    .poll(async () => {
      const read = (await (await api.get(`/api/v1/admin/invoices/${number}`)).json()) as {
        status: string;
        payments: { number: string; method: string; fee: number; autopay: boolean }[];
      };
      paidBy = read.payments[0]?.number ?? "";
      return [read.status, read.payments.map((p) => `${p.method} ${p.fee} ${p.autopay}`)];
    })
    .toEqual(["paid", ["paypal 333 true"]]);
  const receipt = await email("Receipt for your payment");
  expect(receipt.text).toContain("Method: PayPal");
  const token = /\/r\/([A-Za-z0-9_-]+)/.exec(receipt.text)?.[1];
  expect(token, `a link to the receipt in the email:\n${receipt.text}`).toBeTruthy();
  const pdf = await api.get(`/api/v1/receipt-links/${token}/pdf`);
  expect(pdf.status()).toBe(200);
  expect(pdfText(await pdf.body())).toContain("PayPal processing fee, 3.5%");

  // Staff see the payment came from the PayPal account saved for autopay, and who agreed to it.
  await asStaff(page, `/admin/payments/${paidBy}`);
  await expect(page.getByText(`Paid from ${EMAIL}`)).toBeVisible();
  await expect(page.getByText(/^Saved for autopay since, by Dana Whitlock in the portal, /)).toBeVisible();

  // The payer takes the business off their PayPal account, which the development server has the stand-in do: PayPal
  // says so, autopay pauses, and the customer is emailed to choose another method, with nothing left waiting for them.
  const removed = await api.post(`/api/v1/admin/dev/payment-methods/${methods.saved[0]!.id}/events`, {
    data: { kind: "remove" },
  });
  expect(removed.status()).toBe(204);
  const paused = await email("Autopay is paused: your PayPal account was removed");
  expect(paused.text).toContain(`Your PayPal account ${EMAIL} was removed`);
  expect(paused.text).toContain("Autopay is paused until you choose another method for it.");
  expect(paused.text).toContain(`${server!.address}/payment-methods`);
  await api.dispose();
  await page.goto(at(`/subscriptions/${id}`));
  await expect(autopay).toContainText("Autopay is waiting for a method");
  await expect(autopay).toContainText("The card, bank account or PayPal account it charged is gone.");
});

test("a customer whose processing fees staff waive in Edit customer pays with PayPal at no fee, and the receipt says none", async ({
  page,
}) => {
  const [number] = await owing({ title: "Patient portal integration", cents: 95_000 });
  const api = await staff();
  const card = await api.patch("/api/v1/admin/settings/payments", {
    data: { card_fee: true, card_fee_percent: 3, card_fee_fixed: 0 },
  });
  expect(card.status()).toBe(200);
  await api.dispose();

  // Edit customer's switch says the fees as Settings › Payments adds them, as drawn; turned off, the customer's page
  // says the fees are waived.
  await asStaff(page, "/admin/customers/harbor-pine-dental/edit");
  const fees = page.getByRole("switch", {
    name: "Add the processing fee when they pay online: 3% by card, 3.5% by PayPal",
  });
  await expect(fees).toBeChecked();
  await expect(page.getByText("Turn off to waive it for this customer. A bank payment never has one.")).toBeVisible();
  await fees.uncheck();
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page).toHaveURL(at("/admin/customers/harbor-pine-dental"));
  await expect(page.locator("dd[data-test=fees-waived]")).toHaveText("Waived");

  // Pay offers PayPal and the rest with nothing said of fees, and the summary has no fee's line; PayPal is asked for
  // what the invoice owes, and the page after paying has no fee's line either.
  const feeLines = page.locator(".bc-row-line", { hasText: /fee/i });
  await signIn(page);
  await page.goto(at("/pay"));
  await expect(page.locator("label.bc-method", { hasText: "PayPal" })).toContainText("Pay from your PayPal account");
  await expect(page.locator("label.bc-method", { hasText: /fee/i })).toHaveCount(0);
  await expect(feeLines).toHaveCount(0);
  await page.getByRole("radio", { name: "PayPal" }).check();
  await expect(page.getByText("PayPal charges $950.00.")).toBeVisible();
  await expect(feeLines).toHaveCount(0);
  await page.getByRole("button", { name: "Pay with PayPal" }).click();
  await atPayPal(page, `You are asked for $950.00, for Invoice ${number}.`);
  await page.getByRole("button", { name: "Approve" }).click();
  await expect(page).toHaveURL(/\/paid\/PAY-\d{4}-\d{4}$/);
  await expect(page.getByRole("heading", { name: "Payment received" })).toBeVisible();
  await expect(page.locator(".bc-row-line", { hasText: "Total" })).toContainText("$950.00");
  await expect(feeLines).toHaveCount(0);

  // The receipt emailed, and the receipt it leads to, say nothing of a fee.
  // A fee is a word of its own: the link's token and PayPal's capture
  // reference are random letters and digits, which spell "fee" now and then.
  const receipt = await email("Receipt for your payment");
  expect(receipt.text).toContain("Method: PayPal");
  expect(receipt.text).toContain("$950.00");
  expect(receipt.text.replace(/https?:\/\/\S+/g, "")).not.toMatch(/\bfees?\b/i);
  const token = /\/r\/([A-Za-z0-9_-]+)/.exec(receipt.text)?.[1];
  expect(token, `a link to the receipt in the email:\n${receipt.text}`).toBeTruthy();
  const links = await request.newContext({ baseURL: server!.address });
  const pdf = await links.get(`/api/v1/receipt-links/${token}/pdf`);
  expect(pdf.status()).toBe(200);
  const said = pdfText(await pdf.body());
  expect(said).toContain("from the PayPal account payer@paypal.example.");
  expect(said).toContain("$950.00");
  expect(said).not.toMatch(/\bfees?\b/i);
  await links.dispose();
});
