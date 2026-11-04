// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Locator, type Page } from "@playwright/test";

import { ADDRESS, ADMIN, OWN_SERVERS } from "./server";
import { startWithAdmin, type Started } from "./start";

// Time through the real server. Somebody on Staff logs an hour and a half on a project by the hour from its page, whose
// Log time opens Time's Add time with the project chosen; the week and the day read it back, it is changed in its
// window, the project's page, the list and the customer's Projects tab count it, and it is removed. Somebody else
// starts a timer on an internal project, which runs on Time until they stop it, and its time joins the project's,
// never billable. An Admin logs time for somebody else on a fixed price, against a milestone: it is in the price,
// counted against the budget. Everybody who logs time sees everybody's, so these tests share one server
// (e2e/global-setup.ts) with people, customers and projects of their own, read only their own rows and totals, and
// each person runs one timer at most. A day is chosen two days back and its week and day asked for by their addresses,
// as midnight may move the business's today meanwhile. A week with nothing logged needs a server with no time in it,
// so the last two tests have one each to themselves: one with no time at all, where it also starts the week on a
// Sunday, which is the whole install's to choose, and one whose time was all logged in a week gone by, as on a Monday
// morning, where what is ready to invoice stays under the empty week.

// tag is this test's own, in either browser, on a retry included.
function tag(): string {
  const info = test.info();
  return `time ${info.project.name} ${info.workerIndex} ${info.retry}`;
}
// mine is a name no other test uses.
const mine = (name: string): string => `${name} (${tag()})`;
// addressOf is an address no other test uses, for the customer named name.
const addressOf = (name: string): string =>
  `${name
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, ".")
    .replace(/^\.|\.$/g, "")}@time.example`;
// pattern matches text as it is, whatever it holds.
const pattern = (text: string): string => text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

// Person is somebody on the team, who signs in with a password of their own.
interface Person {
  id: number;
  name: string;
  username: string;
  password: string;
}
const admin: Person = { id: 0, name: ADMIN.name, username: ADMIN.username, password: ADMIN.password };

// asAdmin is the admin API of the server at address, signed in as its first Admin.
async function asAdmin(address = ADDRESS): Promise<APIRequestContext> {
  const api = await request.newContext({ baseURL: address });
  const signedIn = await api.post("/api/v1/admin/sessions", {
    data: { username: ADMIN.username, password: ADMIN.password },
  });
  expect(signedIn.status()).toBe(201);
  return api;
}

