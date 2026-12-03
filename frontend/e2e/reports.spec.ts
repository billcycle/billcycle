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
// collected as the tab does, and leads to it. Monthly recurring adds up subscriptions the morning's run starts, one
// paused, resumed and changed in amount, one ended by staff, one the run ends after its only invoice, and one its
// customer cancels in the portal; Time adds up the hours logged on a project by the hour, part of them invoiced, on one
// at a fixed price with a milestone invoiced, and on an internal one, and Projects' time not invoiced leads to it. A
// report adds up everything the server has, so each test has a server to itself, with its first Admin, on a port no
// other test running at once has.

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
const OSPREY = "accounts@osprey.example";
const JUNIPER = "office@juniperridge.example";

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

// portal is the portal's API, signed in as the contact at email with a link emailed to them, as its sign-in page would.
async function portal(email: string): Promise<APIRequestContext> {
  const api = await request.newContext({ baseURL: server!.address });
  const seen = inbox(email, server!.log).filter((m) => m.subject === "Sign-in link").length;
  expect((await api.post("/api/v1/portal/sign-in-links", { data: { email } })).status()).toBe(200);
  await expect
    .poll(() => inbox(email, server!.log).filter((m) => m.subject === "Sign-in link").length, {
      message: `a sign-in link to ${email}`,
      timeout: 15_000,
    })
    .toBeGreaterThan(seen);
  const mail = inbox(email, server!.log)
    .filter((m) => m.subject === "Sign-in link")
    .at(-1)!;
  const token = /\/sign-in\/link#([A-Za-z0-9_-]+)/.exec(mail.text)?.[1];
  expect(token, "a sign-in link in the email").toBeTruthy();
  expect((await api.post("/api/v1/portal/sessions", { data: { token } })).ok()).toBe(true);
  return api;
}

