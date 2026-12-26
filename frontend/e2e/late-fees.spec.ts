// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { inbox, newEmail } from "./mail";
import { pdfText } from "./pdf";
import { ADMIN, OWN_SERVERS } from "./server";
import { startWithAdmin, type Started } from "./start";

// Late fees through the real server: turned on on Settings › Late fees, an invoice sent under the rule and dated back
// so that it is overdue past the day its first fee comes, and the morning's pass run there and then through the
// development route. The fee is on the invoice's page, in its History and in the customer's inbox, Settings › Late fees
// counts it and works the rule out on it, and Remove the fee takes it off again, emailing nobody. The customer sees the
// fee in the portal, with the day the next comes, and the statement lists it under the rule it came by, with the day
// the first comes on an invoice that has none yet. The rule is one per install, and with it on the morning's pass
// would add fees to the overdue invoices other tests count, so each test has a server to itself, with its first Admin,
// on a port no other test running at once has.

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
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

const toast = (page: Page, text: string | RegExp) => page.locator(".toast").filter({ hasText: text });
// row is a setting's row, by its title.
const row = (page: Page, title: string) =>
  page.locator(".bc-set").filter({ has: page.getByRole("heading", { level: 3, name: title, exact: true }) });

// before is the day n days before day, as the server writes days: "2026-11-29".
function before(day: string, n: number): string {
  const d = new Date(`${day}T12:00:00Z`);
  d.setUTCDate(d.getUTCDate() - n);
  return d.toISOString().slice(0, 10);
}
// short is a day as the pages write it: "Dec 14", and with its year when that is not today's.
const short = (day: string, today = day): string =>
  new Date(`${day}T12:00:00Z`).toLocaleDateString("en-US", {
    month: "short",
    day: "numeric",
    year: day.slice(0, 4) === today.slice(0, 4) ? undefined : "numeric",
    timeZone: "UTC",
  });
// long is a day as an email writes it: "December 14, 2026".
const long = (day: string): string =>
  new Date(`${day}T12:00:00Z`).toLocaleDateString("en-US", {
    month: "long",
    day: "numeric",
    year: "numeric",
    timeZone: "UTC",
  });

