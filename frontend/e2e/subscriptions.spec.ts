// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { emailTitled } from "./mail";
import { ADDRESS, ADMIN } from "./server";

// Subscriptions as staff set them up: one made from a customer's Subscriptions tab, its next three runs worked out as
// it is filled in, scheduled; its page saying when it starts; its price changed, which its history says; found on the
// list and opened from it; and listed on the customer's page with what each invoice does. Then one that starts today,
// run as the morning's run would run it: its invoice emailed, and listed on its page, with the run in its history. And
// one staff start now, pause and resume, whose next run they skip and which they end, the customer told of the skip and
// the end. And one whose next run is on Emails › Coming up, opened as the email it will send. One server serves every
// test in both browsers (e2e/global-setup.ts), so each customer is the test's own: named for the browser, the worker,
// the try and the repeat, and called what no other spec's customer is.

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

// firstOf is the first of the month so many months after a day's, both written YYYY-MM-DD.
function firstOf(day: string, months: number): string {
  const [year, month] = day.split("-").map(Number);
  return new Date(Date.UTC(year!, month! - 1 + months, 1)).toISOString().slice(0, 10);
}

// longDay is a day as the pages write it in full, as January 1, 2027.
const longDay = (day: string) =>
  new Date(`${day}T12:00:00Z`).toLocaleDateString("en-US", {
    month: "long",
    day: "numeric",
    year: "numeric",
    timeZone: "UTC",
  });

const toast = (page: Page, text: string) => page.locator(".toast").filter({ hasText: text });
const card = (page: Page, title: string) =>
  page.locator(".card").filter({ has: page.getByRole("heading", { name: title, exact: true }) });

