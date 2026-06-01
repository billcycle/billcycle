// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { inbox, newEmail } from "./mail";
import { ADMIN, OWN_SERVERS } from "./server";
import { startWithAdmin, type Started } from "./start";

// Quotes through the real server: one written on New quote with a line billed once and one billed every month, which
// takes its number as it is first saved; found on the list and opened from there; copied into a new quote, which takes
// the next number; and deleted, which leaves its number unused. Then one sent: its link opened by the customer, which
// staff see as Viewed; read in the portal; and changed and sent again. Quotes are numbered by a count of their own, from
// the first, so each test has a server to itself, with its first Admin, on a port no other test running at once has.

let server: Started | undefined;

test.beforeEach(async () => {
  server = await startWithAdmin(OWN_SERVERS + test.info().parallelIndex);
});

test.afterEach(async () => {
  await server?.stop();
});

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

async function signIn(page: Page): Promise<void> {
  await page.goto(at("/admin"));
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Staff sign-in" })).toHaveCount(0);
}

const toast = (page: Page, text: string | RegExp) => page.locator(".toast").filter({ hasText: text });

// literally is text as a regular expression that matches it alone.
const literally = (text: string) => text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

// addDays is the day n days after day, both as YYYY-MM-DD, counted on the calendar alone.
function addDays(day: string, n: number): string {
  const [year, month, date] = day.split("-").map(Number);
  return new Date(Date.UTC(year!, month! - 1, date! + n)).toISOString().slice(0, 10);
}

// nextNumber is the number the next quote saved takes.
async function nextNumber(api: APIRequestContext): Promise<string> {
  const choices = await api.get("/api/v1/admin/quotes/choices");
  expect(choices.status()).toBe(200);
  return ((await choices.json()) as { next_number: string }).next_number;
}

test("a quote with lines billed once and every month is numbered as it is saved, listed, copied and deleted", async ({
  page,
}) => {
  const api = await staff();
  const added = await api.post("/api/v1/admin/customers", {
    data: { name: "Kestrel Law", email: `kestrel-${test.info().project.name}@quotes.example` },
  });
  expect(added.status()).toBe(201);
  const { slug } = (await added.json()) as { slug: string };
  const first = await nextNumber(api);
  expect(first).toMatch(/^QUO-\d{4}-0001$/);
  const year = first.split("-")[1];
  const second = `QUO-${year}-0002`;
  const title = "Website and hosting";

  // New quote, for the customer: a line billed once, typed on the line it starts with, and one billed every month.
  await signIn(page);
  await page.goto(at(`/admin/quotes/new?customer=${slug}`));
  await expect(page.getByText(`It takes the number ${first} when saved.`)).toBeVisible();
  await expect(page.getByRole("combobox", { name: "Customer", exact: true })).toHaveValue(slug);
  await page.getByRole("textbox", { name: "Title" }).fill(title);
  const items = page.getByRole("textbox", { name: "Item" });
  const rates = page.getByRole("textbox", { name: "Rate" });
  const billed = page.getByRole("combobox", { name: "Billed" });
  await expect(items).toHaveCount(1);
  await items.first().fill("Website build");
  await rates.first().fill("3600");
  await page.getByRole("button", { name: "Add a line" }).click();
  await page.getByRole("button", { name: "Blank line" }).click();
  await expect(items).toHaveCount(2);
  await items.nth(1).fill("Hosting");
  await rates.nth(1).fill("150");
  await billed.nth(1).selectOption({ label: "Every month" });
  const totals = page.locator(".bc-admin-totals");
  await expect(totals).toContainText("One-time total$3,600.00");
  await expect(totals).toContainText("Then every month$150.00");

  // Saved, it takes its number, and is a draft at an address of its own.
  await page.getByRole("button", { name: "Save draft" }).click();
  await expect(toast(page, "Draft saved.")).toBeVisible();
  await expect(page).toHaveURL(at(`/admin/quotes/${first}/edit`));
  await expect(page.getByRole("heading", { level: 1, name: first })).toBeVisible();
  await expect(page.locator(".bc-head .bc-sub")).toHaveText(`Kestrel Law · ${title}`);

  // On the list, with what it comes to once and every month, and opened from there.
  await page
    .locator(".bc-admin-rail")
    .getByRole("link", { name: /^Quotes/ })
    .click();
  await expect(page.getByRole("heading", { level: 1, name: "Quotes" })).toBeVisible();
  const row = page.locator("tbody tr").filter({ hasText: first });
  await expect(row).toContainText(title);
  await expect(row).toContainText("Kestrel Law");
  await expect(row).toContainText("$3,600.00");
  await expect(row).toContainText("$150.00");
  await expect(row).toContainText("Draft");
  await row.getByRole("link", { name: first }).click();
  await expect(page).toHaveURL(at(`/admin/quotes/${first}/edit`));
  await expect(items).toHaveCount(2);

  // Copied into a new quote, which is filled in from it and takes the next number when it is saved.
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("link", { name: "Copy into a new quote" }).click();
  await expect(page).toHaveURL(at(`/admin/quotes/new?from=${first}`));
  await expect(page.getByText(`It takes the number ${second} when saved.`)).toBeVisible();
  await expect(page.getByRole("textbox", { name: "Title" })).toHaveValue(title);
  await expect(items).toHaveCount(2);
  await expect(items.nth(0)).toHaveValue("Website build");
  await expect(items.nth(1)).toHaveValue("Hosting");
  await expect(billed.nth(1)).toHaveValue("true");
  await expect(totals).toContainText("Then every month$150.00");
  await page.getByRole("button", { name: "Save draft" }).click();
  // The first save's word may still be showing beside this one's.
  await expect(toast(page, "Draft saved.").last()).toBeVisible();
  await expect(page).toHaveURL(at(`/admin/quotes/${second}/edit`));

  // The first deleted, after its number is asked about: the list has the copy alone, and the first's number is not
  // given again.
  await page.goto(at(`/admin/quotes/${first}/edit`));
  await expect(items).toHaveCount(2);
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Delete draft" }).click();
  const confirm = page.locator(".modal.show");
  await expect(confirm.getByRole("heading", { name: `Delete ${first}?` })).toBeVisible();
  await confirm.getByRole("button", { name: "Delete draft" }).click();
  await expect(toast(page, `Deleted ${first}.`)).toBeVisible();
  await expect(page).toHaveURL(at("/admin/quotes"));
  await expect(page.locator("tbody tr").filter({ hasText: second })).toHaveCount(1);
  await expect(page.locator("tbody tr").filter({ hasText: first })).toHaveCount(0);
  expect(await nextNumber(api)).toBe(`QUO-${year}-0003`);
  expect((await api.get(`/api/v1/admin/quotes/${first}`)).status()).toBe(404);
  await api.dispose();
});

