// SPDX-License-Identifier: Apache-2.0
import { readFile } from "node:fs/promises";

import { expect, request, test, type APIRequestContext, type Locator, type Page } from "@playwright/test";

import { inbox } from "./mail";
import { ADMIN, home, OWN_SERVERS } from "./server";
import { startWithAdmin, type Started } from "./start";

// Reports through the real server: Home's chart leads to Revenue and its ages to Aging, and each tab adds up what was
// made through the API, as staff and a customer made it: a business that collects Vermont's sales tax and Burlington's
// on top, whose customers pay 3% more by card; an invoice paid by check, one part paid by bank transfer, one paid by
// card in the portal, and one overdue. The Tax collected tab downloads as a CSV, and Settings › Taxes says the tax
// collected as the tab does, and leads to it. A report adds up everything the server has, so each test has a server to
// itself, with its first Admin, on a port no other test running at once has.

let server: Started | undefined;

test.beforeEach(async () => {
  server = await startWithAdmin(OWN_SERVERS + test.info().parallelIndex);
});

test.afterEach(async () => {
  await server?.stop();
});

// The customers' billing contacts.
const HARBOR = "office@harborpine.example";
const KESTREL = "billing@kestrel.example";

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

// addDays is the day n days after day, both as 2006-01-02.
function addDays(day: string, n: number): string {
  return new Date(Date.parse(`${day}T00:00:00Z`) + n * 86_400_000).toISOString().slice(0, 10);
}

// bill sends the customer slug, whose contact is at email, an invoice dated issued of one line of cents, due 30 days
// later, and answers its number.
async function bill(
  api: APIRequestContext,
  customer: { slug: string; email: string },
  issued: string,
  title: string,
  cents: number,
  taxable: boolean,
): Promise<string> {
  const made = await api.post("/api/v1/admin/invoices", {
    data: {
      customer: customer.slug,
      send_to: [customer.email],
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
          taxable,
          discount_percent: 0,
          discount_amount: 0,
        },
      ],
    },
  });
  expect(made.status()).toBe(201);
  const { id } = (await made.json()) as { id: number };
  const sent = await api.post(`/api/v1/admin/invoices/drafts/${id}/send`, {
    data: { to: [customer.email], subject: title, message: "Here it is." },
  });
  expect(sent.status()).toBe(200);
  return ((await sent.json()) as { number: string }).number;
}

// record records a payment by hand of cents against the invoice numbered, received on day.
async function record(
  api: APIRequestContext,
  customer: { slug: string },
  number: string,
  day: string,
  method: string,
  cents: number,
): Promise<void> {
  const recorded = await api.post("/api/v1/admin/payments", {
    data: {
      customer: customer.slug,
      amount: cents,
      received_on: day,
      method,
      reference: "",
      invoices: [{ number, amount: cents }],
      email_receipt: false,
    },
  });
  expect(recorded.status()).toBe(201);
}

// payByCard has Harbor Pine Dental's contact sign in to the portal with a link emailed to them and pay the invoice
// numbered by card, with the development stand-in's test card, as the portal's card field would.
async function payByCard(number: string): Promise<void> {
  const portal = await request.newContext({ baseURL: server!.address });
  const seen = inbox(HARBOR, server!.log).filter((m) => m.subject === "Sign-in link").length;
  expect((await portal.post("/api/v1/portal/sign-in-links", { data: { email: HARBOR } })).status()).toBe(200);
  await expect
    .poll(() => inbox(HARBOR, server!.log).filter((m) => m.subject === "Sign-in link").length, {
      message: `a sign-in link to ${HARBOR}`,
      timeout: 15_000,
    })
    .toBeGreaterThan(seen);
  const mail = inbox(HARBOR, server!.log)
    .filter((m) => m.subject === "Sign-in link")
    .at(-1)!;
  const token = /\/sign-in\/link#([A-Za-z0-9_-]+)/.exec(mail.text)?.[1];
  expect(token, "a sign-in link in the email").toBeTruthy();
  expect((await portal.post("/api/v1/portal/sessions", { data: { token } })).ok()).toBe(true);
  const paid = await portal.post("/api/v1/portal/payments", {
    data: { invoices: [number], amount: 0, method: "card", token: "ctok_dev_4242424242424242_12_2030" },
  });
  expect(paid.status()).toBe(201);
  await portal.dispose();
}