// sendDatedBack sends the customer with slug, at email, an invoice for title of $500.00, dated issued and due 15 days
// after it, and is what the send answers: its number, and the terms it was sent with.
async function sendDatedBack(
  api: APIRequestContext,
  slug: string,
  email: string,
  title: string,
  issued: string,
): Promise<{ number: string; terms_text: string }> {
  const made = await api.post("/api/v1/admin/invoices", {
    data: {
      customer: slug,
      send_to: [email],
      title,
      issued_on: issued,
      terms_days: 15,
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
          unit_price: 50_000,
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
    data: { to: [email], subject: `New invoice: ${title}`, message: "Here it is." },
  });
  expect(sent.status()).toBe(200);
  return (await sent.json()) as { number: string; terms_text: string };
}

test("a late fee is added to an invoice overdue under the rule, told to the customer, and taken off again", async ({
  page,
}) => {
  // Turned on, the rule is the one the settings start with: 1.5% of what is overdue, at least $25.00, from 14 days
  // after the due date, every 30 days, 3 times at most.
  await page.goto(at("/admin/settings/late-fees"));
  await signIn(page);
  await page.getByRole("switch", { name: "Add late fees" }).check();
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(toast(page, "Saved.")).toBeVisible();
  await expect(row(page, "This year")).toContainText("No late fees · Overdue invoices");
  await expect(row(page, "Worked example")).toHaveCount(0);

  // An invoice sent under it, dated 30 days back on 15 days' terms: 15 days overdue, a day past its first fee's day.
  const api = await staff();
  const email = `heron-survey-${test.info().project.name}@latefees.example`;
  const added = await api.post("/api/v1/admin/customers", { data: { name: "Heron Survey", email } });
  expect(added.status()).toBe(201);
  const { slug } = (await added.json()) as { slug: string };
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const due = before(today, 15);
  const { number, terms_text } = await sendDatedBack(api, slug, email, "Boundary survey", before(today, 30));
  // Its terms state the rule it was sent under, which it keeps.
  expect(terms_text).toBe(
    "Payment is due within 15 days. A late fee of 1.5% a month, at least $25.00, is added from 14 days after the due date.",
  );
  await newEmail(email, 0, server!.log);

  // The morning's pass, run now: the fee, and no reminder, since 15 days after the due date is none of their days.
  const ran = await api.post("/api/v1/admin/dev/reminders");
  expect(ran.status()).toBe(200);
  expect(await ran.json()).toEqual({ fees: 1, reminded: 0, quotes: 0 });
  // The customer is told the fee, what is owed now, and when the next comes.
  const told = await newEmail(email, 1, server!.log);
  expect(told.subject).toBe("Late fee added to your invoice");
  expect(told.text).toContain(
    `Invoice ${number}, for Boundary survey, was due on ${long(due)} and is still unpaid, so a late fee of $25.00 was added to it, as its terms say.`,
  );
  expect(told.text).toContain(`Invoice: ${number}\nLate fee: $25.00\nBalance: $525.00`);
  expect(told.text).toContain(
    `If it is still unpaid on ${long(before(today, -30))}, another late fee of $25.00 is added.`,
  );
  // Run again, the pass adds nothing more.
  expect(await (await api.post("/api/v1/admin/dev/reminders")).json()).toEqual({ fees: 0, reminded: 0, quotes: 0 });

  // Settings › Late fees counts it, and works the rule out on its invoice.
  await page.reload();
  await expect(row(page, "This year")).toContainText("1 late fee, $25.00 · Overdue invoices");
  const example = row(page, "Worked example");
  await expect(example).toContainText(`${number}, Heron Survey.`);
  await expect(example).toContainText(
    `$500.00 was due ${short(due, today)}. 1.5% of it is $7.50, less than $25.00, so $25.00 was added on ${short(today)}.`,
  );

  // Its page says so over the invoice, whose sheet has the fee before its total, and History says it was added.
  await example.getByRole("link", { name: number }).click();
  const notice = page.getByRole("alert").filter({ hasText: "days overdue." });
  await expect(notice).toContainText(`15 days overdue. A late fee of $25.00 was added on ${short(today)}.`);
  await expect(page.getByRole("article")).toContainText(`Late fee, added ${short(today)}$25.00`);
  await expect(page.locator(".bc-tl li").first()).toContainText("Late fee of $25.00 added (1.5%, at least $25.00)");
  await expect(page.locator(".card").first().locator(".bc-figure")).toHaveText("$525.00");

  // Remove the fee takes it off, once the window has asked, and nobody is emailed.
  await notice.getByRole("button", { name: "Remove the fee" }).click();
  const asking = page.getByRole("dialog", { name: "Remove the late fee?" });
  await expect(asking).toContainText(
    `The late fee of $25.00 added on ${short(today)} comes off ${number}, which then owes $500.00. Nobody is emailed.`,
  );
  await asking.getByRole("button", { name: "Remove the fee" }).click();
  await expect(toast(page, `Removed the late fee of $25.00 from ${number}.`)).toBeVisible();
  await expect(notice).toHaveCount(0);
  await expect(page.getByRole("article")).not.toContainText("Late fee");
  await expect(page.locator(".card").first().locator(".bc-figure")).toHaveText("$500.00");
  await expect(page.locator(".bc-tl li").first()).toContainText(`Late fee of $25.00 removed by ${ADMIN.name}`);
  expect(inbox(email, server!.log)).toHaveLength(2);

  // Taken off, it is counted no more.
  await page.goto(at("/admin/settings/late-fees"));
  await expect(row(page, "This year")).toContainText("No late fees · Overdue invoices");
  await api.dispose();
});

test("the portal says the late fee and the day the next comes, and the statement lists it by its rule", async ({
  page,
}) => {
  // Fees on, by the rule the settings start with: from 14 days after the due date, then every 30 days.
  const api = await staff();
  expect((await api.patch("/api/v1/admin/settings/late-fees", { data: { add_fees: true } })).status()).toBe(200);
  const email = `osprey-charter-${test.info().project.name}@latefees.example`;
  const added = await api.post("/api/v1/admin/customers", { data: { name: "Osprey Charter", email } });
  expect(added.status()).toBe(201);
  const { slug } = (await added.json()) as { slug: string };
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  // One 15 days overdue, a day past its first fee's day, and one 5 days overdue, whose first fee comes in 9 days.
  const late = (await sendDatedBack(api, slug, email, "Charter software, October", before(today, 30))).number;
  const lately = (await sendDatedBack(api, slug, email, "Charter software, November", before(today, 20))).number;
  expect(await (await api.post("/api/v1/admin/dev/reminders")).json()).toEqual({ fees: 1, reminded: 0, quotes: 0 });

  // Viewed as the customer, the late invoice lists its fee beside what is owed, and says when the next comes.
  await page.goto(at(`/admin/invoices/${late}`));
  await signIn(page);
  await page.getByRole("button", { name: "View as customer" }).click();
  await expect(page).toHaveURL(at(`/invoices/${late}`));
  await expect(page.locator(".bc-row-line")).toHaveText([
    "Invoice$500.00",
    `Late fee, added ${short(today)}$25.00`,
    "Balance due$525.00",
  ]);
  await expect(page.locator("[data-test=next-fee]")).toHaveText(
    `If it is still unpaid on ${long(before(today, -30))}, another late fee of $25.00 is added.`,
  );

  // The statement lists the fee on the day it was added, by the rule it came by; its notes say the fee added and how
  // often another comes, and the day the first comes on the invoice that has none yet.
  const statement = await api.get(`/api/v1/admin/customers/${slug}/statement`);
  expect(statement.status()).toBe(200);
  const said = pdfText(await statement.body());
  expect(said).toContain(`${short(today)}Late fee on ${late} 1.5% a month, at least $25.00 $25.00`);
  expect(said).toContain(
    `${late} was due ${long(before(today, 15))}. A late fee of $25.00 was added on ${long(today)}; another is added ` +
      "every 30 days while it stays unpaid, 3 at most.",
  );
  expect(said).toContain(
    `${lately} was due ${long(before(today, 5))}. A late fee of $25.00 is added on ${long(before(today, -9))} if it ` +
      "stays unpaid.",
  );
  await api.dispose();
});
