// SPDX-License-Identifier: Apache-2.0
import { readFileSync } from "node:fs";

import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { inbox, newEmail } from "./mail";
import { pdfText } from "./pdf";
import { ADDRESS, ADMIN, OWN_SERVERS } from "./server";
import { startWithAdmin } from "./start";

// An invoice sent through the real server: a draft previewed with the email sending sends, sent from the editor, which
// numbers it and moves on to its own page; the email the customer gets, whose link opens the invoice without signing in
// and says how much is due; History saying the customer viewed it; and voiding, which the customer's link then shows.
// One server serves every test in both browsers (e2e/global-setup.ts), and invoice numbers are counted across them all,
// so each browser bills a customer of its own and reads the number it was given from the page. The count moves while
// a send window is open, as another test sends an invoice or raises it: the window then writes in the number sending
// gives now, and the test sends again (sent).
//
// A sent invoice's PDF: opened from its page in a tab of its own, and saved from the customer's link under its file's
// name; the customer's statement, from their page; and the PDFs of several chosen on the list, saved in one zip.
//
// A draft sent later: scheduled from the send window, kept as it is until it goes, on the list and in Emails' Coming
// up, and called off; and one BillCycle sends itself when the time it was scheduled for comes, which takes as long as
// the worker takes to look, once a minute.
//
// What an invoice and its email say of paying online, word for word: by card, with PayPal or from a bank account, each
// fee said.

// mine is a name no other test uses, in either browser, on a retry included.
function mine(what: string): string {
  return `${what} ${test.info().project.name} ${test.info().workerIndex} ${test.info().retry}`;
}