// business is what the reports add up. The business collects Vermont's 6% sales tax, and Burlington's 1% on top, and
// customers pay 3% more by card. Harbor Pine Dental, in Burlington, paid by check today for a firewall, taxed, and by
// card in the portal for help desk hours; Kestrel Law, in Montpelier, paid part of a retainer by bank transfer today,
// and owes for a server move invoiced 40 days ago, due ten days ago. It answers today, and the server move's number.
async function business(): Promise<{ today: string; overdue: string }> {
  const api = await staff();
  expect((await api.patch("/api/v1/admin/settings/taxes", { data: { tax_by: "location" } })).status()).toBe(200);
  const vermont = await api.post("/api/v1/admin/taxes/regions", {
    data: {
      country: "US",
      region: "VT",
      rate: "6",
      registration: "SUT-0042871",
      locals: [{ town: "Burlington", rate: "1" }],
    },
  });
  expect(vermont.status()).toBe(201);
  const fee = await api.patch("/api/v1/admin/settings/payments", {
    data: { card_fee: true, card_fee_percent: 3, card_fee_fixed: 0 },
  });
  expect(fee.status()).toBe(200);
  const customer = async (name: string, contact: string, email: string, city: string) => {
    const added = await api.post("/api/v1/admin/customers", {
      data: { name, contact, email, city, region: "VT", country: "US" },
    });
    expect(added.status()).toBe(201);
    return { slug: ((await added.json()) as { slug: string }).slug, email };
  };
  const harbor = await customer("Harbor Pine Dental", "Dana Whitlock", HARBOR, "Burlington");
  const kestrel = await customer("Kestrel Law", "Maya Brooks", KESTREL, "Montpelier");
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };

  const firewall = await bill(api, harbor, today, "Firewall appliance", 100_000, true);
  await record(api, harbor, firewall, today, "check", 107_000);
  const retainer = await bill(api, kestrel, today, "IT support retainer", 50_000, false);
  await record(api, kestrel, retainer, today, "transfer", 20_000);
  const overdue = await bill(api, kestrel, addDays(today, -40), "Server move", 30_000, false);
  const helpDesk = await bill(api, harbor, today, "Help desk hours", 20_000, false);
  await payByCard(helpDesk);
  // The stand-in says the card was charged as it answers; the invoice is paid once its word is taken.
  await expect
    .poll(
      async () => ((await (await api.get(`/api/v1/admin/invoices/${helpDesk}`)).json()) as { status: string }).status,
    )
    .toBe("paid");
  await api.dispose();
  return { today, overdue };
}

