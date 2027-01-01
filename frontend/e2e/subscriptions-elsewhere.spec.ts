// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { emailTitled, inbox } from "./mail";
import { ADDRESS, ADMIN } from "./server";
import { openSignInLink } from "./signin";

// Subscriptions where else staff meet them. One that has run is on its customer's row on Customers, with what it bills
// and that autopay is off; search finds it by its customer's name and opens it; the customer's Subscriptions tab says
// how many invoices it issued this year and lists the latest, as its form says under Started; the invoice it issued
// prints its own note; its amount changed, its customer is emailed; and Home counts what subscriptions bring in each
// month and lists the days they run on next. A product's new price changes the subscription that bills it when staff
// say so, and its customer is emailed. One its customer cancelled in the portal says so on Customers, in search and on
// Home's Needs attention, until it ends. One server serves every test in both browsers (e2e/global-setup.ts), so each
// customer and product is the test's own: named for the browser, the worker, the try and the repeat, and called what
// no other spec's is.

// mine is a name no other test uses, in either browser, on a retry or a repeat included.
function mine(what: string): string {
  const info = test.info();
  return `${what} ${info.project.name} ${info.workerIndex} ${info.retry} ${info.repeatEachIndex}`;
}

// addressOf is the email of a customer called name.
const addressOf = (name: string) => `${name.replaceAll(" ", "-").toLowerCase()}@example.com`;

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

// addCustomer adds a customer called name, whose contact is who, and returns their slug.
async function addCustomer(api: APIRequestContext, name: string, who: string): Promise<string> {
  const added = await api.post("/api/v1/admin/customers", { data: { name, contact: who, email: addressOf(name) } });
  expect(added.status()).toBe(201);
  return ((await added.json()) as { slug: string }).slug;
}

// subscribe sets up a subscription for the customer, billing one line on the 1st of each month from the day it starts,
// each invoice emailed, with any more of its fields, and returns its ID.
async function subscribe(
  api: APIRequestContext,
  customer: string,
  name: string,
  cents: number,
  startsOn: string,
  more: Record<string, unknown> = {},
): Promise<number> {
  const made = await api.post("/api/v1/admin/subscriptions", {
    data: {
      customer,
      name,
      lines: [{ description: `${name}, {month} {year}`, quantity: 1000, unit_price: cents }],
      every_count: 1,
      every_unit: "months",
      on_day: 1,
      starts_on: startsOn,
      terms_days: 15,
      ends: "never",
      send_itself: true,
      ...more,
    },
  });
  expect(made.status()).toBe(201);
  return ((await made.json()) as { id: number }).id;
}

// runToday makes the day's runs now rather than at six, and waits for the invoice the customer at email is sent by the
// subscription that starts today, returning its number. The server's own worker may have made it already, and another
// test's in the other browser may be among the runs, so what the pass counts is not this test's to check.
async function runToday(api: APIRequestContext, email: string, today: string): Promise<string> {
  expect((await api.post("/api/v1/admin/dev/subscriptions/runs")).status()).toBe(200);
  const sent = await emailTitled(email, `Your ${monthOf(today)} invoice`);
  const number = /INV-\d{4}-\d{4,}/.exec(sent.text)?.[0];
  expect(number, sent.text).toBeTruthy();
  return number!;
}

// firstOf is the first of the month so many months after a day's, both written YYYY-MM-DD.
function firstOf(day: string, months: number): string {
  const [year, month] = day.split("-").map(Number);
  return new Date(Date.UTC(year!, month! - 1 + months, 1)).toISOString().slice(0, 10);
}

// lastOfMonth is the last day of a day's month, written YYYY-MM-DD.
function lastOfMonth(day: string): string {
  const [year, month] = day.split("-").map(Number);
  return new Date(Date.UTC(year!, month!, 0)).toISOString().slice(0, 10);
}

// longDay is a day as the pages write it in full, as January 1, 2027.
const longDay = (day: string) =>
  new Date(`${day}T12:00:00Z`).toLocaleDateString("en-US", {
    month: "long",
    day: "numeric",
    year: "numeric",
    timeZone: "UTC",
  });

