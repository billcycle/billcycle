// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { inbox, type Email } from "./mail";
import { ADMIN, OWN_SERVERS } from "./server";
import { startWithAdmin, type Started } from "./start";

// Settings › Email templates through the real server, with the overdue reminder: its template refused while it writes
// a variable BillCycle does not know, or leaves out the link to pay, each said under the HTML as it is typed; the
// preview following the typing, filled in from the reminder the customer was sent; a variable's button putting it
// where the cursor is; and a test of what is typed sent to whoever typed it, and nobody else, with nothing saved.
// Saved, the template is Edited on the list, and the next overdue reminder staff send is written from it, which
// Activity says; Reset brings back BillCycle's own, which the reminder after is. A saved template is one per install
// and would write the overdue reminders other tests read, so each test has a server to itself, with its first Admin,
// on a port no other test running at once has.

let server: Started | undefined;

test.beforeEach(async () => {
  server = await startWithAdmin(OWN_SERVERS + test.info().parallelIndex);
});

test.afterEach(async () => {
  await server?.stop();
});

// The customer's billing contact, whose invoice is overdue.
const EMAIL = "office@harborpine.example";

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

// titled is the email to address so far whose subject subject matches, oldest first.
function titled(address: string, subject: RegExp): Email[] {
  return inbox(address, server!.log).filter((m) => subject.test(m.subject));
}

// email waits for an email to address whose subject subject matches, beyond the seen it had already, and returns the
// newest: the outbox sends a moment after the page that queued it answers.
async function email(address: string, subject: RegExp, seen = 0): Promise<Email> {
  await expect
    .poll(() => titled(address, subject).length, { message: `an email to ${address}: ${subject}`, timeout: 15_000 })
    .toBeGreaterThan(seen);
  return titled(address, subject).at(-1)!;
}

// BillCycle's own overdue reminder is titled so.
const OWN = /^Overdue: invoice was due /;

