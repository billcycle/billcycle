// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { newEmail } from "./mail";
import { ADDRESS, ADMIN } from "./server";

// Reminders through the real server: when they go, set on Settings › Late fees, which stays set; a customer left out of
// them, which their form, their page and the invoice editor say, and an invoice left out on its own; and reminders sent
// by hand, from an invoice's page, from those chosen on the list and to every one overdue. One server serves every test
// in both browsers (e2e/global-setup.ts), and these settings are one per install, so each browser saves a setting of
// its own, first put back to its default where a try before this one left it saved: Chromium how long before the due
// date the reminder goes, Firefox the last day after it. Neither turns off the reminder before the due date, which the
// customer form's help starts with; the days after it are whatever they are at the time.

// Each browser's own setting: the default it starts from, put back by name, and how the page changes it and shows it.
const OWN = {
  chromium: {
    reset: { remind_before_days: 3 },
    change: (page: Page) =>
      page.getByRole("combobox", { name: "How long before" }).selectOption({ label: "7 days before" }),
    changed: (page: Page) => expect(page.getByRole("combobox", { name: "How long before" })).toHaveValue("7"),
    words: "days before the due date for reminders",
  },
  firefox: {
    reset: { remind_after: "3,7,14" },
    change: (page: Page) => page.getByRole("textbox", { name: "Reminder after the due date 3" }).fill("30"),
    changed: (page: Page) =>
      expect(page.getByRole("textbox", { name: "Reminder after the due date 3" })).toHaveValue("30"),
    words: "days after the due date for reminders",
  },
} as const;

function own(): (typeof OWN)[keyof typeof OWN] {
  return OWN[test.info().project.name as keyof typeof OWN];
}

// mine is a name no other test uses, in either browser, on a retry included.
function mine(what: string): string {
  return `${what} ${test.info().project.name} ${test.info().workerIndex} ${test.info().retry}`;
}

async function asAdmin(): Promise<APIRequestContext> {
  const api = await request.newContext({ baseURL: ADDRESS });
  expect(
    (
      await api.post("/api/v1/admin/sessions", { data: { username: ADMIN.username, password: ADMIN.password } })
    ).status(),
  ).toBe(201);
  return api;
}

async function signIn(page: Page): Promise<void> {
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

const toast = (page: Page, text: string | RegExp) => page.locator(".toast").filter({ hasText: text });
// fact is what a customer's details say beside a title.
const fact = (page: Page, title: string) =>
  page.locator("dt").filter({ hasText: title }).locator("xpath=following-sibling::dd[1]");

test("staff set when reminders go on Settings › Late fees, and it stays set", async ({ page }) => {
  const mine = own();
  const api = await asAdmin();
  expect((await api.patch("/api/v1/admin/settings/late-fees", { data: mine.reset })).status()).toBe(200);
  await api.dispose();

  await page.goto("/admin/settings/late-fees");
  await signIn(page);
  // The page's heading, first, over its Late fees section of the same name.
  await expect(page.getByRole("heading", { level: 2, name: "Late fees" }).first()).toBeVisible();
  await expect(page).toHaveTitle("Late fees · BillCycle");
  await expect(
    page.getByRole("navigation", { name: "Settings" }).getByRole("link", { name: "Late fees" }),
  ).toHaveAttribute("aria-current", "page");
  await expect(page.getByRole("switch", { name: "Remind before it is due" })).toBeChecked();

  await mine.change(page);
  await expect(page.locator(".bc-savebar")).toContainText("1 unsaved change");
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(toast(page, "Saved.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Save changes" })).toBeDisabled();
  await page.reload();
  await mine.changed(page);

  // Activity has the change, found by the section it is in, whose name it keeps: the other tests' entries fill more than
  // a page.
  await page.goto("/admin/activity");
  await page.getByRole("searchbox", { name: "Find in activity" }).fill("late_fees");
  await expect(page).toHaveURL(/q=/);
  await expect(
    page
      .locator(".list-group-item-action")
      .filter({ hasText: `${ADMIN.name} changed the ${mine.words}` })
      .first(),
  ).toBeVisible();
});