// asAdmin is the admin API of the server at address, the shared one unless another is named, signed in as its first
// Admin.
async function asAdmin(address = ADDRESS): Promise<APIRequestContext> {
  const api = await request.newContext({ baseURL: address });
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
const literally = (text: string) => text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

// sent sends the draft with id from its open send window, again with the number written in each time the window says
// the count moved on first, until the server takes it.
async function sent(page: Page, id: number): Promise<void> {
  await expect(async () => {
    const answered = page.waitForResponse(
      (r) => r.request().method() === "POST" && r.url().endsWith(`/api/v1/admin/invoices/drafts/${id}/send`),
    );
    await page.getByRole("dialog").getByRole("button", { name: "Send invoice" }).click();
    expect((await answered).status()).toBe(200);
  }).toPass({ timeout: 20_000 });
}

// drafted adds a customer, with a contact and an address of their own, and a draft invoice to them, on the server at
// address, the shared one unless another is named; it returns the draft's id.
async function drafted(
  customer: string,
  contact: string,
  email: string,
  title: string,
  address = ADDRESS,
): Promise<number> {
  return draftFor(await added(customer, contact, email, address), email, title, address);
}

// added adds a customer, with a contact and an address of their own, and returns their slug.
async function added(customer: string, contact: string, email: string, address = ADDRESS): Promise<string> {
  const api = await asAdmin(address);
  const made = await api.post("/api/v1/admin/customers", {
    data: {
      name: customer,
      contact,
      email,
      address_line1: "12 Mill Street",
      city: "Riverton",
      region: "VT",
      postcode: "05401",
      country: "US",
    },
  });
  expect(made.status()).toBe(201);
  const { slug } = (await made.json()) as { slug: string };
  await api.dispose();
  return slug;
}

// draftFor makes a draft invoice to the customer with slug, sent to email, of one line that is not taxed, so that no
// setting another test saves changes what it comes to; it returns the draft's id.
async function draftFor(slug: string, email: string, title: string, address = ADDRESS): Promise<number> {
  const api = await asAdmin(address);
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const made = await api.post("/api/v1/admin/invoices", {
    data: {
      customer: slug,
      send_to: [email],
      title,
      issued_on: today,
      terms_days: 30,
      due_on: "",
      note: "",
      terms_text: "",
      lines: [
        {
          kind: "item",
          product: "",
          description: "Website care",
          details: "Updates, backups and monitoring",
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
  await api.dispose();
  return id;
}

test("staff send a draft, whose emailed link opens it without signing in, see it viewed, and void it", async ({
  page,
  browser,
}) => {
  const customer = mine("Juniper Ridge Veterinary");
  const contact = "Priya Nair";
  const email = `${mine("office").replaceAll(" ", "-").toLowerCase()}@juniper.example`;
  const title = mine("Website care, December");
  const id = await drafted(customer, contact, email, title);

  // Previewed, with the email sending sends and what sending will do beside the sheet.
  await page.goto(`/admin/invoices/drafts/${id}?view=preview`);
  await signIn(page);
  await expect(page.getByRole("heading", { level: 1, name: "Draft invoice" })).toBeVisible();
  const mail = page.locator(".card").filter({ has: page.getByRole("heading", { name: "The email" }) });
  await expect(mail).toContainText(`New invoice: ${title}`);
  await expect(mail).toContainText(email);
  await expect(mail).toContainText("$500.00");
  const ready = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Ready to send" }) });
  await expect(ready).toContainText(`In English and US dollars, as set for ${customer}`);
  await expect(ready).toContainText(/Takes the number \S+/);

  // Sent from the head, in the send window, to the address the customer's invoices go to.
  await page.locator(".bc-head").getByRole("button", { name: "Send", exact: true }).click();
  const sending = page.getByRole("dialog", { name: `Send the invoice to ${customer}` });
  await expect(sending.locator(".bc-admin-to")).toContainText(email);
  await expect(sending.getByRole("textbox", { name: "Subject" })).toHaveValue(`New invoice: ${title}`);
  await expect(sending).toContainText(/Sending gives it the number \S+\./);
  await sent(page, id);
  await expect(toast(page, new RegExp(`^Sent \\S+ to ${literally(email)}\\.`))).toBeVisible();

  // Its own page, by the number sending gave it, due, with the link staff copy and what has happened to it.
  await expect(page).toHaveURL(/\/admin\/invoices\/[^/]+$/);
  const number = decodeURIComponent(new URL(page.url()).pathname.split("/").at(-1)!);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(`${number}Due`);
  await expect(page.locator(".bc-head .bc-sub")).toHaveText(`${customer} · ${title}`);
  const owed = page.locator(".card").filter({ hasText: "Balance due" }).first();
  await expect(owed.locator(".bc-figure")).toHaveText("$500.00");
  await expect(owed.locator(".bc-code")).toContainText("127.0.0.1");
  await expect(owed.locator(".bc-code")).toContainText("/i/");
  const history = page.locator(".card").filter({ has: page.getByRole("heading", { name: "History" }) });
  await expect(history).toContainText(`Sent to ${email}`);
  await expect(history).toContainText(`Created by ${ADMIN.name}`);
  await expect(page.getByRole("article", { name: `Invoice ${number}` }).locator(".bc-sheet-stamp")).toHaveText("Due");

  // The customer's email, with the amount, the due day and the link to the invoice.
  const received = await newEmail(email);
  expect(received.subject).toBe(`New invoice: ${title}`);
  expect(received.text).toContain(`Here is invoice ${number}, for ${title}.`);
  expect(received.text).toContain("$500.00");
  const link = new RegExp(`${literally(ADDRESS)}/i/[A-Za-z0-9_-]+`).exec(received.text)?.[0];
  expect(link, `a link in the email to ${email}:\n${received.text}`).toBeTruthy();

  // Opened by the customer, who has never signed in: the invoice as it was sent, and what is owed.
  const visitor = await browser.newContext({ locale: "en-US" });
  const theirs = await visitor.newPage();
  await theirs.goto(link!);
  await expect(theirs.getByText("Opened from your email link")).toBeVisible();
  await expect(theirs).toHaveTitle(new RegExp(`Invoice ${number}`));
  const box = theirs.locator(".card").filter({ hasText: "Amount due" });
  await expect(box.locator(".bc-figure")).toHaveText("$500.00");
  await expect(box).toContainText("This link opens this invoice only, so it is safe to forward to whoever pays.");
  await expect(theirs.getByRole("article", { name: `Invoice ${number}` })).toContainText(customer);

  // Staff see who viewed it.
  await page.reload();
  await expect(history).toContainText(`Viewed by ${contact}`);

  // Voided from More, with why and the number typed, after which nothing is owed, here and on the customer's link.
  await page.getByRole("button", { name: "More" }).click();
  await page.locator(".bc-head .dropdown-menu").getByRole("button", { name: "Void invoice" }).click();
  const voiding = page.getByRole("dialog", { name: `Void ${number}?` });
  const confirm = voiding.getByRole("button", { name: "Void invoice" });
  await voiding.getByRole("textbox", { name: "Why" }).fill("Billed twice.");
  await expect(confirm).toBeDisabled();
  await voiding.getByRole("textbox", { name: `Type ${number} to confirm` }).fill(number);
  await confirm.click();
  await expect(toast(page, `${number} is void.`)).toBeVisible();
  await expect(page.locator(".alert-secondary")).toHaveText(
    `Void. Billed twice. The number ${number} stays used, and the customer’s link shows the invoice as void.`,
  );
  await expect(page.locator(".bc-head").getByRole("button", { name: "Send", exact: true })).toHaveCount(0);
  await expect(history).toContainText(`Voided by ${ADMIN.name}: Billed twice.`);
  await theirs.reload();
  await expect(theirs.locator(".card").filter({ hasText: "Nothing owed" })).toContainText(
    "This invoice was voided, so nothing is owed on it.",
  );
  await visitor.close();

  // On the list's Void tab, found by its customer, where it owes nothing.
  await page
    .locator(".bc-admin-rail")
    .getByRole("link", { name: /^Invoices/ })
    .click();
  await page.getByRole("navigation", { name: "Invoices by status" }).getByRole("link", { name: /^Void/ }).click();
  await expect(page).toHaveURL("/admin/invoices?status=void");
  await page.getByRole("searchbox", { name: "Find an invoice or a customer" }).fill(customer);
  const row = page.getByRole("row").filter({ hasText: number });
  await expect(row).toContainText(customer);
  await expect(row).toContainText("Void");
  await row.getByRole("link", { name: number }).click();
  await expect(page).toHaveURL(`/admin/invoices/${encodeURIComponent(number)}`);
});

test("a sent invoice's PDF opens from its page in a tab of its own, and the customer's link saves it", async ({
  page,
  browser,
}) => {
  const customer = mine("Alder Creek Bakery");
  const email = `${mine("orders").replaceAll(" ", "-").toLowerCase()}@aldercreek.example`;
  const id = await drafted(customer, "Tomas Lindqvist", email, mine("Website care, January"));
  await page.goto(`/admin/invoices/drafts/${id}`);
  await signIn(page);
  await page.locator(".bc-head").getByRole("button", { name: "Send", exact: true }).click();
  // Attached, as Settings says until the window says otherwise.
  await expect(page.getByRole("dialog").getByRole("switch", { name: "Attach the PDF" })).toBeChecked();
  await sent(page, id);
  await expect(page).toHaveURL(/\/admin\/invoices\/[^/]+$/);
  const number = decodeURIComponent(new URL(page.url()).pathname.split("/").at(-1)!);
  // The file is named as Settings › Invoices & quotes names PDFs, which the invoicing test in Firefox saves with
  // " invoice" before ".pdf" while the tests run.
  const named = new RegExp(`^${literally(`${number} ${customer}`)}( invoice)?\\.pdf$`);

  // PDF opens it in a tab of its own, for the browser to show.
  const answered = page
    .context()
    .waitForEvent("response", (r) => r.url().endsWith(`/api/v1/admin/invoices/${encodeURIComponent(number)}/pdf`));
  const opened = page.context().waitForEvent("page");
  await page.locator(".bc-head").getByRole("link", { name: "PDF" }).click();
  const shown = await answered;
  expect(shown.status()).toBe(200);
  expect(shown.headers()["content-type"]).toBe("application/pdf");
  const disposition = shown.headers()["content-disposition"] ?? "";
  expect(disposition).toMatch(/^inline; filename="/);
  expect(/filename="([^"]*)"/.exec(disposition)?.[1]).toMatch(named);
  await (await opened).close();

  // The customer's email carries it, under the same name.
  const received = await newEmail(email);
  expect(received.attachments).toHaveLength(1);
  expect(received.attachments[0]).toMatch(named);

  // See the message ends with the file, as a mail app shows it, which opens the PDF in a tab of its own.
  const api = await asAdmin();
  const listed = (await (await api.get(`/api/v1/admin/emails?q=${encodeURIComponent(email)}&limit=5`)).json()) as {
    items: { id: number }[];
  };
  await api.dispose();
  await page.goto(`/admin/emails/${listed.items[0]!.id}`);
  const frame = page.locator("iframe.bc-mail-frame");
  const pdf = `/api/v1/admin/invoices/${encodeURIComponent(number)}/pdf`;
  await expect
    .poll(() =>
      frame.evaluate((el: HTMLIFrameElement) =>
        [...el.contentDocument!.querySelectorAll("a")].map((a) => a.getAttribute("href")),
      ),
    )
    .toEqual([null, pdf]);
  await expect(page.frameLocator("iframe.bc-mail-frame").getByText(/PDF, 1 page/)).toBeVisible();
  const fromMessage = page.context().waitForEvent("response", (r) => r.url().endsWith(pdf));
  await page.frameLocator("iframe.bc-mail-frame").getByRole("link", { name: named }).click();
  expect((await fromMessage).headers()["content-type"]).toBe("application/pdf");

  // The customer's link saves it, under the same name.
  const link = new RegExp(`${literally(ADDRESS)}/i/[A-Za-z0-9_-]+`).exec(received.text)?.[0];
  expect(link, `a link in the email to ${email}:\n${received.text}`).toBeTruthy();
  const visitor = await browser.newContext({ locale: "en-US" });
  const theirs = await visitor.newPage();
  await theirs.goto(link!);
  const saving = theirs.waitForEvent("download");
  await theirs.getByRole("link", { name: "Download PDF" }).click();
  const download = await saving;
  expect(download.suggestedFilename()).toMatch(named);
  expect(
    readFileSync(await download.path())
      .subarray(0, 5)
      .toString(),
  ).toBe("%PDF-");
  await visitor.close();

  // The customer's page opens their statement, named for their initials and the month, in a tab of its own.
  const lookup = await asAdmin();
  const found = (await (await lookup.get(`/api/v1/admin/customers?q=${encodeURIComponent(customer)}`)).json()) as {
    items: { slug: string }[];
  };
  await lookup.dispose();
  const slug = found.items[0]!.slug;
  await page.goto(`/admin/customers/${slug}/invoices`);
  const statement = page
    .context()
    .waitForEvent("response", (r) => r.url().endsWith(`/api/v1/admin/customers/${slug}/statement`));
  const statementTab = page.context().waitForEvent("page");
  await page.locator(".card .bc-acts").getByRole("link", { name: "Statement" }).click();
  const drawn = await statement;
  expect(drawn.status()).toBe(200);
  expect(drawn.headers()["content-type"]).toBe("application/pdf");
  expect(drawn.headers()["content-disposition"]).toMatch(/^inline; filename="Statement-AC-\d{4}-\d{2}\.pdf"/);
  await (await statementTab).close();
});

test("invoices chosen on the list save as their PDFs in one zip, a draft chosen beside them adding nothing", async ({
  page,
}) => {
  const customer = mine("Fernhill Florists");
  const email = `${mine("accounts").replaceAll(" ", "-").toLowerCase()}@fernhill.example`;
  const slug = await added(customer, "Ines Okafor", email);
  const api = await asAdmin();
  const numbers: string[] = [];
  for (const title of ["Spring planting", "Summer care"]) {
    const id = await draftFor(slug, email, mine(title));
    const sending = await api.post(`/api/v1/admin/invoices/drafts/${id}/send`, {
      data: { to: [email], subject: "Your invoice", message: "Here it is." },
    });
    expect(sending.status()).toBe(200);
    numbers.push(((await sending.json()) as { number: string }).number);
  }
  await api.dispose();
  await draftFor(slug, email, mine("Autumn tidy"));

  await page.goto(`/admin/invoices?customer=${slug}`);
  await signIn(page);
  await expect(page.locator("tbody tr")).toHaveCount(3);
  const bar = page.getByRole("region", { name: /chosen$/ });
  await expect(bar).toHaveCount(0);
  for (const number of numbers) {
    await page.getByRole("checkbox", { name: `Select ${number}` }).check();
  }
  await page.getByRole("checkbox", { name: "Select draft" }).check();
  await expect(bar).toContainText("3 chosen");

  const saving = page.waitForEvent("download");
  await bar.getByRole("link", { name: "Download PDFs" }).click();
  const download = await saving;
  expect(download.suggestedFilename()).toMatch(/^Invoices \d{4}-\d{2}-\d{2}\.zip$/);
  const zip = readFileSync(await download.path());
  expect(zip.subarray(0, 4).toString("latin1")).toBe("PK\u0003\u0004");
  // A zip keeps its files' names as they are, so each sent invoice's PDF is found by its name, and it ends with a record
  // counting its files (22 bytes, as it has no comment): the two sent, and nothing for the draft.
  for (const number of numbers) {
    expect(zip.includes(`${number} ${customer}`), `${number}'s PDF in the zip`).toBe(true);
  }
  const end = zip.subarray(zip.length - 22);
  expect(end.readUInt32LE(0)).toBe(0x06054b50);
  expect(end.readUInt16LE(10)).toBe(2);

  await bar.getByRole("button", { name: "Clear" }).click();
  await expect(bar).toHaveCount(0);
  await expect(page.getByRole("checkbox", { name: "Select all" })).not.toBeChecked();
});

// The fees are settings every test paying on the shared server would be offered, so this test has a server to itself,
// with its first Admin, on a port no other test running at once has.
test("an invoice and its email name a card, PayPal and a bank account as the ways to pay, each fee said", async () => {
  const own = await startWithAdmin(OWN_SERVERS + test.info().parallelIndex);
  try {
    const api = await asAdmin(own.address);
    const fees = await api.patch("/api/v1/admin/settings/payments", {
      data: {
        card_fee: true,
        card_fee_percent: 3,
        card_fee_fixed: 0,
        paypal_fee: true,
        paypal_fee_percent: 3.5,
        paypal_fee_fixed: 0,
      },
    });
    expect(fees.status()).toBe(200);
    const email = "office@harborpine.example";
    const id = await drafted("Harbor Pine Dental", "Dana Whitlock", email, "Website care, January", own.address);
    const sending = await api.post(`/api/v1/admin/invoices/drafts/${id}/send`, {
      data: { to: [email], subject: "New invoice: Website care, January", message: "Here is this month's invoice." },
    });
    expect(sending.status()).toBe(200);
    const { number } = (await sending.json()) as { number: string };

    // The email names the ways its button pays by, each fee said, and a bank account's none.
    const received = await newEmail(email, 0, own.log);
    expect(received.text).toContain(
      "Pay by card (a 3% fee is added), with PayPal (a 3.5% fee) or from a bank account (no fee).",
    );
    // The PDF says the same in its note on paying, at the portal's address.
    const pdf = await api.get(`/api/v1/admin/invoices/${encodeURIComponent(number)}/pdf`);
    expect(pdf.status()).toBe(200);
    expect(pdfText(await pdf.body())).toContain(
      `Pay online at ${new URL(own.address).host}: card (a 3% processing fee is added), PayPal (a 3.5% fee) or ` +
        "bank account (no fee).",
    );
    await api.dispose();
  } finally {
    await own.stop();
  }
});

test("a number another invoice takes while the send window is open is written into the email before it goes", async ({
  page,
}) => {
  const customer = mine("Alder Creek Books");
  const email = `${mine("ap").replaceAll(" ", "-").toLowerCase()}@aldercreek.example`;
  const title = mine("Bookkeeping, December");
  const id = await drafted(customer, "Wren Ellis", email, title);
  const annex = `annex-${email}`;
  const other = await drafted(mine("Alder Creek Annex"), "Wren Ellis", annex, mine("Annex bookkeeping"));

  await page.goto(`/admin/invoices/drafts/${id}`);
  await signIn(page);
  await page.locator(".bc-head").getByRole("button", { name: "Send", exact: true }).click();
  const sending = page.getByRole("dialog", { name: `Send the invoice to ${customer}` });
  const message = sending.getByRole("textbox", { name: "Message" });
  await expect(message).toHaveValue(/Here is invoice \S+, for /);
  const was = /Here is invoice (\S+), for /.exec(await message.inputValue())![1]!;

  // The other draft is sent meanwhile, with an email written for no number, which goes as it is; it takes the number
  // the window was opened with, or one past it where another test sent first.
  const api = await asAdmin();
  const by = await api.post(`/api/v1/admin/invoices/drafts/${other}/send`, {
    data: { to: [annex], subject: "Your invoice", message: "Here it is." },
  });
  expect(by.status()).toBe(200);
  await api.dispose();

  // So sending this one is refused, and the window writes in the number it would have now, and says so.
  await sending.getByRole("button", { name: "Send invoice" }).click();
  const warning = sending.getByRole("alert").filter({ hasText: "While this window was open" });
  await expect(warning).toContainText(`Where the email said ${was}, it now says`);
  const now = /moved on to (\S+)\./.exec((await warning.textContent()) ?? "")![1]!;
  expect(now).not.toBe(was);
  await expect(message).toHaveValue(new RegExp(`Here is invoice ${literally(now)}, for `));
  await expect(sending.locator(".alert-info")).toContainText(`Sending gives it the number ${now}.`);

  // Checked, it is sent, and its email names the number it has.
  await sent(page, id);
  await expect(page).toHaveURL(/\/admin\/invoices\/[^/]+$/);
  const number = decodeURIComponent(new URL(page.url()).pathname.split("/").at(-1)!);
  expect((await newEmail(email)).text).toContain(`Here is invoice ${number}, for ${title}.`);
  expect((await newEmail(annex)).text).toContain("Here it is.");
});

test("staff schedule a draft to be sent later, find it on the list and in Coming up, and call the send off", async ({
  page,
}) => {
  const customer = mine("Birch Hollow Florist");
  const email = `${mine("orders").replaceAll(" ", "-").toLowerCase()}@birchhollow.example`;
  const title = mine("Shop website, December");
  const id = await drafted(customer, "Ada Moss", email, title);

  // Scheduled from the send window's Send later, for tomorrow morning.
  await page.goto(`/admin/invoices/drafts/${id}`);
  await signIn(page);
  await page.locator(".bc-head").getByRole("button", { name: "Send", exact: true }).click();
  const sending = page.getByRole("dialog", { name: `Send the invoice to ${customer}` });
  await expect(sending.getByRole("textbox", { name: "Subject" })).toHaveValue(`New invoice: ${title}`);
  await sending.getByRole("button", { name: "Send later" }).click();
  await sending.getByRole("button", { name: /^Tomorrow morning/ }).click();
  await expect(toast(page, new RegExp(`^Scheduled to be sent .+, 8:00 AM, to ${literally(email)}\\.`))).toBeVisible();

  // The draft stays where it is, kept as it is until it goes.
  await expect(page).toHaveURL(`/admin/invoices/drafts/${id}`);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Draft invoiceScheduled");
  const waiting = page.getByRole("status").filter({ hasText: "Until then it stays as it is" });
  await expect(waiting).toContainText(`To ${email}, as ${ADMIN.name} scheduled it.`);
  await expect(page.getByRole("textbox", { name: "Title" })).toBeDisabled();
  await expect(page.locator(".bc-head").getByRole("button", { name: "Save draft" })).toHaveCount(0);

  // Badged on the list's Drafts tab, with when it goes.
  await page.goto("/admin/invoices?status=draft");
  await page.getByRole("searchbox", { name: "Find an invoice or a customer" }).fill(customer);
  const row = page.getByRole("row").filter({ hasText: customer });
  await expect(row).toContainText("Scheduled");
  await expect(row).toContainText(/Sends \w{3}, \w{3} \d+(, \d{4})?, 8:00 AM/);

  // In what BillCycle will send in the next 14 days, which opens the email it will be sent with, as the send would
  // write it now, and leads on to the draft.
  await page.goto("/admin/emails?status=queued");
  const coming = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Coming up" }) });
  const planned = coming.getByRole("row").filter({ hasText: customer });
  await expect(planned).toContainText(`${customer}, ${title}, $500.00`);
  await expect(planned).toContainText("1 email");
  await planned.getByRole("link", { name: "Scheduled invoice" }).click();
  await expect(page).toHaveURL(`/admin/emails/coming-up/invoices/${id}`);
  const head = page.locator(".bc-mail-head");
  await expect(head.locator(".subj")).toHaveText(`New invoice: ${title}`);
  await expect(head).toContainText(`Ada Moss <${email}>`);
  // It names the number it would take now, as the head says, which it takes only when it goes.
  const takes = head.locator("dt").filter({ hasText: "Number" }).locator("xpath=following-sibling::dd[1]");
  await expect(takes).toHaveText(
    /^It takes the next number when it goes: \S+, unless another invoice is sent first\.$/,
  );
  const number = /: (\S+), unless/.exec((await takes.textContent()) ?? "")![1]!;
  await expect
    .poll(() =>
      page.locator("iframe.bc-mail-frame").evaluate((el: HTMLIFrameElement) => el.contentDocument?.body?.textContent),
    )
    .toContain(`Here is invoice ${number}, for ${title}.`);
  await head.getByRole("link", { name: "Open the draft" }).click();
  await expect(page).toHaveURL(`/admin/invoices/drafts/${id}`);

  // Called off, it is a draft that can be changed again, and Coming up has it no more.
  await waiting.getByRole("button", { name: "Cancel the send" }).click();
  await expect(toast(page, "The send is cancelled, and the draft can be changed again.")).toBeVisible();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Draft invoiceDraft");
  await expect(page.getByRole("textbox", { name: "Title" })).toBeEnabled();
  await page.goto("/admin/emails?status=queued");
  await expect(
    page.locator(".card").filter({ has: page.getByRole("heading", { name: "Coming up" }) }),
  ).not.toContainText(customer);
});

// inTwoMinutes is two minutes from now in zone, as the send window's day and time fields take it.
function inTwoMinutes(zone: string): { day: string; time: string } {
  const parts = Object.fromEntries(
    new Intl.DateTimeFormat("en-US", {
      timeZone: zone,
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
      hourCycle: "h23",
    })
      .formatToParts(new Date(Date.now() + 2 * 60_000))
      .map((p) => [p.type, p.value]),
  );
  return { day: `${parts.year}-${parts.month}-${parts.day}`, time: `${parts.hour}:${parts.minute}` };
}

test("BillCycle sends a draft itself when the time it was scheduled for comes, and the customer gets it", async ({
  page,
}) => {
  // The worker looks once a minute, so the send goes within a minute of its time, two minutes from now.
  test.setTimeout(240_000);
  const customer = mine("Larkspur Dental");
  const email = `${mine("front-desk").replaceAll(" ", "-").toLowerCase()}@larkspur.example`;
  const title = mine("Patient portal, December");
  const id = await drafted(customer, "Noor Haddad", email, title);

  // Scheduled for a day and a time chosen in the send window, two minutes from now where the business is. The server
  // reads them in the time zone the business has when the window schedules, and that zone is one setting on a server
  // every test shares, which Settings' own test moves (e2e/settings.spec.ts). Moved between reading it here and
  // scheduling, the time is read hours from the one meant, or as passed; so the moment the server took is checked, and
  // the send called off and scheduled again until it is the one meant.
  await page.goto(`/admin/invoices/drafts/${id}`);
  await signIn(page);
  const sending = page.getByRole("dialog", { name: `Send the invoice to ${customer}` });
  await expect(async () => {
    const api = await asAdmin();
    expect([200, 409]).toContain((await api.delete(`/api/v1/admin/invoices/drafts/${id}/schedule`)).status());
    const { time_zone } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { time_zone: string };
    await api.dispose();
    const at = inTwoMinutes(time_zone);
    await page.goto(`/admin/invoices/drafts/${id}`);
    await page.locator(".bc-head").getByRole("button", { name: "Send", exact: true }).click();
    await expect(sending.getByRole("textbox", { name: "Subject" })).toHaveValue(`New invoice: ${title}`);
    await sending.getByRole("button", { name: "Send later" }).click();
    await sending.getByRole("button", { name: "Choose a day and time…" }).click();
    await sending.getByLabel("Day").fill(at.day);
    await sending.getByLabel("Time").fill(at.time);
    const answered = page.waitForResponse(
      (r) => r.request().method() === "POST" && r.url().endsWith(`/api/v1/admin/invoices/drafts/${id}/schedule`),
    );
    await sending.getByRole("button", { name: "Schedule" }).click();
    const scheduled = await answered;
    expect(scheduled.status(), "the time, read where the business is").toBe(200);
    const { schedule } = (await scheduled.json()) as { schedule: { send_at: string } };
    expect(Date.parse(schedule.send_at) - Date.now(), "the wait for the moment the server took").toBeLessThan(150_000);
  }).toPass({ timeout: 90_000 });
  await expect(toast(page, new RegExp(`^Scheduled to be sent .+, to ${literally(email)}\\.`))).toBeVisible();

  // Sent by BillCycle once its time has come, with the number it took then, which the email names.
  const received = await (async () => {
    await expect
      .poll(() => inbox(email).length, { message: `the scheduled email to ${email}`, timeout: 200_000 })
      .toBe(1);
    return inbox(email)[0]!;
  })();
  expect(received.subject).toBe(`New invoice: ${title}`);
  const number = /Here is invoice (\S+), for /.exec(received.text)?.[1];
  expect(number, `the number in the email to ${email}:\n${received.text}`).toBeTruthy();

  // Its page says it was sent as scheduled, and by whom.
  await page.goto(`/admin/invoices/${encodeURIComponent(number!)}`);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(`${number}Due`);
  const history = page.locator(".card").filter({ has: page.getByRole("heading", { name: "History" }) });
  await expect(history).toContainText(`Sent to ${email}, as ${ADMIN.name} scheduled it`);
});

test("a link that opens nothing is the not-found page, at the address asked for", async ({ page }) => {
  await page.goto("/i/no-such-link");
  await expect(page.getByRole("heading", { level: 1, name: "Page not found" })).toBeVisible();
  await expect(page).toHaveURL("/i/no-such-link");
});

test("an invoice nobody has is the not-found page, at the address asked for", async ({ page }) => {
  await page.goto("/admin/invoices/INV-1999-0001");
  await signIn(page);
  await expect(page.getByRole("heading", { level: 1, name: "Page not found" })).toBeVisible();
  await expect(page).toHaveURL("/admin/invoices/INV-1999-0001");
});