// shortDay is a day as lists write it, as Dec 31, with the year when it is not this year's where the business is, which
// is in UTC: Jan 1, 2027.
function shortDay(day: string): string {
  const at = new Date(`${day}T12:00:00Z`);
  return at.toLocaleDateString("en-US", {
    month: "short",
    day: "numeric",
    year: at.getUTCFullYear() === new Date().getUTCFullYear() ? undefined : "numeric",
    timeZone: "UTC",
  });
}

// monthOf is the name of a day's month, as December.
const monthOf = (day: string) =>
  new Date(`${day}T12:00:00Z`).toLocaleDateString("en-US", { month: "long", timeZone: "UTC" });

const toast = (page: Page, text: string) => page.locator(".toast").filter({ hasText: text });
const card = (page: Page, title: string) =>
  page.locator(".card").filter({ has: page.getByRole("heading", { name: title, exact: true }) });

// The search box, opened from the bar, with what is typed in it, and its row in the Subscriptions group naming what.
async function searchFor(page: Page, typed: string, what: string) {
  await page.getByRole("button", { name: "Search customers, invoices, quotes…" }).click();
  const box = page.getByRole("dialog", { name: "Search" });
  await box.getByRole("combobox", { name: "Search" }).fill(typed);
  return box.getByRole("group", { name: "Subscriptions" }).getByRole("option").filter({ hasText: what });
}

test("a subscription that ran is on Customers and in search, its customer's tab lists what it issued, and Home counts it", async ({
  page,
}) => {
  const api = await asAdmin();
  const name = mine("Bramblewood Kennels");
  const email = addressOf(name);
  const slug = await addCustomer(api, name, "Ines Ward");
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  // It starts today, with a note of its own for each invoice, and runs next on the first of next month.
  const id = await subscribe(api, slug, "Boarding software", 4500, today, { note: "Thank you for boarding with us." });
  const number = await runToday(api, email, today);
  await api.dispose();
  const next = firstOf(today, 1);

  // Customers: their row says what it bills and how often, over its name, and that autopay is off.
  await page.goto(`/admin/customers?q=${encodeURIComponent(name)}`);
  await signIn(page);
  const row = page.getByRole("row").filter({ hasText: name });
  await expect(row.locator("[data-test=subscription]")).toContainText("$45.00 a month");
  await expect(row.locator("[data-test=subscription] .bc-cell-sub")).toHaveText("Boarding software");
  await expect(row.locator("[data-test=autopay]")).toHaveText("Off");

  // Search finds it by its customer's name: whose it is, what it bills and its next run, badged as it stands.
  const found = await searchFor(page, name, "Boarding software");
  await expect(found).toContainText(`${name} · $45.00 a month · next ${shortDay(next)}`);
  await expect(found).toContainText("Active");
  await found.click();
  await expect(page).toHaveURL(`/admin/subscriptions/${id}`);

  // The customer's Subscriptions tab says how many invoices it issued this year, and lists the latest under it, whose
  // All of them opens it.
  await page.goto(`/admin/customers/${slug}/subscriptions`);
  await expect(card(page, "Subscriptions")).toContainText(
    `$45.00 a month, on the 1st · next ${longDay(next)} · 1 invoice this year`,
  );
  const lately = card(page, "The invoices it issued lately");
  await expect(lately.getByRole("row").filter({ hasText: number })).toContainText("$45.00");
  await lately.getByRole("link", { name: "All of them" }).click();
  await expect(page).toHaveURL(`/admin/subscriptions/${id}`);

  // The invoice it issued prints its note.
  await page.goto(`/admin/invoices/${number}`);
  await expect(page.getByText("Thank you for boarding with us.")).toBeVisible();

  // Its form says under Started how many invoices it issued this year, and who is emailed when the amount changes;
  // changed, they are.
  await page.goto(`/admin/subscriptions/${id}/edit`);
  await expect(page.getByText("1 invoice this year", { exact: true })).toBeVisible();
  await expect(card(page, "When changes apply")).toContainText("Ines Ward is emailed when the amount changes.");
  await page.getByRole("textbox", { name: "Rate" }).fill("50");
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(toast(page, "Subscription saved")).toBeVisible();
  await expect(page).toHaveURL(`/admin/subscriptions/${id}`);
  // The email says what it was, on a line of its own; the day it changes from is written as Settings › General says,
  // which another test may change meanwhile.
  const told = await emailTitled(email, "Boarding software changes to $50.00 a month");
  expect(told.text).toContain("Until now: $45.00 a month");

  // Home: monthly recurring counts the subscriptions active and opens them, and Next runs lists the days they run on
  // next, each with the invoices it makes, which other tests' subscriptions are among.
  await page.goto("/admin/");
  const recurring = page.locator(".bc-kpis > *").filter({ hasText: "Monthly recurring" });
  await expect(recurring).toHaveAttribute("href", "/admin/subscriptions");
  await expect(recurring.locator(".sub")).toContainText(/[\d,]+ active · [\d,]+ on autopay \(\d+%\)/);
  const runs = card(page, "Next runs");
  await expect(runs.getByRole("link", { name: "Subscriptions" })).toHaveAttribute("href", "/admin/subscriptions");
  await expect(runs.getByRole("listitem").first().locator(".small")).toHaveText(
    /^[\d,]+ invoices? · .+ · (sent to pay|[\d,]+ charged automatically)$/,
  );
});

