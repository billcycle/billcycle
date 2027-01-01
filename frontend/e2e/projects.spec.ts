// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Locator, type Page } from "@playwright/test";

import { ADDRESS, ADMIN, OWN_SERVERS } from "./server";
import { startWithAdmin, type Started } from "./start";

// Projects through the real server. A project by the hour is started from a quote waiting for an answer, which gives
// it its rate and budget from the quote's hours and its first tasks from the quote's lines; a task is added and one
// ticked done, the project is marked as done in its window, and the customer's Projects tab lists it. A project at a
// fixed price is started with two milestones, one on a day and one waiting for an event, whose sum is its price; its
// page shows what is still to invoice and when, a milestone changed in Edit project changes the price, and the list
// finds it by name. Projects are records, so those two tests share one server (e2e/global-setup.ts) with customers
// and names no other test uses. The page with no projects at all needs a server with none, so the last test has one
// to itself, with its first Admin, where it starts an internal project from that page.

// tag is this test's own, in either browser, on a retry included. It names this file as well, as another file may name
// its customers by the browser and the worker alone.
function tag(): string {
  const info = test.info();
  return `projects ${info.project.name} ${info.workerIndex} ${info.retry}`;
}
// mine is a name no other test uses.
const mine = (name: string): string => `${name} (${tag()})`;
// addressOf is an address no other test uses, for the customer named name.
const addressOf = (name: string): string =>
  `${name
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, ".")
    .replace(/^\.|\.$/g, "")}@projects.example`;

// staff is the admin API of the server at address, signed in as its first Admin.
async function staff(address = ADDRESS): Promise<APIRequestContext> {
  const api = await request.newContext({ baseURL: address });
  const signedIn = await api.post("/api/v1/admin/sessions", {
    data: { username: ADMIN.username, password: ADMIN.password },
  });
  expect(signedIn.status()).toBe(201);
  return api;
}

// addCustomer adds a customer, as staff do, and returns its slug.
async function addCustomer(api: APIRequestContext, name: string): Promise<string> {
  const added = await api.post("/api/v1/admin/customers", {
    data: { name, contact: "Dana Whitlock", email: addressOf(name) },
  });
  expect(added.status()).toBe(201);
  return ((await added.json()) as { slug: string }).slug;
}

// today is the server's day, as the window counts from it.
async function today(api: APIRequestContext): Promise<string> {
  return ((await (await api.get("/api/v1/admin/projects/choices")).json()) as { today: string }).today;
}

// addDays is the day n days after day, both as YYYY-MM-DD, counted on the calendar alone.
function addDays(day: string, n: number): string {
  const [year, month, date] = day.split("-").map(Number);
  return new Date(Date.UTC(year!, month! - 1, date! + n)).toISOString().slice(0, 10);
}

// shown is a day as a page writes it beside others: "Dec 29", with its year when that is not this year's.
function shown(day: string, now: string): string {
  return new Date(`${day}T12:00:00Z`).toLocaleDateString("en-US", {
    month: "short",
    day: "numeric",
    year: day.slice(0, 4) === now.slice(0, 4) ? undefined : "numeric",
    timeZone: "UTC",
  });
}
// withYear is a day as Details write it: "Dec 29, 2026".
const withYear = (day: string): string =>
  new Date(`${day}T12:00:00Z`).toLocaleDateString("en-US", {
    month: "short",
    day: "numeric",
    year: "numeric",
    timeZone: "UTC",
  });

