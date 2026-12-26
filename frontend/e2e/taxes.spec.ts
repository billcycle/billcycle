// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type Page } from "@playwright/test";

import { ADDRESS, ADMIN } from "./server";

// Settings › Taxes through the real server: a state listed with a town's rate, its rate changed from New Year's Day and
// its registration number changed; a customer in the town, who pays both rates, then is marked exempt with their
// certificate; one rate everywhere, chosen and discarded; and the state taken off again. Then a province of Canada, with
// both taxes charged there, which start at their standard rates and are printed with their numbers. One server serves every test
// in both browsers (e2e/global-setup.ts), and how tax is charged is one setting per install, so each browser lists a
// state of its own, and the only setting saved is the one both save alike, before the test: tax by location.

// Each browser's own: the state it lists, and a town there; and the province it lists, with the tax charged there beside
// the GST, and a town there.
const OWN = {
  chromium: {
    code: "VT",
    state: "Vermont",
    town: "Burlington",
    abroad: { code: "QC", province: "Quebec", tax: "QST", rate: "9.975", town: "Montréal" },
  },
  firefox: {
    code: "CO",
    state: "Colorado",
    town: "Denver",
    abroad: { code: "SK", province: "Saskatchewan", tax: "PST", rate: "6", town: "Regina" },
  },
} as const;

function own(): (typeof OWN)[keyof typeof OWN] {
  return OWN[test.info().project.name as keyof typeof OWN];
}

// mine is a name no other test uses, in either browser, on a retry included.
function mine(what: string): string {
  return `${what} ${test.info().project.name} ${test.info().workerIndex} ${test.info().retry}`;
}