test("a product's new price changes the subscription that bills it when staff say so, and its customer is emailed", async ({
  page,
}) => {
  const api = await asAdmin();
  const product = mine("Stable care");
  const sku = mine("STC").replaceAll(" ", "-").toUpperCase();
  const listed = await api.post("/api/v1/admin/products", {
    data: { name: product, sku, kind: "recurring", unit: "month", price: 6000, taxable: false, description: "" },
  });
  expect(listed.status()).toBe(201);
  const { slug: productSlug } = (await listed.json()) as { slug: string };
  const name = mine("Thornbury Stables");
  const email = addressOf(name);
  const slug = await addCustomer(api, name, "Tess Avery");
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  // It bills the product at its price from the first of next month.
  const id = await subscribe(api, slug, "Stable software", 6000, firstOf(today, 1), {
    lines: [{ product: productSlug, description: "Stable software, {month} {year}", quantity: 1000, unit_price: 6000 }],
  });
  await api.dispose();

  // The product's window asks, of a new price, whether the subscription that bills it changes too, unticked.
  await page.goto(`/admin/products/${productSlug}`);
  await signIn(page);
  const editing = page.getByRole("dialog", { name: `Edit ${product}` });
  await expect(editing.getByLabel("Price")).toHaveValue("60.00");
  await editing.getByLabel("Price").fill("65");
  const also = editing.getByRole("checkbox", { name: `Also change the subscription that bills ${product}` });
  await expect(also).not.toBeChecked();
  await expect(editing).toContainText("Unticked, it keeps $60.00, and only new lines use $65.00.");
  await also.check();
  await editing.getByRole("button", { name: "Save product" }).click();
  await expect(page.getByRole("status").filter({ hasText: `Saved ${product}.` })).toBeVisible();
  await expect(editing).toBeHidden();

  // Ticked, the subscription bills the new price from its next run, its customer emailed, and its history says so.
  await emailTitled(email, "Stable software changes to $65.00 a month");
  await page.goto(`/admin/subscriptions/${id}`);
  await expect(page.getByText(`${name} · $65.00 a month · emailed to pay`)).toBeVisible();
  await expect(card(page, "History")).toContainText(`${ADMIN.name} changed it, from $60.00 to $65.00 a month`);
});