// signIn signs the first Admin in at the page the browser is on.
async function signIn(page: Page): Promise<void> {
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

const toast = (page: Page, text: string | RegExp) => page.locator(".toast").filter({ hasText: text });
// tile is the figure labelled label, whose value and the line under it are .val and .sub.
const tile = (page: Page, label: string) =>
  page.locator(".bc-kpi").filter({ has: page.locator(".lbl").getByText(label, { exact: true }) });
const card = (page: Page, name: string) =>
  page.locator(".card").filter({ has: page.getByRole("heading", { level: 2, name, exact: true }) });
// details are what a project's Details card lists, a line each: "Customer: Kestrel Law".
async function details(page: Page): Promise<string[]> {
  return card(page, "Details")
    .locator("dt")
    .evaluateAll((dts) => dts.map((dt) => `${dt.textContent?.trim()}: ${dt.nextElementSibling?.textContent?.trim()}`));
}
// cells are the cells of a table's row, a string each.
const cells = (row: Locator) => row.locator("td");

test("a project by the hour is started from a quote, gains a task, has one done, and is marked as done", async ({
  page,
}) => {
  const api = await staff();
  const customer = mine("Quill & Fern Studio");
  const slug = await addCustomer(api, customer);
  const now = await today(api);

  // A product sold by the hour, and a quote for 24 of its hours and a brand guide, sent and waiting for an answer.
  const product = mine("Design hours");
  const listed = await api.post("/api/v1/admin/products", {
    data: {
      name: product,
      sku: tag().replaceAll(" ", "-").toUpperCase(),
      kind: "time",
      unit: "hour",
      price: 13_500,
      taxable: false,
      description: "",
    },
  });
  expect(listed.status()).toBe(201);
  const { slug: productSlug } = (await listed.json()) as { slug: string };
  const { days } = (await (await api.get("/api/v1/admin/quotes/choices")).json()) as { days: number };
  const title = "Brand refresh, phase 2";
  const line = { kind: "item", details: "", taxable: false, discount_percent: 0, discount_amount: 0 };
  const made = await api.post("/api/v1/admin/quotes", {
    data: {
      customer: slug,
      send_to: [addressOf(customer)],
      title,
      issued_on: now,
      valid_until: addDays(now, days),
      note: "",
      prepared_by: 0,
      lines: [
        { ...line, product: productSlug, description: "Design work", quantity: 24_000, unit_price: 13_500 },
        { ...line, product: "", description: "Print-ready brand guide", quantity: 1000, unit_price: 40_000 },
      ],
    },
  });
  expect(made.status()).toBe(201);
  const { number } = (await made.json()) as { number: string };
  const sent = await api.post(`/api/v1/admin/quotes/${number}/send`, {
    data: { to: [addressOf(customer)], subject: `Quote ${number}`, message: "Here is our quote.", attach_pdf: false },
  });
  expect(sent.status()).toBe(200);

  await page.goto("/admin/projects");
  await signIn(page);
  await expect(page).toHaveTitle("Projects · BillCycle");
  await page.getByRole("link", { name: "New project" }).click();
  const win = page.getByRole("dialog", { name: "New project" });
  await expect(win).toBeVisible();
  const name = mine("Brand refresh");
  await win.getByLabel("Customer").selectOption({ label: customer });
  await win.getByLabel("Name").fill(name);
  await expect(win.getByLabel("By the hour")).toBeChecked();
  // The quote gives the rate and its product, the budget from its hours, and its lines as the first tasks.
  await win.getByLabel("From a quote").selectOption({ label: `${number} · ${title}` });
  await expect(win.getByLabel("Rate", { exact: true })).toHaveValue("135.00");
  await expect(win.getByText(`From ${product}`)).toBeVisible();
  await expect(win.getByLabel("Budget")).toHaveValue("24");
  await expect(win.getByText(`The hours on ${number}`)).toBeVisible();
  await expect(win.getByText("Waiting for approval. Its lines become the first tasks.")).toBeVisible();
  await expect(win.getByLabel("By the hour, at $135.00")).toBeChecked();
  // Whoever starts it leads it, unless they choose somebody else.
  await expect(win.getByLabel("Lead").locator("option:checked")).toHaveText(ADMIN.name);
  const due = addDays(now, 30);
  await win.getByLabel("Due").fill(due);
  await win.getByRole("button", { name: "Create project" }).click();

  await expect(toast(page, `Started ${name}.`)).toBeVisible();
  await expect(page).toHaveURL(/\/admin\/projects\/\d+$/);
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
  await expect(page.locator(".bc-head .bc-sub")).toHaveText(
    `${customer} · By the hour, $135.00 · led by ${ADMIN.name}`,
  );
  await expect(tile(page, "Due").locator(".val")).toHaveText(shown(due, now));
  const tasks = card(page, "Tasks");
  await expect(tasks.locator("li")).toHaveText(["Design work", "Print-ready brand guide"]);
  await expect(tasks.locator(".bc-sub")).toHaveText("0 of 2 done");
  expect(await details(page)).toEqual([
    `Customer: ${customer}`,
    "Billing: By the hour, $135.00",
    "Budget: 24 h",
    `Lead: ${ADMIN.name}`,
    `Due: ${withYear(due)}`,
    `Started: ${withYear(now)}`,
  ]);

  // A task of its own, then one ticked done.
  await tasks.getByRole("button", { name: "Add", exact: true }).click();
  const adding = page.getByRole("dialog", { name: "Add a task" });
  await expect(adding).toBeVisible();
  await adding.getByLabel("Name").fill("Kick-off call");
  await adding.getByRole("button", { name: "Add task" }).click();
  await expect(toast(page, "Added Kick-off call.")).toBeVisible();
  await expect(adding).toBeHidden();
  await expect(tasks.locator("li")).toHaveText(["Design work", "Print-ready brand guide", "Kick-off call"]);
  const tick = tasks.getByRole("button", { name: "Kick-off call done" });
  await tick.click();
  await expect(tick).toHaveAttribute("aria-pressed", "true");
  await expect(tasks.locator(".bc-sub")).toHaveText("1 of 3 done");

  // Marked as done in its window.
  await page.getByRole("button", { name: "Edit project" }).click();
  const editing = page.getByRole("dialog", { name: `Edit ${name}` });
  await expect(editing).toBeVisible();
  await editing.getByRole("button", { name: "Mark as done" }).click();
  await expect(toast(page, `${name} is done.`)).toBeVisible();
  await expect(editing).toBeHidden();
  await expect(page.locator(".bc-head h1 .bc-badge")).toHaveText("Done");

  // The customer's Projects tab lists it, as it stands.
  await page.goto(`/admin/customers/${slug}/projects`);
  await expect(page.getByRole("heading", { level: 1, name: customer })).toBeVisible();
  const theirs = card(page, "Projects");
  await expect(theirs.getByRole("link", { name })).toBeVisible();
  await expect(theirs.locator(".bc-badge")).toHaveText("Done");
  // Under it, the hours logged of its budget, none yet, and of them those invoiced and not.
  await expect(theirs.locator(".small.text-body-secondary")).toHaveText([
    `By the hour at $135.00 · led by ${ADMIN.name} · due ${shown(due, now)}`,
    "0 h logged of 24 h0 h invoiced · 0 h not yet",
  ]);
  await theirs.getByRole("link", { name }).click();
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
  await api.dispose();
});

test("a project at a fixed price is priced by its milestones, changed in its window, and found on the list", async ({
  page,
}) => {
  const api = await staff();
  const customer = mine("Larkspur Freight");
  await addCustomer(api, customer);
  const now = await today(api);
  const first = addDays(now, 10);

  await page.goto("/admin/projects/new");
  await signIn(page);
  const win = page.getByRole("dialog", { name: "New project" });
  await expect(win).toBeVisible();
  const name = mine("Fleet dashboard");
  await win.getByLabel("Customer").selectOption({ label: customer });
  await win.getByLabel("Name").fill(name);
  await win.getByLabel("Fixed price, in milestones").check();
  await expect(win.getByLabel("Rate", { exact: true })).toHaveCount(0);
  await expect(win.getByLabel("From a quote")).toHaveCount(0);
  await win.getByLabel("Milestone 1", { exact: true }).fill("Design");
  await win.getByLabel("Milestone 1’s amount").fill("3000");
  await win.getByLabel("The day milestone 1 is invoiced on").fill(first);
  await win.getByRole("button", { name: "Add a milestone" }).click();
  await win.getByLabel("Milestone 2", { exact: true }).fill("Launch");
  await win.getByLabel("Milestone 2’s amount").fill("4500");
  await win.getByLabel("What milestone 2 waits for").fill("When it launches");
  await expect(win.locator("[data-test=milestones-total]")).toHaveText("Total $7,500.00");
  await win.getByRole("button", { name: "Create project" }).click();

  await expect(toast(page, `Started ${name}.`)).toBeVisible();
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
  await expect(page.locator(".bc-head .bc-sub")).toHaveText(
    `${customer} · Fixed price, $7,500.00 · led by ${ADMIN.name}`,
  );
  await expect(tile(page, "Price").locator(".val")).toHaveText("$7,500.00");
  await expect(tile(page, "Still to invoice").locator(".val")).toHaveText("$7,500.00");
  await expect(tile(page, "Still to invoice").locator(".sub")).toHaveText(`2 milestones, next ${shown(first, now)}`);
  const milestones = card(page, "Milestones").locator("tbody tr");
  await expect(milestones).toHaveCount(2);
  await expect(cells(milestones.nth(0))).toHaveText([
    "Design",
    "$3,000.00",
    shown(first, now),
    "Scheduled",
    "Invoice now",
  ]);
  await expect(cells(milestones.nth(1))).toHaveText([
    "Launch",
    "$4,500.00",
    "When it launches",
    "Pending",
    "Invoice now",
  ]);
  // Its time is logged against its milestones, so it has no tasks to show.
  await expect(card(page, "Tasks")).toHaveCount(0);

  // A milestone changed in Edit project changes the price.
  await page.getByRole("button", { name: "Edit project" }).click();
  const editing = page.getByRole("dialog", { name: `Edit ${name}` });
  await expect(editing).toBeVisible();
  await editing.getByLabel("Milestone 2’s amount").fill("5000");
  await expect(editing.locator("[data-test=milestones-total]")).toHaveText("Total $8,000.00");
  await editing.getByRole("button", { name: "Save project" }).click();
  await expect(toast(page, `Saved ${name}.`)).toBeVisible();
  await expect(editing).toBeHidden();
  await expect(tile(page, "Price").locator(".val")).toHaveText("$8,000.00");
  await expect(cells(milestones.nth(1))).toHaveText([
    "Launch",
    "$5,000.00",
    "When it launches",
    "Pending",
    "Invoice now",
  ]);

  // The list finds it by its name.
  await page.getByRole("navigation", { name: "Breadcrumb" }).getByRole("link", { name: "Projects" }).click();
  await expect(page).toHaveTitle("Projects · BillCycle");
  await page.getByLabel("Find a project or customer").fill(name);
  const rows = page.locator("tbody tr");
  await expect(rows).toHaveCount(1);
  await expect(rows.first()).toContainText(customer);
  await expect(cells(rows.first()).nth(1)).toHaveText("Fixed price, $8,000.00");
  await expect(cells(rows.first()).nth(2)).toHaveText("0 hNo budget");
  await expect(cells(rows.first()).nth(3).locator(".bc-cell-sub")).toHaveText("2 milestones");
  await expect(cells(rows.first()).nth(3)).toContainText("$8,000.00");
  await rows.first().getByRole("link", { name }).click();
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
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

  test("with no projects yet, the first is started from the empty page, an internal one", async ({ page }) => {
    await page.goto(`${own!.address}/admin/projects`);
    await signIn(page);
    await expect(page).toHaveTitle("Projects · BillCycle");
    const empty = page.locator(".card").filter({ has: page.getByRole("heading", { name: "No projects yet" }) });
    await expect(empty).toContainText(
      "A project gathers the time logged for a customer, so it can be invoiced by the hour or by milestone.",
    );
    // The empty page has the one way to start a project, in place of the head's.
    await expect(page.getByRole("link", { name: "New project" })).toHaveCount(1);
    await empty.getByRole("link", { name: "New project" }).click();
    const win = page.getByRole("dialog", { name: "New project" });
    await expect(win).toBeVisible();
    await win.getByLabel("Internal, not billed").check();
    // The business's own has no customer.
    await expect(win.getByLabel("Customer")).toHaveCount(0);
    await win.getByLabel("Name").fill("Moving billing to BillCycle");
    await win.getByRole("button", { name: "Create project" }).click();

    await expect(toast(page, "Started Moving billing to BillCycle.")).toBeVisible();
    await expect(page.getByRole("heading", { level: 1, name: "Moving billing to BillCycle" })).toBeVisible();
    await expect(page.getByRole("note")).toHaveText(
      "An internal project. Its time is never invoiced, and the reports count it as not billable.",
    );
    await expect(page.locator(".bc-head .bc-sub")).toHaveText(`Internal · not billed · led by ${ADMIN.name}`);
    expect((await details(page)).slice(0, 3)).toEqual([
      "Customer: None, internal",
      "Billing: Not billed",
      "Budget: None",
    ]);

    // The rail leads back to the list, which counts it.
    await page.getByRole("navigation", { name: "Main" }).getByRole("link", { name: "Projects" }).click();
    await expect(page).toHaveTitle("Projects · BillCycle");
    await expect(page.locator(".bc-head .bc-sub")).toHaveText("1 project · 1 active");
    await expect(tile(page, "Active projects").locator(".val")).toHaveText("1");
    await expect(tile(page, "Active projects").locator(".sub")).toHaveText("1 internal, not billed");
    await expect(page.locator("tbody tr")).toHaveCount(1);
    await expect(page.locator("tbody tr").first()).toContainText("Moving billing to BillCycle");
  });
});