async function signIn(page: Page): Promise<void> {
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

const toast = (page: Page, text: string) => page.locator(".toast").filter({ hasText: text });

// ready has the install charge tax by location, as both browsers have it, and takes off the state this browser lists
// where a try before this one left it listed.
async function ready(code: string): Promise<void> {
  const api = await request.newContext({ baseURL: ADDRESS });
  expect(
    (
      await api.post("/api/v1/admin/sessions", { data: { username: ADMIN.username, password: ADMIN.password } })
    ).status(),
  ).toBe(201);
  expect((await api.patch("/api/v1/admin/settings/taxes", { data: { tax_by: "location" } })).status()).toBe(200);
  const listed = (await (await api.get("/api/v1/admin/taxes")).json()) as { regions: { id: number; region: string }[] };
  for (const r of listed.regions.filter((r) => r.region === code)) {
    expect((await api.delete(`/api/v1/admin/taxes/regions/${r.id}`)).status()).toBe(200);
  }
  await api.dispose();
}

// takeOff takes a listed state off, from its Edit.
async function takeOff(page: Page, state: string): Promise<void> {
  await page.getByRole("button", { name: `Edit ${state}`, exact: true }).click();
  const edit = page.getByRole("dialog", { name: `Edit ${state}` });
  await edit.getByRole("button", { name: "Take off the list" }).click();
  await expect(edit.getByRole("alert")).toContainText(`Take ${state} off the list?`);
  await edit.getByRole("button", { name: "Take it off" }).click();
  await expect(toast(page, `Took ${state} off the list.`)).toBeVisible();
}

test("staff list a state with a town's rate, change it from New Year's Day, and a customer there pays it until exempt", async ({
  page,
}) => {
  const { code, state, town } = own();
  const name = mine("Lakeside Outfitters");
  const email = `${mine("office").replaceAll(" ", "-")}@lakeside.example`;
  const row = page.locator("tbody tr").filter({ has: page.getByText(state, { exact: true }) });
  await ready(code);

  await page.goto("/admin/settings/taxes");
  await signIn(page);
  await expect(page.getByRole("heading", { level: 2, name: "Taxes" })).toBeVisible();
  await expect(page.getByRole("navigation", { name: "Settings" }).getByRole("link", { name: "Taxes" })).toHaveAttribute(
    "aria-current",
    "page",
  );

  await expect(page.getByRole("radio", { name: "By location" })).toBeChecked();
  await expect(row).toHaveCount(0);

  // Listed, with its rate, its registration number and a town's rate.
  await page.getByRole("button", { name: "Add a state or region" }).click();
  const add = page.getByRole("dialog", { name: "Add a state or region" });
  await expect(add.getByLabel("Country")).toHaveValue("US");
  await add.getByLabel("State", { exact: true }).selectOption(code);
  await add.getByLabel("Rate", { exact: true }).fill("6");
  await add.getByLabel("Registration number").fill("4021-7781");
  await add.getByRole("button", { name: "Add a town" }).click();
  const first = add.getByRole("group", { name: "Local rate 1" });
  await first.getByLabel("Town").fill(town);
  await first.getByLabel("Rate").fill("1");
  await add.getByRole("button", { name: "Add state" }).click();
  await expect(toast(page, `Added ${state}.`)).toContainText("Its customers pay its sales tax from today.");
  await expect(row).toContainText(`Plus 1% local tax in ${town}`);
  await expect(row).toContainText("7% there");
  await expect(row).toContainText("4021-7781");

  // Its rate changes from New Year's Day, which the form starts at.
  await row.getByRole("button", { name: `Change ${state}` }).click();
  const change = page.getByRole("dialog", { name: `Change ${state} sales tax` });
  await expect(change.getByLabel("New rate")).toBeFocused();
  await expect(change.getByLabel("From")).toHaveValue(/^\d{4}-01-01$/);
  await expect(change).toContainText(`The towns’ 1% local tax stays as it is.`);
  await change.getByLabel("New rate").fill("6.5");
  await change.getByRole("button", { name: /^Change from Jan 1, \d{4}$/ }).click();
  await expect(toast(page, `${state} sales tax changes to 6.5% on Jan 1,`)).toBeVisible();
  await expect(row).toContainText(/6\.5% from Jan 1, \d{4}/);

  // Its registration number, changed.
  await row.getByRole("button", { name: `Edit ${state}`, exact: true }).click();
  const edit = page.getByRole("dialog", { name: `Edit ${state}` });
  await expect(edit.getByLabel("Registration number")).toBeFocused();
  await edit.getByLabel("Registration number").fill("4021-7782");
  await edit.getByRole("button", { name: "Save", exact: true }).click();
  await expect(toast(page, `Saved ${state}.`)).toBeVisible();
  await expect(row).toContainText("4021-7782");

  // A customer in the town pays the state's rate and the town's, as the form says while the address is typed.
  await page.goto("/admin/customers/new");
  await page.getByRole("textbox", { name: "Company name" }).fill(name);
  await page.getByRole("textbox", { name: "Email", exact: true }).fill(email);
  await page.getByLabel("City").fill(town);
  await page.getByLabel("State", { exact: true }).fill(state.toLowerCase());
  const from = page.locator("label").filter({ hasText: "From the customer’s address" });
  await expect(from).toHaveText(`From the customer’s address: ${state} sales tax 6% + ${town} local tax 1%`);
  await expect(page.getByText(`The rates of ${town}, ${code}, on taxable products`)).toBeVisible();
  await page.getByRole("button", { name: "Save customer" }).click();
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
  const details = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Details" }) });
  await expect(details).toContainText(`${state} sales tax 6% + ${town} local tax 1%`);
  await expect(details).toContainText("From the address, on taxable products");

  // Marked exempt, with their certificate, which Settings › Taxes asks for. It is good for two years, so that the page
  // writes the year of the day it ends whatever day this is.
  const ends = new Date().getFullYear() + 2;
  await details.getByRole("link", { name: "Edit" }).click();
  await page.getByRole("radio", { name: "Exempt", exact: true }).check();
  await page.getByLabel("Certificate number").fill("E-2291-0417");
  await page.getByLabel("Expires").fill(`${ends}-06-30`);
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(toast(page, `Saved ${name}.`)).toBeVisible();
  await expect(details).toContainText("Exempt");
  await expect(details).toContainText(`Certificate E-2291-0417, until Jun 30, ${ends}`);

  // Settings › Taxes lists them as exempt; one rate everywhere is chosen and discarded, never saved.
  await page.goto("/admin/settings/taxes");
  await expect(page.getByRole("link", { name })).toBeVisible();
  await page.getByRole("radio", { name: "One rate everywhere" }).check();
  await expect(page.locator(".alert-warning[role=note]")).toContainText(/With one rate|No rate is added yet/);
  await expect(page.getByRole("heading", { level: 2, name: "Tax rates" })).toBeVisible();
  await page.getByRole("button", { name: "Discard" }).click();
  await expect(page.getByRole("heading", { level: 2, name: "United States" })).toBeVisible();

  // Activity has each change, and the state is taken off again.
  // Found by the state's code, which is how the entries keep it: the other tests' entries fill more than a page.
  await page.goto("/admin/activity");
  await page.getByRole("searchbox", { name: "Find in activity" }).fill(code);
  await expect(page).toHaveURL(new RegExp(`q=${code}`));
  const entries = page.locator(".list-group-item-action");
  await expect(entries.filter({ hasText: `${ADMIN.name} listed ${state} for sales tax, at 6%` }).first()).toBeVisible();
  await expect(
    entries.filter({ hasText: `${ADMIN.name} changed ${state}’s sales tax from 6% to 6.5%` }).first(),
  ).toContainText(/From Jan 1, \d{4}/);
  await page.goto("/admin/settings/taxes");
  await takeOff(page, state);
  await expect(row).toHaveCount(0);
});

test("staff list a province with both of its taxes, and a customer there is billed them by name and number", async ({
  page,
}) => {
  const { code, province, tax, rate, town } = own().abroad;
  const name = mine("Atelier Nord");
  const section = page.locator("section.card").filter({ has: page.getByRole("heading", { name: "Other countries" }) });
  const rows = section.locator("tbody tr");
  await ready(code);

  await page.goto("/admin/settings/taxes");
  await signIn(page);
  await section.getByRole("button", { name: "Add a country" }).click();
  const add = page.getByRole("dialog", { name: "Add a country" });
  await add.getByLabel("Country").selectOption("CA");
  await add.getByLabel("Province").selectOption(code);
  const [gst, second] = [add.getByRole("group", { name: "Tax 1" }), add.getByRole("group", { name: "Tax 2" })];
  await expect(gst.getByLabel("Tax", { exact: true })).toHaveValue("GST");
  await expect(gst.getByLabel("Rate")).toHaveValue("5");
  await expect(second.getByLabel("Tax", { exact: true })).toHaveValue(tax);
  await expect(second.getByLabel("Rate")).toHaveValue(rate);
  await expect(add).toContainText("is filled in. Check it before adding it.");
  await gst.getByLabel("Registration number").fill("123456789 RT0001");
  await second.getByLabel("Registration number").fill(`${tax}-0042871`);
  await add.getByRole("button", { name: "Add region" }).click();
  await expect(toast(page, `Added ${province}.`)).toContainText("Its customers pay its tax from today.");
  await expect(rows.filter({ hasText: province })).toContainText("GST 5%");
  await expect(rows.filter({ hasText: `${tax}-0042871` })).toContainText(`${tax} ${rate}%`);

  // A customer there pays both, as the form says while the address is typed.
  await page.goto("/admin/customers/new");
  await page.getByRole("textbox", { name: "Company name" }).fill(name);
  await page
    .getByRole("textbox", { name: "Email", exact: true })
    .fill(`${mine("nord").replaceAll(" ", "-")}@atelier.example`);
  await page.getByLabel("Country").selectOption("CA");
  await page.getByLabel("City").fill(town);
  await page.getByLabel("Province").fill(province);
  await expect(page.locator("label").filter({ hasText: "From the customer’s address" })).toHaveText(
    `From the customer’s address: GST 5% + ${tax} ${rate}%`,
  );
  await page.getByRole("button", { name: "Save customer" }).click();
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();

  // An invoice to them charges both, and says the number each is collected under.
  await page.goto("/admin/invoices/new");
  await page.getByRole("combobox", { name: "Customer", exact: true }).selectOption({ label: name });
  await page.getByRole("textbox", { name: "Item" }).fill("Showroom display");
  await page.getByRole("textbox", { name: "Rate" }).fill("1000");
  await page.getByRole("combobox", { name: "Tax", exact: true }).selectOption({ label: "Taxable" });
  await expect(page.locator(".bc-admin-totals")).toContainText(`${tax} ${rate}%`);
  await page.getByRole("navigation", { name: "Edit or preview" }).getByRole("link", { name: "Preview" }).click();
  const sheet = page.getByRole("article", { name: /^Invoice/ });
  await expect(sheet).toContainText("GST number 123456789 RT0001");
  await expect(sheet).toContainText(`${tax} number ${tax}-0042871`);
  await expect(sheet).toContainText(`${tax} ${rate}% on $1,000.00`);

  await page.goto("/admin/settings/taxes");
  await takeOff(page, province);
  await expect(rows.filter({ hasText: province })).toHaveCount(0);
});
