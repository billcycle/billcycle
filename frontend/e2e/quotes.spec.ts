// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { inbox, newEmail } from "./mail";
import { ADMIN, OWN_SERVERS } from "./server";
import { openSignInLink } from "./signin";
import { startWithAdmin, type Started } from "./start";

// Quotes through the real server: one written on New quote with a line billed once and one billed every month, which
// takes its number as it is first saved; found on the list and opened from there; copied into a new quote, which takes
// the next number; and deleted, which leaves its number unused. Then one sent: its link opened by the customer, which
// staff see as Viewed; read in the portal; and changed and sent again. Then two approved by staff for their customer: one
// whose deposit invoice is emailed at once and whose monthly part grows a subscription the customer has, and one whose
// monthly part starts a subscription of its own. Then one approved by its customer from its link, with their name typed,
// whose signed copy reaches them and whose approval reaches staff, and one declined in the portal with a reason. Then,
// after approval: the rest of one asking a deposit invoiced less the deposit; and one whose setup is billed with the
// first invoice of the subscription it starts, whose start is moved, which the customer's portal says is coming, and
// which the subscription's first run bills. Quotes are numbered by a count of their own, from the first, so each test
// has a server to itself, with its first Admin, on a port no other test running at once has.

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
  await openSignInLink(theirs, signInLink!);
  await expect(theirs).toHaveURL(at("/"));
  const quotes = theirs.locator('nav[aria-label="Your account"]').getByRole("link", { name: /^Quotes/ });
  await expect(quotes.locator(".badge")).toContainText("1");
  await quotes.click();
  const waiting = theirs.locator(".card").filter({ has: theirs.getByRole("heading", { name: /^Waiting for you/ }) });
  await expect(waiting).toContainText(title);
  await waiting.getByRole("link", { name: `Review and approve ${number}` }).click();
  await expect(theirs).toHaveURL(at(`/quotes/${number}`));
  await expect(theirs.getByRole("heading", { level: 1 })).toHaveText(`${number}Pending`);
  await expect(theirs.locator(".bc-figure-plain")).toHaveText("$6,800.00");
  await expect(theirs.locator(".bc-row-line").filter({ hasText: "Valid until" })).toBeVisible();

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

// firstOfNextMonth is the first day of the month after day's, both as YYYY-MM-DD.
function firstOfNextMonth(day: string): string {
  const [year, month] = day.split("-").map(Number);
  return new Date(Date.UTC(year!, month!, 1)).toISOString().slice(0, 10);
}