test("a customer left out of reminders leaves out their invoices, and an invoice can be left out alone", async ({
  page,
}) => {
  const name = mine("Osprey Marine");
  const api = await asAdmin();
  const added = await api.post("/api/v1/admin/customers", {
    data: { name, email: `${mine("billing").replaceAll(" ", "-")}@osprey.example` },
  });
  expect(added.status()).toBe(201);
  const { slug } = (await added.json()) as { slug: string };

  // Left out on their form, which says when reminders go as the settings stand.
  await page.goto(`/admin/customers/${slug}/edit`);
  await signIn(page);
  const theirs = page.getByRole("switch", { name: "Send payment reminders" });
  await expect(theirs).toBeChecked();
  await expect(
    page.getByText(/^Before the due date, and .+ days? after it, as Settings › Late fees sets them\.$/),
  ).toBeVisible();
  await expect(page.getByRole("link", { name: "Settings › Late fees" })).toHaveAttribute(
    "href",
    "/admin/settings/late-fees",
  );
  await theirs.uncheck();
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByRole("status")).toContainText(`Saved ${name}.`);
  await expect(fact(page, "Reminders")).toHaveText("Off");
  await expect(page.locator(".bc-tl")).toContainText(`${ADMIN.name} changed the reminders`);

  // Their new invoice is left out with them, and says so.
  await page.goto(`/admin/invoices/new?customer=${slug}`);
  const its = page.getByRole("switch", { name: "Send reminders" });
  await expect(its).not.toBeChecked();
  await expect(its).toBeDisabled();
  await expect(page.getByText(`${name} is left out of reminders, on their page.`)).toBeVisible();

  // Put back in, their invoices are reminded, unless one is left out on its own, which its draft keeps.
  await page.goto(`/admin/customers/${slug}/edit`);
  await theirs.check();
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByRole("status")).toContainText(`Saved ${name}.`);
  await expect(fact(page, "Reminders")).toHaveText("On");
  await page.goto(`/admin/invoices/new?customer=${slug}`);
  await expect(its).toBeChecked();
  await expect(its).toBeEnabled();
  await expect(page.getByText(`As set for ${name}.`)).toBeVisible();
  await its.uncheck();
  await page.getByRole("button", { name: "Save draft" }).click();
  await expect(page).toHaveURL(/\/admin\/invoices\/drafts\/\d+$/);
  await page.reload();
  await expect(its).not.toBeChecked();
  await expect(its).toBeEnabled();

  const draft = new URL(page.url()).pathname.replace(/^\/admin/, "");
  expect((await api.delete(`/api/v1/admin${draft}`)).status()).toBe(204);
  await api.dispose();
});