// network is an address of a network of its own, for each sign-in link a test asks for: the server takes only so many
// from one network, and every test runs on this machine, which the server trusts as its proxy (e2e/start.ts). Its
// second number is none the portal's tests use.
let networks = 0;
function network(): string {
  const info = test.info();
  return `10.${info.project.name === "firefox" ? 4 : 3}.${info.workerIndex % 250}.${(networks++ % 250) + 1}`;
}

// portalSignIn signs the customer whose contact is at email in to the portal, with the newest link emailed to them.
async function portalSignIn(page: Page, email: string): Promise<void> {
  const links = () => inbox(email).filter((m) => m.subject === "Sign-in link");
  const seen = links().length;
  const api = await request.newContext({ baseURL: ADDRESS, extraHTTPHeaders: { "X-Forwarded-For": network() } });
  expect((await api.post("/api/v1/portal/sign-in-links", { data: { email } })).status()).toBe(200);
  await api.dispose();
  await expect
    .poll(() => links().length, { message: `a sign-in link to ${email}`, timeout: 15_000 })
    .toBeGreaterThan(seen);
  const link = new RegExp(`${ADDRESS.replaceAll(".", "\\.")}/sign-in/link#[A-Za-z0-9_-]+`).exec(
    links().at(-1)!.text,
  )?.[0];
  expect(link, links().at(-1)!.text).toBeTruthy();
  await openSignInLink(page, link!);
  await expect(page).toHaveURL("/");
}

test("a subscription its customer cancelled says so on Customers, in search and on Home until it ends", async ({
  page,
  browser,
}) => {
  const api = await asAdmin();
  const name = mine("Foxglove Florist");
  const email = addressOf(name);
  const slug = await addCustomer(api, name, "Dana Whitlock");
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  // It starts today, and its first invoice is made and emailed; cancelled, it runs to the day before its next run, the
  // last of this month, and leaves that invoice to pay.
  const id = await subscribe(api, slug, "Online store hosting", 24000, today);
  await runToday(api, email, today);
  await api.dispose();
  const ends = shortDay(lastOfMonth(today));

  // The customer cancels it in the portal.
  const theirs = await browser.newContext();
  const customer = await theirs.newPage();
  await portalSignIn(customer, email);
  await customer.goto(`/subscriptions/${id}`);
  await customer.locator("[data-test=cancel]").getByRole("button", { name: "Cancel subscription" }).click();
  const asking = customer.getByRole("dialog", { name: "Cancel Online store hosting?" });
  await asking.getByRole("button", { name: "Cancel my subscription" }).click();
  await expect(asking).toBeHidden();
  await expect(customer.getByRole("heading", { level: 1 })).toContainText("Cancelled");
  await theirs.close();

  // Customers: their row says it is cancelled, and the day it ends, under what it bills.
  await page.goto(`/admin/customers?q=${encodeURIComponent(name)}`);
  await signIn(page);
  const row = page.getByRole("row").filter({ hasText: name });
  await expect(row.locator("[data-test=subscription]")).toContainText("$240.00 a month");
  await expect(row.locator("[data-test=subscription] .bc-cell-sub")).toHaveText(`Cancelled, ends ${ends}`);

  // Search says the day it ends rather than a next run.
  const found = await searchFor(page, name, "Online store hosting");
  await expect(found).toContainText(`${name} · $240.00 a month · ends ${ends}`);
  await page.keyboard.press("Escape");

  // Home: Needs attention says its customer cancelled it, what it bills, when it ends and the invoice it leaves to pay,
  // and Open opens it.
  await page.goto("/admin/");
  const attention = page
    .locator(".card")
    .filter({ has: page.getByRole("heading", { level: 2, name: /^Needs attention/ }) });
  const cancelled = attention.locator(".list-group-item").filter({ hasText: `${name} cancelled their subscription` });
  await expect(cancelled).toContainText(
    `Online store hosting · $240.00 a month · it ends ${ends} · ${monthOf(today)}'s invoice still to pay`,
  );
  await cancelled.getByRole("link", { name: "Open" }).click();
  await expect(page).toHaveURL(`/admin/subscriptions/${id}`);
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Cancelled");
});
