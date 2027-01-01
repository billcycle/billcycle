// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { inbox, type Email } from "./mail";
import { ADMIN, OWN_SERVERS } from "./server";
import { startWithAdmin, type Started } from "./start";

// Settings › Customer portal through the real server: with Pay invoices off the portal leaves Pay out and says who
// takes payment, the sign-in page says customers sign in to see their invoices, not to pay them, and the API refuses to
// take one; a notice shows under the bar of the portal, of an invoice's link and of the sign-in page; Revoke every
// link, in its window, stops the link in an invoice's email, which then offers a fresh one by email; sign-in links made
// shorter say so on the sign-in page and in their email; and with passwords off the sign-in page offers only the
// emailed link, the API refuses a password, and Signing in says passwords are off. Every one of these is install-wide,
// and would change what every other test running at once is offered, so each test has a server to itself, with its
// first Admin, on a port no other test running at once has.

let server: Started | undefined;

test.beforeEach(async () => {
  server = await startWithAdmin(OWN_SERVERS + test.info().parallelIndex);
});

test.afterEach(async () => {
  await server?.stop();
});

// The customer's billing contact, whom each test bills and signs in.
const EMAIL = "office@harborpine.example";
// Where the business is written to, as the portal's lines about switched-off controls say.
const BILLING = "billing@fjordworks.example";

// at is path on the test's own server.
function at(path: string): string {
  return `${server!.address}${path}`;
}

// staff is the admin API of the test's own server, signed in as its first Admin just now, so that what asks for the
// password typed lately is taken.
async function staff(): Promise<APIRequestContext> {
  const api = await request.newContext({ baseURL: server!.address });
  const signedIn = await api.post("/api/v1/admin/sessions", {
    data: { username: ADMIN.username, password: ADMIN.password },
  });
  expect(signedIn.status()).toBe(201);
  return api;
}

// settle saves Settings › Customer portal's settings given, as its page would.
async function settle(settings: Record<string, unknown>): Promise<void> {
  const api = await staff();
  expect((await api.patch("/api/v1/admin/settings/portal", { data: settings })).status()).toBe(200);
  await api.dispose();
}

// titled is the email to EMAIL with subject so far, oldest first.
function titled(subject: string): Email[] {
  return inbox(EMAIL, server!.log).filter((m) => m.subject === subject);
}

// email waits for an email to EMAIL with subject beyond the seen it had already, and returns the newest.
async function email(subject: string, seen = 0): Promise<Email> {
  await expect
    .poll(() => titled(subject).length, { message: `an email to ${EMAIL}: ${subject}`, timeout: 15_000 })
    .toBeGreaterThan(seen);
  return titled(subject).at(-1)!;
}

// linkIn is the invoice's link in an email.
function linkIn(mail: Email): string {
  const link = new RegExp(`${server!.address.replaceAll(".", "\\.")}/i/[A-Za-z0-9_-]+`).exec(mail.text)?.[0];
  expect(link, `an invoice's link in the email to ${EMAIL}`).toBeTruthy();
  return link!;
}