// owing adds a customer of its own and sends them an invoice through the API, of one line that is not taxed, dated ago
// days back and due 15 days after that; it returns the invoice's number and the address it went to, once its email has.
// The days are counted back from the business's today, or from the day given.
async function owing(
  api: APIRequestContext,
  who: string,
  ago: number,
  from?: string,
): Promise<{ number: string; email: string }> {
  const name = mine(who);
  const email = `${name.replaceAll(" ", "-").toLowerCase()}@reminded.example`;
  const added = await api.post("/api/v1/admin/customers", { data: { name, email } });
  expect(added.status()).toBe(201);
  const { slug } = (await added.json()) as { slug: string };
  const today = from ?? ((await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string }).today;
  const issued = new Date(`${today}T12:00:00Z`);
  issued.setUTCDate(issued.getUTCDate() - ago);
  const made = await api.post("/api/v1/admin/invoices", {
    data: {
      customer: slug,
      send_to: [email],
      title: name,
      issued_on: issued.toISOString().slice(0, 10),
      terms_days: 15,
      due_on: "",
      note: "",
      terms_text: "",
      lines: [
        {
          kind: "item",
          product: "",
          description: "Website care",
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
    data: { to: [email], subject: `New invoice: ${name}`, message: "Here it is." },
  });
  expect(sent.status()).toBe(200);
  const { number } = (await sent.json()) as { number: string };
  await newEmail(email);
  return { number, email };
}

test("staff send a reminder from an invoice's page, to those chosen on the list, and to every one overdue", async ({
  page,
}) => {
  // Neither falls on a day the daily reminders go: 15 days before the due date, and 10 after it.
  const api = await asAdmin();
  const soon = await owing(api, "Heron Dental", 0);
  const late = await owing(api, "Kite Surveying", 25);
  await api.dispose();

  // From its page: the reminder that fits the day, to the address it went to, which History says who sent.
  await page.goto(`/admin/invoices/${soon.number}`);
  await signIn(page);
  await page.getByRole("button", { name: "Send a reminder" }).click();
  await expect(toast(page, `Sent a reminder for ${soon.number} to ${soon.email}.`)).toBeVisible();
  await expect(page.locator(".bc-tl li").first()).toContainText(`Reminder sent by ${ADMIN.name}: due in 15 days`);
  const reminder = await newEmail(soon.email, 1);
  expect(reminder.subject).toBe("Payment reminder: due in 15 days");
  expect(reminder.text).toContain(`Invoice ${soon.number}`);

  // Chosen on the list the same day, it is passed over, as it was reminded today.
  await page.goto(`/admin/invoices?q=${encodeURIComponent(soon.number)}`);
  await page.getByRole("checkbox", { name: `Select ${soon.number}` }).check();
  await page.getByRole("region", { name: "1 chosen" }).getByRole("button", { name: "Send reminders" }).click();
  await expect(toast(page, "No reminders sent.")).toContainText("Passed over: 1 reminded today already.");

  // The Overdue tab says what is overdue, and Remind all now sends the late one the overdue email. The other browser's
  // try may send it first, as one server serves both, so the toast is either's, and the email is what is checked.
  await page.goto("/admin/invoices?status=overdue&when=any-time");
  const notice = page.locator(".alert-warning");
  await expect(notice).toContainText(/\$[\d,.]+ (is|are) overdue across \d+ invoices?\./);
  await expect(notice).toContainText(/Reminders go out on their own, .+ days? after the due date\./);
  await expect(notice.getByRole("link", { name: "Change the rules" })).toHaveAttribute(
    "href",
    "/admin/settings/late-fees",
  );
  await notice.getByRole("button", { name: "Remind all now" }).click();
  await expect(toast(page, /Sent a reminder for|Sent reminders for|No reminders sent/)).toBeVisible();
  const overdue = await newEmail(late.email, 1);
  expect(overdue.subject).toMatch(/^Overdue: invoice was due /);
  expect(overdue.text).toContain(late.number);
});

// How many days ahead each browser's invoice coming up falls due on a first try; a retry is two days on.
const AHEAD = { chromium: 9, firefox: 10 } as const;

test("a reminder going out in the next days is on Emails › Coming up, and opens as the email it will be", async ({
  page,
}) => {
  // Due 9 to 14 days after the day the run began, on a day no other try's invoice falls due, so that its reminder is a
  // row of its own. The days are counted from that day, not the business's today: another test changes the time zone,
  // which in the evening moves today back a day while the run goes on, and the browsers' invoices would then fall due on
  // the same day. Today is a day either side of it at most, and the reminder before the due date still goes within 14
  // days, whether 3 days before it or 7, as either browser may have it.
  const ahead = AHEAD[test.info().project.name as keyof typeof AHEAD] + 2 * test.info().retry;
  const api = await asAdmin();
  const owed = await owing(api, "Wren Bakery", 15 - ahead, process.env.E2E_DAY);
  await api.dispose();
  const name = mine("Wren Bakery");

  // Listed with the invoice it reminds, and opened. The other browser's try may change how long before the due date it
  // goes while this one looks, which moves the reminder to another day, so it is looked for again until the two agree.
  await page.goto("/admin/emails?status=queued");
  await signIn(page);
  const coming = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Coming up" }) });
  await expect(coming).toContainText(owed.number);
  const head = page.locator(".bc-mail-head");
  await expect(async () => {
    await page.goto("/admin/emails?status=queued");
    const row = coming
      .getByRole("row")
      .filter({ hasText: `${owed.number},` })
      .filter({ has: page.getByRole("link", { name: "Reminder", exact: true }) });
    await expect(row).toContainText(`${name}, ${owed.number}, due `, { timeout: 2_000 });
    await expect(row).toContainText("1 email");
    await row.getByRole("link", { name: "Reminder", exact: true }).click();
    await expect(page).toHaveURL(new RegExp(`/admin/emails/coming-up/reminders/${owed.number}/\\d{4}-\\d{2}-\\d{2}$`));
    await expect(head.locator(".subj")).toHaveText(/^Payment reminder: due in \d+ days$/, { timeout: 2_000 });
  }).toPass();

  // As it will be sent: to the address the invoice goes to, its button leading nowhere until its link is made when it
  // goes, and naming the invoice, which the head leads to.
  await expect(head).toContainText(owed.email);
  await expect(head.locator(".bc-badge")).toHaveText("Scheduled");
  await expect(head).toContainText("Made when it goes, so its button leads nowhere here.");
  const message = page.locator("iframe.bc-mail-frame");
  const inside = () =>
    message.evaluate((el: HTMLIFrameElement) => {
      const doc = el.contentDocument!;
      return {
        said: doc.body?.textContent ?? "",
        links: [...doc.querySelectorAll("a")].map((a) => [a.textContent!.trim(), a.getAttribute("href")]),
      };
    });
  await expect.poll(async () => (await inside()).links).toEqual([["View and pay invoice", null]]);
  expect((await inside()).said).toContain(`Invoice ${owed.number}`);
  await head.getByRole("link", { name: `Open ${owed.number}` }).click();
  await expect(page).toHaveURL(`/admin/invoices/${owed.number}`);
});