test("a quote is sent, its link opened, read in the portal, changed and sent again", async ({ page, browser }) => {
  const api = await staff();
  const customer = "Harbor & Pine Dental";
  const contact = "Dana Whitlock";
  const email = `dana-${test.info().project.name}@quotes.example`;
  const added = await api.post("/api/v1/admin/customers", { data: { name: customer, contact, email } });
  expect(added.status()).toBe(201);
  const { slug } = (await added.json()) as { slug: string };
  const { today, days } = (await (await api.get("/api/v1/admin/quotes/choices")).json()) as {
    today: string;
    days: number;
  };
  const title = "Second office";
  const line = { kind: "item", product: "", details: "", quantity: 1000, taxable: false };
  const made = await api.post("/api/v1/admin/quotes", {
    data: {
      customer: slug,
      send_to: [email],
      title,
      issued_on: today,
      valid_until: addDays(today, days),
      note: "",
      prepared_by: 0,
      lines: [
        { ...line, description: "Network setup", unit_price: 680_000, discount_percent: 0, discount_amount: 0 },
        {
          ...line,
          description: "Managed IT",
          unit_price: 39_000,
          discount_percent: 0,
          discount_amount: 0,
          monthly: true,
        },
      ],
    },
  });
  expect(made.status()).toBe(201);
  const { number } = (await made.json()) as { number: string };

  // Sent from the editor, to the address it is for, after which it has a page of its own.
  await signIn(page);
  await page.goto(at(`/admin/quotes/${number}/edit`));
  await page.locator(".bc-head").getByRole("button", { name: "Send", exact: true }).click();
  const sending = page.getByRole("dialog", { name: `Send ${number}` });
  await expect(sending.getByRole("textbox", { name: "Subject" })).toHaveValue(`Quote: ${title}`);
  await expect(sending.getByRole("button", { name: "Send quote" })).toBeEnabled();
  await sending.getByRole("button", { name: "Send quote" }).click();
  await expect(toast(page, `Sent ${number} to ${email}.`)).toBeVisible();
  await expect(page).toHaveURL(at(`/admin/quotes/${number}`));
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(`${number}Pending`);
  const stands = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Where it stands" }) });
  await expect(stands).toContainText(`Sent to ${email} by ${ADMIN.name}; not viewed yet`);
  const summary = page.locator(".card").filter({ hasText: "One-time total" });
  await expect(summary.locator(".bc-figure")).toHaveText("$6,800.00");
  await expect(summary).toContainText("then $390.00 a month");
  await expect(summary.locator(".bc-code")).toContainText("/q/");

  // The customer's email, with the link that opens the quote.
  const received = await newEmail(email, 0, server!.log);
  expect(received.subject).toBe(`Quote: ${title}`);
  expect(received.text).toContain(`Here is our quote ${number}, for ${title}.`);
  const link = new RegExp(`${literally(server!.address)}/q/[A-Za-z0-9_-]+`).exec(received.text)?.[0];
  expect(link, `a link in the email to ${email}:\n${received.text}`).toBeTruthy();

  // Opened by the customer, who has not signed in: the quote as it was sent, which staff then see they viewed.
  const visitor = await browser.newContext({ locale: "en-US" });
  const theirs = await visitor.newPage();
  await theirs.goto(link!);
  await expect(theirs.getByText("Opened from your email link")).toBeVisible();
  await expect(theirs).toHaveTitle(new RegExp(`Quote ${number}`));
  const box = theirs.locator(".card").filter({ hasText: "One-time total" });
  await expect(box.locator(".bc-figure")).toHaveText("$6,800.00");
  await expect(box).toContainText("then $390.00 a month");
  await expect(box).toContainText("This link opens this quote only.");
  await expect(theirs.getByRole("article", { name: `Quote ${number}` })).toContainText("Network setup");
  await page.reload();
  await expect(stands).toContainText(`Viewed by ${contact}`);
  await expect(stands).not.toContainText("not viewed yet");

  // Read in the portal, signed in with a link emailed to the contact: Quotes counts it and lists it as waiting.
  const signIns = () => inbox(email, server!.log).filter((m) => m.subject === "Sign-in link");
  const portal = await request.newContext({ baseURL: server!.address });
  expect((await portal.post("/api/v1/portal/sign-in-links", { data: { email } })).status()).toBe(200);
  await portal.dispose();
  await expect.poll(() => signIns().length, { message: `a sign-in link to ${email}`, timeout: 15_000 }).toBe(1);
  const signInLink = new RegExp(`${literally(server!.address)}/sign-in/link#[A-Za-z0-9_-]+`).exec(
    signIns()[0]!.text,
  )?.[0];
  expect(signInLink, `a sign-in link in:\n${signIns()[0]!.text}`).toBeTruthy();
  await theirs.goto(signInLink!);
  await expect(theirs).toHaveURL(at("/"));
  const quotes = theirs.locator('nav[aria-label="Your account"]').getByRole("link", { name: /^Quotes/ });
  await expect(quotes.locator(".badge")).toContainText("1");
  await quotes.click();
  const waiting = theirs.locator(".card").filter({ has: theirs.getByRole("heading", { name: /^Waiting for you/ }) });
  await expect(waiting).toContainText(title);
  await waiting.getByRole("link", { name: `Review ${number}` }).click();
  await expect(theirs).toHaveURL(at(`/quotes/${number}`));
  await expect(theirs.getByRole("heading", { level: 1 })).toHaveText(`${number}Pending`);
  await expect(theirs.locator(".bc-figure-plain")).toHaveText("$6,800.00");
  await expect(theirs.locator(".bc-row-line")).toContainText("Valid until");

  // Changed and sent again, from Edit and resend, under the same number.
  await page.getByRole("button", { name: "Edit and resend" }).click();
  await expect(page).toHaveURL(at(`/admin/quotes/${number}/edit`));
  const rates = page.getByRole("textbox", { name: "Rate" });
  await expect(rates).toHaveCount(2);
  await rates.first().fill("7200");
  await expect(page.locator(".bc-admin-totals")).toContainText("One-time total$7,200.00");
  await page.locator(".bc-head").getByRole("button", { name: "Send", exact: true }).click();
  const again = page.getByRole("dialog", { name: `Send ${number}` });
  await expect(again.getByRole("button", { name: "Send quote" })).toBeEnabled();
  await again.getByRole("button", { name: "Send quote" }).click();
  await expect(toast(page, `Sent ${number} to ${email}.`).last()).toBeVisible();
  await expect(page).toHaveURL(at(`/admin/quotes/${number}`));
  await expect(summary.locator(".bc-figure")).toHaveText("$7,200.00");
  await expect(stands).toContainText(`Sent again to ${email} by ${ADMIN.name}; not viewed yet`);
  // Each email carries a link of its own, and the link sent first opens the quote as it was sent last.
  const resent = await newEmail(email, 2, server!.log);
  expect(resent.subject).toBe(`Quote: ${title}`);
  expect(resent.text).toContain("$7,200.00");
  expect(resent.text).toMatch(new RegExp(`${literally(server!.address)}/q/[A-Za-z0-9_-]+`));
  await theirs.goto(link!);
  await expect(theirs.locator(".card").filter({ hasText: "One-time total" }).locator(".bc-figure")).toHaveText(
    "$7,200.00",
  );
  await visitor.close();
  await api.dispose();
});