// owing names the business Fjord Works, written to at BILLING, adds Harbor Pine Dental, whose contact is at EMAIL, and
// sends them an invoice for $500.00 dated today, due in 30 days. It answers the link in the invoice's email.
async function owing(): Promise<string> {
  const api = await staff();
  expect(
    (
      await api.patch("/api/v1/admin/settings/general", {
        data: { business_name: "Fjord Works", billing_email: BILLING },
      })
    ).status(),
  ).toBe(200);
  const added = await api.post("/api/v1/admin/customers", {
    data: { name: "Harbor Pine Dental", contact: "Dana Whitlock", email: EMAIL },
  });
  expect(added.status()).toBe(201);
  const { slug } = (await added.json()) as { slug: string };
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const made = await api.post("/api/v1/admin/invoices", {
    data: {
      customer: slug,
      send_to: [EMAIL],
      title: "Website care",
      issued_on: today,
      terms_days: 30,
      due_on: "",
      note: "",
      terms_text: "",
      lines: [
        {
          kind: "item",
          product: "",
          description: "Website care",
          details: "",
          quantity: 1000,
          unit_price: 50_000,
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
    data: { to: [EMAIL], subject: "New invoice: Website care", message: "Here is this month's invoice." },
  });
  expect(sent.status()).toBe(200);
  await api.dispose();
  return linkIn(await email("New invoice: Website care"));
}

// HELLO is the portal's greeting of the customer's contact, who has been sent an invoice.
const HELLO = { level: 1, name: "Hello, Dana" } as const;

// signIn signs the customer in to the portal from the sign-in page, with the link emailed to them, as they would, and
// waits for their account's page.
async function signIn(page: Page): Promise<void> {
  const seen = titled("Sign-in link").length;
  await page.goto(at("/sign-in"));
  await expect(page.getByRole("heading", { level: 1, name: "Sign in" })).toBeVisible();
  await page.getByLabel("Email").fill(EMAIL);
  await page.getByRole("button", { name: "Email me a sign-in link" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Check your email" })).toBeVisible();
  const mail = await email("Sign-in link", seen);
  const link = new RegExp(`${server!.address.replaceAll(".", "\\.")}/sign-in/link#[A-Za-z0-9_-]+`).exec(mail.text);
  expect(link, "a sign-in link in the email").not.toBeNull();
  await page.goto(link![0]);
  await expect(page).toHaveURL(at("/"));
  await expect(page.getByRole("heading", HELLO)).toBeVisible();
}

test("with Pay invoices off, the portal leaves Pay out and says who takes payment, and the API refuses one", async ({
  page,
}) => {
  await owing();
  await signIn(page);
  // Pay now beside the balance, and Pay on the invoice's row.
  const toPay = page.locator(".card").filter({ has: page.getByRole("heading", { name: "To pay" }) });
  await expect(page.getByRole("link", { name: "Pay now" })).toBeVisible();
  await expect(toPay.getByRole("link", { name: /^Pay INV-/ })).toBeVisible();

  await settle({ pay: false });
  await page.reload();
  await expect(page.getByRole("heading", HELLO)).toBeVisible();
  await expect(toPay.getByRole("link", { name: /^INV-/ })).toBeVisible();
  await expect(page.getByRole("link", { name: "Pay now" })).toHaveCount(0);
  await expect(toPay.getByRole("link", { name: /^Pay INV-/ })).toHaveCount(0);
  await expect(toPay).toContainText(`To pay, write to ${BILLING}: Fjord Works takes payment for you.`);

  // Whatever the page leaves out, the server refuses to take a payment, saying why.
  const refused = await page.request.post(at("/api/v1/portal/payments"), {
    data: { invoices: [], amount: 0, method: "card", token: "tok" },
  });
  expect(refused.status()).toBe(403);
  expect(await refused.json()).toMatchObject({
    code: "turned_off",
    error: "Fjord Works has turned this off in the portal.",
    details: { setting: "pay" },
  });
});

test("the sign-in page says customers sign in to pay their invoices too, until Pay invoices is off", async ({
  page,
}) => {
  const api = await staff();
  const named = await api.patch("/api/v1/admin/settings/general", { data: { business_name: "Fjord Works" } });
  expect(named.status()).toBe(200);
  await api.dispose();
  // The stand-ins take payments on a development server, so customers can pay while the portal lets them.
  await page.goto(at("/sign-in"));
  await expect(page.getByRole("heading", { level: 1, name: "Sign in" })).toBeVisible();
  await expect(page.getByText("to see and pay your invoices from Fjord Works.", { exact: true })).toBeVisible();

  await settle({ pay: false });
  await page.reload();
  await expect(page.getByRole("heading", { level: 1, name: "Sign in" })).toBeVisible();
  await expect(page.getByText("to see your invoices from Fjord Works.", { exact: true })).toBeVisible();
});

test("the notice shows under the bar in the portal, on an invoice's link and on the sign-in page", async ({
  page,
  browser,
}) => {
  const link = await owing();
  const notice = "Our office is closed December 24 to January 1.";
  await settle({ notice, notice_from: "", notice_until: "" });

  await signIn(page);
  await expect(page.getByRole("status").filter({ hasText: notice })).toBeVisible();

  // Whoever has the link, not signed in, reads it over the invoice; and so does whoever signs in.
  const elsewhere = await browser.newContext();
  const other = await elsewhere.newPage();
  await other.goto(link);
  await expect(other.getByText("Opened from your email link")).toBeVisible();
  await expect(other.getByRole("status").filter({ hasText: notice })).toBeVisible();
  await other.goto(at("/sign-in"));
  await expect(other.getByRole("heading", { level: 1, name: "Sign in" })).toBeVisible();
  await expect(other.getByRole("status").filter({ hasText: notice })).toBeVisible();

  // Shown from a day still to come, it is not shown yet.
  await settle({ notice_from: "2099-12-24" });
  await other.reload();
  await expect(other.getByRole("heading", { level: 1, name: "Sign in" })).toBeVisible();
  await expect(other.getByText(notice)).toHaveCount(0);
  await elsewhere.close();
});

test("Revoke every link stops the link in an invoice's email, which then offers a fresh one", async ({
  page,
  browser,
}) => {
  const link = await owing();
  const customer = await browser.newContext();
  const holder = await customer.newPage();
  await holder.goto(link);
  await expect(holder.getByText("Opened from your email link")).toBeVisible();

  await page.goto(at("/admin/settings/portal"));
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("heading", { level: 2, name: "Customer portal" })).toBeVisible();
  // The row's heading says, after its title, that it asks for the password typed lately.
  const revoke = page
    .locator(".bc-set")
    .filter({ has: page.getByRole("heading", { level: 3, name: /^Revoke every link/ }) });
  await expect(revoke).toContainText("Last done: never");
  await revoke.getByRole("button", { name: "Revoke every link" }).click();
  const dialog = page.getByRole("dialog", { name: "Revoke every link?" });
  await expect(dialog).toContainText("for the one customer");
  await dialog.getByLabel("Why").fill("A forwarded email reached the wrong person");
  await dialog.getByRole("button", { name: "Revoke every link" }).click();
  await expect(dialog).toBeHidden();
  await expect(revoke).toContainText(`by ${ADMIN.name}`);

  // The link opens the invoice no more, and offers a fresh one, sent to the address it went to, which opens it.
  const seen = titled("New invoice: Website care").length;
  await holder.reload();
  await expect(holder.getByRole("heading", { name: "This link has expired" })).toBeVisible();
  await holder.getByRole("button", { name: "Email me a new link" }).click();
  await expect(holder.getByRole("heading", { name: "Check your email" })).toBeVisible();
  const fresh = linkIn(await email("New invoice: Website care", seen));
  expect(fresh).not.toBe(link);
  await holder.goto(fresh);
  await expect(holder.getByText("Opened from your email link")).toBeVisible();
  await customer.close();
});

test("a sign-in link made shorter says so on the sign-in page and in its email", async ({ page }) => {
  await owing();
  await settle({ link_for: "10m" });
  const seen = titled("Sign-in link").length;
  await page.goto(at("/sign-in"));
  await expect(page.getByRole("heading", { level: 1, name: "Sign in" })).toBeVisible();
  await page.getByLabel("Email").fill(EMAIL);
  await page.getByRole("button", { name: "Email me a sign-in link" }).click();
  await expect(
    page.getByText("a sign-in link is on its way. It works once, within 10 minutes, on any device."),
  ).toBeVisible();
  expect((await email("Sign-in link", seen)).text).toContain("It works once, within 10 minutes, on any device.");
});

test("with passwords off, the sign-in page offers the emailed link alone, and a password is refused", async ({
  page,
}) => {
  await owing();
  await signIn(page);
  await settle({ passwords: false });

  await page.goto(at("/signing-in"));
  await expect(page.getByRole("heading", { level: 1, name: "Signing in" })).toBeVisible();
  await expect(page.getByText("Passwords are turned off for now. Sign in with the link we email you.")).toBeVisible();
  await expect(page.getByRole("button", { name: /password/i })).toHaveCount(0);

  const elsewhere = await page.context().browser()!.newContext();
  const other = await elsewhere.newPage();
  await other.goto(at("/sign-in"));
  await expect(other.getByRole("heading", { level: 1, name: "Sign in" })).toBeVisible();
  await expect(other.getByRole("button", { name: "Email me a sign-in link" })).toBeVisible();
  await expect(other.getByRole("button", { name: "Sign in with a password" })).toHaveCount(0);
  const refused = await other.request.post(at("/api/v1/portal/sessions"), {
    data: { email: EMAIL, password: "harbor-pine-front-desk" },
  });
  expect(refused.status()).toBe(403);
  expect(await refused.json()).toMatchObject({
    code: "turned_off",
    error: "Fjord Works has turned off signing in with a password. Email yourself a sign-in link.",
  });
  await elsewhere.close();
});