test("a quote approved for its customer emails its deposit invoice and grows a subscription; another starts one", async ({
  page,
}) => {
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
  const subscribed = await api.post("/api/v1/admin/subscriptions", {
    data: {
      customer: slug,
      name: "Website care",
      lines: [{ description: "Website care, {month} {year}", quantity: 1000, unit_price: 95_000 }],
      every_count: 1,
      every_unit: "months",
      on_day: 1,
      starts_on: firstOfNextMonth(today),
      terms_days: 15,
      ends: "never",
      send_itself: true,
    },
  });
  expect(subscribed.status()).toBe(201);
  const { id: subscription } = (await subscribed.json()) as { id: number };

  // quote saves a quote for the customer, a line billed once and a line billed every month, with what approving it
  // does with each; and sends it, as only a quote waiting on its customer can be approved.
  const line = { kind: "item", product: "", details: "", quantity: 1000, taxable: false };
  const priced = { discount_percent: 0, discount_amount: 0 };
  async function quote(
    title: string,
    once: [string, number],
    monthly: [string, number],
    approving: Record<string, unknown>,
  ): Promise<string> {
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
          { ...line, ...priced, description: once[0], unit_price: once[1] },
          { ...line, ...priced, description: monthly[0], unit_price: monthly[1], monthly: true },
        ],
        ...approving,
      },
    });
    expect(made.status()).toBe(201);
    const { number } = (await made.json()) as { number: string };
    const sent = await api.post(`/api/v1/admin/quotes/${number}/send`, {
      data: { to: [email], subject: `Quote: ${title}`, message: "Here is our quote.", attach_pdf: false },
    });
    expect(sent.status()).toBe(200);
    return number;
  }
  const grows = await quote("Second office", ["Network setup", 680_000], ["Managed IT", 39_000], {
    one_time_as: "deposit",
    deposit_percent: 25,
    monthly_as: "add",
    subscription,
  });

  // Approved for them by phone, from its page, in a window that says what approving it starts.
  await signIn(page);
  await page.goto(at(`/admin/quotes/${grows}`));
  await page.getByRole("button", { name: "Approve for them" }).click();
  const approving = page.getByRole("dialog", { name: `Approve for ${customer}` });
  await expect(approving.getByRole("textbox", { name: "Approved by" })).toHaveValue(contact);
  const starts = approving.locator('[data-test="starts"] .bc-row-line');
  await expect(starts).toHaveCount(2);
  await expect(starts.first()).toContainText("Deposit invoice, sent now");
  await expect(starts.first()).toContainText("$1,700.00");
  await expect(starts.last()).toContainText("Added to Website care");
  await expect(starts.last()).toContainText("$390.00 a month");
  await approving.getByRole("combobox", { name: "How" }).selectOption({ label: "By phone" });
  await approving.getByRole("button", { name: "Mark approved" }).click();
  await expect(toast(page, `${grows} is approved.`)).toBeVisible();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(`${grows}Approved`);
  const approved = page.locator(".alert-success");
  await expect(approved).toContainText(`Approved by ${contact} on`);
  await expect(approved).toContainText(`by phone, recorded by ${ADMIN.name}. It started what is listed on the right.`);
  await expect(page.locator('[data-test="approval"]')).toContainText("By phone");
  await expect(page.getByRole("heading", { name: "Where it stands" })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Approve for them" })).toHaveCount(0);

  // What it started: the deposit invoice, sent, and the subscription, grown by the monthly part.
  const read = (await (await api.get(`/api/v1/admin/quotes/${grows}`)).json()) as {
    started: { invoices: { number: string }[] };
  };
  const deposit = read.started.invoices[0]!.number;
  const started = page.locator('[data-test="started"]');
  const invoice = started.getByRole("link", { name: new RegExp(`^Deposit invoice ${literally(deposit)}`) });
  await expect(invoice).toContainText("$1,700.00, due on receipt");
  await expect(invoice.locator(".bc-badge")).toHaveText("Due");
  const grown = started.getByRole("link", { name: /^Subscription: Website care/ });
  await expect(grown).toContainText("$390.00 a month added to it");

  // The deposit invoice is emailed as the approval is recorded, not at the scheduled sends' next look a minute on.
  const invoiced = () => inbox(email, server!.log).filter((m) => m.text.includes(`Invoice: ${deposit}`));
  await expect.poll(() => invoiced().length, { message: `${deposit} emailed to ${email}`, timeout: 15_000 }).toBe(1);
  expect(invoiced()[0]!.subject).toBe("New invoice: Second office, deposit");
  expect(invoiced()[0]!.text).toContain("Amount: $1,700.00");

  await grown.click();
  await expect(page).toHaveURL(at(`/admin/subscriptions/${subscription}`));
  await expect(page.locator("main")).toContainText("$1,340.00 a month");
  await expect(page.locator("main")).toContainText("from $950.00 to $1,340.00 a month");

  // Another, whose one-time part is invoiced in full and whose monthly part starts a subscription of its own, which
  // says on its page which approval made it.
  const own = await quote("Phones", ["Phone system", 60_000], ["Phone support", 7_900], {
    one_time_as: "invoice",
    monthly_as: "own",
  });
  await page.goto(at(`/admin/quotes/${own}`));
  await page.getByRole("button", { name: "Approve for them" }).click();
  const again = page.getByRole("dialog", { name: `Approve for ${customer}` });
  const startsAgain = again.locator('[data-test="starts"] .bc-row-line');
  await expect(startsAgain).toHaveCount(2);
  await expect(startsAgain.first()).toContainText("Invoice, sent now");
  await expect(startsAgain.first()).toContainText("$600.00");
  await expect(startsAgain.last()).toContainText("A subscription of its own");
  await expect(startsAgain.last()).toContainText("$79.00 a month");
  await again.getByRole("button", { name: "Mark approved" }).click();
  await expect(toast(page, `${own} is approved.`)).toBeVisible();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(`${own}Approved`);
  await expect(started.getByRole("link", { name: /^Invoice / })).toContainText("$600.00, due");
  const made = started.getByRole("link", { name: /^Subscription: / });
  await expect(made).toContainText("$79.00 a month from");
  await expect(made.locator(".bc-badge")).toHaveText("Scheduled");
  await made.click();
  await expect(page).toHaveURL(new RegExp(`${literally(at("/admin/subscriptions/"))}\\d+$`));
  await expect(page.locator("main")).toContainText(`Made when ${contact} approved ${own} on`);
  await expect(page.locator("main")).toContainText("$79.00 a month");
  await api.dispose();
});

