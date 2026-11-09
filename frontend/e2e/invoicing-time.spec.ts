// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Locator, type Page } from "@playwright/test";

import { ADDRESS, ADMIN, OWN_SERVERS } from "./server";
import { startWithAdmin, type Started } from "./start";

// Invoicing a project's time and milestones through the real server. An Admin invoices a project by the hour's
// unbilled time from its page, a line for each task, leaving the latest entry for another invoice: the draft opens in
// the editor, its lines saying the hours they bill, and the project's page, its customer's Projects tab, the list and
// Ready to invoice on Time then say what is on the draft and what is not, Ready's Invoice leading back to the time
// left. Sending the draft marks its time invoiced. Time taken off a draft, a draft deleted and an invoice voided are
// each free to invoice again. The invoice editor's Time from a project puts a project's time on the draft being
// written. A fixed price's milestone is invoiced now from its page, and sending its draft counts in the price
// invoiced. Those tests share one server (e2e/global-setup.ts) with customers and projects of their own, and read only
// their own rows and totals; their milestones are dated weeks ahead or wait for something to happen, so that the
// morning's run never drafts them. That run drafts every milestone of the install dated the day it runs, so the last
// test has a server of its own, one for each worker, where a milestone dated today is drafted when the run is asked
// for.

// tag is this test's own, in either browser, on a retry included. It names this file as well, as another file may name
// its customers by the browser and the worker alone.
function tag(): string {
  const info = test.info();
  return `invoicing time ${info.project.name} ${info.workerIndex} ${info.retry}`;
}
// mine is a name no other test uses.
const mine = (name: string): string => `${name} (${tag()})`;
// addressOf is an address no other test uses, for the customer named name.
const addressOf = (name: string): string =>
  `${name
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, ".")
    .replace(/^\.|\.$/g, "")}@invoicing-time.example`;

// asAdmin is the admin API of the server at address, signed in as its first Admin.
async function asAdmin(address = ADDRESS): Promise<APIRequestContext> {
  const api = await request.newContext({ baseURL: address });
  const signedIn = await api.post("/api/v1/admin/sessions", {
    data: { username: ADMIN.username, password: ADMIN.password },
  });
  expect(signedIn.status()).toBe(201);
  return api;
}

// addCustomer adds a customer, as staff do, and returns its slug.
async function addCustomer(api: APIRequestContext, name: string): Promise<string> {
  const added = await api.post("/api/v1/admin/customers", { data: { name, email: addressOf(name) } });
  expect(added.status()).toBe(201);
  return ((await added.json()) as { slug: string }).slug;
}

// addProject starts a project as its window does, and returns its ID.
async function addProject(api: APIRequestContext, project: Record<string, unknown>): Promise<number> {
  const made = await api.post("/api/v1/admin/projects", {
    data: {
      customer: "",
      rate: 0,
      budget_minutes: null,
      due_on: "",
      lead: null,
      quote: "",
      milestones: [],
      ...project,
    },
  });
  expect(made.status()).toBe(201);
  return ((await made.json()) as { id: number }).id;
}

// addTask adds a task to the project, and returns its ID.
async function addTask(api: APIRequestContext, project: number, name: string): Promise<number> {
  const added = await api.post(`/api/v1/admin/projects/${project}/tasks`, { data: { name } });
  expect(added.status()).toBe(201);
  return ((await added.json()) as { id: number }).id;
}

// logTime logs billable time of the Admin's own on the project, and returns the entry's ID.
async function logTime(
  api: APIRequestContext,
  project: number,
  entry: { task?: number; day: string; minutes: number; note: string },
): Promise<number> {
  const logged = await api.post("/api/v1/admin/time", {
    data: {
      staff: null,
      worked_on: entry.day,
      project,
      task: entry.task ?? null,
      milestone: null,
      minutes: entry.minutes,
      note: entry.note,
      billable: true,
    },
  });
  expect(logged.status()).toBe(201);
  return ((await logged.json()) as { id: number }).id;
}