// asStaff opens path in admin, signed in there as the server's first Admin.
async function asStaff(page: Page, path: string): Promise<void> {
  await page.goto(at(path));
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

// tile is a figure at the top of a tab, by its label.
const tile = (page: Page, label: string): Locator =>
  page.locator(".bc-kpi").filter({ has: page.locator(".lbl", { hasText: new RegExp(`^${label}$`) }) });

// tab is the report a tab names, and the tab itself.
const tab = (page: Page, name: string): Locator =>
  page.getByRole("navigation", { name: "Which report" }).getByRole("link", { name, exact: true });

// open opens the report a tab names, and waits for its figures.
async function open(page: Page, name: string, report: string): Promise<void> {
  await tab(page, name).click();
  await expect(page).toHaveURL(new RegExp(`/admin/reports/${report}(\\?|$)`));
  await expect(tab(page, name)).toHaveAttribute("aria-current", "page");
  await expect(page.locator("[data-test=currency-line]")).toBeVisible();
}

test("each report adds up what was made, Home and Settings › Taxes lead to them, and Tax collected downloads", async ({
  page,
}) => {
  const { today, overdue } = await business();

  // Home's chart leads to Revenue, of this year, in the one currency there is.
  await asStaff(page, "/admin/");
  await expect(page.getByRole("heading", { level: 1, name: home("Robin") })).toBeVisible();
  await page.locator(".bc-acts").getByRole("link", { name: "Reports", exact: true }).click();
  await expect(page).toHaveURL(at("/admin/reports/revenue"));
  await expect(page.getByRole("heading", { level: 1, name: "Reports" })).toBeVisible();
  await expect(tab(page, "Revenue")).toHaveAttribute("aria-current", "page");
  await expect(page.locator("[data-test=currency-line]")).toHaveText(
    "In USD, the one currency your customers are billed in. Each currency is totalled on its own, and nothing is converted.",
  );
  await expect(page.getByLabel("Period")).toHaveValue("this-year");
  // The rail's Reports, first under Records, is the page's.
  await expect(page.locator(".bc-admin-rail").getByRole("link", { name: "Reports" })).toHaveAttribute(
    "aria-current",
    "page",
  );

  // Aging is of today: what is owed, by how late it is.
  await open(page, "Aging", "aging");
  await expect(page.getByLabel("Period")).toHaveCount(0);
  await expect(tile(page, "Outstanding")).toContainText("$600.00");
  await expect(tile(page, "Outstanding")).toContainText("2 open invoices");
  await expect(tile(page, "Overdue")).toContainText("$300.00");
  await expect(tile(page, "Not yet due")).toContainText("$300.00");
  await expect(tile(page, "Oldest")).toContainText("10 days");
  await expect(tile(page, "Oldest")).toContainText(`${overdue} · Kestrel Law`);
  const late = page.locator("[data-test=overdue]").locator("tbody tr");
  await expect(late).toHaveCount(1);
  await expect(late).toContainText(overdue);
  await expect(late).toContainText("$300.00");

  // By method: the check and the transfer staff recorded, and the card through Stripe’s stand-in, with its fee apart.
  await open(page, "By method", "methods");
  await expect(tile(page, "Collected")).toContainText("$1,470.00");
  await expect(tile(page, "Paid online")).toContainText("$200.00");
  await expect(tile(page, "Recorded by staff")).toContainText("$1,270.00");
  const ways = page.locator("[data-test=by-method]");
  await expect(ways.locator("tbody tr").filter({ hasText: "Check" })).toContainText("$1,070.00");
  await expect(ways.locator("tbody tr").filter({ hasText: "Bank transfer" })).toContainText("$200.00");
  const card = ways.locator("tbody tr").filter({ hasText: "Card" });
  await expect(card).toContainText("Through Stripe stand-in");
  await expect(card).toContainText("$6.00");
  await expect(ways.locator("tfoot")).toContainText("$1,470.00");

  // Tax collected: the firewall's, paid; Vermont's rate, and Burlington's on top.
  await open(page, "Tax collected", "tax");
  await expect(tile(page, "Tax collected")).toContainText("$70.00");
  await expect(tile(page, "Taxable sales")).toContainText("$1,000.00");
  await expect(tile(page, "Taxable sales")).toContainText("of $1,200.00 in sales");
  await expect(tile(page, "Still to collect")).toContainText("$0.00");
  const rates = page.locator("[data-test=by-rate]");
  await expect(rates.locator("tbody tr").filter({ hasText: "Vermont" })).toContainText("$60.00");
  await expect(rates.locator("tbody tr").filter({ hasText: "Burlington" })).toContainText("$10.00");

  // Its CSV is what the tab shows, as a spreadsheet reads it.
  const downloading = page.waitForEvent("download");
  await page.getByRole("button", { name: "Download CSV" }).click();
  const file = await downloading;
  expect(file.suggestedFilename()).toBe(`tax-${today}-usd.csv`);
  const lines = (await readFile((await file.path())!, "utf8")).split("\r\n");
  expect(lines.slice(0, 7)).toEqual([
    '\uFEFF"Tax collected","Sales tax by where the customer is, on the invoices paid this year","USD"',
    "",
    '"Tax collected","70.00"',
    '"Taxable sales","1000.00"',
    '"Sales","1200.00"',
    '"Still to collect","0.00"',
    "",
  ]);
  expect(lines).toContain('"Vermont","SUT-0042871","6%","1","1000.00","60.00","0.00"');
  expect(lines).toContain('"Burlington, Vermont","","1%","1","1000.00","10.00","0.00"');

  // Fees collected: the card's 3%, against what the stand-in kept, which it never says.
  await open(page, "Fees collected", "fees");
  await expect(tile(page, "Fees collected")).toContainText("$6.00");
  await expect(tile(page, "Providers' fees")).toContainText("1 payment's fee not yet known");

  // Revenue over the last 12 months, the overdue invoice's month among them whenever this is.
  await open(page, "Revenue", "revenue");
  await page.getByLabel("Period").selectOption("last-12-months");
  await expect(page).toHaveURL(at("/admin/reports/revenue?period=last-12-months"));
  await expect(tile(page, "Billed")).toContainText("$2,070.00");
  await expect(tile(page, "Billed")).toContainText("4 invoices");
  await expect(tile(page, "Collected")).toContainText("$1,470.00");
  await expect(tile(page, "Collected")).toContainText("3 payments");
  await expect(tile(page, "Collected of billed")).toContainText("71%");
  await expect(tile(page, "Collected of billed")).toContainText("$600.00 still open");
  await expect(page.locator("[data-test=top]").locator("tbody tr").first()).toContainText("Harbor Pine Dental");

  // Home's ages lead to Aging.
  await page.goto(at("/admin/"));
  await expect(page.getByRole("heading", { level: 1, name: home("Robin") })).toBeVisible();
  await page.locator(".bc-acts").getByRole("link", { name: "Aging report" }).click();
  await expect(page).toHaveURL(at("/admin/reports/aging"));
  await expect(tile(page, "Outstanding")).toContainText("$600.00");

  // Settings › Taxes says the tax collected this year as Tax collected does, and leads to it.
  await page.goto(at("/admin/settings/taxes"));
  await expect(page.getByRole("heading", { level: 2, name: "Taxes" })).toBeVisible();
  const collected = page
    .locator(".bc-set")
    .filter({ has: page.getByRole("heading", { name: "Tax collected", exact: true }) });
  await expect(collected).toContainText("$70.00 on paid invoices this year · Reports");
  await expect(collected).toContainText("Added up from the invoices");
  await collected.getByRole("link", { name: "Reports" }).click();
  await expect(page).toHaveURL(at("/admin/reports/tax"));
  await expect(tile(page, "Tax collected")).toContainText("$70.00");
});