test("a quote approved from its link emails the signed copy and tells staff; another is declined in the portal", async ({
  page,
  browser,
}) => {
  const api = await staff();
  const customer = "Maple Street Yoga";
  const contact = "Hannah Lee";
  const email = `hannah-${test.info().project.name}@quotes.example`;
  const added = await api.post("/api/v1/admin/customers", { data: { name: customer, contact, email } });
  expect(added.status()).toBe(201);
  const { slug } = (await added.json()) as { slug: string };
  const { today, days } = (await (await api.get("/api/v1/admin/quotes/choices")).json()) as {
    today: string;
    days: number;
  };
  const line = { kind: "item", product: "", details: "", quantity: 1000, taxable: false, discount_percent: 0 };
  // quote makes a quote of one line billed once and one billed every month, asking for the signed copy, and sends it to
  // the contact, without its PDF.
  async function quote(title: string): Promise<string> {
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
          { ...line, description: "Website setup", unit_price: 60_000, discount_amount: 0 },
          { ...line, description: "Website care", unit_price: 7_900, discount_amount: 0, monthly: true },
        ],
        one_time_as: "invoice",
        monthly_as: "own",
        signed_copy: true,
      },
    });
    expect(made.status()).toBe(201);
    const { number } = (await made.json()) as { number: string };
    const sent = await api.post(`/api/v1/admin/quotes/${number}/send`, {
      data: { to: [email], subject: `Quote: ${title}`, message: "Here is our quote.", attach_pdf: false },
    });
    expect(sent.status()).toBe(200);
    return number;
  }
  const titled = (subject: string) => inbox(email, server!.log).filter((m) => m.subject === subject);
  const told = (subject: string) => inbox(ADMIN.email, server!.log).filter((m) => m.subject === subject);

  // Approved from the emailed link, by whoever holds it, with their name typed and the terms ticked.
  const approving = await quote("Website care and setup");
  await expect
    .poll(() => titled("Quote: Website care and setup").length, { message: `the quote to ${email}`, timeout: 15_000 })
    .toBe(1);
  const link = new RegExp(`${literally(server!.address)}/q/[A-Za-z0-9_-]+`).exec(
    titled("Quote: Website care and setup")[0]!.text,
  )?.[0];
  expect(link, "a link in the quote's email").toBeTruthy();
  const visitor = await browser.newContext({ locale: "en-US" });
  const theirs = await visitor.newPage();
  await theirs.goto(link!);
  await theirs.getByRole("button", { name: "Approve", exact: true }).click();
  await expect(theirs.getByRole("region", { name: "Terms" })).toBeVisible();
  await theirs.getByRole("textbox", { name: "Your full name" }).fill(contact);
  await theirs.getByLabel("I approve this quote and accept the terms").check();
  await theirs.getByRole("button", { name: "Approve quote" }).click();
  // The box then says so, in place of a toast.
  await expect(theirs.getByText("Approved. Thank you.")).toBeVisible();
  // The server's business has no name, so it is staff who are told.
  await expect(theirs.getByText(new RegExp(`${contact} approved it on .+\\. Staff have been told\\.`))).toBeVisible();

  // The signed copy reaches the contact, the quote's PDF attached, and staff are told who signed it.
  await expect
    .poll(() => titled("Quote approved: Website care and setup").length, {
      message: `the signed copy to ${email}`,
      timeout: 15_000,
    })
    .toBe(1);
  const copy = titled("Quote approved: Website care and setup")[0]!;
  expect(copy.text).toContain(`Quote ${approving}, for Website care and setup, was approved from the emailed link.`);
  expect(copy.text).toContain(`Signed as: “${contact}”`);
  expect(copy.attachments).toHaveLength(1);
  expect(copy.attachments[0]).toMatch(/\.pdf$/);
  await expect
    .poll(() => told(`${customer} approved ${approving}`).length, { message: "staff told", timeout: 15_000 })
    .toBe(1);
  const notified = told(`${customer} approved ${approving}`)[0]!;
  expect(notified.text).toContain(`${contact} approved it from the emailed link on`);
  expect(notified.text).toContain(`signing it as “${contact}”`);

  // Staff's page of it says how it was approved, and opens the signed copy.
  await signIn(page);
  await page.goto(at(`/admin/quotes/${approving}`));
  await expect(page.locator(".alert-success")).toContainText(`Approved by ${contact} on`);
  await expect(page.locator(".alert-success")).toContainText("from the emailed link");
  const approval = page.locator('[data-test="approval"]');
  await expect(approval).toContainText("Kept with the quote, and printed on the signed copy");
  await expect(approval).toContainText(`“${contact}”`);
  const signedCopy = page.getByRole("button", { name: "Signed copy" });
  await expect(signedCopy).toHaveAttribute("href", `/api/v1/admin/quotes/${approving}/pdf`);
  const pdf = await api.get(`/api/v1/admin/quotes/${approving}/pdf`);
  expect(pdf.status()).toBe(200);
  expect(pdf.headers()["content-type"]).toBe("application/pdf");

  // Another, declined in the portal with a reason, signed in with a link emailed to the contact.
  const declining = await quote("Yoga studio photos");
  const signIns = () => titled("Sign-in link");
  const portal = await request.newContext({ baseURL: server!.address });
  expect((await portal.post("/api/v1/portal/sign-in-links", { data: { email } })).status()).toBe(200);
  await portal.dispose();
  await expect.poll(() => signIns().length, { message: `a sign-in link to ${email}`, timeout: 15_000 }).toBe(1);
  const signInLink = new RegExp(`${literally(server!.address)}/sign-in/link#[A-Za-z0-9_-]+`).exec(
    signIns()[0]!.text,
  )?.[0];
  expect(signInLink, "a sign-in link").toBeTruthy();
  await openSignInLink(theirs, signInLink!);
  await expect(theirs).toHaveURL(at("/"));
  await theirs.goto(at(`/quotes/${declining}`));
  await theirs.getByRole("button", { name: "Decline", exact: true }).click();
  const asked = theirs.getByRole("dialog", { name: `Decline ${declining}?` });
  await asked.getByRole("textbox", { name: /Why are you declining it/ }).fill("The timing is wrong this year.");
  await asked.getByRole("button", { name: "Decline quote" }).click();
  await expect(
    toast(theirs, new RegExp(`${literally(declining)} is declined\\. Staff have been told\\.`)),
  ).toBeVisible();
  // Declining goes back to Quotes, where it is among the earlier quotes; its page keeps the reason given.
  await expect(theirs).toHaveURL(at("/quotes"));
  await expect(theirs.getByText("No quotes waiting for you.")).toBeVisible();
  await theirs.getByRole("link", { name: declining }).click();
  await expect(theirs.getByRole("heading", { level: 1 })).toHaveText(`${declining}Declined`);
  await expect(theirs.getByText("“The timing is wrong this year.”")).toBeVisible();

  // Staff are told why, and no signed copy goes out for it.
  await expect
    .poll(() => told(`${customer} declined ${declining}`).length, { message: "staff told", timeout: 15_000 })
    .toBe(1);
  const notice = told(`${customer} declined ${declining}`)[0]!;
  expect(notice.text).toContain(`${contact} declined it in the portal on`);
  expect(notice.text).toContain("Their reason: “The timing is wrong this year.”");
  expect(titled("Quote approved: Yoga studio photos")).toHaveLength(0);
  await page.goto(at(`/admin/quotes/${declining}`));
  await expect(page.locator('[data-test="decline"]')).toContainText("The timing is wrong this year.");
  await visitor.close();
  await api.dispose();
});

