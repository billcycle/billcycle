// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { ADDRESS, ADMIN, home } from "./server";

// Admin's home, where signing in lands, and the page somebody is shown at an address their role does not open. One
// server serves every test in both browsers (e2e/global-setup.ts). No test names the business, so its step on Home's
// setup list is always left to do; each test adds the people it uses, under usernames no other test has.

async function signIn(page: Page, user: string, password: string): Promise<void> {
  await page.getByLabel("Username").fill(user);
  await page.getByLabel("Password", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

// The rail drawn beside the page, rather than its copy in the phone's menu.
const rail = (page: Page) => page.locator(".bc-admin-rail");
const HEADING = home("Robin");

test("signing in lands on Home, where an Admin sees what is left to set up", async ({ page }) => {
  await page.goto("/admin/sign-in");
  await signIn(page, ADMIN.username, ADMIN.password);
  await expect(page).toHaveURL("/admin/");
  await expect(page.getByRole("heading", { level: 1, name: HEADING })).toBeVisible();
  await expect(rail(page).getByRole("link", { name: "Home", exact: true })).toHaveAttribute("aria-current", "page");
  // The bar ends with the heading, as the drawing's does, where the tab says Home.
  await expect(page.getByRole("navigation", { name: "Breadcrumb" })).toHaveText(HEADING);
  await expect(page).toHaveTitle("Home · BillCycle");
  // Under Settings, which BillCycle this is; the business's name joins it once it has one, which no test gives.
  await expect(rail(page).locator(".bc-rail-foot p")).toHaveText(/^BillCycle \S+$/);
  // The colour mode is in the account menu, where admin has room for its three choices.
  await page.locator(".bc-acct").click();
  const colour = page.locator(".bc-acct-menu").getByRole("group", { name: "Colour" });
  await colour.getByRole("button", { name: "Dark" }).click();
  await expect(page.locator("html")).toHaveAttribute("data-bs-theme", "dark");

  await expect(page.getByRole("heading", { level: 2, name: "Set up BillCycle" })).toBeVisible();
  const step = (name: string) => page.locator(".list-group-item").filter({ hasText: name });
  // The setup gave an address to send from, and the server writes email to its log: mail is set up.
  await expect(step("Sending mail")).toContainText("From billing@example.com");
  await expect(step("Sending mail")).toContainText("Done");
  await expect(page.locator(".bc-kpi").first()).toContainText(/Outstanding\$[\d,]+\.\d\d/);

  await step("Your business").getByRole("link", { name: "Fill in" }).click();
  await expect(page).toHaveURL("/admin/settings/general");
});

test("a role that does not open a page is told so, where it asked, and can go home or sign out", async ({ page }) => {
  // Somebody on Staff, which opens neither settings nor records, with a password of their own.
  const admin = await request.newContext({ baseURL: ADDRESS });
  expect(
    (
      await admin.post("/api/v1/admin/sessions", { data: { username: ADMIN.username, password: ADMIN.password } })
    ).status(),
  ).toBe(201);
  const username = `staff-${test.info().project.name}-${test.info().workerIndex}-${test.info().retry}`;
  const added = await admin.post("/api/v1/admin/team", {
    data: { name: "Jamie Cole", username, email: `${username}@example.com`, role: "staff" },
  });
  expect(added.status()).toBe(201);
  const temporary = ((await added.json()) as { temporary_password: string }).temporary_password;
  await admin.dispose();
  const password = "harbor-quill-orbit-48";
  const first = await request.newContext({ baseURL: ADDRESS });
  expect((await first.post("/api/v1/admin/sessions", { data: { username, password: temporary } })).status()).toBe(201);
  expect((await first.put("/api/v1/admin/first-password", { data: { password } })).status()).toBe(200);
  await first.dispose();

  await page.goto("/admin/settings/team");
  await signIn(page, username, password);
  await expect(page.getByRole("heading", { level: 1, name: "You can't open this page" })).toBeVisible();
  await expect(page).toHaveURL("/admin/settings/team");
  await expect(page.getByText("You're signed in as Jamie Cole.")).toContainText("Staff can see customers");

  // Home opens for every role, without the setup list, which only somebody who may finish it sees.
  await page.getByRole("link", { name: "Go to the home page" }).click();
  await expect(page.getByRole("heading", { level: 1, name: home("Jamie") })).toBeVisible();
  await expect(page.getByRole("heading", { level: 2, name: "Set up BillCycle" })).toHaveCount(0);
  await expect(rail(page).getByRole("link", { name: "Settings" })).toHaveCount(0);

  await page.goto("/admin/emails");
  await expect(page.getByRole("heading", { level: 1, name: "You can't open this page" })).toBeVisible();
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page).toHaveURL("/admin/sign-in");
});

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

test("on a normal day, Home adds up the invoices and lists what needs somebody, each with its button", async ({
  page,
}) => {
  // An invoice dated 120 days ago on fifteen days' terms, so 105 days overdue, sent to an address that does not exist,
  // so its email fails. No other test leaves an invoice so far overdue, nor so many failures that this one is not
  // among the five Home lists. Another test moving the business's time zone across midnight meanwhile moves its today,
  // so the days are taken a day either side. The customer's name is no other test's: one with the same browser, worker
  // and try would be refused as a customer who has it already.
  const info = test.info();
  const name = `Linden Bakery ${info.project.name} ${info.workerIndex} ${info.retry}`;
  const address = `${name.replaceAll(" ", "-").toLowerCase()}@linden.invalid`;
  const api = await asAdmin();
  const added = await api.post("/api/v1/admin/customers", { data: { name, email: address } });
  expect(added.status()).toBe(201);
  const { slug } = (await added.json()) as { slug: string };
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const issued = new Date(`${today}T12:00:00Z`);
  issued.setUTCDate(issued.getUTCDate() - 120);
  const made = await api.post("/api/v1/admin/invoices", {
    data: {
      customer: slug,
      send_to: [address],
      title: "Menu boards",
      issued_on: issued.toISOString().slice(0, 10),
      terms_days: 15,
      due_on: "",
      note: "",
      terms_text: "",
      lines: [
        {
          kind: "item",
          product: "",
          description: "Menu boards",
          details: "",
          quantity: 1000,
          unit_price: 125_000,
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
    data: { to: [address], subject: "New invoice: Menu boards", message: "Here it is." },
  });
  expect(sent.status()).toBe(200);
  const { number } = (await sent.json()) as { number: string };
  // The outbox tries it straight away, and the server refuses it as a mail server would.
  let failure = 0;
  await expect
    .poll(async () => {
      const found = (await (
        await api.get(`/api/v1/admin/emails?status=failed&q=${encodeURIComponent(address)}`)
      ).json()) as { items: { id: number }[] };
      failure = found.items[0]?.id ?? 0;
      return failure;
    })
    .toBeGreaterThan(0);
  await api.dispose();

  await page.goto("/admin/sign-in");
  await signIn(page, ADMIN.username, ADMIN.password);
  await expect(page.getByRole("heading", { level: 1, name: "Hello, Robin" })).toBeVisible();
  await expect(page.locator(".bc-head .bc-sub")).toHaveText(/^\w+day, \w+ \d{1,2}, \d{4}$/);

  // The figures, each opening the list it counts: Overdue in red, as something is.
  const tile = (label: string) => page.locator(".bc-kpis > *").filter({ hasText: label });
  await expect(tile("Outstanding")).toHaveAttribute("href", "/admin/invoices");
  await expect(tile("Overdue")).toHaveAttribute("href", "/admin/invoices?status=overdue");
  await expect(tile("Overdue").locator(".bc-kpi")).toHaveClass(/danger/);
  await expect(tile("Overdue").locator(".sub")).toHaveText(/^\d+ invoices?, oldest \d+ days?$/);
  // Collected counts what the other tests' payments brought in, if any, on the server they share.
  await expect(tile("Collected, last 30 days")).toHaveAttribute("href", "/admin/payments");
  await expect(tile("Collected, last 30 days").locator(".sub")).toHaveText(/^(No payments|\d+ payments?)$/);
  await expect(page.getByRole("img", { name: /^Billed and collected by month, \d{4}$/ })).toBeVisible();
  // Recording a payment comes before writing an invoice, as drawn.
  const head = page.locator(".bc-head");
  await expect(head.getByRole("link", { name: "Record payment" })).toHaveAttribute("href", "/admin/payments/new");
  await expect(head.getByRole("link").last()).toHaveText("New invoice");
  await expect(page.getByRole("heading", { level: 2, name: "Outstanding by age" })).toBeVisible();

  // The rail counts the failure beside Emails.
  await expect(rail(page).locator('a[href="/admin/emails"] .bc-count')).toHaveAttribute("title", /^\d+ not delivered$/);

  // Needs attention: the invoice, with Open, and its email, with Fix.
  const attention = page
    .locator(".card")
    .filter({ has: page.getByRole("heading", { level: 2, name: /^Needs attention/ }) });
  const overdue = attention
    .locator(".list-group-item")
    .filter({ hasText: new RegExp(`${name} is 10[4-6] days overdue`) });
  await expect(overdue).toContainText(`${number} · $1,250.00 · no reminders sent`);
  const bounced = attention.locator(".list-group-item").filter({ hasText: address });
  await expect(bounced).toContainText("Invoice could not be delivered");
  await expect(bounced.getByRole("link", { name: "Fix" })).toHaveAttribute(
    "href",
    `/admin/emails?status=failed&email=${failure}`,
  );
  // The latest on Activity, for an Admin, who reads it.
  await expect(page.getByRole("heading", { level: 2, name: "Activity" })).toBeVisible();

  await overdue.getByRole("link", { name: "Open" }).click();
  await expect(page).toHaveURL(`/admin/invoices/${number}`);
  await page.goBack();
  await bounced.getByRole("link", { name: "Fix" }).click();
  await expect(page).toHaveURL(`/admin/emails?status=failed&email=${failure}`);
  await expect(page.locator(".bc-panel")).toContainText(address);
});