test("staff set up a subscription from a customer's page, change its price and find it on the list", async ({
  page,
}) => {
  const api = await asAdmin();
  const info = test.info();
  const name = `Lakeside Kennels ${info.project.name} ${info.workerIndex} ${info.retry} ${info.repeatEachIndex}`;
  const email = `${name.replaceAll(" ", "-").toLowerCase()}@example.com`;
  const added = await api.post("/api/v1/admin/customers", { data: { name, contact: "Nora Quill", email } });
  expect(added.status()).toBe(201);
  const slug = ((await added.json()) as { slug: string }).slug;
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  // A new subscription starts on the first of next month, and runs on that day of each month after it.
  const runs = [1, 2, 3].map((months) => firstOf(today, months));

  // The customer's tab says they have none, and its New subscription chooses them.
  await page.goto(`/admin/customers/${slug}/subscriptions`);
  await signIn(page);
  const theirs = card(page, "Subscriptions");
  await expect(theirs.getByRole("heading", { name: "No subscriptions", exact: true })).toBeVisible();
  await theirs.getByRole("link", { name: "New subscription" }).click();
  await expect(page).toHaveURL(`/admin/subscriptions/new?customer=${slug}`);
  await expect(page.getByRole("heading", { level: 1, name: "New subscription" })).toBeVisible();
  await expect(page.getByRole("combobox", { name: "Customer", exact: true })).toHaveValue(slug);

  // Filled in, its next three runs are worked out: each emailed to the customer's contact.
  await page.getByLabel("Name", { exact: true }).fill("Boarding software");
  await page.getByRole("textbox", { name: "Item" }).fill("Boarding software, {month} {year}");
  await page.getByRole("textbox", { name: "Rate" }).fill("79");
  await expect(card(page, "What each invoice bills")).toContainText(/Each invoice\s*\$79\.00/);
  const three = card(page, "The next three").getByRole("listitem");
  await expect(three).toHaveCount(3);
  for (const [i, day] of runs.entries()) {
    await expect(three.nth(i)).toContainText(longDay(day));
    await expect(three.nth(i)).toContainText("Emailed to Nora Quill, due");
    await expect(three.nth(i)).toContainText("$79.00");
  }
  await expect(page.getByText(`Issued and emailed to ${email} on the day.`)).toBeVisible();

  // Scheduled, its page says when it starts and what the first run makes: emailed to pay, as the customer's autopay is
  // off.
  await page.getByRole("button", { name: "Save and schedule" }).click();
  await expect(toast(page, "Subscription scheduled")).toBeVisible();
  await expect(page).toHaveURL(/\/admin\/subscriptions\/\d+$/);
  const address = new URL(page.url()).pathname;
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Boarding software");
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Scheduled");
  await expect(page.locator(".alert-info")).toContainText(
    `Starts ${longDay(runs[0]!)}. Autopay is off, so the first invoice is emailed to pay.`,
  );
  await expect(card(page, "What happens next")).toContainText("First run");
  await expect(card(page, "What happens next")).toContainText(longDay(runs[0]!));
  await expect(card(page, "Details")).toContainText("Month, on the 1st");
  await expect(card(page, "History")).toContainText(`${ADMIN.name} started it, $79.00 a month`);

  // Its price changed, the change is on its page and in its history.
  await card(page, "Details").getByRole("link", { name: "Edit" }).click();
  await expect(page).toHaveURL(`${address}/edit`);
  await expect(page.getByRole("textbox", { name: "Rate" })).toHaveValue("79.00");
  await page.getByRole("textbox", { name: "Rate" }).fill("85");
  await expect(card(page, "What each invoice bills")).toContainText(/Each invoice\s*\$85\.00/);
  await expect(card(page, "When changes apply")).toContainText("Changes apply from the next run");
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(toast(page, "Subscription saved")).toBeVisible();
  await expect(page).toHaveURL(address);
  await expect(page.getByText(`${name} · $85.00 a month · emailed to pay`)).toBeVisible();
  await expect(card(page, "History")).toContainText(`${ADMIN.name} changed it, from $79.00 to $85.00 a month`);

  // Found on the list by its customer, and opened from it.
  await page.getByRole("link", { name: "Subscriptions", exact: true }).first().click();
  await expect(page.getByRole("heading", { level: 1, name: "Subscriptions" })).toBeVisible();
  await page.getByRole("searchbox", { name: "Find a customer or a service" }).fill(name);
  await expect(page).toHaveURL(/q=/);
  const row = page.getByRole("row").filter({ hasText: name });
  await expect(row).toHaveCount(1);
  await expect(row).toContainText("Boarding software");
  await expect(row).toContainText("Every month, on the 1st");
  await expect(row).toContainText("$85.00");
  await expect(row).toContainText("Scheduled");
  await row.getByRole("link", { name }).click();
  await expect(page).toHaveURL(address);

  // The customer's tab lists it, with what each invoice does, and opens it.
  await page.goto(`/admin/customers/${slug}/subscriptions`);
  await expect(theirs).toContainText("Boarding software");
  await expect(theirs).toContainText("$85.00 a month, on the 1st");
  await expect(theirs).toContainText(`Each invoice emailed to ${email}`);
  await theirs.getByRole("link", { name: "Open: Boarding software" }).click();
  await expect(page).toHaveURL(address);
});