// payByCard has Harbor Pine Dental's contact pay the invoice numbered by card in the portal, with the development
// stand-in's test card, as the portal's card field would.
async function payByCard(number: string): Promise<void> {
  const api = await portal(HARBOR);
  const paid = await api.post("/api/v1/portal/payments", {
    data: { invoices: [number], amount: 0, method: "card", token: "ctok_dev_4242424242424242_12_2030" },
  });
  expect(paid.status()).toBe(201);
  await api.dispose();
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
      taxes: [{ rate: "6", registration: "SUT-0042871" }],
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

// subscription is a subscription as its window sends it: one line of cents a month, from today, then on the 1st of each
// month, its invoices kept as drafts for staff to send; and more, as the window says.
function subscription(
  customer: string,
  name: string,
  cents: number,
  today: string,
  more: Record<string, unknown> = {},
): Record<string, unknown> {
  return {
    customer,
    name,
    lines: [{ description: name, quantity: 1000, unit_price: cents }],
    every_count: 1,
    every_unit: "months",
    on_day: 1,
    starts_on: today,
    terms_days: 15,
    ends: "never",
    send_itself: false,
    ...more,
  };
}

// subscriptions is what Monthly recurring adds up, all of it today: Harbor Pine Dental's managed IT at $950.00 a month;
// Kestrel Law's website hosting at $45.00, paused, resumed and raised to $60.00, and its email filtering at $75.00,
// which staff end; Osprey's offsite backups at $120.00, whose first invoice is its only one; and Juniper Ridge's network
// care at $200.00, which Juniper Ridge cancels in the portal. The morning's run starts each with its first invoice, and
// ends the backups. It answers today, the day the network care runs to, and the network care's ID.
async function subscriptions(): Promise<{ today: string; ends: string; network: number }> {
  const api = await staff();
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const customer = async (name: string, email: string): Promise<string> => {
    const added = await api.post("/api/v1/admin/customers", { data: { name, email } });
    expect(added.status()).toBe(201);
    return ((await added.json()) as { slug: string }).slug;
  };
  const subscribe = async (body: Record<string, unknown>): Promise<number> => {
    const made = await api.post("/api/v1/admin/subscriptions", { data: body });
    expect(made.status()).toBe(201);
    return ((await made.json()) as { id: number }).id;
  };
  const act = async (id: number, action: string, data: Record<string, unknown> = {}): Promise<void> => {
    expect((await api.post(`/api/v1/admin/subscriptions/${id}/${action}`, { data })).status()).toBe(200);
  };
  const harbor = await customer("Harbor Pine Dental", HARBOR);
  const kestrel = await customer("Kestrel Law", KESTREL);
  const osprey = await customer("Osprey Charter Services", OSPREY);
  const juniper = await customer("Juniper Ridge Veterinary", JUNIPER);
  await subscribe(subscription(harbor, "Managed IT", 95_000, today));
  const hosting = await subscribe(subscription(kestrel, "Website hosting", 4_500, today));
  const filtering = await subscribe(subscription(kestrel, "Email filtering", 7_500, today));
  await subscribe(subscription(osprey, "Offsite backups", 12_000, today, { ends: "after", ends_after: 1 }));
  const network = await subscribe(subscription(juniper, "Network care", 20_000, today));
  const ran = await api.post("/api/v1/admin/dev/subscriptions/runs");
  expect(ran.status()).toBe(200);
  expect(((await ran.json()) as { made: number }).made).toBe(5);

  await act(hosting, "pause", { until: addDays(today, 60) });
  await act(hosting, "resume");
  const raised = await api.put(`/api/v1/admin/subscriptions/${hosting}`, {
    data: subscription(kestrel, "Website hosting", 6_000, today),
  });
  expect(raised.status()).toBe(200);
  await act(filtering, "end", { when: "now", on: "", email: false });

  const theirs = await portal(JUNIPER);
  const cancelled = await theirs.post(`/api/v1/portal/subscriptions/${network}/cancel`, {
    data: { reason: "Moving the clinic" },
  });
  expect(cancelled.status()).toBe(200);
  await theirs.dispose();
  const care = (await (await api.get(`/api/v1/admin/subscriptions/${network}`)).json()) as {
    cancelled: { ends_on: string } | null;
  };
  expect(care.cancelled).not.toBeNull();
  await api.dispose();
  return { today, ends: care.cancelled!.ends_on, network };
}

// shown is a day of this year as a report writes it: "Dec 4".
function shown(day: string): string {
  return new Date(`${day}T12:00:00Z`).toLocaleDateString("en-US", { month: "short", day: "numeric", timeZone: "UTC" });
}

test("Monthly recurring adds up each start, pause, resumption, change, cancellation and end, and downloads", async ({
  page,
}) => {
  const { today, ends, network } = await subscriptions();

  await asStaff(page, "/admin/reports/mrr");
  await expect(page.getByRole("heading", { level: 1, name: "Reports" })).toBeVisible();
  await expect(tab(page, "Monthly recurring")).toHaveAttribute("aria-current", "page");
  await expect(page.getByLabel("Period")).toHaveValue("this-year");
  // Today's: the managed IT, the hosting at its new amount, and the network care, which runs on to its last day.
  await expect(tile(page, "Monthly recurring")).toContainText("$1,210.00");
  await expect(tile(page, "Monthly recurring")).toContainText("3 subscriptions · 0 on autopay");
  // Gained: five starts, the hosting's resumption and its raise. Lost: its pause and the two ends; the network care is
  // lost once it ends.
  await expect(tile(page, "New this year")).toContainText("+$1,450.00");
  await expect(tile(page, "New this year")).toContainText("5 subscriptions");
  await expect(tile(page, "Lost or paused")).toContainText("−$240.00");
  await expect(tile(page, "Lost or paused")).toContainText(`3 subscriptions · 1 more ends ${shown(ends)}`);
  // Nothing was recurring as the year began, so there is nothing to churn.
  await expect(tile(page, "Churn")).toContainText("—");
  await expect(tile(page, "Churn")).toContainText("Nothing was recurring on Jan 1");
  await expect(page.locator("[data-test=mrr-chart] svg")).toBeVisible();
  await expect(page.locator("[data-test=moves] svg")).toBeVisible();

  // Each change on its day, the oldest first: the run's starts, and the end of the backups' only run, then what staff
  // and the customer did.
  const changes = page.locator("[data-test=changes] tbody tr");
  await expect(changes).toHaveCount(11);
  const said = [
    ["Harbor Pine Dental", "Managed IT", `Started ${shown(today)}`, "+$950.00", "Active"],
    ["Kestrel Law", "Website hosting", `Started ${shown(today)}`, "+$45.00", "Active"],
    ["Kestrel Law", "Email filtering", `Started ${shown(today)}`, "+$75.00", "Ended"],
    ["Osprey Charter Services", "Offsite backups", `Started ${shown(today)}`, "+$120.00", "Ended"],
    ["Osprey Charter Services", "Offsite backups", `Ended ${shown(today)}`, "−$120.00", "Ended"],
    ["Juniper Ridge Veterinary", "Network care", `Started ${shown(today)}`, "+$200.00", "Cancelled"],
    ["Kestrel Law", "Website hosting", `Paused ${shown(today)}, until`, "−$45.00", "Active"],
    ["Kestrel Law", "Website hosting", `Resumed ${shown(today)}`, "+$45.00", "Active"],
    ["Kestrel Law", "Website hosting", `Changed ${shown(today)}`, "+$15.00", "Active"],
    ["Kestrel Law", "Email filtering", `Ended ${shown(today)}`, "−$75.00", "Ended"],
    [
      "Juniper Ridge Veterinary",
      "Network care",
      `Cancelled ${shown(today)}, ends ${shown(ends)}`,
      "−$200.00",
      "Cancelled",
    ],
  ];
  for (const [n, words] of said.entries()) {
    for (const word of words) {
      await expect(changes.nth(n)).toContainText(word);
    }
  }
  // The month's figures add up to the year's.
  const foot = page.locator("[data-test=by-month] tfoot");
  for (const word of ["$1,210.00", "+$1,450.00", "−$240.00"]) {
    await expect(foot).toContainText(word);
  }

  // Its CSV is what the tab shows, as a spreadsheet reads it.
  const downloading = page.waitForEvent("download");
  await page.getByRole("button", { name: "Download CSV" }).click();
  const file = await downloading;
  expect(file.suggestedFilename()).toBe(`mrr-${today}-usd.csv`);
  const lines = (await readFile((await file.path())!, "utf8")).split("\r\n");
  expect(lines.slice(0, 11)).toEqual([
    '\uFEFF"Monthly recurring","What subscriptions bring in each month, and what changed this year","USD"',
    "",
    '"Monthly recurring","1210.00"',
    '"Subscriptions","3"',
    '"New this year","1450.00"',
    '"Lost or paused","-240.00"',
    '"Churn",""',
    "",
    '"What changed"',
    '"Customer","Subscription","What happened","Each month","Status"',
    `"Harbor Pine Dental","Managed IT","Started ${shown(today)}","950.00","Active"`,
  ]);
  expect(lines).toContain(
    `"Juniper Ridge Veterinary","Network care","Cancelled ${shown(today)}, ends ${shown(ends)}","-200.00","Cancelled"`,
  );

  // A change opens its subscription.
  await changes.nth(10).locator("td").last().click();
  await expect(page).toHaveURL(at(`/admin/subscriptions/${network}`));
  await expect(page.getByRole("heading", { level: 1, name: "Network care" })).toBeVisible();
});

// work is what Time adds up, all of it logged today by the first Admin: Harbor Pine Dental's office move, by the hour at
// $150.00 with a 20-hour budget, five hours billable, two of them invoiced; its client portal, at a fixed price, with an
// hour logged and its $3,000.00 design milestone invoiced; and half an hour on internal tooling, which bills nobody. It
// answers today.
async function work(): Promise<string> {
  const api = await staff();
  const { today } = (await (await api.get("/api/v1/admin/time/choices")).json()) as { today: string };
  const added = await api.post("/api/v1/admin/customers", { data: { name: "Harbor Pine Dental", email: HARBOR } });
  expect(added.status()).toBe(201);
  const harbor = ((await added.json()) as { slug: string }).slug;
  const project = async (body: Record<string, unknown>): Promise<number> => {
    const made = await api.post("/api/v1/admin/projects", {
      data: { customer: "", rate: 0, budget_minutes: null, due_on: "", lead: null, quote: "", milestones: [], ...body },
    });
    expect(made.status()).toBe(201);
    return ((await made.json()) as { id: number }).id;
  };
  const log = async (project: number, minutes: number, billable: boolean): Promise<number> => {
    const logged = await api.post("/api/v1/admin/time", {
      data: { staff: null, worked_on: today, project, task: null, milestone: null, minutes, note: "", billable },
    });
    expect(logged.status()).toBe(201);
    return ((await logged.json()) as { id: number }).id;
  };
  const send = async (made: { json: () => Promise<unknown>; status: () => number }): Promise<void> => {
    expect(made.status()).toBe(201);
    const { id } = (await made.json()) as { id: number };
    const sent = await api.post(`/api/v1/admin/invoices/drafts/${id}/send`, {
      data: { to: [HARBOR], subject: "Your invoice", message: "Here it is." },
    });
    expect(sent.status()).toBe(200);
  };
  const office = await project({
    customer: harbor,
    name: "Office move",
    billing: "hourly",
    rate: 15_000,
    budget_minutes: 1_200,
  });
  const clientPortal = await project({
    customer: harbor,
    name: "Client portal",
    billing: "fixed",
    milestones: [
      { name: "Design", amount: 300_000, due_on: addDays(today, 20), waits_for: "" },
      { name: "Build", amount: 600_000, due_on: "", waits_for: "When it launches" },
    ],
  });
  const tooling = await project({ name: "Internal tooling", billing: "internal" });
  await log(office, 180, true);
  const invoiced = await log(office, 120, true);
  await log(clientPortal, 60, true);
  await log(tooling, 30, false);
  await send(
    await api.post(`/api/v1/admin/projects/${office}/invoices`, { data: { entries: [invoiced], lines: "entry" } }),
  );
  const { milestones } = (await (await api.get(`/api/v1/admin/projects/${clientPortal}`)).json()) as {
    milestones: { id: number; name: string }[];
  };
  const design = milestones.find((m) => m.name === "Design")!;
  await send(await api.post(`/api/v1/admin/projects/${clientPortal}/milestones/${design.id}/invoices`));
  await api.dispose();
  return today;
}

test("Time adds up the hours logged and invoiced, Projects' time not invoiced leads to it, and it downloads", async ({
  page,
}) => {
  const today = await work();

  // Projects' time not invoiced is the office move's three hours not invoiced, and leads to Time.
  await asStaff(page, "/admin/projects");
  await expect(page.getByRole("heading", { level: 1, name: "Projects" })).toBeVisible();
  await expect(tile(page, "Time not invoiced")).toContainText("$450.00");
  await tile(page, "Time not invoiced").click();
  await expect(page).toHaveURL(at("/admin/reports/time"));
  await expect(page.getByRole("heading", { level: 1, name: "Reports" })).toBeVisible();
  await expect(tab(page, "Time")).toHaveAttribute("aria-current", "page");
  // Time is of today, this week's hours and what is still to invoice, so it takes no period.
  await expect(page.locator("[data-test=currency-line]")).toBeVisible();
  await expect(page.getByLabel("Period")).toHaveCount(0);

  await expect(tile(page, "Logged this week")).toContainText("6.5 h");
  await expect(tile(page, "Logged this week")).toContainText("6 h billable (92%)");
  await expect(tile(page, "Not invoiced")).toContainText("$450.00");
  await expect(tile(page, "Not invoiced")).toContainText("3 h on hourly projects");
  await expect(tile(page, "Invoiced from time")).toContainText("$300.00");
  await expect(tile(page, "Invoiced from time")).toContainText("2 h this year");
  await expect(tile(page, "Milestones invoiced")).toContainText("$3,000.00");

  const projects = page.locator("[data-test=projects] tbody tr");
  await expect(projects).toHaveCount(3);
  const row = (name: string): Locator => projects.filter({ hasText: name });
  for (const word of ["Harbor Pine Dental", "5 h", "20 h", "$450.00", "$300.00"]) {
    await expect(row("Office move")).toContainText(word);
  }
  for (const word of ["Harbor Pine Dental", "1 h", "$3,000.00"]) {
    await expect(row("Client portal")).toContainText(word);
  }
  for (const word of ["Internal", "0.5 h"]) {
    await expect(row("Internal tooling")).toContainText(word);
  }
  const share = page.locator("[data-test=share]");
  await expect(share).toContainText(ADMIN.name);
  await expect(share).toContainText("92% · 6 of 6.5 h");

  // Its CSV is what the tab shows, hours as numbers.
  const downloading = page.waitForEvent("download");
  await page.getByRole("button", { name: "Download CSV" }).click();
  const file = await downloading;
  expect(file.suggestedFilename()).toBe(`time-${today}-usd.csv`);
  const lines = (await readFile((await file.path())!, "utf8")).split("\r\n");
  expect(lines.slice(0, 12)).toEqual([
    '\uFEFF"Time","Hours logged, invoiced and still to invoice","USD"',
    "",
    '"Logged this week","6.5"',
    '"Billable","6"',
    '"Not invoiced","450.00"',
    '"Hours not invoiced","3"',
    '"Invoiced from time","300.00"',
    '"Hours invoiced from time","2"',
    '"Milestones invoiced","3000.00"',
    "",
    '"Projects"',
    '"Project","Customer","Logged","Budget","Not invoiced","Invoiced"',
  ]);
  expect(lines).toContain('"Office move","Harbor Pine Dental","5","20","450.00","300.00"');
  expect(lines).toContain('"Client portal","Harbor Pine Dental","1","","","3000.00"');
  expect(lines).toContain('"Internal tooling","Internal","0.5","","",""');
  expect(lines).toContain(`"${ADMIN.name}","6.5","6","92%"`);
});