// The pages' ways of writing a day: Jan 1, 2027 in short, January 1, 2027 in full, and its month alone, as January.
const shortDay = (day: string) =>
  new Date(`${day}T00:00:00Z`).toLocaleDateString("en-US", {
    month: "short",
    day: "numeric",
    year: "numeric",
    timeZone: "UTC",
  });
const fullDay = (day: string) =>
  new Date(`${day}T00:00:00Z`).toLocaleDateString("en-US", {
    month: "long",
    day: "numeric",
    year: "numeric",
    timeZone: "UTC",
  });
const monthOf = (day: string) =>
  new Date(`${day}T00:00:00Z`).toLocaleDateString("en-US", { month: "long", timeZone: "UTC" });

test("the rest of an approved quote is invoiced less its deposit; another's setup waits for its subscription's first run", async ({
  page,
  browser,
}) => {
  const api = await staff();
  const { today, days } = (await (await api.get("/api/v1/admin/quotes/choices")).json()) as {
    today: string;
    days: number;
  };
  // customer adds one, with the address their email goes to.
  async function customer(name: string, contact: string, email: string): Promise<string> {
    const added = await api.post("/api/v1/admin/customers", { data: { name, contact, email } });
    expect(added.status()).toBe(201);
    return ((await added.json()) as { slug: string }).slug;
  }
  // sent saves and sends a quote of the lines given, [description, price, monthly], with what approving it does with
  // each part; approve approves it for its customer, by phone, today.
  const line = { kind: "item", product: "", details: "", quantity: 1000, taxable: false };
  async function sent(
    slug: string,
    email: string,
    title: string,
    lines: [string, number, boolean][],
    approving: Record<string, unknown>,
  ): Promise<string> {
    const made = await api.post("/api/v1/admin/quotes", {
      data: {
        customer: slug,
        send_to: [email],
        title,
        issued_on: today,
        valid_until: addDays(today, days),
        note: "",
        prepared_by: 0,
        lines: lines.map(([description, unit_price, monthly]) => ({
          ...line,
          description,
          unit_price,
          monthly,
          discount_percent: 0,
          discount_amount: 0,
        })),
        ...approving,
      },
    });
    expect(made.status()).toBe(201);
    const { number } = (await made.json()) as { number: string };
    const mailed = await api.post(`/api/v1/admin/quotes/${number}/send`, {
      data: { to: [email], subject: `Quote: ${title}`, message: "Here is our quote.", attach_pdf: false },
    });
    expect(mailed.status()).toBe(200);
    return number;
  }
  async function approve(number: string, by: string): Promise<void> {
    const yes = await api.post(`/api/v1/admin/quotes/${number}/approve`, {
      data: { by, how: "phone", on: today, version: 1 },
    });
    expect(yes.status()).toBe(200);
  }
  await signIn(page);
  const started = page.locator('[data-test="started"]');

  // Harbor's quote asks a quarter as a deposit, sent as it is approved. Invoice the rest, on its page, drafts what is
  // left and opens the draft, whose totals take the deposit off, naming its invoice.
  const harbor = `dana-${test.info().project.name}@quotes.example`;
  const network = await sent(
    await customer("Harbor & Pine Dental", "Dana Whitlock", harbor),
    harbor,
    "Second office",
    [["Network setup", 680_000, false]],
    { one_time_as: "deposit", deposit_percent: 25, monthly_as: "own" },
  );
  await approve(network, "Dana Whitlock");
  const read = (await (await api.get(`/api/v1/admin/quotes/${network}`)).json()) as {
    started: { invoices: { number: string; part: string }[] };
  };
  const deposit = read.started.invoices.find((i) => i.part === "deposit")!.number;
  await page.goto(at(`/admin/quotes/${network}`));
  await page.getByRole("button", { name: "Invoice the rest" }).click();
  await expect(toast(page, "The rest is drafted, less the deposit. Send it when the work is done.")).toBeVisible();
  await expect(page).toHaveURL(new RegExp(`${literally(at("/admin/invoices/drafts/"))}\\d+$`));
  const taken = page.locator('[data-test="deposit"]');
  await expect(taken).toContainText(`Deposit, ${deposit}`);
  await expect(taken).toContainText("$1,700.00");
  await expect(page.locator("main")).toContainText("$5,100.00");
  await page.goto(at(`/admin/quotes/${network}`));
  const rest = started.getByRole("link", { name: /^Invoice\b/ });
  await expect(rest).toContainText("$5,100.00, a draft to send when the work is done");
  await expect(rest.locator(".bc-badge")).toHaveText("Draft");
  await expect(page.getByRole("button", { name: "Invoice the rest" })).toHaveCount(0);

  // Maple's quote bills its setup with the first invoice of the subscription it starts, on the first 1st after
  // approval. Its page says so; Move the start, under More, puts it off a month, setup and all.
  const maple = `hannah-${test.info().project.name}@quotes.example`;
  const mapleSlug = await customer("Maple Street Yoga", "Hannah Lee", maple);
  const care = await sent(
    mapleSlug,
    maple,
    "Website care and setup",
    [
      ["Website setup", 60_000, false],
      ["Website care", 7_900, true],
    ],
    { one_time_as: "subscription", monthly_as: "own" },
  );
  // The editor offers the fourth choice for what it bills once, chosen.
  await page.goto(at(`/admin/quotes/${care}/edit`));
  await expect(page.getByRole("radio", { name: "Bill it with the subscription's first invoice" })).toBeChecked();
  await approve(care, "Hannah Lee");
  const first = firstOfNextMonth(today);
  const second = firstOfNextMonth(first);
  await page.goto(at(`/admin/quotes/${care}`));
  const setup = started.getByRole("link", { name: /^Website setup/ });
  await expect(setup).toContainText(`On the first invoice, ${shortDay(first)}, with ${monthOf(first)}'s $79.00`);
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Move the start" }).click();
  const moving = page.getByRole("dialog", { name: `Move the start of ${care}` });
  await expect(moving.getByRole("combobox", { name: "Start with the run on" })).toHaveValue(second);
  await moving.getByRole("button", { name: "Move the start" }).click();
  await expect(toast(page, `${care} now starts with the run on ${shortDay(second)}.`)).toBeVisible();
  await expect(setup).toContainText(`On the first invoice, ${shortDay(second)}, with ${monthOf(second)}'s $79.00`);
  const subscription = Number(
    /\/(\d+)$/.exec((await started.getByRole("link", { name: /^Subscription: / }).getAttribute("href"))!)![1],
  );

  // Hannah, signed in to the portal with a link emailed to her, is told when the first invoice comes and what it
  // bills, with the setup from her quote, and is offered autopay for it.
  const signIns = () => inbox(maple, server!.log).filter((m) => m.subject === "Sign-in link");
  expect((await api.post("/api/v1/portal/sign-in-links", { data: { email: maple } })).status()).toBe(200);
  await expect.poll(() => signIns().length, { message: `a sign-in link to ${maple}`, timeout: 15_000 }).toBe(1);
  const signInLink = new RegExp(`${literally(server!.address)}/sign-in/link#[A-Za-z0-9_-]+`).exec(
    signIns()[0]!.text,
  )?.[0];
  expect(signInLink, "a sign-in link").toBeTruthy();
  const visitor = await browser.newContext({ locale: "en-US" });
  const theirs = await visitor.newPage();
  await openSignInLink(theirs, signInLink!);
  await expect(theirs).toHaveURL(at("/"));
  const coming = theirs.locator('[data-test="first-invoice"]');
  await expect(coming.getByRole("heading", { name: `Your first invoice comes on ${fullDay(second)}` })).toBeVisible();
  await expect(coming).toContainText(
    `Website care, $79.00 a month, and the $600.00 setup from the quote you approved on ${shortDay(today).replace(/, \d{4}$/, "")}.`,
  );
  await expect(coming.locator('[data-test="step-autopay"]')).toContainText(
    `Website care, $79.00 a month from ${fullDay(second)}.`,
  );
  await expect(theirs.locator('[data-test="quotes"]')).toContainText("Website care and setup");
  await theirs.goto(at("/invoices"));
  await expect(theirs.locator("main")).toContainText(
    `Your first invoice comes on ${fullDay(second)}: $679.00, for Website care and the setup from your quote.`,
  );
  await theirs.getByRole("link", { name: "Pay it automatically" }).click();
  await expect(theirs).toHaveURL(at(`/subscriptions/${subscription}?autopay=on`));
  const turning = theirs.getByRole("dialog", { name: "Pay Website care automatically" });
  await expect(turning).toContainText(
    "starting with the first: $679.00, with the setup from the quote. After that, $79.00 a month.",
  );
  await turning.getByRole("button", { name: "Cancel" }).click();
  await expect(turning).toBeHidden();
  await expect(theirs.locator('[data-test="next"]')).toContainText("Website setup, from the quote");
  await expect(theirs.locator('[data-test="whats-in"]')).toContainText(
    `From quote ${care}, approved by Hannah Lee on ${fullDay(today)}.`,
  );
  await visitor.close();

  // The work starts early after all: the subscription's editor starts it today, keeping the setup, and the morning's
  // run, made now through the development route, bills both on the first invoice, which the quote lists.
  await page.goto(at(`/admin/subscriptions/${subscription}/edit`));
  await page.getByLabel("Starts", { exact: true }).fill(today);
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page).toHaveURL(at(`/admin/subscriptions/${subscription}`));
  expect((await api.post("/api/v1/admin/dev/subscriptions/runs")).status()).toBe(200);
  let number = "";
  await expect
    .poll(async () => {
      const sub = (await (await api.get(`/api/v1/admin/subscriptions/${subscription}`)).json()) as {
        invoices: { number: string | null }[];
      };
      number = sub.invoices[0]?.number ?? "";
      return number;
    })
    .toBeTruthy();
  const billed = (await (await api.get(`/api/v1/admin/invoices/${number}`)).json()) as {
    total: number;
    lines: { description: string }[];
  };
  expect(billed.lines.map((l) => l.description)).toEqual(["Website care", "Website setup"]);
  expect(billed.total).toBe(67_900);
  await page.goto(at(`/admin/quotes/${care}`));
  await expect(started.getByRole("link", { name: new RegExp(`^Invoice ${literally(number)}`) })).toContainText(
    "$679.00",
  );
  await expect(started.getByRole("link", { name: /^Website setup/ })).toHaveCount(0);
  await api.dispose();
});