test("a subscription that starts today runs: its invoice is emailed, and its page lists it", async ({ page }) => {
  const api = await asAdmin();
  const info = test.info();
  const name = `Juniper Ridge Veterinary ${info.project.name} ${info.workerIndex} ${info.retry} ${info.repeatEachIndex}`;
  const email = `${name.replaceAll(" ", "-").toLowerCase()}@example.com`;
  const added = await api.post("/api/v1/admin/customers", { data: { name, contact: "Ines Ward", email } });
  expect(added.status()).toBe(201);
  const slug = ((await added.json()) as { slug: string }).slug;
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const made = await api.post("/api/v1/admin/subscriptions", {
    data: {
      customer: slug,
      name: "Website hosting",
      lines: [{ description: "Website hosting, {month} {year}", quantity: 1000, unit_price: 4500 }],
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
  const { id } = (await made.json()) as { id: number };

  // The day's runs, made now rather than at six; the server's own worker may have made this one already, and another
  // test's in the other browser may be among them, so what the pass counts is not this test's to check.
  expect((await api.post("/api/v1/admin/dev/subscriptions/runs")).status()).toBe(200);
  const month = new Date(`${today}T12:00:00Z`).toLocaleDateString("en-US", { month: "long", timeZone: "UTC" });
  const period = `${month} ${today.slice(0, 4)}`;
  const sent = await emailTitled(email, `Your ${month} invoice`);
  const number = /INV-\d{4}-\d{4,}/.exec(sent.text)?.[0];
  expect(number, sent.text).toBeTruthy();

  // Its page lists the invoice it issued, says it runs next on the first of next month, and has the run in its history.
  await page.goto(`/admin/subscriptions/${id}`);
  await signIn(page);
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Active");
  await expect(card(page, "What happens next")).toContainText(longDay(firstOf(today, 1)));
  const issued = card(page, "The invoices it issued");
  await expect(issued).toContainText("1 invoice this year, $45.00");
  const row = issued.getByRole("row").filter({ hasText: number! });
  await expect(row).toContainText(period);
  await expect(row).toContainText("$45.00");
  await expect(row).toContainText("Not yet");
  await expect(row).toContainText("Due");
  await expect(card(page, "History")).toContainText(`Ran: ${number}, $45.00`);

  // The row opens the invoice, which bills the run's month.
  await row.getByRole("link", { name: number }).click();
  await expect(page).toHaveURL(`/admin/invoices/${number}`);
  await expect(page.getByText(`Website hosting, ${period}`).first()).toBeVisible();
});

test("staff start a subscription now, pause and resume it, skip its next run and end it, telling the customer", async ({
  page,
}) => {
  const api = await asAdmin();
  const info = test.info();
  const name = `Wrenfield Bakery ${info.project.name} ${info.workerIndex} ${info.retry} ${info.repeatEachIndex}`;
  const email = `${name.replaceAll(" ", "-").toLowerCase()}@example.com`;
  const added = await api.post("/api/v1/admin/customers", { data: { name, contact: "Otto Lund", email } });
  expect(added.status()).toBe(201);
  const slug = ((await added.json()) as { slug: string }).slug;
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const made = await api.post("/api/v1/admin/subscriptions", {
    data: {
      customer: slug,
      name: "Bread delivery",
      lines: [{ description: "Bread delivery, {month} {year}", quantity: 1000, unit_price: 12000 }],
      every_count: 1,
      every_unit: "months",
      on_day: 1,
      starts_on: firstOf(today, 1),
      terms_days: 15,
      ends: "never",
      send_itself: true,
    },
  });
  expect(made.status()).toBe(201);
  const { id } = (await made.json()) as { id: number };
  const monthOf = (day: string) =>
    new Date(`${day}T12:00:00Z`).toLocaleDateString("en-US", { month: "long", timeZone: "UTC" });
  const heading = page.getByRole("heading", { level: 1 });
  const dialog = (title: string | RegExp) => page.getByRole("dialog", { name: title });

  // Started now, once asked: its first invoice is made today and emailed, billing this month.
  await page.goto(`/admin/subscriptions/${id}`);
  await signIn(page);
  await expect(heading).toContainText("Scheduled");
  await page.getByRole("button", { name: "Start now" }).click();
  await dialog("Start it today?").getByRole("button", { name: "Start now" }).click();
  await expect(toast(page, "It has started, and its first invoice is made.")).toBeVisible();
  await expect(heading).toContainText("Active");
  await emailTitled(email, `Your ${monthOf(today)} invoice`);

  // Paused until a day three months on, which the page says over it all; then resumed now.
  await page.getByRole("button", { name: "Pause", exact: true }).click();
  await dialog("Pause this subscription?").getByLabel("Until").fill(firstOf(today, 3));
  await dialog("Pause this subscription?").getByRole("button", { name: "Pause it" }).click();
  await expect(toast(page, `Paused until ${longDay(firstOf(today, 3))}.`)).toBeVisible();
  await expect(heading).toContainText("Paused");
  const notice = page.locator(".alert-warning").filter({ hasText: "Paused until" });
  await expect(notice).toContainText(`Paused until ${longDay(firstOf(today, 3))} by`);
  await notice.getByRole("button", { name: "Resume now" }).click();
  await expect(heading).toContainText("Active");
  await expect(notice).toHaveCount(0);

  // Its next run skipped, with why, the customer told which month.
  await card(page, "What happens next").getByRole("button", { name: "Skip it" }).click();
  const skip = dialog(/^Skip the .* run\?$/);
  await skip.getByLabel("Why").fill("Closed for the holidays.");
  await skip.getByRole("button", { name: /^Skip / }).click();
  await expect(toast(page, "run is skipped.")).toBeVisible();
  await expect(card(page, "What happens next")).toContainText(longDay(firstOf(today, 2)));
  await emailTitled(email, `Your ${monthOf(firstOf(today, 1))} invoice is skipped`);

  // Ended now, the customer told; nothing is left to do to it.
  await page.getByRole("button", { name: "End", exact: true }).click();
  await dialog("End this subscription?").getByLabel("Now").check();
  await dialog("End this subscription?").getByRole("button", { name: "End it" }).click();
  await expect(toast(page, "It has ended.")).toBeVisible();
  await expect(heading).toContainText("Ended");
  await expect(page.getByRole("button", { name: "Run now" })).toHaveCount(0);
  await emailTitled(email, "Your subscription has ended");
  const history = card(page, "History");
  for (const said of ["ended it", "skipped the", "resumed it", "paused it until", "started it now"]) {
    await expect(history).toContainText(said);
  }
});

// How many days ahead each browser's subscription runs, so that each is a row of Coming up of its own.
const AHEAD = { chromium: 4, firefox: 6 } as const;

// runDay is the day so many days after today, or the day after it when that is the first of a month, when another
// test's subscriptions start.
function runDay(today: string, ahead: number): Date {
  const at = new Date(`${today}T12:00:00Z`);
  at.setUTCDate(at.getUTCDate() + ahead);
  if (at.getUTCDate() === 1) {
    at.setUTCDate(2);
  }
  return at;
}

test("a subscription's next run is on Emails › Coming up, and opens as the email it will send", async ({ page }) => {
  const api = await asAdmin();
  const info = test.info();
  const name = `Larkspur Design Studio ${info.project.name} ${info.workerIndex} ${info.retry} ${info.repeatEachIndex}`;
  const email = `${name.replaceAll(" ", "-").toLowerCase()}@example.com`;
  const added = await api.post("/api/v1/admin/customers", { data: { name, contact: "Maya Lindqvist", email } });
  expect(added.status()).toBe(201);
  const slug = ((await added.json()) as { slug: string }).slug;
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const at = runDay(today, AHEAD[info.project.name as keyof typeof AHEAD] + 2 * info.retry);
  const day = at.toISOString().slice(0, 10);
  const made = await api.post("/api/v1/admin/subscriptions", {
    data: {
      customer: slug,
      name: "Hosting & care",
      lines: [{ description: "Hosting & care, {month} {year}", quantity: 1000, unit_price: 28500 }],
      every_count: 1,
      every_unit: "months",
      on_day: at.getUTCDate(),
      starts_on: day,
      terms_days: 15,
      ends: "never",
      send_itself: true,
    },
  });
  expect(made.status()).toBe(201);
  const { id } = (await made.json()) as { id: number };
  await api.dispose();

  // Its first run is a row of its own, at six in the morning that day, naming whose subscription it is and what its
  // invoice will come to.
  await page.goto("/admin/emails?status=queued");
  await signIn(page);
  const coming = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Coming up" }) });
  const row = coming.getByRole("row").filter({ hasText: `${name}'s subscription, $285.00` });
  await expect(row).toContainText("6:00 AM");
  await expect(row).toContainText("1 email");
  await row.getByRole("link", { name: "New invoice", exact: true }).click();
  await expect(page).toHaveURL(`/admin/emails/coming-up/runs/${id}/${day}`);

  // As it will be sent: to the customer, with the run's month in its subject, numbered as its invoice would be now, and
  // leading to the subscription.
  const month = at.toLocaleDateString("en-US", { month: "long", timeZone: "UTC" });
  const head = page.locator(".bc-mail-head");
  await expect(head.locator(".subj")).toHaveText(`Your ${month} invoice`);
  await expect(head).toContainText(email);
  await expect(head.locator(".bc-badge")).toHaveText("Scheduled");
  await expect(head).toContainText(/It takes the next number when it goes: INV-\d{4}-\d{4,}/);
  await head.getByRole("link", { name: "Open the subscription" }).click();
  await expect(page).toHaveURL(`/admin/subscriptions/${id}`);
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Hosting & care");
});