// overdue adds Harbor Pine Dental, whose contact is at EMAIL, sends them an invoice dated 40 days ago on 30 days' terms,
// so 10 days overdue, and reminds them of it once, as Send a reminder does. It answers the invoice's number once the
// list of templates says the overdue reminder was sent, which the preview is then filled in from.
async function overdue(): Promise<string> {
  const api = await staff();
  const added = await api.post("/api/v1/admin/customers", {
    data: { name: "Harbor Pine Dental", contact: "Dana Whitlock", email: EMAIL },
  });
  expect(added.status()).toBe(201);
  const { slug } = (await added.json()) as { slug: string };
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const issued = new Date(`${today}T12:00:00Z`);
  issued.setUTCDate(issued.getUTCDate() - 40);
  const made = await api.post("/api/v1/admin/invoices", {
    data: {
      customer: slug,
      send_to: [EMAIL],
      title: "Cleaning schedule",
      issued_on: issued.toISOString().slice(0, 10),
      terms_days: 30,
      due_on: "",
      note: "",
      terms_text: "",
      lines: [
        {
          kind: "item",
          product: "",
          description: "Cleaning schedule",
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
    data: { to: [EMAIL], subject: "New invoice: Cleaning schedule", message: "Here is this month's invoice." },
  });
  expect(sent.status()).toBe(200);
  const { number } = (await sent.json()) as { number: string };
  expect((await api.post(`/api/v1/admin/invoices/${number}/reminders`)).status()).toBe(200);
  await email(EMAIL, OWN);
  await expect
    .poll(
      async () => {
        const listed = (await (await api.get("/api/v1/admin/email-templates")).json()) as {
          items: { kind: string; last_sent: string | null }[];
        };
        return listed.items.find((i) => i.kind === "overdue")?.last_sent ?? null;
      },
      { message: "the overdue reminder listed as sent" },
    )
    .not.toBeNull();
  await api.dispose();
  return number;
}

// asStaff opens path in admin, signed in there as the server's first Admin.
async function asStaff(page: Page, path: string): Promise<void> {
  await page.goto(at(path));
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

const toast = (page: Page, text: string | RegExp) => page.locator(".toast").filter({ hasText: text });

// row is the list's row for the email named name, found by its Edit button, as its name may carry the Edited chip.
const row = (page: Page, name: string) =>
  page.locator("li.list-group-item").filter({ has: page.getByRole("link", { name: `Edit ${name}`, exact: true }) });

// A template of the overdue reminder that writes what it is given between the greeting and the link to pay, with the
// Powered by every customer's email holds.
function written(middle: string, link = '<p><a href="{{invoice.pay_url}}">Pay {{invoice.number}}</a></p>'): string {
  return ["<p>Hello {{contact.first_name}},</p>", middle, link, "{{brand.powered_by}}"].join("\n");
}

test("a template is refused until it knows its variables and has the link to pay, previewed as typed and tested", async ({
  page,
}) => {
  const number = await overdue();

  // The list: the overdue reminder is BillCycle's own, sent today.
  await asStaff(page, "/admin/settings/templates");
  await expect(page).toHaveTitle("Email templates · BillCycle");
  const reminder = row(page, "Overdue reminder");
  await expect(reminder).toContainText("As set under Late fees · Last sent today");
  await expect(reminder).not.toContainText("Edited");
  await reminder.getByRole("link", { name: "Edit Overdue reminder" }).click();
  await expect(page).toHaveTitle("Overdue reminder · BillCycle");

  // The preview is filled in from the reminder the customer was sent, to them, under BillCycle's own subject.
  await expect(page.getByRole("combobox", { name: "Preview with" })).toContainText(`${number} · Harbor Pine Dental`);
  const head = page.locator(".bc-mail-head");
  await expect(head.locator("dd").first()).toHaveText(EMAIL);
  await expect(head.locator("dd.subj")).toHaveText(OWN);
  await expect(page.getByText("The whole email: its layout, colours and words.")).toContainText(
    "the link to pay must be there",
  );

  // A variable's button puts it where the cursor is, in the field typed in last, and the preview follows.
  const subject = page.getByLabel("Subject", { exact: true });
  await subject.fill("Overdue:  is waiting");
  for (let i = 0; i < " is waiting".length; i++) {
    await subject.press("ArrowLeft");
  }
  await page.getByRole("button", { name: "{{invoice.number}}", exact: true }).click();
  await expect(subject).toHaveValue("Overdue: {{invoice.number}} is waiting");
  await expect(head.locator("dd.subj")).toHaveText(`Overdue: ${number} is waiting`);

  // A variable BillCycle does not know is refused where it is, as it is typed, and on saving.
  const html = page.getByLabel("HTML", { exact: true });
  const refusal = page.locator(".invalid-feedback");
  await html.fill(written("<p>It is {{invoice.days_late}} days late.</p>"));
  await expect(refusal).toHaveText("The HTML, line 2: {{invoice.days_late}} is not a variable this email knows.");
  await expect(html).toHaveClass(/is-invalid/);
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(refusal).toHaveText("The HTML, line 2: {{invoice.days_late}} is not a variable this email knows.");

  // So is a template without the link to pay.
  await html.fill(written("<p>It was due {{invoice.due_date}}.</p>", "<p>Reply to pay.</p>"));
  await expect(refusal).toHaveText("The HTML: the email must have {{invoice.pay_url}} in it.");

  // Put right, the preview writes it.
  await html.fill(written("<p>It was due {{invoice.due_date}}, and {{invoice.balance}} is still open.</p>"));
  await expect(refusal).toHaveCount(0);
  const frame = page.frameLocator("iframe.bc-mail-frame");
  await expect(frame.getByText("Hello Dana,")).toBeVisible();
  await expect(frame.getByText(/and \$1,250\.00 is still open\./)).toBeVisible();
  await expect(frame.getByText(`Pay ${number}`, { exact: true })).toBeVisible();

  // A test goes to whoever wrote it, as it is typed, and to nobody else; nothing is saved.
  await expect(page.getByText(`Sends to ${ADMIN.email}, filled in from ${number}, in English.`)).toBeVisible();
  await page.getByRole("button", { name: "Send a test to me" }).click();
  await expect(toast(page, `Test sent to ${ADMIN.email}, filled in from ${number}, in English.`)).toBeVisible();
  const tested = await email(ADMIN.email, new RegExp(`^Overdue: ${number} is waiting$`));
  expect(tested.text).toContain("Hello Dana,");
  expect(tested.text).toContain("$1,250.00 is still open.");
  expect(titled(EMAIL, /^Overdue/)).toHaveLength(1);
  await expect(page.locator(".bc-savebar")).toContainText("2 unsaved changes");
});

test("a saved template is Edited and writes the next overdue reminder, until Reset brings back BillCycle's own", async ({
  page,
}) => {
  const number = await overdue();

  // Emails leads to the templates.
  await asStaff(page, "/admin/emails");
  await expect(page).toHaveTitle("Emails · BillCycle");
  await page.getByRole("link", { name: "Email templates" }).first().click();
  await expect(page).toHaveTitle("Email templates · BillCycle");
  await row(page, "Overdue reminder").getByRole("link", { name: "Edit Overdue reminder" }).click();
  await expect(page).toHaveTitle("Overdue reminder · BillCycle");

  // Saved, the head says who changed it, and the bar what it goes out with.
  await expect(page.getByLabel("Subject", { exact: true })).toHaveValue(
    "Overdue: invoice was due {{invoice.due_short}}",
  );
  await page.getByLabel("Subject", { exact: true }).fill("Still open: {{invoice.number}}");
  await page.getByLabel("HTML", { exact: true }).fill(written("<p>{{invoice.balance}} is still open.</p>"));
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(toast(page, "Saved.")).toBeVisible();
  await expect(page.getByText(new RegExp(`· edited by ${ADMIN.name}, `))).toBeVisible();
  await expect(page.getByText(`English: edited by ${ADMIN.name}, `)).toBeVisible();
  await expect(page.locator(".bc-savebar")).toHaveText(
    /Saved, it goes out with the next overdue reminder in English\. Every change is logged under Activity\./,
  );

  // The list marks it Edited, saying by whom.
  await page.getByRole("link", { name: "All templates" }).click();
  await expect(page).toHaveTitle("Email templates · BillCycle");
  await expect(row(page, "Overdue reminder")).toContainText("Edited");
  await expect(row(page, "Overdue reminder")).toContainText(`English edited by ${ADMIN.name}`);

  // The next overdue reminder is written from it.
  await page.goto(at(`/admin/invoices/${number}`));
  await expect(page).toHaveTitle(`${number} · BillCycle`);
  await page.getByRole("button", { name: "Send a reminder" }).click();
  await expect(toast(page, `Sent a reminder for ${number} to ${EMAIL}.`)).toBeVisible();
  const theirs = await email(EMAIL, new RegExp(`^Still open: ${number}$`));
  expect(theirs.text).toContain("Hello Dana,");
  expect(theirs.text).toContain("$1,250.00 is still open.");

  // Activity says who changed it.
  await page.goto(at("/admin/activity"));
  await expect(page).toHaveTitle("Activity · BillCycle");
  await expect(page.locator(".list-group-item-action").filter({ hasText: "changed the email template" })).toContainText(
    `${ADMIN.name} changed the email template “Overdue reminder” in English`,
  );

  // Reset brings back BillCycle's own, which the reminder after is.
  await page.goto(at("/admin/settings/templates/overdue"));
  await expect(page).toHaveTitle("Overdue reminder · BillCycle");
  await page.getByRole("button", { name: "Reset to BillCycle's" }).click();
  await expect(toast(page, "Reset to BillCycle's own.")).toBeVisible();
  await expect(page.getByLabel("Subject", { exact: true })).toHaveValue(
    "Overdue: invoice was due {{invoice.due_short}}",
  );
  await expect(page.getByRole("button", { name: "Reset to BillCycle's" })).toBeDisabled();
  await page.getByRole("link", { name: "All templates" }).click();
  await expect(page).toHaveTitle("Email templates · BillCycle");
  await expect(row(page, "Overdue reminder")).not.toContainText("Edited");
  const before = titled(EMAIL, OWN).length;
  await page.goto(at(`/admin/invoices/${number}`));
  await expect(page).toHaveTitle(`${number} · BillCycle`);
  await page.getByRole("button", { name: "Send a reminder" }).click();
  await expect(toast(page, `Sent a reminder for ${number} to ${EMAIL}.`)).toBeVisible();
  const own = await email(EMAIL, OWN, before);
  expect(own.text).toContain(number);
});