// invoiceTime puts the entries on a new draft, as Invoice unbilled time does, and returns the draft's ID.
async function invoiceTime(
  api: APIRequestContext,
  project: number,
  entries: number[],
  lines: "all" | "task" | "entry",
): Promise<number> {
  const made = await api.post(`/api/v1/admin/projects/${project}/invoices`, { data: { entries, lines } });
  expect(made.status()).toBe(201);
  return ((await made.json()) as { id: number }).id;
}

// send sends the draft to the customer, and returns its number and the day it was issued.
async function send(api: APIRequestContext, draft: number, customer: string): Promise<{ number: string; on: string }> {
  const sent = await api.post(`/api/v1/admin/invoices/drafts/${draft}/send`, {
    data: { to: [addressOf(customer)], subject: "Your invoice", message: "Here it is." },
  });
  expect(sent.status()).toBe(200);
  const { number, issued_on: on } = (await sent.json()) as { number: string; issued_on: string };
  return { number, on };
}

// madeOn is the day the draft was made, as the business counts it.
async function madeOn(api: APIRequestContext, draft: number): Promise<string> {
  return ((await (await api.get(`/api/v1/admin/invoices/drafts/${draft}`)).json()) as { issued_on: string }).issued_on;
}

// today is the business's day.
async function today(api: APIRequestContext): Promise<string> {
  return ((await (await api.get("/api/v1/admin/projects/choices")).json()) as { today: string }).today;
}

// addDays is the day n days after day, both as YYYY-MM-DD, counted on the calendar alone.
function addDays(day: string, n: number): string {
  const [year, month, date] = day.split("-").map(Number);
  return new Date(Date.UTC(year!, month! - 1, date! + n)).toISOString().slice(0, 10);
}

// shown is a day as a page writes it beside others: "Dec 29", with its year when that is not this year's where the
// business is, which is in UTC.
const shown = (day: string): string =>
  new Date(`${day}T12:00:00Z`).toLocaleDateString("en-US", {
    month: "short",
    day: "numeric",
    year: Number(day.slice(0, 4)) === new Date().getUTCFullYear() ? undefined : "numeric",
    timeZone: "UTC",
  });
// monthDay is a day as the line of an entry writes it, never with its year: "Dec 29".
const monthDay = (day: string): string =>
  new Date(`${day}T12:00:00Z`).toLocaleDateString("en-US", { month: "short", day: "numeric", timeZone: "UTC" });