// addPerson adds somebody of the test's own to the team, on Staff, with the password they choose at their first
// sign-in.
async function addPerson(api: APIRequestContext, first: string): Promise<Person> {
  const info = test.info();
  const username = `time-${first.toLowerCase()}-${info.project.name}-${info.workerIndex}-${info.retry}`;
  const name = mine(`${first} Lindqvist`);
  const added = await api.post("/api/v1/admin/team", {
    data: { name, username, email: `${username}@time.example`, role: "staff" },
  });
  expect(added.status()).toBe(201);
  const { member, temporary_password: temporary } = (await added.json()) as {
    member: { id: number };
    temporary_password: string;
  };
  const password = "copper-lantern-tide-57";
  const firstTime = await request.newContext({ baseURL: ADDRESS });
  expect((await firstTime.post("/api/v1/admin/sessions", { data: { username, password: temporary } })).status()).toBe(
    201,
  );
  expect((await firstTime.put("/api/v1/admin/first-password", { data: { password } })).status()).toBe(200);
  await firstTime.dispose();
  return { id: member.id, name, username, password };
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

// today is the business's day, as the window counts from it.
async function today(api: APIRequestContext): Promise<string> {
  return ((await (await api.get("/api/v1/admin/time/choices")).json()) as { today: string }).today;
}

// daysOf are the days of the week the day is in, as the server counts a week.
async function daysOf(api: APIRequestContext, day: string): Promise<string[]> {
  return ((await (await api.get(`/api/v1/admin/time?week=${day}`)).json()) as { days: string[] }).days;
}

// addDays is the day n days after day, both as YYYY-MM-DD, counted on the calendar alone.
function addDays(day: string, n: number): string {
  const [year, month, date] = day.split("-").map(Number);
  return new Date(Date.UTC(year!, month! - 1, date! + n)).toISOString().slice(0, 10);
}

// written is a day as the pages write it, with the options given, and its year when it is not this one's where the
// business is, which is in UTC.
function written(day: string, options: Intl.DateTimeFormatOptions): string {
  return new Date(`${day}T12:00:00Z`).toLocaleDateString("en-US", {
    ...options,
    year: Number(day.slice(0, 4)) === new Date().getUTCFullYear() ? undefined : "numeric",
    timeZone: "UTC",
  });
}
// column is a day as the week's columns and the Day view's buttons write it: "Thu 17".
const column = (day: string): string =>
  `${new Date(`${day}T12:00:00Z`).toLocaleDateString("en-US", { weekday: "short", timeZone: "UTC" })} ${Number(day.slice(8))}`;

async function signIn(page: Page, who: Person): Promise<void> {
  await page.getByLabel("Username").fill(who.username);
  await page.getByLabel("Password", { exact: true }).fill(who.password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

// initials are a person's, as their circle beside their name shows them.
const initials = (name: string): string =>
  name
    .split(/\s+/)
    .slice(0, 2)
    .map((word) => word[0]!.toUpperCase())
    .join("");

const toast = (page: Page, text: string | RegExp) => page.locator(".toast").filter({ hasText: text });
// tile is the figure labelled label, whose value and the line under it are .val and .sub.
const tile = (page: Page, label: string) =>
  page.locator(".bc-kpi").filter({ has: page.locator(".lbl").getByText(label, { exact: true }) });
const card = (page: Page, name: string) =>
  page.locator(".card").filter({ has: page.getByRole("heading", { level: 2, name, exact: true }) });
const cells = (row: Locator) => row.locator("td");
// row is the week's cells for the project named name: its name and line, a cell for each day, and its total. The week
// is one grid of cells, so they are its cell holding the project's name and the eight after it.
const row = (page: Page, name: string) =>
  page
    .locator("[data-test=week] .bc-week > div")
    .filter({ has: page.getByRole("link", { name, exact: true }) })
    .locator("xpath=. | following-sibling::div[position() <= 8]");

test("time is logged from a project's page, read in the week and the day, changed, counted and removed", async ({
  page,
}) => {
  const api = await asAdmin();
  const person = await addPerson(api, "Avery");
  const customer = mine("Kestrel Law");
  const slug = await addCustomer(api, customer);
  const name = mine("Office move");
  const id = await addProject(api, {
    customer: slug,
    name,
    billing: "hourly",
    rate: 12_500,
    budget_minutes: 10 * 60,
    lead: person.id,
  });
  const survey = await addTask(api, id, "Survey new office");
  await addTask(api, id, "Cabling plan");
  const day = addDays(await today(api), -2);
  const days = await daysOf(api, day);
  await api.dispose();

  await page.goto(`/admin/projects/${id}`);
  await signIn(page, person);
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
  await expect(tile(page, "Hours").locator(".val")).toHaveText("0 of 10 h");
  await expect(card(page, "Time").locator(".card-body")).toHaveText("No time logged yet.");

  // Log time opens Add time on Time, with the project chosen and its first task not done.
  await page.locator(".bc-head").getByRole("link", { name: "Log time" }).click();
  await expect(page).toHaveURL(`/admin/time?add=1&project=${id}`);
  const win = page.getByRole("dialog", { name: "Add time" });
  await expect(win).toBeVisible();
  // Somebody on Staff logs their own time; Admins and Billing choose whose.
  await expect(win.getByLabel("Who")).toBeDisabled();
  await expect(win.getByLabel("Who").locator("option:checked")).toHaveText(person.name);
  await expect(win.getByLabel("Project")).toHaveValue(String(id));
  await expect(win.getByLabel("Task")).toHaveValue(String(survey));
  await win.getByLabel("Task").selectOption({ label: "Cabling plan" });
  await win.getByLabel("Date").fill(day);
  await win.getByLabel("Hours").fill("1:30");
  await win.getByLabel("Note").fill("Vendor quotes for cabling");
  await expect(win.getByLabel("Billable")).toBeChecked();
  await expect(win.getByText("Invoiced at $125.00 an hour, the project's rate.")).toBeVisible();
  await win.getByRole("button", { name: "Add time" }).click();
  await expect(toast(page, "Logged 1.5 h.")).toBeVisible();
  await expect(win).toBeHidden();
  await expect(page).toHaveURL("/admin/time");

  // The week it is in: the person's hours, and the project's row with them on the day.
  await page.goto(`/admin/time?week=${day}`);
  await expect(page).toHaveTitle("Time · BillCycle");
  const week = page.locator("[data-test=week]");
  await expect(week.locator(".bc-work-span").filter({ hasText: person.name })).toContainText("1.5 h · 1.5 h billable");
  await expect(row(page, name)).toHaveText([
    `${name}Cabling plan`,
    ...days.map((d) => (d === day ? "1.5" : "·")),
    "1.5",
  ]);
  // It is ready to invoice, from its project.
  const ready = page.locator("[data-test=ready] li").filter({ hasText: name });
  await expect(ready).toContainText(`${customer} · 1.5 h not invoiced`);
  await expect(ready).toContainText("$187.50");

  // The day: Day shows a day of the week, and the day's button chooses it.
  await week.getByRole("button", { name: "Day", exact: true }).click();
  await page
    .getByRole("group", { name: "Day", exact: true })
    .getByRole("button", { name: column(day) })
    .click();
  await expect(page).toHaveURL(`/admin/time?day=${day}`);
  const theDay = page.locator("[data-test=day]");
  await expect(theDay.getByRole("heading", { level: 2 })).toHaveText(
    written(day, { weekday: "long", month: "long", day: "numeric" }),
  );
  const entry = theDay.locator("tbody tr").filter({ hasText: name });
  await expect(entry.locator("td.bc-money")).toHaveText("1.5");
  await expect(entry).toContainText("Cabling plan");

  // Changed in the window it was added in.
  await entry.getByRole("button", { name: `Edit ${person.name}’s 1.5 h` }).click();
  const editing = page.getByRole("dialog", { name: "Edit time" });
  await expect(editing).toBeVisible();
  await expect(editing.getByLabel("Hours")).toHaveValue("1.5");
  await expect(editing.getByLabel("Date")).toHaveValue(day);
  await editing.getByLabel("Hours").fill("2");
  await editing.getByRole("button", { name: "Save" }).click();
  await expect(toast(page, `Saved ${person.name}’s 2 h.`)).toBeVisible();
  await expect(editing).toBeHidden();
  await expect(entry.locator("td.bc-money")).toHaveText("2");

  // The project's page lists it, not invoiced yet, and counts it against the budget and its task.
  await entry.getByRole("link", { name }).click();
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
  await expect(tile(page, "Hours").locator(".val")).toHaveText("2 of 10 h");
  await expect(tile(page, "Hours").locator(".sub")).toHaveText("20% of the budget");
  const time = card(page, "Time");
  await expect(time.locator(".bc-sub")).toHaveText("1 entry, billable, at $125.00 an hour");
  await expect(cells(time.locator("tbody tr"))).toHaveText([
    written(day, { weekday: "short", month: "short", day: "numeric" }),
    `${initials(person.name)}${person.name}`,
    "Cabling planVendor quotes for cabling",
    "2",
    "Unbilled",
  ]);
  await expect(card(page, "Tasks").locator("li")).toHaveText(["Survey new office", "Cabling plan2 h"]);

  // The list, and the customer's Projects tab, count it too.
  await page.getByRole("navigation", { name: "Breadcrumb" }).getByRole("link", { name: "Projects" }).click();
  await expect(page).toHaveTitle("Projects · BillCycle");
  await page.getByLabel("Find a project or customer").fill(name);
  const rows = page.locator("tbody tr");
  await expect(rows).toHaveCount(1);
  await expect(cells(rows.first()).nth(2)).toHaveText("2 of 10 h");
  await page.goto(`/admin/customers/${slug}/projects`);
  await expect(page.getByRole("heading", { level: 1, name: customer })).toBeVisible();
  await expect(card(page, "Projects").locator("[data-test=hours]")).toHaveText(
    "2 h logged of 10 h0 h invoiced · 2 h not yet",
  );

  // Removed from the day.
  await page.goto(`/admin/time?day=${day}`);
  await expect(page).toHaveTitle("Time · BillCycle");
  const again = page.locator("[data-test=day] tbody tr").filter({ hasText: name });
  await again.getByRole("button", { name: `Remove ${person.name}’s 2 h` }).click();
  await expect(toast(page, `Removed ${person.name}’s 2 h.`)).toBeVisible();
  await expect(again).toHaveCount(0);
});

test("a timer runs on Time until its person stops it, and its time joins the project's, never billable", async ({
  page,
}) => {
  const api = await asAdmin();
  const person = await addPerson(api, "Morgan");
  const name = mine("Backup rotation");
  const id = await addProject(api, { name, billing: "internal" });
  await api.dispose();

  await page.goto("/admin/time");
  await signIn(page, person);
  await expect(page).toHaveTitle("Time · BillCycle");
  const start = page.locator(".bc-head").getByRole("button", { name: "Start timer" });
  await start.click();
  const win = page.getByRole("dialog", { name: "Start timer" });
  await expect(win).toBeVisible();
  // A timer is the person's own, from now: it asks neither whose nor when, nor how long.
  await expect(win.getByLabel("Who")).toHaveCount(0);
  await expect(win.getByLabel("Hours")).toHaveCount(0);
  await win.getByLabel("Project").selectOption(String(id));
  await expect(win.getByLabel("Billable")).toBeDisabled();
  await expect(win.getByLabel("Billable")).not.toBeChecked();
  await expect(win.getByText("An internal project's time is never billable.")).toBeVisible();
  await win.getByLabel("Note").fill("Restore drill");
  await win.getByRole("button", { name: "Start timer" }).click();
  await expect(toast(page, "Your timer is running.")).toBeVisible();
  await expect(win).toBeHidden();

  // It runs, with its clock, and one is all a person runs.
  const running = page.locator("[data-test=running] .card-body > div").filter({ hasText: person.name });
  await expect(running.getByRole("link", { name })).toBeVisible();
  await expect(running).toContainText(`${person.name} · Restore drill · started`);
  await expect(running).toContainText("not billable");
  await expect(running.getByRole("timer")).toHaveText(/^\d+:\d\d:\d\d$/);
  await expect(start).toBeDisabled();
  await expect(start).toHaveAttribute("title", "Your timer is running: stop it to start another.");

  await running.getByRole("button", { name: "Stop" }).click();
  await expect(toast(page, new RegExp(`Logged [\\d.]+ h from ${pattern(person.name)}’s timer\\.`))).toBeVisible();
  await expect(running).toHaveCount(0);
  await expect(start).toBeEnabled();

  // The project's page has it among the time logged on it, by whoever logged it.
  await page.goto(`/admin/projects/${id}`);
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
  await expect(tile(page, "People").locator(".val")).toHaveText("1");
  await expect(tile(page, "People").locator(".sub")).toHaveText(person.name);
  const logged = card(page, "Time this week").locator("tbody tr");
  await expect(logged).toHaveCount(1);
  await expect(cells(logged.first()).nth(2)).toHaveText("No taskRestore drill");
  await expect(cells(logged.first()).nth(4)).toHaveText("Not billable");
});

test("an Admin logs time for somebody on a fixed price, against a milestone, in the price and its budget", async ({
  page,
}) => {
  const api = await asAdmin();
  const person = await addPerson(api, "Rowan");
  const customer = mine("Larkspur Freight");
  const slug = await addCustomer(api, customer);
  const name = mine("Fleet dashboard");
  const id = await addProject(api, {
    customer: slug,
    name,
    billing: "fixed",
    budget_minutes: 40 * 60,
    milestones: [
      { name: "Design", amount: 300_000, due_on: addDays(await today(api), 10), waits_for: "" },
      { name: "Build", amount: 600_000, due_on: "", waits_for: "When it launches" },
    ],
  });
  await api.dispose();

  await page.goto(`/admin/projects/${id}`);
  await signIn(page, admin);
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
  await expect(tile(page, "Price per hour so far").locator(".val")).toHaveText("—");
  await expect(tile(page, "Price per hour so far").locator(".sub")).toHaveText("$225.00 if it takes all 40 h");
  await card(page, "Time this week").getByRole("link", { name: "Log time" }).click();
  const win = page.getByRole("dialog", { name: "Add time" });
  await expect(win).toBeVisible();
  await win.getByLabel("Who").selectOption({ label: person.name });
  // A fixed price's time is logged against its milestones, and is in the price.
  await expect(win.getByLabel("Milestone")).toHaveValue(/\d+/);
  await win.getByLabel("Milestone").selectOption({ label: "Build" });
  await expect(win.getByLabel("Billable")).toBeDisabled();
  await expect(win.getByLabel("Billable")).toBeChecked();
  await expect(win.getByText("In the price: a fixed price's time counts against its budget.")).toBeVisible();
  await win.getByLabel("Hours").fill("3");
  await win.getByLabel("Note").fill("Map layer");
  await win.getByRole("button", { name: "Add time" }).click();
  await expect(toast(page, `Logged 3 h for ${person.name}.`)).toBeVisible();
  await expect(win).toBeHidden();

  await page.goto(`/admin/projects/${id}`);
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
  await expect(tile(page, "Hours").locator(".val")).toHaveText("3 of 40 h");
  await expect(tile(page, "Hours").locator(".sub")).toHaveText("8% of the budget");
  await expect(tile(page, "Price per hour so far").locator(".val")).toHaveText("$3,000.00");
  const time = card(page, "Time this week");
  await expect(time.locator(".bc-sub")).toHaveText(
    "3 h this week · 3 h in all. Tracked against the budget, not invoiced by the hour.",
  );
  const logged = time.locator("tbody tr");
  await expect(logged).toHaveCount(1);
  await expect(cells(logged.first()).nth(1)).toHaveText(`${initials(person.name)}${person.name}`);
  await expect(cells(logged.first()).nth(2)).toHaveText("BuildMap layer");
  await expect(cells(logged.first()).nth(4)).toHaveText("In the price");
  const budget = card(page, "Budget");
  await expect(budget.getByRole("progressbar", { name: "Hours used of the budget" })).toHaveAttribute(
    "aria-valuenow",
    "8",
  );
  await expect(budget.locator(".small span")).toHaveText(["3 h logged", "37 h left"]);
});

test.describe("on a server of its own", () => {
  let own: Started | undefined;

  test.beforeEach(async () => {
    own = await startWithAdmin(OWN_SERVERS + test.info().parallelIndex);
  });

  test.afterEach(async () => {
    await own?.stop();
  });

  test("with nothing logged, Time says so, and its week starts on the day the business chose", async ({ page }) => {
    const api = await asAdmin(own!.address);
    // The week starts on a Sunday, for the whole install, which only a server of its own may choose.
    expect((await api.patch("/api/v1/admin/settings/general", { data: { week_start: "sunday" } })).status()).toBe(200);
    const days = await daysOf(api, await today(api));
    await api.dispose();
    expect(new Date(`${days[0]}T12:00:00Z`).getUTCDay()).toBe(0);

    await page.goto(`${own!.address}/admin/time`);
    await signIn(page, admin);
    await expect(page).toHaveTitle("Time · BillCycle");
    await expect(
      page.getByRole("navigation", { name: "Main" }).getByRole("link", { name: "Time", exact: true }),
    ).toHaveAttribute("aria-current", "page");
    await expect(page.locator(".bc-head .bc-sub")).toHaveText(/^Week of .+ · nothing logged yet$/);
    const none = page.locator("[data-test=nothing-logged]");
    await expect(none.getByRole("heading", { name: "Nothing logged this week" })).toBeVisible();
    await expect(none).toContainText(
      "Start a timer, or add time by hand. Time logged on a project can be invoiced from the project.",
    );
    await expect(none.getByRole("button", { name: "Start timer" })).toBeEnabled();
    // With nothing ready to invoice either, the empty week is alone, as drawn.
    await expect(page.locator("[data-test=ready]")).toHaveCount(0);

    // The New menu's Time entry opens Add time, here on no project: there is none.
    await page.getByRole("button", { name: "New", exact: true }).click();
    await page.getByRole("link", { name: "Time entry", exact: true }).click();
    const win = page.getByRole("dialog", { name: "Add time" });
    await expect(win).toBeVisible();
    await expect(page).toHaveURL(`${own!.address}/admin/time?add=1`);
    await expect(win.getByLabel("Project")).toHaveValue("");
    await expect(win.getByLabel("Billable")).toBeDisabled();
    await expect(win.getByText("Time on no project is not billable.")).toBeVisible();
    await win.getByLabel("Hours").fill("2");
    await win.getByLabel("Note").fill("Customer calls");
    await win.getByRole("button", { name: "Add time" }).click();
    await expect(toast(page, "Logged 2 h.")).toBeVisible();

    // Now there is a week, from Sunday.
    const week = page.locator("[data-test=week]");
    await expect(week.locator(".bc-week > .h")).toHaveText(["Project and task", ...days.map(column), "Total"]);
    await expect(week.locator(".bc-work-span")).toHaveText(`${initials(ADMIN.name)}${ADMIN.name}2 h · 0 h billable`);
    await expect(week.locator(".bc-week > div").nth(10)).toHaveText("No projectCustomer calls · not billable");
    await expect(page.locator(".bc-head .bc-sub")).toHaveText(/^Week of .+, \d{4}$/);
  });

  test("with time logged only in a week gone by, Time keeps what is ready to invoice under the empty week", async ({
    page,
  }) => {
    const api = await asAdmin(own!.address);
    const customer = mine("Kestrel Law");
    const slug = await addCustomer(api, customer);
    const name = mine("Office move");
    const id = await addProject(api, { customer: slug, name, billing: "hourly", rate: 12_500 });
    // A week back is in the week before this one, whatever day this is, so this week has nothing logged, as on a Monday
    // morning.
    const logged = await api.post("/api/v1/admin/time", {
      data: {
        staff: null,
        worked_on: addDays(await today(api), -7),
        project: id,
        task: null,
        milestone: null,
        minutes: 90,
        note: "Vendor quotes",
        billable: true,
      },
    });
    expect(logged.status()).toBe(201);
    await api.dispose();

    await page.goto(`${own!.address}/admin/time`);
    await signIn(page, admin);
    await expect(page).toHaveTitle("Time · BillCycle");
    await expect(page.locator(".bc-head .bc-sub")).toHaveText(/^Week of .+ · nothing logged yet$/);
    await expect(
      page.locator("[data-test=nothing-logged]").getByRole("heading", { name: "Nothing logged this week" }),
    ).toBeVisible();
    await expect(page.locator("[data-test=week]")).toHaveCount(0);
    // What is ready to invoice is not the week's, and stays under it (not drawn).
    const ready = page.locator("[data-test=ready] li");
    await expect(ready).toHaveCount(1);
    await expect(ready).toContainText(name);
    await expect(ready).toContainText(`${customer} · 1.5 h not invoiced`);
    await expect(ready).toContainText("$187.50");

    // Its Invoice leads to the project's Invoice unbilled time, with the time logged that week.
    await ready.getByRole("link", { name: "Invoice", exact: true }).click();
    await expect(page).toHaveURL(`${own!.address}/admin/projects/${id}?invoice=1`);
    const win = page.getByRole("dialog", { name: "Invoice unbilled time" });
    await expect(win).toBeVisible();
    await expect(win.locator("tbody tr")).toHaveCount(1);
    await expect(win.locator("tbody tr")).toContainText("Vendor quotes");
    await expect(win.getByRole("button", { name: "Make a draft for $187.50" })).toBeEnabled();
  });
});