// signIn signs the first Admin in at the page the browser is on.
async function signIn(page: Page): Promise<void> {
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

// draftOf is the ID of the draft the editor has open.
const draftOf = (page: Page): number => Number(new URL(page.url()).pathname.split("/").pop());

const toast = (page: Page, text: string | RegExp) => page.locator(".toast").filter({ hasText: text });
// tile is the figure labelled label, whose value and the line under it are .val and .sub.
const tile = (page: Page, label: string) =>
  page.locator(".bc-kpi").filter({ has: page.locator(".lbl").getByText(label, { exact: true }) });
const card = (page: Page, name: string) =>
  page.locator(".card").filter({ has: page.getByRole("heading", { level: 2, name, exact: true }) });
const cells = (row: Locator) => row.locator("td");
// billed is what a project's Time card says of whether the entry noted note is invoiced.
const billed = (page: Page, note: string) =>
  card(page, "Time").locator("tbody tr").filter({ hasText: note }).locator("td").nth(4);
// chips are what the editor says under each line billing a project's time, in the lines as the screen shows them: the
// table, or on a phone the cards, each kept while the other is hidden.
const chips = (page: Page) => page.locator("[data-test=time-chip]").filter({ visible: true });
// onDraft is the notice over a project's figures while its time is on a draft, without its button.
const onDraft = (page: Page) => page.locator(".alert").filter({ hasText: "on a draft invoice" });
const invoiceTimeButton = (page: Page) =>
  page.locator(".bc-head").getByRole("button", { name: "Invoice unbilled time" });

test("a project's time is invoiced a line for each task, the draft opens, and sending it marks the time invoiced", async ({
  page,
}) => {
  const api = await asAdmin();
  const customer = mine("Kestrel Law");
  const slug = await addCustomer(api, customer);
  const name = mine("Office move");
  const id = await addProject(api, { customer: slug, name, billing: "hourly", rate: 12_500 });
  const survey = await addTask(api, id, "Survey new office");
  const cabling = await addTask(api, id, "Cabling plan");
  const now = await today(api);
  await logTime(api, id, { task: survey, day: addDays(now, -3), minutes: 90, note: "Walkthrough with the landlord" });
  await logTime(api, id, { task: cabling, day: addDays(now, -2), minutes: 60, note: "Vendor quotes" });
  await logTime(api, id, { task: cabling, day: addDays(now, -1), minutes: 30, note: "Rack layout" });

  await page.goto(`/admin/projects/${id}`);
  await signIn(page);
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
  // None of it is invoiced yet.
  await expect(tile(page, "Not invoiced yet").locator(".val")).toHaveText("$375.00");
  await expect(tile(page, "Not invoiced yet").locator(".sub")).toHaveText("3 h at $125.00");
  await expect(tile(page, "Invoiced").locator(".val")).toHaveText("$0.00");
  await expect(tile(page, "Invoiced").locator(".sub")).toHaveText("Nothing sent yet");
  await expect(card(page, "Invoices").locator(".card-body")).toHaveText(
    "Nothing invoiced yet. Invoice the time to make a draft.",
  );
  await expect(billed(page, "Rack layout")).toHaveText("Unbilled");

  // Invoice unbilled time has every entry chosen at first. The latest is left for another invoice, and each task is a
  // line, which the window reads as the draft will.
  await invoiceTimeButton(page).click();
  const win = page.getByRole("dialog", { name: "Invoice unbilled time" });
  await expect(win).toBeVisible();
  await expect(win).toContainText(
    `Choose the time to put on a new draft invoice for ${customer}. Nothing is sent until you send the draft.`,
  );
  const entries = win.locator("tbody tr");
  await expect(entries).toHaveCount(3);
  await expect(win.getByRole("checkbox", { name: "Choose all" })).toBeChecked();
  await expect(win.getByRole("button", { name: "Make a draft for $375.00" })).toBeEnabled();
  await entries.filter({ hasText: "Rack layout" }).getByRole("checkbox").uncheck();
  await expect(win.getByRole("checkbox", { name: "Choose all" })).not.toBeChecked();
  await win.getByLabel("One line for each task").check();
  const reads = win.locator("[data-test=reads]");
  await expect(reads.locator("b")).toHaveText("Survey new office");
  await expect(reads.locator(".bc-money")).toHaveText("1.5 × $125.00 = $187.50");
  await expect(reads).toContainText(`${name} (time from the project)`);
  await expect(reads).toContainText("and 1 more line");
  await win.getByRole("button", { name: "Make a draft for $312.50" }).click();

  // The draft opens, a line for each task, each saying the hours it bills.
  await expect(toast(page, "Made a draft of the time. Nothing is sent until you send it.")).toBeVisible();
  await expect(page).toHaveURL(/\/admin\/invoices\/drafts\/\d+$/);
  const draft = draftOf(page);
  const items = page.getByRole("textbox", { name: "Item" });
  await expect(items).toHaveCount(2);
  await expect(items.nth(0)).toHaveValue("Survey new office");
  await expect(items.nth(1)).toHaveValue("Cabling plan");
  await expect(page.getByRole("textbox", { name: "Quantity" }).nth(0)).toHaveValue("1.5");
  await expect(page.getByRole("textbox", { name: "Quantity" }).nth(1)).toHaveValue("1");
  await expect(page.getByRole("textbox", { name: "Details" }).nth(0)).toHaveValue(`${name} (time from the project)`);
  await expect(chips(page)).toHaveText([`1.5 h from ${name}`, `1 h from ${name}`]);
  const from = page.locator("[data-test=project-time]");
  await expect(from.getByRole("heading", { level: 2 })).toHaveText("From project time");
  await expect(from).toContainText(
    `2.5 h at $125.00 an hour, logged by ${ADMIN.name}. Sending this invoice marks the time invoiced on the project.`,
  );

  // The project's page says what is on the draft, and what is not.
  const made = await madeOn(api, draft);
  await from.getByRole("link", { name }).click();
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
  await expect(onDraft(page).locator(".flex-grow-1")).toHaveText(
    `2.5 h are on a draft invoice for $312.50, made ${shown(made)}. Sending it marks the time invoiced.`,
  );
  await expect(onDraft(page).getByRole("link", { name: "Open the draft" })).toHaveAttribute(
    "href",
    `/admin/invoices/drafts/${draft}`,
  );
  await expect(tile(page, "Not invoiced yet").locator(".val")).toHaveText("$62.50");
  await expect(tile(page, "Not invoiced yet").locator(".sub")).toHaveText("0.5 h at $125.00");
  await expect(billed(page, "Walkthrough with the landlord")).toHaveText("On a draft");
  await expect(billed(page, "Vendor quotes")).toHaveText("On a draft");
  await expect(billed(page, "Rack layout")).toHaveText("Unbilled");
  const invoices = card(page, "Invoices").locator("li");
  await expect(invoices).toHaveCount(1);
  await expect(invoices.first().getByRole("link", { name: "Draft invoice" })).toHaveAttribute(
    "href",
    `/admin/invoices/drafts/${draft}`,
  );
  await expect(invoices.first()).toContainText(`No number yet · made ${shown(made)} · 2.5 h`);
  await expect(invoices.first()).toContainText("$312.50");
  await expect(invoices.first().locator(".bc-badge")).toHaveText("Draft");

  // Ready to invoice has the project twice: its time left, which Invoice leads to, and its draft. It does whether or not
  // this week has time logged, as on a Monday all of it was logged last week.
  await page.getByRole("navigation", { name: "Main" }).getByRole("link", { name: "Time", exact: true }).click();
  await expect(page).toHaveTitle("Time · BillCycle");
  const ready = page.locator("[data-test=ready] li").filter({ hasText: name });
  await expect(ready).toHaveCount(2);
  await expect(ready.nth(0)).toContainText(`${customer} · 0.5 h not invoiced`);
  await expect(ready.nth(0)).toContainText("$62.50");
  await expect(ready.nth(1)).toContainText(`${customer} · 2.5 h on a draft`);
  await expect(ready.nth(1)).toContainText("$312.50");
  await expect(ready.nth(1).getByRole("link", { name: "Open draft" })).toHaveAttribute(
    "href",
    `/admin/invoices/drafts/${draft}`,
  );
  await ready.nth(0).getByRole("link", { name: "Invoice", exact: true }).click();
  await expect(page).toHaveURL(`/admin/projects/${id}?invoice=1`);
  const rest = page.getByRole("dialog", { name: "Invoice unbilled time" });
  await expect(rest).toBeVisible();
  await expect(rest.locator("tbody tr")).toHaveCount(1);
  await expect(rest.locator("tbody tr")).toContainText("Rack layout");
  await expect(rest.getByRole("button", { name: "Make a draft for $62.50" })).toBeEnabled();
  await rest.getByRole("button", { name: "Cancel" }).click();
  await expect(rest).toBeHidden();
  await expect(page).toHaveURL(`/admin/projects/${id}`);

  // Sent, the draft's time is invoiced, and the invoice is listed by its number.
  const { number, on } = await send(api, draft, customer);
  await page.reload();
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
  await expect(tile(page, "Invoiced").locator(".val")).toHaveText("$312.50");
  await expect(tile(page, "Invoiced").locator(".sub")).toHaveText("2.5 h on 1 invoice");
  await expect(tile(page, "Not invoiced yet").locator(".val")).toHaveText("$62.50");
  await expect(onDraft(page)).toHaveCount(0);
  await expect(billed(page, "Walkthrough with the landlord")).toHaveText("Billed");
  await expect(billed(page, "Vendor quotes")).toHaveText("Billed");
  await expect(billed(page, "Rack layout")).toHaveText("Unbilled");
  await expect(invoices.first().getByRole("link", { name: number })).toHaveAttribute(
    "href",
    `/admin/invoices/${number}`,
  );
  await expect(invoices.first()).toContainText(`Issued ${shown(on)} · 2.5 h`);
  await expect(invoices.first().locator(".bc-badge")).toHaveText("Due");

  // The customer's Projects tab and the list count it too.
  await page.goto(`/admin/customers/${slug}/projects`);
  await expect(page.getByRole("heading", { level: 1, name: customer })).toBeVisible();
  const theirs = card(page, "Projects");
  await expect(theirs.locator("[data-test=invoiced]")).toHaveText("2.5 h invoiced · 0.5 h not yet");
  await expect(theirs.getByRole("link", { name: "Invoice unbilled time" })).toHaveAttribute(
    "href",
    `/admin/projects/${id}?invoice=1`,
  );
  await page.goto("/admin/projects");
  await expect(page).toHaveTitle("Projects · BillCycle");
  await page.getByLabel("Find a project or customer").fill(name);
  const rows = page.locator("tbody tr");
  await expect(rows).toHaveCount(1);
  await expect(cells(rows.first()).nth(3)).toHaveText("$62.500.5 h not invoiced");
  await api.dispose();
});

test("time taken off its draft, a draft deleted, and an invoice voided are each free to invoice again", async ({
  page,
}) => {
  const api = await asAdmin();
  const customer = mine("Harbor Dental");
  const slug = await addCustomer(api, customer);
  const name = mine("Patient portal");
  const id = await addProject(api, { customer: slug, name, billing: "hourly", rate: 10_000 });
  const discovery = await addTask(api, id, "Discovery");
  const build = await addTask(api, id, "Build");
  const now = await today(api);
  const first = await logTime(api, id, { task: discovery, day: addDays(now, -2), minutes: 120, note: "Workshops" });
  const second = await logTime(api, id, { task: build, day: addDays(now, -1), minutes: 180, note: "Sign-in screens" });
  const draft = await invoiceTime(api, id, [first, second], "task");

  // The build's line taken off the draft frees its time; the discovery's stays on it.
  await page.goto(`/admin/invoices/drafts/${draft}`);
  await signIn(page);
  const items = page.getByRole("textbox", { name: "Item" });
  await expect(items).toHaveCount(2);
  await expect(items.nth(1)).toHaveValue("Build");
  await page.getByRole("button", { name: "Remove the line" }).nth(1).click();
  await expect(items).toHaveCount(1);
  const saving = page.waitForResponse(
    (r) => r.request().method() === "PUT" && r.url().endsWith(`/api/v1/admin/invoices/drafts/${draft}`),
  );
  await page.getByRole("button", { name: "Save draft" }).click();
  expect((await saving).status()).toBe(200);
  await page.locator("[data-test=project-time]").getByRole("link", { name }).click();
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
  await expect(billed(page, "Workshops")).toHaveText("On a draft");
  await expect(billed(page, "Sign-in screens")).toHaveText("Unbilled");
  await expect(tile(page, "Not invoiced yet").locator(".val")).toHaveText("$300.00");
  await expect(tile(page, "Not invoiced yet").locator(".sub")).toHaveText("3 h at $100.00");
  await expect(onDraft(page)).toContainText("2 h are on a draft invoice for $200.00");

  // The draft deleted frees the rest.
  await onDraft(page).getByRole("link", { name: "Open the draft" }).click();
  await expect(page).toHaveURL(`/admin/invoices/drafts/${draft}`);
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Delete draft" }).click();
  await page.getByRole("dialog", { name: "Delete this draft?" }).getByRole("button", { name: "Delete draft" }).click();
  await expect(toast(page, "Draft deleted.")).toBeVisible();
  await page.goto(`/admin/projects/${id}`);
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
  await expect(billed(page, "Workshops")).toHaveText("Unbilled");
  await expect(billed(page, "Sign-in screens")).toHaveText("Unbilled");
  await expect(tile(page, "Not invoiced yet").locator(".val")).toHaveText("$500.00");
  await expect(onDraft(page)).toHaveCount(0);
  await expect(card(page, "Invoices").locator(".card-body")).toHaveText(
    "Nothing invoiced yet. Invoice the time to make a draft.",
  );

  // Invoiced again, all of it on one line, and sent: none of it is left to invoice.
  const { number } = await send(api, await invoiceTime(api, id, [first, second], "all"), customer);
  await page.reload();
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
  await expect(billed(page, "Workshops")).toHaveText("Billed");
  await expect(billed(page, "Sign-in screens")).toHaveText("Billed");
  await expect(tile(page, "Invoiced").locator(".val")).toHaveText("$500.00");
  await expect(tile(page, "Invoiced").locator(".sub")).toHaveText("5 h on 1 invoice");
  await expect(invoiceTimeButton(page)).toHaveCount(0);

  // The invoice voided frees its time to be invoiced again, and is no longer listed.
  await card(page, "Invoices").getByRole("link", { name: number }).click();
  await expect(page).toHaveURL(`/admin/invoices/${number}`);
  await page.getByRole("button", { name: "More" }).click();
  await page.locator(".bc-head .dropdown-menu").getByRole("button", { name: "Void invoice" }).click();
  const voiding = page.getByRole("dialog", { name: `Void ${number}?` });
  await voiding.getByRole("textbox", { name: "Why" }).fill("Billed at last year's rate.");
  await voiding.getByRole("textbox", { name: `Type ${number} to confirm` }).fill(number);
  await voiding.getByRole("button", { name: "Void invoice" }).click();
  await expect(toast(page, `${number} is void.`)).toBeVisible();
  await page.goto(`/admin/projects/${id}`);
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
  await expect(billed(page, "Workshops")).toHaveText("Unbilled");
  await expect(billed(page, "Sign-in screens")).toHaveText("Unbilled");
  await expect(tile(page, "Invoiced").locator(".sub")).toHaveText("Nothing sent yet");
  await expect(tile(page, "Not invoiced yet").locator(".val")).toHaveText("$500.00");
  await expect(card(page, "Invoices").locator(".card-body")).toHaveText(
    "Nothing invoiced yet. Invoice the time to make a draft.",
  );
  await expect(invoiceTimeButton(page)).toBeVisible();
  await api.dispose();
});

test("the invoice editor's Time from a project puts a project's time on the draft being written", async ({ page }) => {
  const api = await asAdmin();
  const customer = mine("Larkspur Freight");
  const slug = await addCustomer(api, customer);
  const name = mine("Fleet tracking");
  const id = await addProject(api, { customer: slug, name, billing: "hourly", rate: 15_000 });
  const design = await addTask(api, id, "Map design");
  const day = addDays(await today(api), -1);
  await logTime(api, id, { task: design, day, minutes: 60, note: "Layers and legend" });
  await logTime(api, id, { day, minutes: 45, note: "Call with the dispatch team" });

  await page.goto(`/admin/invoices/new?customer=${slug}`);
  await signIn(page);
  await expect(page.getByRole("heading", { level: 1, name: "New invoice" })).toBeVisible();
  await page.getByRole("textbox", { name: "Title" }).fill("Fleet tracking, the first month");
  // The draft is saved first, so that there is a draft for the time to go on.
  await page.getByRole("button", { name: "Add a line" }).click();
  await page.getByRole("button", { name: /^Time from a project/ }).click();
  await expect(page).toHaveURL(/\/admin\/invoices\/drafts\/\d+$/);
  const draft = draftOf(page);
  const win = page.getByRole("dialog", { name: "Invoice unbilled time" });
  await expect(win).toBeVisible();
  await expect(win).toContainText(
    `Choose the time to put on this draft for ${customer}. Nothing is sent until you send the draft.`,
  );
  await expect(win.locator("tbody tr")).toHaveCount(2);
  await win.getByLabel("One line for each entry").check();
  const reads = win.locator("[data-test=reads]");
  await expect(reads.locator("b")).toHaveText("Map design");
  await expect(reads.locator(".bc-money")).toHaveText("1 × $150.00 = $150.00");
  await expect(reads).toContainText(`${monthDay(day)} · ${ADMIN.name}`);
  await expect(reads).toContainText("and 1 more line");
  await win.getByRole("button", { name: "Add $262.50 to the draft" }).click();

  await expect(toast(page, "Added the time to the draft.")).toBeVisible();
  await expect(win).toBeHidden();
  const items = page.getByRole("textbox", { name: "Item" });
  await expect(items).toHaveCount(2);
  await expect(items.nth(0)).toHaveValue("Map design");
  await expect(items.nth(1)).toHaveValue("Call with the dispatch team");
  await expect(chips(page)).toHaveText([`1 h from ${name}`, `0.75 h from ${name}`]);
  const from = page.locator("[data-test=project-time]");
  await expect(from).toContainText(`1.75 h at $150.00 an hour, logged by ${ADMIN.name}.`);

  // All of the project's time is on the draft now, so there is none to add.
  await page.getByRole("button", { name: "Add a line" }).click();
  await page.getByRole("button", { name: /^Time from a project/ }).click();
  await expect(toast(page, `${customer} has no project with time to invoice.`)).toBeVisible();

  // The project's page says so, and its figure leads to the draft.
  const made = await madeOn(api, draft);
  await from.getByRole("link", { name }).click();
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
  await expect(onDraft(page).locator(".flex-grow-1")).toHaveText(
    `All 1.75 h are on a draft invoice for $262.50, made ${shown(made)}. Sending it marks the time invoiced.`,
  );
  await expect(tile(page, "On a draft invoice").locator(".val")).toHaveText("$262.50");
  await expect(tile(page, "On a draft invoice").locator(".sub")).toHaveText("1.75 h at $150.00");
  await expect(invoiceTimeButton(page)).toHaveCount(0);
  await page
    .getByRole("link")
    .filter({ has: tile(page, "On a draft invoice") })
    .click();
  await expect(page).toHaveURL(`/admin/invoices/drafts/${draft}`);
  await api.dispose();
});

test("a fixed price's milestone is invoiced now from its page, and its draft sent counts in the price invoiced", async ({
  page,
}) => {
  const api = await asAdmin();
  const customer = mine("Copperline Logistics");
  const slug = await addCustomer(api, customer);
  const name = mine("Warehouse dashboard");
  const design = addDays(await today(api), 20);
  const id = await addProject(api, {
    customer: slug,
    name,
    billing: "fixed",
    milestones: [
      { name: "Design", amount: 300_000, due_on: design, waits_for: "" },
      { name: "Build", amount: 600_000, due_on: "", waits_for: "When it launches" },
    ],
  });

  await page.goto(`/admin/projects/${id}`);
  await signIn(page);
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
  await expect(tile(page, "Price").locator(".sub")).toHaveText("$0.00 invoiced (0%)");
  const milestones = card(page, "Milestones").locator("tbody tr");
  await expect(cells(milestones.nth(0))).toHaveText(["Design", "$3,000.00", shown(design), "Scheduled", "Invoice now"]);
  await expect(cells(milestones.nth(1))).toHaveText([
    "Build",
    "$6,000.00",
    "When it launches",
    "Pending",
    "Invoice now",
  ]);
  await expect(page.locator(".bc-head").getByRole("button", { name: "Invoice a milestone" })).toBeVisible();

  // It launched early: Invoice now drafts its milestone, and the draft opens.
  await milestones.nth(1).getByRole("button", { name: "Invoice now" }).click();
  await expect(toast(page, "Made a draft for Build. Nothing is sent until you send it.")).toBeVisible();
  await expect(page).toHaveURL(/\/admin\/invoices\/drafts\/\d+$/);
  const draft = draftOf(page);
  const items = page.getByRole("textbox", { name: "Item" });
  await expect(items).toHaveCount(1);
  await expect(items.first()).toHaveValue("Build");
  await expect(page.getByRole("textbox", { name: "Details" }).first()).toHaveValue(`${name} (milestone 2 of 2)`);
  const from = page.locator("[data-test=project-time]");
  await expect(from.getByRole("heading", { level: 2 })).toHaveText("From a project");
  await expect(from).toContainText(
    "A milestone of its fixed price. Sending this invoice marks the milestone invoiced on the project.",
  );

  // On the project's page it is on a draft, and Design is still to invoice.
  await from.getByRole("link", { name }).click();
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
  await expect(cells(milestones.nth(1))).toHaveText(["Build", "$6,000.00", "When it launches", "On a draft", ""]);
  await expect(tile(page, "Price").locator(".sub")).toHaveText("$0.00 invoiced (0%)");
  await expect(tile(page, "Still to invoice").locator(".val")).toHaveText("$9,000.00");

  // Sent, it is billed, and counts in what the price has invoiced.
  const { number } = await send(api, draft, customer);
  await page.reload();
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
  await expect(cells(milestones.nth(1))).toHaveText(["Build", "$6,000.00", "—", "Billed", ""]);
  await expect(tile(page, "Price").locator(".sub")).toHaveText("$6,000.00 invoiced (67%)");
  await expect(tile(page, "Still to invoice").locator(".val")).toHaveText("$3,000.00");

  // The invoice says what it was made for.
  await page.goto(`/admin/invoices/${number}`);
  await expect(card(page, "History")).toContainText(`Created by ${ADMIN.name} for the milestone Build`);
  await api.dispose();
});

test.describe("on a server of its own", () => {
  let own: Started | undefined;

  test.beforeEach(async () => {
    own = await startWithAdmin(OWN_SERVERS + test.info().parallelIndex);
  });

  test.afterEach(async () => {
    await own?.stop();
  });

  test("a milestone dated today is drafted by the morning's run, once, and waits on its draft to be sent", async ({
    page,
  }) => {
    const api = await asAdmin(own!.address);
    const customer = "Juniper Health";
    const slug = await addCustomer(api, customer);
    const now = await today(api);
    const later = addDays(now, 30);
    const name = "Clinic intranet";
    const id = await addProject(api, {
      customer: slug,
      name,
      billing: "fixed",
      milestones: [
        { name: "Deposit", amount: 150_000, due_on: now, waits_for: "" },
        { name: "Handover", amount: 250_000, due_on: later, waits_for: "" },
      ],
    });
    // The run drafts today's milestone, and only once: run again, it finds it on its draft.
    const run = async (): Promise<number> => {
      const ran = await api.post("/api/v1/admin/dev/milestones/runs");
      expect(ran.status()).toBe(200);
      return ((await ran.json()) as { made: number }).made;
    };
    expect(await run()).toBe(1);
    expect(await run()).toBe(0);

    await page.goto(`${own!.address}/admin/projects/${id}`);
    await signIn(page);
    await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
    const milestones = card(page, "Milestones").locator("tbody tr");
    await expect(cells(milestones.nth(0))).toHaveText(["Deposit", "$1,500.00", shown(now), "On a draft", ""]);
    await expect(cells(milestones.nth(1))).toHaveText([
      "Handover",
      "$2,500.00",
      shown(later),
      "Scheduled",
      "Invoice now",
    ]);

    // Its draft waits among the drafts, for staff to send; sent, it says the run made it.
    await page.goto(`${own!.address}/admin/invoices?status=draft`);
    await expect(page).toHaveTitle("Invoices · BillCycle");
    const row = page.getByRole("row").filter({ hasText: customer });
    await expect(row).toHaveCount(1);
    await expect(row).toContainText("$1,500.00");
    await row.getByRole("link", { name: "No number yet" }).click();
    await expect(page).toHaveURL(/\/admin\/invoices\/drafts\/\d+$/);
    await expect(page.getByRole("textbox", { name: "Item" })).toHaveValue("Deposit");
    await expect(page.getByRole("textbox", { name: "Details" }).first()).toHaveValue(`${name} (milestone 1 of 2)`);
    await expect(page.locator("[data-test=project-time]")).toContainText("A milestone of its fixed price.");
    const { number } = await send(api, draftOf(page), customer);
    await page.goto(`${own!.address}/admin/invoices/${number}`);
    await expect(card(page, "History")).toContainText("Created by BillCycle for the milestone Deposit");
    await api.dispose();
  });
});
