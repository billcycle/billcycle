// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { typeCard } from "./card";
import { emailTitled, inbox, newEmail } from "./mail";
import { ADDRESS, ADMIN, OWN_SERVERS } from "./server";
import { openSignInLink } from "./signin";
import { startWithAdmin, type Started } from "./start";

// Signing in to the portal through the real server. A customer's contact asks for a link at the sign-in page, reads it
// in their email (the server's log, as a development server writes email), and opens it to their account. Opened in a
// browser that did not ask for it, as any invitation is, a link says whom it is for and waits for Sign in to be
// pressed; where somebody else is signed in, it says that too, and they stay so until it is. The link works once:
// opened again, it says so with the address filled in, to send another in one click. The page answers alike for an
// address nobody has, and a wrong password says only that the two do not match. Signed in, the overview says
// what the customer owes once an invoice is sent them, and signing out leaves it; their invoices are listed, found, and
// opened, each with its PDF, and the statement of their account is a click away. Payments lists what they paid, each
// payment with the invoices it paid and its receipt, which the overview's Recent payments and the box of an invoice
// paid in full offer too. Subscriptions lists what bills them on a schedule, each with its next invoice and what it
// paid this year, and opens one, with the invoice it makes next and those it sent, which open. A customer cancels one,
// is emailed, and keeps it; cancelled again, staff see who cancelled it and why, and keep it going as the customer asked;
// and the customer asks staff for a change, who are emailed. Company details changes the name and address their invoices print, which staff then see, and
// the addresses invoices go to. Signing in adds a password, which then signs in, signs out of another browser, and
// takes the password away again. Emails turns reminders off and on, and opens an email sent the customer as it landed,
// leading to its invoice. A customer who comes in at staff's sign-in, or from an invoice's link, is shown the way to
// their own. Staff invite a new customer's contact, who signs in from the invitation, which then says it has run out,
// and send them a sign-in link from the customer's form; the list says who has visited. Staff view a customer's portal
// as its contact sees it, from the customer's page and an invoice's, under a strip that says so, where nothing can be
// changed, and stop viewing to go back. Staff see the autopay a customer turned on, on the customer's page, and turn it
// off, which the portal then says. Staff turn autopay on with a support code the customer reads back, or send the
// contact a link that signs them in at the subscription, to turn it on themselves. A customer whose autopay card runs out
// before its next charge is warned on Payment methods and emailed, and replaces it there. Autopay declined at a
// subscription's invoice is shown to staff on Home, in the customers list, on the invoice, on Payments' Failed tab and
// the try's page, and in search, whose Try now the bank declines again; once the customer replaces the card, Try now
// pays the invoice, which staff's lists and the portal say autopay paid: the invoice is named by its run's month,
// Payments counts the payment as autopay's, and the overview shows the subscription beside it, while an invoice made by
// hand says it waits for the customer. Autopay's last try at an invoice, declined, pauses it, and staff's pages of the
// customer say at which invoice. One server serves every test in both browsers (e2e/global-setup.ts), so each test's
// customer has an address no other test uses; the test of the last try has a server to itself, where autopay tries
// once.

// mine is an address no other test uses, in either browser, on a retry included.
function mine(who: string): string {
  const info = test.info();
  return `${who}.${info.project.name}.${info.workerIndex}.${info.retry}@harborpine.example`;
}

// staff is the admin API, signed in as the Admin every test shares.
async function staff(): Promise<APIRequestContext> {
  const api = await request.newContext({ baseURL: ADDRESS });
  const signedIn = await api.post("/api/v1/admin/sessions", {
    data: { username: ADMIN.username, password: ADMIN.password },
  });
  expect(signedIn.status()).toBe(201);
  return api;
}

// addCustomer adds a customer, as staff do, whose contact is Dana Whitlock at email, with any more of its fields, and
// returns its slug.
async function addCustomer(name: string, email: string, more: Record<string, unknown> = {}): Promise<string> {
  const api = await staff();
  const added = await api.post("/api/v1/admin/customers", { data: { name, contact: "Dana Whitlock", email, ...more } });
  expect(added.status()).toBe(201);
  const { slug } = (await added.json()) as { slug: string };
  await api.dispose();
  return slug;
}

// sendInvoice sends the customer an invoice dated today for one line of cents, due in 30 days, and returns its number.
async function sendInvoice(customer: string, email: string, title: string, cents: number): Promise<string> {
  const api = await staff();
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const made = await api.post("/api/v1/admin/invoices", {
    data: {
      customer,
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
          description: title,
          details: "",
          quantity: 1000,
          unit_price: cents,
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
    data: { to: [email], subject: `New invoice: ${title}`, message: "Here is this month's invoice." },
  });
  expect(sent.status()).toBe(200);
  const { number } = (await sent.json()) as { number: string };
  await api.dispose();
  return number;
}

// network is an address of a network of its own, for each link a test asks for: the server takes only so many sign-in
// links from one network, and every test runs on this machine, which the server trusts as its proxy (e2e/start.ts).
let networks = 0;
function network(): string {
  const info = test.info();
  return `10.${info.project.name === "firefox" ? 2 : 1}.${info.workerIndex % 250}.${(networks++ % 250) + 1}`;
}

// signIn signs the customer whose contact is at email in to the portal, with a link emailed to them, as they would. It
// waits for the sign-in email itself, the newest of them: an invoice sent just before can still be on its way, and
// arrive after it.
async function signIn(page: Page, email: string): Promise<void> {
  const links = () => inbox(email).filter((m) => m.subject === "Sign-in link");
  const seen = links().length;
  const api = await request.newContext({ baseURL: ADDRESS, extraHTTPHeaders: { "X-Forwarded-For": network() } });
  expect((await api.post("/api/v1/portal/sign-in-links", { data: { email } })).status()).toBe(200);
  await api.dispose();
  await expect
    .poll(() => links().length, { message: `a sign-in link to ${email}`, timeout: 15_000 })
    .toBeGreaterThan(seen);
  await openSignInLink(page, signInLink(links().at(-1)!.text));
  await expect(page).toHaveURL("/");
}

// signInLink is the link to sign in in an email, which leads back to the server under test.
function signInLink(text: string): string {
  const link = new RegExp(`${ADDRESS.replaceAll(".", "\\.")}/sign-in/link#[A-Za-z0-9_-]+`).exec(text)?.[0];
  if (!link) {
    throw new Error(`there is no sign-in link in:\n${text}`);
  }
  return link;
}

test("a customer signs in to the portal with a link emailed to them, which works once", async ({ page, browser }) => {
  const email = mine("dana");
  const name = `Harbor & Pine Dental ${test.info().project.name} ${test.info().workerIndex}`;
  await addCustomer(name, email);

  // The account asks who is there first.
  await page.goto("/");
  await expect(page).toHaveURL("/sign-in");
  await expect(page.getByRole("heading", { level: 1, name: "Sign in" })).toBeVisible();
  await page.getByLabel("Email").fill(` ${email.toUpperCase()} `);
  await page.getByRole("button", { name: "Email me a sign-in link" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Check your email" })).toBeVisible();
  await expect(page.getByText("a sign-in link is on its way. It works once, within 15 minutes")).toBeVisible();

  const mail = await newEmail(email);
  expect(mail.subject).toBe("Sign-in link");
  expect(mail.text).toContain("Hi Dana,");
  const link = signInLink(mail.text);

  // Opened in another browser, which did not ask for it, it says whom it is for and waits for Sign in to be pressed,
  // which leaves it as it was.
  const elsewhere = await browser.newContext();
  const other = await elsewhere.newPage();
  await other.goto(link);
  await expect(other.getByRole("heading", { level: 1, name: "Sign in as Dana Whitlock" })).toBeVisible();
  await expect(other.getByText(`This link was sent to ${email} and opens ${name}.`)).toBeVisible();
  await expect(other.getByRole("button", { name: "Sign in", exact: true })).toBeVisible();
  await expect(other).toHaveURL(/\/sign-in\/link#/);

  // Opened where it was asked for, it signs in by itself, and leaves for the account in place of itself.
  await page.goto(link);
  await expect(page).toHaveURL("/");
  await expect(page.getByRole("heading", { level: 1, name: "Welcome, Dana" })).toBeVisible();
  // Signed in, the sign-in page goes on to the account.
  await page.goto("/sign-in");
  await expect(page).toHaveURL("/");

  // In the other browser, the same link says it has run out, with the address it went to, to send another: pressed
  // now, as it was opened before, and as opened again.
  await other.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(other).toHaveURL("/sign-in?link=expired");
  await other.goto(link);
  await expect(other).toHaveURL("/sign-in?link=expired");
  await expect(other.getByRole("alert")).toContainText("That sign-in link has expired.");
  await expect(other.getByLabel("Email")).toHaveValue(email);
  await other.getByRole("button", { name: "Email me a new link" }).click();
  await expect(other.getByRole("heading", { level: 1, name: "Check your email" })).toBeVisible();
  await expect(other).toHaveURL("/sign-in");
  await newEmail(email, 1);
  await elsewhere.close();
});

test("a link for somebody else, opened where a customer is signed in, says whose it is, and signs nobody out until Sign in is pressed", async ({
  page,
}) => {
  const [dana, ivy] = [mine("dana-stays"), mine("ivy")];
  const at = `${test.info().project.name} ${test.info().workerIndex}`;
  await addCustomer(`Harbor & Pine Dental ${at} stays`, dana);
  await addCustomer(`Kestrel Law ${at}`, ivy, { contact: "Ivy Moss" });
  await signIn(page, dana);
  await expect(page.getByRole("heading", { level: 1, name: "Welcome, Dana" })).toBeVisible();

  const api = await request.newContext({ baseURL: ADDRESS, extraHTTPHeaders: { "X-Forwarded-For": network() } });
  expect((await api.post("/api/v1/portal/sign-in-links", { data: { email: ivy } })).status()).toBe(200);
  await api.dispose();
  const link = signInLink((await newEmail(ivy)).text);

  // Dana stays as she is, and the link is not used.
  await page.goto(link);
  await expect(page.getByRole("heading", { level: 1, name: "Sign in as Ivy Moss" })).toBeVisible();
  await expect(page.getByText(`This link was sent to ${ivy} and opens Kestrel Law ${at}.`)).toBeVisible();
  await expect(page.getByRole("alert")).toHaveText(
    `You are signed in as Dana Whitlock, ${dana}. Signing in with this link ends that on this device.`,
  );
  await page.getByRole("button", { name: "Stay as Dana Whitlock" }).click();
  await expect(page).toHaveURL("/");
  await expect(page.getByRole("heading", { level: 1, name: "Welcome, Dana" })).toBeVisible();

  // Opened again and pressed, Ivy is signed in, in Dana's place.
  await openSignInLink(page, link);
  await expect(page).toHaveURL("/");
  await expect(page.getByRole("heading", { level: 1, name: "Welcome, Ivy" })).toBeVisible();
});

test("staff invite a new customer's contact, who signs in from the invitation, and send them a link from the form", async ({
  page,
  browser,
}) => {
  const email = mine("invited");
  const name = `Harbor & Pine Dental ${test.info().project.name} ${test.info().workerIndex} invited`;

  // Staff add the customer, with the invitation's switch on as it starts, naming the contact once typed.
  await page.goto("/admin/customers/new");
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await page.getByRole("textbox", { name: "Company name" }).fill(name);
  await page.getByLabel("Contact", { exact: true }).fill("Dana Whitlock");
  await page.getByRole("textbox", { name: "Email", exact: true }).fill(email);
  await expect(page.getByRole("switch", { name: "Invite Dana Whitlock to the portal when saved" })).toBeChecked();
  await page.getByRole("button", { name: "Save customer" }).click();
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
  const details = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Details" }) });
  await expect(details).toContainText(/Invited \w+ \d+, not signed in yet/);
  await expect(page.locator(".bc-tl")).toContainText(`${ADMIN.name} invited the contact to the portal, at ${email}`);
  const customer = page.url();

  // The invitation welcomes the contact, and its link works for a week.
  const invitation = await newEmail(email);
  expect(invitation.subject).toMatch(/^Welcome to .+ billing$/);
  expect(invitation.text).toContain("Hi Dana,");
  expect(invitation.text).toContain(`has set up a billing account for ${name}.`);
  expect(invitation.text).toContain("The link works once, within 7 days.");
  expect(invitation.text).toContain(`Sent because ${ADMIN.name} at`);
  const link = signInLink(invitation.text);

  // The contact opens it in their own browser, which says whom it is for, and is in once they press Sign in.
  const theirs = await browser.newContext();
  const contact = await theirs.newPage();
  await openSignInLink(contact, link);
  await expect(contact).toHaveURL("/");
  await expect(contact.getByRole("heading", { level: 1, name: "Welcome, Dana" })).toBeVisible();
  await theirs.close();

  // Opened again, it says the invitation has run out, and how long one works.
  const later = await browser.newContext();
  const again = await later.newPage();
  await again.goto(link);
  await expect(again).toHaveURL("/sign-in?link=expired");
  await expect(again.getByRole("alert")).toHaveText(
    "That invitation has expired. An invitation works once, within 7 days of being sent. Send yourself a sign-in link.",
  );
  await expect(again.getByLabel("Email")).toHaveValue(email);
  await later.close();

  // Staff see the visit, and send a sign-in link from the customer's form, which says who sent it.
  await page.reload();
  await expect(details).toContainText(/Last visit \w+ \d+/);
  await page.goto(`${customer}/edit`);
  const portal = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Customer portal" }) });
  await expect(portal).toContainText("Dana Whitlock");
  await expect(portal).toContainText(
    new RegExp(`${email.replaceAll(".", "\\.")} · signs in with an emailed link · last visit`),
  );
  await portal.getByRole("button", { name: "Send a sign-in link" }).click();
  await expect(page.getByRole("status")).toContainText(
    `A sign-in link is on its way to ${email}. It works once, within 15 minutes.`,
  );
  const sent = await newEmail(email, 1);
  expect(sent.subject).toBe("Sign-in link");
  expect(sent.text).toContain(`${ADMIN.name} sent you this link, to sign in to your`);
  expect(sent.text).not.toContain("If you did not ask for it");
  await page.goto(customer);
  await expect(page.locator(".bc-tl")).toContainText(`${ADMIN.name} sent the contact a sign-in link, at ${email}`);

  // The list says who has visited, and finds them among those who have.
  await page.goto(`/admin/customers?portal=visited&q=${encodeURIComponent(email)}`);
  const row = page.getByRole("row").filter({ hasText: name });
  await expect(row).toContainText(/Visited \w+ \d+/);
  await page.getByRole("combobox", { name: "Portal" }).selectOption("never");
  await expect(page).toHaveURL(/portal=never/);
  await expect(page.getByText("Nothing here matches. Try other filters.")).toBeVisible();
});

test("the sign-in page says nothing of who is a customer", async ({ page }) => {
  await page.goto("/sign-in");
  await page.getByLabel("Email").fill(mine("nobody"));
  await page.getByRole("button", { name: "Email me a sign-in link" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Check your email" })).toBeVisible();
  await page.getByRole("button", { name: "Use a different email" }).click();

  // A password for an address nobody has is answered as a wrong one is.
  await page.getByRole("button", { name: "Sign in with a password" }).click();
  await page.getByLabel("Email").fill(mine("nobody"));
  await page.getByLabel("Password").fill("harbor-pine-front-desk");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page.getByRole("alert")).toHaveText(
    "That email and password do not match. Check both, or email yourself a sign-in link.",
  );
  await expect(page.getByLabel("Password")).toHaveValue("");
});

test("a customer's overview says what they owe once an invoice is sent them, and signing out leaves it", async ({
  page,
}) => {
  const email = mine("overview");
  const name = `Harbor & Pine Dental ${test.info().project.name} ${test.info().workerIndex} overview`;
  const slug = await addCustomer(name, email);
  await signIn(page, email);

  // Sent nothing yet, they are welcomed, and owe nothing.
  await expect(page.getByRole("heading", { level: 1, name: "Welcome, Dana" })).toBeVisible();
  await expect(page.getByText(`Billing for ${name}`)).toBeVisible();
  await expect(page.getByRole("heading", { name: "No invoices yet" })).toBeVisible();
  const card = page.locator(".bc-acard");
  await expect(card).toContainText("$0.00");
  await expect(card).toContainText("Nothing to pay. Thank you.");

  // Sent one, they see it to pay, and their balance over the year.
  const number = await sendInvoice(slug, email, "Website care, December", 50_000);
  await page.reload();
  await expect(page.getByRole("heading", { level: 1, name: "Hello, Dana" })).toBeVisible();
  await expect(card).toContainText("$500.00");
  await expect(card).toContainText("1 invoice · next due");
  await expect(page.getByRole("img", { name: "Your balance over the last twelve months" })).toBeVisible();
  const row = page.getByRole("row", { name: new RegExp(number) });
  await expect(row).toContainText("Website care, December");
  await expect(row).toContainText("in 4 weeks");
  await expect(row).toContainText("$500.00");

  // Signing out, from the menu by their name, leaves for the sign-in page, and the account asks who is there again.
  await page.getByRole("button", { name: "Dana Whitlock" }).click();
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page).toHaveURL("/sign-in");
  await page.goto("/");
  await expect(page).toHaveURL("/sign-in");
});

test("a customer at staff's sign-in, or on an invoice's link, is shown the way to their own sign-in", async ({
  page,
}) => {
  // At staff's door, under the card.
  await page.goto("/admin/");
  await page.getByRole("link", { name: "Customers sign in here" }).click();
  await expect(page).toHaveURL("/sign-in");
  await expect(page.getByRole("heading", { level: 1, name: "Sign in" })).toBeVisible();

  // On an invoice opened from its email: by the line under what is owed, and by the bar's Sign in.
  const email = mine("doors");
  const slug = await addCustomer(
    `Harbor & Pine Dental ${test.info().project.name} ${test.info().workerIndex} doors`,
    email,
  );
  await sendInvoice(slug, email, "Website care, December", 50_000);
  const link = new RegExp(`${ADDRESS.replaceAll(".", "\\.")}/i/[A-Za-z0-9_-]+`).exec((await newEmail(email)).text)?.[0];
  expect(link, `a link in the email to ${email}`).toBeTruthy();
  await page.goto(link!);
  const box = page.locator(".card").filter({ hasText: "Amount due" });
  await expect(box).toContainText("To see your account, sign in.");
  await box.getByRole("link", { name: "sign in" }).click();
  await expect(page).toHaveURL("/sign-in");
  await page.goBack();
  await page.getByRole("banner").getByRole("link", { name: "Sign in", exact: true }).click();
  await expect(page).toHaveURL("/sign-in");
  await expect(page.getByRole("heading", { level: 1, name: "Sign in" })).toBeVisible();
});

test("a customer lists their invoices, finds one, opens it, and downloads it and their statement", async ({ page }) => {
  const email = mine("invoices");
  const slug = await addCustomer(
    `Harbor & Pine Dental ${test.info().project.name} ${test.info().workerIndex} invoices`,
    email,
  );
  await signIn(page, email);
  const first = await sendInvoice(slug, email, "Workstation replacements", 233_730);
  const second = await sendInvoice(slug, email, "Patient portal integration", 195_750);
  await page.reload();

  // From the overview, every invoice to pay, the soonest due first: both are due in 30 days, so the first sent leads.
  await page.getByRole("link", { name: "All invoices" }).click();
  await expect(page).toHaveURL("/invoices");
  await expect(page.getByRole("heading", { level: 1, name: "Invoices" })).toBeVisible();
  await expect(page.getByText("$4,294.80 to pay · the next is due")).toBeVisible();
  const invoices = page.getByRole("navigation", { name: "Your account" }).getByRole("link", { name: /^Invoices/ });
  await expect(invoices).toHaveAttribute("aria-current", "page");
  await expect(invoices).toContainText("2 to pay");
  const toPay = page.locator(".card").filter({ has: page.getByRole("heading", { name: "To pay" }) });
  const rows = toPay.locator("tbody tr");
  await expect(rows).toHaveCount(2);
  await expect(rows.first()).toContainText(first);
  // Under them, the paid ones, of which there are none yet.
  const paid = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Paid", exact: true }) });
  await expect(paid).toContainText("No invoices paid this year.");

  // The search finds one by its amount, written as it is shown.
  const find = page.getByRole("searchbox", { name: "Find an invoice or amount" });
  await find.fill("$1,957.50");
  await expect(rows).toHaveCount(1);
  await expect(rows.first()).toContainText(second);
  await find.fill("");
  await expect(rows).toHaveCount(2);

  // The statement of the account is a PDF.
  const statement = await page.request.get((await page.getByRole("link", { name: "Statement" }).getAttribute("href"))!);
  expect(statement.status()).toBe(200);
  expect(statement.headers()["content-type"]).toBe("application/pdf");

  // A row opens its invoice: what is owed, the invoice as it was sent, its PDF, and the other one still open.
  await page
    .getByRole("row", { name: new RegExp(first) })
    .getByRole("cell")
    .nth(1)
    .click();
  await expect(page).toHaveURL(`/invoices/${first}`);
  await expect(page.getByRole("heading", { level: 1 })).toContainText(first);
  await expect(page.getByText("Amount due")).toBeVisible();
  await expect(page.getByRole("article", { name: `Invoice ${first}` })).toContainText("Workstation replacements");
  const pdf = await page.request.get((await page.getByRole("link", { name: "Download PDF" }).getAttribute("href"))!);
  expect(pdf.status()).toBe(200);
  expect(pdf.headers()["content-type"]).toBe("application/pdf");
  expect((await pdf.body()).subarray(0, 5).toString()).toBe("%PDF-");
  await page.getByRole("link", { name: second }).click();
  await expect(page).toHaveURL(`/invoices/${second}`);
  await expect(page.getByRole("heading", { level: 1 })).toContainText(second);

  // An invoice that is not theirs is no page of theirs at all.
  await page.goto("/invoices/INV-1999-0001");
  await expect(page.getByRole("heading", { level: 1, name: "Page not found" })).toBeVisible();
});

test("a customer sees what they paid, with each receipt, on Payments, the overview and the invoices it paid", async ({
  page,
}) => {
  const email = mine("payments");
  const slug = await addCustomer(
    `Harbor & Pine Dental ${test.info().project.name} ${test.info().workerIndex} payments`,
    email,
  );
  const first = await sendInvoice(slug, email, "Workstation replacements", 233_730);
  const second = await sendInvoice(slug, email, "Patient portal integration", 195_750);
  // Staff record a check that pays the first in full and some of the second.
  const api = await staff();
  const recorded = await api.post("/api/v1/admin/payments", {
    data: {
      customer: slug,
      amount: 283_730,
      method: "check",
      reference: "2901",
      invoices: [
        { number: first, amount: 233_730 },
        { number: second, amount: 50_000 },
      ],
      email_receipt: false,
    },
  });
  expect(recorded.status()).toBe(201);
  const { number } = (await recorded.json()) as { number: string };
  await api.dispose();
  const receipt = number.replace(/^PAY/, "RCT");
  await signIn(page, email);

  // The overview's Recent payments has it, with its receipt; All payments leads to the rest.
  const recent = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Recent payments" }) });
  await expect(recent).toContainText("$2,837.30");
  await expect(recent).toContainText("Check 2901");
  await expect(recent.getByRole("link", { name: `Receipt ${receipt}` })).toBeVisible();
  await recent.getByRole("link", { name: "All payments" }).click();

  // Payments: what they paid this year, and the check with the invoices it paid, how it came and its receipt.
  await expect(page).toHaveURL("/payments");
  await expect(page.getByRole("heading", { level: 1, name: "Payments" })).toBeVisible();
  await expect(
    page.getByRole("navigation", { name: "Your account" }).getByRole("link", { name: "Payments" }),
  ).toHaveAttribute("aria-current", "page");
  const figure = page.locator(".bc-kpi");
  await expect(figure).toContainText("Paid this year");
  await expect(figure).toContainText("$2,837.30");
  await expect(figure).toContainText("1 payment");
  const row = page.getByRole("row").filter({ hasText: receipt });
  await expect(row).toContainText(`for ${first}, ${second}`);
  await expect(row).toContainText("Check 2901");
  const saved = await page.request.get(
    (await row.getByRole("link", { name: `Receipt ${receipt}` }).getAttribute("href"))!,
  );
  expect(saved.status()).toBe(200);
  expect(saved.headers()["content-type"]).toBe("application/pdf");
  expect(saved.headers()["content-disposition"]).toMatch(/^attachment; filename="/);
  expect((await saved.body()).subarray(0, 5).toString()).toBe("%PDF-");

  // The invoice the check paid in full says how, with its receipt to download first.
  await page.goto(`/invoices/${first}`);
  const box = page.locator(".vstack > .card").first();
  await expect(box).toContainText(", by check");
  await expect(box).toContainText("Paid withCheck 2901");
  await expect(box).toContainText(`Receipt${receipt}`);
  const download = await page.request.get(
    (await box.getByRole("link", { name: "Download receipt" }).getAttribute("href"))!,
  );
  expect(download.status()).toBe(200);
  expect(download.headers()["content-type"]).toBe("application/pdf");

  // The second, part paid, lists the part of the check that went to it.
  await page.goto(`/invoices/${second}`);
  await expect(page.locator(".vstack > .card").first()).toContainText(/Paid \w{3} \d{1,2}, Check 2901\$500\.00/);

  // A receipt that is not theirs is not found.
  expect((await page.request.get("/api/v1/portal/payments/PAY-1999-0001/receipt")).status()).toBe(404);
});

// firstOf is the first of the month so many months after a day's, both written YYYY-MM-DD.
function firstOf(day: string, months: number): string {
  const [year, month] = day.split("-").map(Number);
  return new Date(Date.UTC(year!, month! - 1 + months, 1)).toISOString().slice(0, 10);
}

// longDay is a day as the pages write it in full, as January 1, 2027; month is its month and year, as January 2027.
const longDay = (day: string) =>
  new Date(`${day}T12:00:00Z`).toLocaleDateString("en-US", {
    month: "long",
    day: "numeric",
    year: "numeric",
    timeZone: "UTC",
  });
const month = (day: string) =>
  new Date(`${day}T12:00:00Z`).toLocaleDateString("en-US", { month: "long", year: "numeric", timeZone: "UTC" });

test("a customer sees their subscription, its next invoice and the invoices it sent, and opens one", async ({
  page,
}) => {
  const email = mine("subscriptions");
  const slug = await addCustomer(
    `Harbor & Pine Dental ${test.info().project.name} ${test.info().workerIndex} subscriptions`,
    email,
  );
  // Staff set up a subscription that starts today, the day's runs make its first invoice and email it, and a check
  // pays it.
  const api = await staff();
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const made = await api.post("/api/v1/admin/subscriptions", {
    data: {
      customer: slug,
      name: "Website hosting",
      lines: [{ description: "Website hosting, {month} {year}", quantity: 1000, unit_price: 4500 }],
      every_count: 1,
      every_unit: "months",
      on_day: 1,
      starts_on: today,
      terms_days: 15,
      ends: "never",
      send_itself: true,
    },
  });
  expect(made.status()).toBe(201);
  const { id } = (await made.json()) as { id: number };
  expect((await api.post("/api/v1/admin/dev/subscriptions/runs")).status()).toBe(200);
  const number = await firstInvoiceOf(api, id);
  const recorded = await api.post("/api/v1/admin/payments", {
    data: {
      customer: slug,
      amount: 4500,
      method: "check",
      reference: "2901",
      invoices: [{ number, amount: 4500 }],
      email_receipt: false,
    },
  });
  expect(recorded.status()).toBe(201);
  await api.dispose();
  await signIn(page, email);

  // Subscriptions lists it: what it bills and how often, since today, its next invoice on the first of next month, and
  // what it paid this year.
  const places = page.getByRole("navigation", { name: "Your account" });
  await places.getByRole("link", { name: "Subscriptions" }).click();
  await expect(page).toHaveURL("/subscriptions");
  await expect(page.getByRole("heading", { level: 1, name: "Subscriptions" })).toBeVisible();
  await expect(places.getByRole("link", { name: "Subscriptions" })).toHaveAttribute("aria-current", "page");
  const card = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Website hosting" }) });
  await expect(card).toContainText("Active");
  await expect(card).toContainText(`$45.00 every month, on the 1st · since ${longDay(today)}`);
  const next = firstOf(today, 1);
  await expect(card).toContainText(`Next invoice${longDay(next)}$45.00, `);
  await expect(card).toContainText("Paid this year$45.00");
  await expect(card).toContainText("1 invoice");

  // Manage opens it: the invoice its next run will make, line by line, and the invoice it sent, paid by check.
  await card.getByRole("link", { name: "Manage Website hosting" }).click();
  await expect(page).toHaveURL(`/subscriptions/${id}`);
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Website hosting");
  const coming = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Next invoice" }) });
  await expect(coming).toContainText(`${longDay(next)}, `);
  await expect(coming).toContainText(`Website hosting, ${month(next)}$45.00`);
  const sent = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Invoices" }) });
  await expect(sent).toContainText("1 this year");
  const row = sent.getByRole("row").filter({ hasText: number });
  await expect(row).toContainText(month(today));
  await expect(row).toContainText("Check 2901");
  await expect(row).toContainText("$45.00");

  // The row opens the invoice, paid.
  await row.getByRole("link", { name: number }).click();
  await expect(page).toHaveURL(`/invoices/${number}`);
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Paid");

  // Another customer's subscription is not found.
  expect((await page.request.get("/api/v1/portal/subscriptions/999999")).status()).toBe(404);
});

test("a customer cancels a subscription and keeps it, staff keep it going as asked, and a change is asked for", async ({
  page,
  browser,
}) => {
  const email = mine("cancelling");
  const name = `Wildflower Florist ${test.info().project.name} ${test.info().workerIndex} ${test.info().retry}`;
  const slug = await addCustomer(name, email);
  // Staff set up a subscription that starts today, whose first invoice the day's runs make and email.
  const api = await staff();
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const made = await api.post("/api/v1/admin/subscriptions", {
    data: {
      customer: slug,
      name: "Online store hosting",
      lines: [{ description: "Online store hosting, {month} {year}", quantity: 1000, unit_price: 24000 }],
      every_count: 1,
      every_unit: "months",
      on_day: 1,
      starts_on: today,
      terms_days: 15,
      ends: "never",
      send_itself: true,
    },
  });
  expect(made.status()).toBe(201);
  const { id } = (await made.json()) as { id: number };
  expect((await api.post("/api/v1/admin/dev/subscriptions/runs")).status()).toBe(200);
  await api.dispose();
  // It runs to the day before its next run, the last of this month.
  const next = firstOf(today, 1);
  const ends = new Date(Date.UTC(Number(next.slice(0, 4)), Number(next.slice(5, 7)) - 1, 0)).toISOString().slice(0, 10);
  const endsShort = new Date(`${ends}T12:00:00Z`).toLocaleDateString("en-US", {
    month: "short",
    day: "numeric",
    timeZone: "UTC",
  });
  await signIn(page, email);

  // Cancel at any time, under its invoices, asks first, and the page then says it is cancelled until the day it ends.
  await page.goto(`/subscriptions/${id}`);
  const stop = page.locator("[data-test=cancel]");
  await expect(stop).toContainText(`If you cancel now, it runs to ${longDay(ends)}`);
  await stop.getByRole("button", { name: "Cancel subscription" }).click();
  const asking = page.getByRole("dialog", { name: "Cancel Online store hosting?" });
  await expect(asking).toContainText(`Your services carry on until ${longDay(ends)}.`);
  await asking.getByRole("textbox", { name: "Why are you cancelling?" }).fill("Moving to a yearly plan");
  await asking.getByRole("button", { name: "Cancel my subscription" }).click();
  await expect(asking).toBeHidden();
  await expect(page.locator(".toast").filter({ hasText: "Subscription cancelled." })).toBeVisible();
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Cancelled");
  const told = page.getByRole("status").filter({ hasText: "You cancelled this subscription today" });
  await expect(told).toContainText(`It runs to ${longDay(ends)}`);
  await emailTitled(email, `Your subscription is cancelled: it ends ${endsShort}`);
  await emailTitled(ADMIN.email, `${name} cancelled their subscription`);

  // Keep my subscription undoes it.
  await told.getByRole("button", { name: "Keep my subscription" }).click();
  await expect(page.locator(".toast").filter({ hasText: "Your subscription carries on as before." })).toBeVisible();
  await expect(told).toBeHidden();
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Active");

  // Cancelled again, staff in another browser see who cancelled it, when and why, and keep it going as asked.
  await stop.getByRole("button", { name: "Cancel subscription" }).click();
  await asking.getByRole("textbox", { name: "Why are you cancelling?" }).fill("Closing the shop");
  await asking.getByRole("button", { name: "Cancel my subscription" }).click();
  await expect(asking).toBeHidden();
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Cancelled");
  const office = await browser.newContext();
  const admin = await office.newPage();
  await admin.goto(`/admin/subscriptions/${id}`);
  await admin.getByLabel("Username").fill(ADMIN.username);
  await admin.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await admin.getByRole("button", { name: "Sign in" }).click();
  await expect(admin.getByRole("heading", { level: 1 })).toContainText("Cancelled");
  await expect(admin.getByRole("status").filter({ hasText: "Cancelled by Dana Whitlock" })).toContainText(
    "“Closing the shop”",
  );
  const record = admin.locator(".card").filter({ has: admin.getByRole("heading", { name: "The cancellation" }) });
  await expect(record).toContainText("Dana Whitlock The account owner");
  await expect(record).toContainText(ADMIN.email);
  const before = admin.locator(".card").filter({ has: admin.getByRole("heading", { name: "Before it ends" }) });
  await before.getByRole("button", { name: "Keep it going" }).click();
  const keeping = admin.getByRole("dialog", { name: "Keep it going?" });
  await keeping.getByRole("textbox", { name: "How they asked" }).fill("By phone");
  await keeping.getByRole("button", { name: "Keep it going" }).click();
  await expect(keeping).toBeHidden();
  await expect(admin.locator(".toast").filter({ hasText: "It runs again." })).toBeVisible();
  await expect(admin.getByRole("heading", { level: 1 })).toContainText("Active");
  const history = admin.locator(".card").filter({ has: admin.getByRole("heading", { name: "History" }) });
  await expect(history).toContainText(`${ADMIN.name} kept it going, as the customer asked: By phone`);
  await office.close();

  // The customer asks for a change, which staff are emailed.
  await page.reload();
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Active");
  await page.getByRole("button", { name: "Ask for a change" }).click();
  const change = page.getByRole("dialog", { name: "Ask for a change" });
  await change.getByRole("combobox", { name: "What would you like?" }).selectOption({ label: "Pause it for a while" });
  await change.getByRole("textbox", { name: "Tell us more" }).fill("Closed for January");
  await change.getByRole("button", { name: "Send request" }).click();
  await expect(change).toBeHidden();
  await expect(page.locator(".toast").filter({ hasText: "Request sent." })).toBeVisible();
  const asked = await emailTitled(ADMIN.email, `${name} asked for a change to Online store hosting`);
  expect(asked.text).toContain("Closed for January");
});

test("a customer turns autopay on with a new card, changes its day, moves it to another card, and turns it off", async ({
  page,
}) => {
  const email = mine("autopay");
  const slug = await addCustomer(
    `Harbor & Pine Dental ${test.info().project.name} ${test.info().workerIndex} autopay`,
    email,
  );
  // A subscription that starts on the first of next month, due 15 days after each invoice.
  const api = await staff();
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const starts = firstOf(today, 1);
  const made = await api.post("/api/v1/admin/subscriptions", {
    data: {
      customer: slug,
      name: "Website care",
      lines: [{ description: "Website care, {month} {year}", quantity: 1000, unit_price: 9500 }],
      every_count: 1,
      every_unit: "months",
      on_day: 1,
      starts_on: starts,
      terms_days: 15,
      ends: "never",
      send_itself: true,
    },
  });
  expect(made.status()).toBe(201);
  const { id } = (await made.json()) as { id: number };
  await api.dispose();
  await signIn(page, email);
  const toast = (text: string) => page.locator(".toast").filter({ hasText: text });

  // Subscriptions says autopay is off; the subscription's own page turns it on.
  await page.goto("/subscriptions");
  const listed = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Website care" }) });
  await expect(listed).toContainText("AutopayOff");
  await listed.getByRole("link", { name: "Manage Website care" }).click();
  await expect(page).toHaveURL(`/subscriptions/${id}`);
  const autopay = page.locator('[data-test="autopay"]');
  await expect(autopay).toContainText("Autopay is off");
  await autopay.getByRole("button", { name: "Turn on autopay" }).click();

  // The window offers a new card, saved for autopay with nothing charged, the day it charges, and the words agreed to,
  // which follow the day, and name a PayPal account too, as the development server's stand-in for PayPal can save one.
  const turning = page.getByRole("dialog", { name: "Pay Website care automatically" });
  await expect(turning).toContainText(
    "Each invoice of this subscription is paid by itself, starting with the first: $95.00.",
  );
  await expect(turning).toContainText("Saved for autopay. Nothing is charged now.");
  const agree = turning.locator('[data-test="agree"]');
  await expect(agree).toContainText(
    /charge this card(, bank account)? or PayPal account for each of your subscription invoices on the day it is issued\./,
  );
  await turning.getByLabel(/^Its due date, 15 days later/).check();
  await expect(agree).toContainText(
    /charge this card(, bank account)? or PayPal account for each of your subscription invoices on its due date\./,
  );
  await typeCard(page, "4242 4242 4242 4242");
  await turning.getByRole("button", { name: "Turn on autopay" }).click();
  await expect(turning).toBeHidden();
  await expect(toast("Autopay is on. Visa ••4242 pays each invoice of this subscription.")).toBeVisible();
  await expect(autopay).toContainText("Autopay is on");
  // The account card beside every page says so, with the first charge to come.
  const account = page.locator(".bc-acard");
  await expect(account).toContainText("Autopay on · Visa ••4242");
  await expect(account).toContainText(/Next charge \$[\d.,]+ on /);
  // The words agreed to are kept as they were shown, so a card saved in the window is "this card, bank account or PayPal
  // account" there; the line above them names it.
  await expect(autopay.locator('[data-test="agreed"]')).toContainText(
    /^What you agreed toYou let .* charge this card(, bank account)? or PayPal account for each of your subscription invoices on its due date\./,
  );
  await expect(autopay.getByLabel(/^Its due date, 15 days later/)).toBeChecked();
  await expect(page.locator('[data-test="charges"]')).toContainText(/^Autopay will charge \$[\d.]+ to Visa ••4242 on /);

  // The day changes as it is chosen, agreed to in the words for it.
  await autopay.getByLabel(/^The day each invoice is issued/).check();
  await expect(toast("Autopay now charges each invoice the day it is issued.")).toBeVisible();
  await expect(autopay.locator('[data-test="agreed"]')).toContainText("on the day it is issued.");

  // Payment methods chips the card autopay charges, which can't be removed while it does; a card saved for autopay
  // takes it over, and the first can go.
  await autopay.getByRole("link", { name: "Use another method" }).click();
  await expect(page).toHaveURL("/payment-methods");
  const visa = page.locator(".bc-method").filter({ hasText: "Visa ••4242" });
  await expect(visa).toContainText("Autopay");
  await expect(visa).toContainText("Expires 12/30 · pays Website care");
  await expect(page.getByRole("button", { name: "Remove Visa ••4242" })).toBeDisabled();
  await page.getByRole("button", { name: "Add a card" }).click();
  const adding = page.getByRole("dialog", { name: "Add a card" });
  await expect(adding.getByRole("switch", { name: "Use it for autopay" })).toBeChecked();
  await expect(adding).toContainText("Autopay uses Visa ••4242 now, and moves to this card.");
  await expect(adding.locator('[data-test="agree"]')).toContainText(
    /charge this card for each of your subscription invoices on the day it is issued\./,
  );
  await typeCard(page, "5555 5555 5555 4444");
  await adding.getByRole("button", { name: "Save card" }).click();
  await expect(adding).toBeHidden();
  await expect(toast("Mastercard ••4444 is saved. Autopay charges it from now on.")).toBeVisible();
  await expect(page.locator(".bc-method").filter({ hasText: "Mastercard ••4444" })).toContainText("Autopay");
  await page.getByRole("button", { name: "Remove Visa ••4242" }).click();
  await expect(toast("Visa ••4242 is removed.")).toBeVisible();

  // Turned off, after asking, it charges nothing more.
  await page.goto("/subscriptions");
  await expect(listed).toContainText("AutopayOnMastercard ••4444");
  await page.goto(`/subscriptions/${id}`);
  await expect(autopay).toContainText("Mastercard ••4444 pays each invoice of this subscription.");
  await autopay.getByRole("button", { name: "Turn off autopay" }).click();
  const asking = page.getByRole("dialog", { name: "Turn off autopay?" });
  await asking.getByRole("button", { name: "Turn off autopay" }).click();
  await expect(asking).toBeHidden();
  await expect(toast("Autopay is off. Each invoice waits for you to pay it.")).toBeVisible();
  await expect(autopay).toContainText("Autopay is off");
  await expect(page.locator('[data-test="charges"]')).toHaveCount(0);
  await expect(account).toContainText("Autopay offTurn it on to pay your subscription automatically.");

  // The account owner was emailed each change but the last, as it was theirs.
  await expect
    .poll(
      () =>
        inbox(email)
          .map((m) => m.subject)
          .filter((subject) => subject.startsWith("Autopay")),
      {
        message: `autopay's emails to ${email}`,
        timeout: 15_000,
      },
    )
    .toEqual([
      "Autopay is on for your subscription",
      "Autopay now charges on the day each invoice is issued",
      "Autopay now charges Mastercard ••4444",
    ]);
});

test("staff see the autopay a customer turned on, keep its card, and turn it off, which the portal then says", async ({
  page,
  browser,
}) => {
  const email = mine("autopay-off");
  const name = `Harbor & Pine Dental ${test.info().project.name} ${test.info().workerIndex} autopay off`;
  const slug = await addCustomer(name, email);
  const api = await staff();
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const made = await api.post("/api/v1/admin/subscriptions", {
    data: {
      customer: slug,
      name: "Website care",
      lines: [{ description: "Website care, {month} {year}", quantity: 1000, unit_price: 9500 }],
      every_count: 1,
      every_unit: "months",
      on_day: 1,
      starts_on: firstOf(today, 1),
      terms_days: 15,
      ends: "never",
      send_itself: true,
    },
  });
  expect(made.status()).toBe(201);
  const { id } = (await made.json()) as { id: number };
  await api.dispose();

  // The customer turns autopay on from the subscription's page, with a new card, on the day each invoice is issued.
  await signIn(page, email);
  await page.goto(`/subscriptions/${id}`);
  const autopay = page.locator('[data-test="autopay"]');
  await autopay.getByRole("button", { name: "Turn on autopay" }).click();
  const turning = page.getByRole("dialog", { name: "Pay Website care automatically" });
  await typeCard(page, "4242 4242 4242 4242");
  await turning.getByRole("button", { name: "Turn on autopay" }).click();
  await expect(turning).toBeHidden();
  await expect(autopay).toContainText("Autopay is on");

  // Staff, in another browser, see it on the customer's Overview, and the day it charges in Details.
  const office = await browser.newContext();
  const admin = await office.newPage();
  await admin.goto(`/admin/customers/${slug}`);
  await admin.getByLabel("Username").fill(ADMIN.username);
  await admin.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await admin.getByRole("button", { name: "Sign in" }).click();
  const card = admin
    .locator(".card")
    .filter({ has: admin.getByRole("heading", { level: 2, name: "Autopay", exact: true }) });
  await expect(card).toContainText("On, turned on in the portal");
  await expect(card).toContainText("Visa ••4242");
  await expect(card).toContainText("PaysWebsite care");
  const details = admin.locator(".card").filter({ has: admin.getByRole("heading", { name: "Details" }) });
  await expect(details).toContainText("Autopay chargesOn the issue date, Dana's choice");

  // Payment methods chips the card it charges, which staff could remove (autopay would wait for another), and turns
  // autopay off after asking, keeping the card.
  await card.getByRole("link", { name: "Manage" }).click();
  await expect(admin).toHaveURL(`/admin/customers/${slug}/payment-methods`);
  const visa = admin.locator(".list-group-item").filter({ hasText: "Visa ••4242" });
  await expect(visa).toContainText("Pays by autopay");
  await expect(admin.getByRole("button", { name: "Remove Visa ••4242" })).toBeEnabled();
  const staffCard = admin.locator('[data-test="autopay"]');
  await expect(staffCard).toContainText("Website care is charged to Visa ••4242 on the issue date, Dana's choice.");
  await staffCard.getByRole("button", { name: "Turn autopay off" }).click();
  const asking = admin.getByRole("dialog", { name: `Turn autopay off for ${name}?` });
  await expect(asking).toContainText("Nobody is emailed that it is off, and the saved Visa ••4242 stays.");
  await asking.getByRole("button", { name: "Turn autopay off" }).click();
  await expect(asking).toBeHidden();
  await expect(admin.locator(".toast").filter({ hasText: `Autopay is off for ${name}.` })).toBeVisible();
  await expect(staffCard).toContainText("Autopay is off");
  await expect(staffCard).toContainText("Dana can turn autopay on in the portal.");
  await expect(staffCard.getByRole("button", { name: "Turn autopay off" })).toHaveCount(0);
  await expect(visa).toContainText("Saved, not on autopay");
  await expect(admin.getByRole("button", { name: "Remove Visa ••4242" })).toBeEnabled();
  // The Overview has no autopay card now, and its trail says who turned it off.
  await admin.locator(".bc-tabs").getByRole("link", { name: "Overview" }).click();
  await expect(details).not.toContainText("Autopay charges");
  await expect(card).toHaveCount(0);
  await expect(admin.locator(".bc-tl")).toContainText(`${ADMIN.name} turned off autopay`);
  await office.close();

  // The portal says it is off, beside every page too, and the customer was emailed only that it was on.
  await page.reload();
  await expect(autopay).toContainText("Autopay is off");
  await expect(page.locator('[data-test="account-autopay"]')).toContainText("Autopay off");
  await expect
    .poll(
      () =>
        inbox(email)
          .map((m) => m.subject)
          .filter((subject) => subject.startsWith("Autopay")),
      { message: `autopay's emails to ${email}`, timeout: 15_000 },
    )
    .toEqual(["Autopay is on for your subscription"]);
});

test("a customer changes their company's details, which staff then see, and where their invoices go", async ({
  page,
}) => {
  const email = mine("account");
  const name = `Harbor & Pine Dental ${test.info().project.name} ${test.info().workerIndex} account`;
  const slug = await addCustomer(name, email, { country: "US" });
  await signIn(page, email);

  // The account menu leads to Company details, as the places down the left do.
  await page.locator(".bc-acct").click();
  await page.locator(".bc-acct-menu").getByRole("link", { name: "Company details" }).click();
  await expect(page).toHaveURL("/account");
  await expect(page.getByRole("heading", { level: 1, name: "Company details" })).toBeVisible();
  const here = page.getByRole("navigation", { name: "Your account" }).getByRole("link", { name: "Company details" });
  await expect(here).toHaveAttribute("aria-current", "page");

  // What is typed shows in the box as invoices will print it, and is counted until it is saved.
  const box = page.getByTestId("bill-to");
  const status = page.locator(".card-footer [role=status]");
  await expect(status).toHaveText("No changes");
  const renamed = `${name} Family`;
  await page.getByLabel("Company name").fill(renamed);
  await page.getByLabel("Address", { exact: true }).fill("48 Commercial Street");
  await page.getByLabel("City").fill("Portland");
  await page.getByLabel("State").fill("ME");
  await page.getByLabel("ZIP code").fill("04101");
  await page.getByLabel("Tax ID").fill("01-2345678");
  await expect(box).toContainText("48 Commercial Street");
  await expect(box).toContainText("Tax ID 01-2345678");
  await expect(status).toHaveText("6 changes not saved yet");
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText(/^Saved\. Invoices from now on show your changes, and .+ been told\.$/)).toBeVisible();
  await expect(status).toContainText("Saved today at");
  await expect(page.locator(".bc-pbar")).toContainText(`Billing for ${renamed}`);

  // Staff see the company as it was saved, and who changed it.
  const api = await staff();
  const customer = (await (await api.get(`/api/v1/admin/customers/${slug}`)).json()) as Record<string, unknown>;
  expect(customer).toMatchObject({ name: renamed, tax_id: "01-2345678", city: "Portland", region: "ME" });
  const { items } = (await (await api.get(`/api/v1/admin/customers/${slug}/activity`)).json()) as {
    items: { actor_kind: string; actor_name: string; action: string }[];
  };
  expect(items[0]).toMatchObject({ actor_kind: "customer", actor_name: "Dana Whitlock", action: "customers.changed" });
  await api.dispose();
  await page.reload();
  await expect(page.getByLabel("Tax ID")).toHaveValue("01-2345678");

  // Invoices go to one more address, and then not; the last one stays.
  const books = mine("books");
  const listed = page.locator(".list-group-item");
  await expect(listed).toHaveCount(1);
  await expect(
    listed.first().getByRole("button", { name: `Remove ${email}, and stop sending invoices there` }),
  ).toBeDisabled();
  await page.getByLabel("Add an address").fill(books);
  await page.getByRole("button", { name: "Add", exact: true }).click();
  await expect(page.getByText(`Invoices go to ${books} too from now on.`)).toBeVisible();
  await expect(listed).toHaveCount(2);
  await page.getByRole("button", { name: `Remove ${books}, and stop sending invoices there` }).click();
  await expect(page.getByText(`Invoices no longer go to ${books}.`)).toBeVisible();
  await expect(listed).toHaveCount(1);
});

test("a customer adds a password and signs in with it, signs out of another browser, and takes the password away", async ({
  page,
  browser,
}) => {
  const email = mine("security");
  const slug = await addCustomer(
    `Harbor & Pine Dental ${test.info().project.name} ${test.info().workerIndex} security`,
    email,
  );
  await signIn(page, email);
  // Signed in in another browser too, to be signed out of from here.
  const elsewhere = await browser.newContext();
  const other = await elsewhere.newPage();
  await signIn(other, email);

  // The account menu leads to Signing in, as the places down the left do.
  await page.locator(".bc-acct").click();
  await page.locator(".bc-acct-menu").getByRole("link", { name: "Signing in" }).click();
  await expect(page).toHaveURL("/signing-in");
  await expect(page.getByRole("heading", { level: 1, name: "Signing in" })).toBeVisible();
  await expect(page.getByText(`To ${email}. Each link works once, within 15 minutes.`)).toBeVisible();
  const devices = page.locator(".list-group-item");
  await expect(devices).toHaveCount(2);
  await expect(devices.first()).toContainText("This device");

  // A password is ticked off against its rules as it is typed: neither the address it signs in with nor a common one.
  await page.getByRole("button", { name: "Add a password" }).click();
  const rule = (words: string) => page.locator("li", { hasText: words });
  await page.getByLabel("New password").fill(email);
  await expect(rule("Not your email address")).toHaveClass(/text-danger/);
  await page.getByLabel("New password").fill("qwertyuiop12");
  await expect(rule("Not a common password")).toHaveClass(/text-danger/);
  await page.getByLabel("New password").fill("harbor-pine-front-desk");
  await expect(page.getByText("Strong")).toBeVisible();
  await page.getByLabel("Type it again").fill("harbor-pine-front-desk");
  await page.getByRole("button", { name: "Save password" }).click();
  await expect(page.getByText("Password saved. Sign in with it, or with a link by email.")).toBeVisible();
  await expect(page.getByText(/^Set today at .+\. Either way works\.$/)).toBeVisible();

  // The other browser, signed out of from here, signs in again with the password.
  await devices
    .nth(1)
    .getByRole("button", { name: /^Sign out of / })
    .click();
  await expect(devices).toHaveCount(1);
  await other.reload();
  await expect(other).toHaveURL(/\/sign-in/);
  await other.getByRole("button", { name: "Sign in with a password" }).click();
  await other.getByLabel("Email").fill(email);
  await other.getByLabel("Password").fill("harbor-pine-front-desk");
  await other.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(other).toHaveURL("/");

  // Signing out everywhere else ends it again, and there is then nowhere else.
  await page.reload();
  await expect(devices).toHaveCount(2);
  await page.getByRole("button", { name: "Sign out everywhere else" }).click();
  await expect(devices).toHaveCount(1);
  await expect(page.getByRole("button", { name: "Sign out everywhere else" })).toBeDisabled();
  await other.reload();
  await expect(other).toHaveURL(/\/sign-in/);
  await elsewhere.close();

  // Taken away, the password is gone; the link works on.
  await page.getByRole("button", { name: "Remove" }).click();
  await expect(page.getByText("Password removed. Sign in with a link by email.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Add a password" })).toBeVisible();

  // Staff see each change on the customer's activity, as the contact's.
  const api = await staff();
  const { items } = (await (await api.get(`/api/v1/admin/customers/${slug}/activity`)).json()) as {
    items: { actor_name: string; action: string }[];
  };
  expect(items.slice(0, 3).map((e) => [e.actor_name, e.action])).toEqual([
    ["Dana Whitlock", "portal.password_removed"],
    ["Dana Whitlock", "portal.signed_out_elsewhere"],
    ["Dana Whitlock", "portal.password_set"],
  ]);
  await api.dispose();
});

test("a customer chooses what they get by email, and opens an email sent them as it landed", async ({ page }) => {
  const email = mine("emails");
  const name = `Harbor & Pine Dental ${test.info().project.name} ${test.info().workerIndex} emails`;
  const slug = await addCustomer(name, email);
  const number = await sendInvoice(slug, email, "Patient portal integration", 120000);
  await signIn(page, email);

  // The account menu leads to Emails, as the places down the left do.
  await page.locator(".bc-acct").click();
  await page.locator(".bc-acct-menu").getByRole("link", { name: "Emails" }).click();
  await expect(page).toHaveURL("/emails");
  await expect(page.getByRole("heading", { level: 1, name: "Emails" })).toBeVisible();
  const here = page.getByRole("navigation", { name: "Your account" }).getByRole("link", { name: "Emails" });
  await expect(here).toHaveAttribute("aria-current", "page");
  await expect(page.getByText(`Sent to ${email}.`)).toBeVisible();

  // Invoices keep coming to the only address they go to, and autopay's emails, support codes and sign-in links always
  // go; receipts turn off and on again, and reminders turn off, and on again. The Reminders switch is the person's own,
  // as Receipts and Quotes are, so staff see it off on the person and not on the whole customer, whose switch on the
  // customer's form is staff's: one person's choice leaves everybody else's reminders as they were.
  const invoices = page.getByRole("switch", { name: "Invoices" });
  await expect(invoices).toBeChecked();
  await expect(invoices).toBeDisabled();
  await expect(page.getByText("Always sent while no other address gets them.", { exact: false })).toBeVisible();
  await expect(page.getByRole("switch", { name: "Autopay" })).toBeDisabled();
  await expect(page.getByRole("switch", { name: "Support codes" })).toBeDisabled();
  await expect(page.getByRole("switch", { name: "Sign-in links" })).toBeDisabled();
  const receipts = page.getByRole("switch", { name: "Receipts" });
  await expect(receipts).toBeChecked();
  await receipts.uncheck();
  await expect(receipts).not.toBeChecked();
  await expect(receipts).toBeEnabled();
  await page.reload();
  await expect(receipts).not.toBeChecked();
  await receipts.check();
  await expect(receipts).toBeChecked();
  const reminders = page.getByRole("switch", { name: "Reminders" });
  await expect(reminders).toBeChecked();
  await reminders.uncheck();
  await expect(reminders).not.toBeChecked();
  await expect(reminders).toBeEnabled();
  const api = await staff();
  const customer = (await (await api.get(`/api/v1/admin/customers/${slug}`)).json()) as { reminders: boolean };
  expect(customer.reminders).toBe(true);
  const { items: people } = (await (await api.get(`/api/v1/admin/customers/${slug}/people`)).json()) as {
    items: { email: string; reminders: boolean }[];
  };
  expect(people.map((p) => [p.email, p.reminders])).toEqual([[email, false]]);
  await api.dispose();
  await page.reload();
  await expect(reminders).not.toBeChecked();
  await reminders.check();
  await expect(reminders).toBeChecked();

  // What was sent, the newest first: the sign-in link, then the invoice, which opens as it landed and leads to the
  // invoice it carried.
  const rows = page.locator("tbody tr");
  await expect(rows).toHaveCount(2);
  await expect(rows.nth(0)).toContainText("Sign-in link");
  await expect(rows.nth(1)).toContainText("New invoice: Patient portal integration");
  await rows.nth(1).locator("td").first().click();
  await expect(page).toHaveURL(/\/emails\/\d+$/);
  await expect(page.locator(".bc-mail-head")).toContainText("New invoice: Patient portal integration");
  await expect(page.locator(".bc-mail-head")).toContainText(`Dana Whitlock <${email}>`);
  await expect(page.frameLocator("iframe.bc-mail-frame").getByText("Here is this month's invoice.")).toBeVisible();
  await page.getByRole("link", { name: `Open ${number}` }).click();
  await expect(page).toHaveURL(`/invoices/${number}`);
});

test("staff view a customer's portal as its contact sees it, change nothing, and stop viewing", async ({ page }) => {
  const email = mine("viewed");
  const name = `Harbor & Pine Dental ${test.info().project.name} ${test.info().workerIndex} viewed`;
  const slug = await addCustomer(name, email);
  const number = await sendInvoice(slug, email, "Cleanings, December", 42_000);

  // From the customer's page, View as customer opens their portal, under the strip.
  await page.goto(`/admin/customers/${slug}`);
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
  await page.getByRole("button", { name: "View as customer" }).click();
  await expect(page).toHaveURL("/");
  const strip = page.locator(".bc-imp");
  await expect(strip).toContainText(`Viewing as ${name}. You see what Dana Whitlock sees.`);
  await expect(page.getByRole("heading", { level: 1, name: "Hello, Dana" })).toBeVisible();
  await expect(page.getByRole("row", { name: new RegExp(number) })).toContainText("$420.00");

  // Every page is there to read, and nothing can be changed, by the page or by asking the server.
  const places = page.getByRole("navigation", { name: "Your account" });
  await places.getByRole("link", { name: "Company details" }).click();
  await expect(page.getByRole("textbox", { name: "Company name" })).toHaveValue(name);
  await expect(page.getByRole("textbox", { name: "Company name" })).toBeDisabled();
  await places.getByRole("link", { name: "Signing in" }).click();
  await expect(page.getByRole("button", { name: "Add a password" })).toBeDisabled();
  await places.getByRole("link", { name: "Emails" }).click();
  await expect(page.getByRole("switch", { name: "Reminders" })).toBeDisabled();
  const refused = await page.request.put("/api/v1/portal/emails/reminders", { data: { on: false } });
  expect(refused.status()).toBe(403);
  expect(((await refused.json()) as { code: string }).code).toBe("viewing_only");

  // Stop viewing goes back to the customer, whose Activity says who looked and as whom, and whose contact has still not
  // visited.
  await strip.getByRole("button", { name: "Stop viewing" }).click();
  await expect(page).toHaveURL(`/admin/customers/${slug}`);
  await expect(page.locator(".bc-tl")).toContainText(`${ADMIN.name} viewed the portal as Dana Whitlock`);
  const details = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Details" }) });
  await expect(details).not.toContainText("Last visit");

  // From an invoice's page, View as customer opens that invoice; signing out of the portal stops viewing too.
  await page.goto(`/admin/invoices/${number}`);
  await page.getByRole("button", { name: "View as customer" }).click();
  await expect(page).toHaveURL(`/invoices/${number}`);
  await expect(page.getByRole("heading", { level: 1, name: new RegExp(number) })).toBeVisible();
  await expect(strip).toBeVisible();
  await page.getByRole("button", { name: "Dana Whitlock" }).click();
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page).toHaveURL(`/admin/customers/${slug}`);

  // The view over, the portal asks who is there.
  await page.goto("/");
  await expect(page).toHaveURL("/sign-in");
});

test("staff turn a customer's autopay on with the support code the customer reads back", async ({ page, browser }) => {
  const email = mine("support-code");
  const name = `Harbor & Pine Dental ${test.info().project.name} ${test.info().workerIndex} support code`;
  const slug = await addCustomer(name, email);

  // The customer saves a card in the portal, without autopay, which they have nothing to pay by yet.
  await signIn(page, email);
  await page.goto("/payment-methods");
  await page.getByRole("button", { name: "Add a card" }).click();
  const adding = page.getByRole("dialog", { name: "Add a card" });
  await typeCard(page, "4242 4242 4242 4242");
  await adding.getByRole("button", { name: "Save card" }).click();
  await expect(adding).toBeHidden();

  const api = await staff();
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const made = await api.post("/api/v1/admin/subscriptions", {
    data: {
      customer: slug,
      name: "Website care",
      lines: [{ description: "Website care, {month} {year}", quantity: 1000, unit_price: 9500 }],
      every_count: 1,
      every_unit: "months",
      on_day: 1,
      starts_on: firstOf(today, 1),
      terms_days: 15,
      ends: "never",
      send_itself: true,
    },
  });
  expect(made.status()).toBe(201);
  const { id } = (await made.json()) as { id: number };
  await api.dispose();

  // Staff, asked on the phone, start from the subscription's editor, which leads to the customer's Payment methods
  // with the window open.
  const office = await browser.newContext();
  const admin = await office.newPage();
  await admin.goto(`/admin/subscriptions/${id}/edit`);
  await admin.getByLabel("Username").fill(ADMIN.username);
  await admin.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await admin.getByRole("button", { name: "Sign in" }).click();
  await expect(admin.getByText(`Autopay is off for ${name}.`)).toContainText(
    "or, when they ask you to, you can turn it on with a support code they read back.",
  );
  await admin.getByRole("link", { name: "Turn on with a support code" }).click();
  await expect(admin).toHaveURL(`/admin/customers/${slug}/payment-methods`);
  const sending = admin.getByRole("dialog", { name: "Turn on autopay with a support code" });
  await expect(sending).toContainText(`BillCycle emails a 6-digit code to ${email}, the account owner's address.`);
  await expect(sending).toContainText("Visa ••4242, saved in the portal");
  await sending.getByRole("button", { name: "Send the code" }).click();

  // The window takes the code: a wrong one says so, and the one emailed turns autopay on.
  const entering = admin.getByRole("dialog", { name: "Enter the support code" });
  await expect(entering).toContainText(`Sent to ${email} at`);
  const sent = await emailTitled(email, "Your support code");
  const code = /\b(\d{3} \d{3})\b/.exec(sent.text)?.[1];
  expect(code).toBeTruthy();
  await entering.getByLabel("Support code").fill(code === "000 000" ? "111 111" : "000 000");
  await entering.getByRole("button", { name: "Turn on autopay" }).click();
  await expect(entering).toContainText("That is not the code. It can be tried 4 more times.");
  await entering.getByLabel("Support code").fill(code!);
  await entering.getByRole("button", { name: "Turn on autopay" }).click();
  await expect(entering).toBeHidden();
  await expect(admin.locator(".toast").filter({ hasText: `Autopay is on for ${name}.` })).toBeVisible();
  const staffCard = admin.locator('[data-test="autopay"]');
  await expect(staffCard).toContainText("Autopay is on");
  await expect(staffCard).toContainText(`${ADMIN.name} turned it on with the support code Dana Whitlock read back.`);
  await expect(admin.locator(".list-group-item").filter({ hasText: "Visa ••4242" })).toContainText("Pays by autopay");

  // Settings › Autopay & retries says who did it last, and for whom.
  await admin.goto("/admin/settings/autopay");
  await expect(admin.locator('[data-test="last-code"]')).toContainText(`Last: ${ADMIN.name} for ${name}`);
  await office.close();

  // The customer was emailed that it is on, by whom, and the portal says so.
  const on = await emailTitled(email, "Autopay is on for your subscription");
  expect(on.text).toContain(`${ADMIN.name} turned it on with the support code you read them.`);
  await page.goto(`/subscriptions/${id}`);
  await expect(page.locator('[data-test="autopay"]')).toContainText("Autopay is on");
});

test("staff send a customer's contact a link to turn autopay on, which signs them in at the subscription", async ({
  page,
  browser,
}) => {
  const email = mine("autopay-link");
  const name = `Harbor & Pine Dental ${test.info().project.name} ${test.info().workerIndex} autopay link`;
  const slug = await addCustomer(name, email);
  const api = await staff();
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const made = await api.post("/api/v1/admin/subscriptions", {
    data: {
      customer: slug,
      name: "Website care",
      lines: [{ description: "Website care, {month} {year}", quantity: 1000, unit_price: 9500 }],
      every_count: 1,
      every_unit: "months",
      on_day: 1,
      starts_on: firstOf(today, 1),
      terms_days: 15,
      ends: "never",
      send_itself: true,
    },
  });
  expect(made.status()).toBe(201);
  const { id } = (await made.json()) as { id: number };
  await api.dispose();

  // Staff send it from the subscription's editor, which says where it went, and the customer's page who sent it.
  const office = await browser.newContext();
  const admin = await office.newPage();
  await admin.goto(`/admin/subscriptions/${id}/edit`);
  await admin.getByLabel("Username").fill(ADMIN.username);
  await admin.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await admin.getByRole("button", { name: "Sign in" }).click();
  await expect(admin.getByText(`Autopay is off for ${name}.`)).toBeVisible();
  await admin.getByRole("button", { name: "Send them the link" }).click();
  await expect(
    admin.locator(".toast").filter({ hasText: `A link to turn on autopay is on its way to ${email}.` }),
  ).toBeVisible();
  await admin.goto(`/admin/customers/${slug}`);
  await expect(admin.locator(".bc-tl")).toContainText(
    `${ADMIN.name} sent the contact a link to turn on autopay for Website care, at ${email}`,
  );
  await office.close();

  // The email names the subscription and who sent it, and its link signs the contact in at the subscription's page,
  // where they turn autopay on.
  const sent = await emailTitled(email, "Turn on autopay for Website care");
  expect(sent.text).toContain("Hi Dana,");
  expect(sent.text).toContain(`${ADMIN.name} sent you this link, to turn on autopay for Website care.`);
  expect(sent.text).toContain("It works once, within 15 minutes, on any device.");
  await openSignInLink(page, signInLink(sent.text));
  await expect(page).toHaveURL(`/subscriptions/${id}`);
  const autopay = page.locator('[data-test="autopay"]');
  await expect(autopay).toContainText("Autopay is off");
  await expect(autopay.getByRole("button", { name: "Turn on autopay" })).toBeVisible();
});

test("a customer whose autopay card runs out before its next charge is warned and emailed, and replaces it", async ({
  page,
}) => {
  const email = mine("card-expiry");
  const slug = await addCustomer(
    `Harbor & Pine Dental ${test.info().project.name} ${test.info().workerIndex} card expiry`,
    email,
  );
  const api = await staff();
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const made = await api.post("/api/v1/admin/subscriptions", {
    data: {
      customer: slug,
      name: "Website care",
      lines: [{ description: "Website care, {month} {year}", quantity: 1000, unit_price: 9500 }],
      every_count: 1,
      every_unit: "months",
      on_day: 1,
      starts_on: firstOf(today, 1),
      terms_days: 15,
      ends: "never",
      send_itself: true,
    },
  });
  expect(made.status()).toBe(201);
  const { id } = (await made.json()) as { id: number };
  await api.dispose();
  // The card the customer turns autopay on with runs out at the end of this month, where the business is, before the
  // subscription's first invoice next month.
  const [year, mm] = today.split("-");
  const ending = month(today);
  await signIn(page, email);
  await page.goto(`/subscriptions/${id}`);
  await page.locator('[data-test="autopay"]').getByRole("button", { name: "Turn on autopay" }).click();
  const turning = page.getByRole("dialog", { name: "Pay Website care automatically" });
  await typeCard(page, "4242 4242 4242 4242", `${mm} / ${year!.slice(2)}`);
  await turning.getByRole("button", { name: "Turn on autopay" }).click();
  await expect(turning).toBeHidden();

  // Payment methods warns of it, with the charge at stake (with the card fee while another test has one set), and
  // chips it.
  await page.goto("/payment-methods");
  const warning = page.locator('[data-test="ends-first"]');
  await expect(warning).toContainText(`Visa ••4242 expires at the end of ${ending}.`);
  await expect(warning).toContainText(
    /Autopay charges it next on \w+ 1, \d{4}: \$[\d.,]+ for Website care(, with the card fee)?\. Replace it before then/,
  );
  await expect(page.locator(".bc-method").filter({ hasText: "Visa ••4242" })).toContainText("Expires soon");

  // The morning's reminders email the customer to replace it.
  const office = await staff();
  expect((await office.post("/api/v1/admin/dev/cards/reminders")).status()).toBe(200);
  await office.dispose();
  const reminder = await emailTitled(email, "Your Visa ••4242 expires soon");
  expect(reminder.text).toContain(`expires at the end of ${ending}. Autopay charges it for Website care`);
  expect(reminder.text).toContain(`Replace card: ${ADDRESS}/payment-methods`);

  // Replaced from the warning, autopay moves to the new card, and the warning goes.
  await warning.getByRole("button", { name: "Replace card" }).click();
  const replacing = page.getByRole("dialog", { name: "Replace Visa ••4242" });
  await expect(replacing.getByRole("switch", { name: "Use it for autopay" })).toBeChecked();
  await typeCard(page, "5555 5555 5555 4444");
  await replacing.getByRole("button", { name: "Save card" }).click();
  await expect(replacing).toBeHidden();
  await expect(page.locator(".bc-method").filter({ hasText: "Mastercard ••4444" })).toContainText("Autopay");
  await expect(warning).toBeHidden();
});

test("autopay declined at a subscription's invoice is shown to staff everywhere, and paid by a try now with a new card", async ({
  page,
  browser,
}) => {
  const email = mine("autopay-declined");
  const name = `Harbor & Pine Dental ${test.info().project.name} ${test.info().workerIndex} declined`;
  const slug = await addCustomer(name, email);
  // A subscription whose invoice is emailed on the day it runs. It starts next month while the customer turns autopay
  // on, so that no other test's run of the day's subscriptions issues its invoice before autopay is on.
  const api = await staff();
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const made = await api.post("/api/v1/admin/subscriptions", {
    data: {
      customer: slug,
      name: "Website care",
      lines: [{ description: "Website care, {month} {year}", quantity: 1000, unit_price: 9500 }],
      every_count: 1,
      every_unit: "months",
      on_day: 1,
      starts_on: firstOf(today, 1),
      terms_days: 15,
      ends: "never",
      send_itself: true,
    },
  });
  expect(made.status()).toBe(201);
  const { id } = (await made.json()) as { id: number };

  // The customer turns autopay on with a card the bank then declines every charge to, for want of funds.
  await signIn(page, email);
  await page.goto(`/subscriptions/${id}`);
  const autopay = page.locator('[data-test="autopay"]');
  await autopay.getByRole("button", { name: "Turn on autopay" }).click();
  const turning = page.getByRole("dialog", { name: "Pay Website care automatically" });
  await typeCard(page, "4000 0000 0000 9995");
  await turning.getByRole("button", { name: "Turn on autopay" }).click();
  await expect(turning).toBeHidden();
  await expect(autopay).toContainText("Autopay is on");

  // Run now starts it today and issues its invoice, which autopay charges the day it is issued, and the bank declines
  // it. The other browser's pass, run at the same time, may be the one that charges it, leaving this one nothing to
  // do while the decline lands, so Home is read once the decline is kept.
  expect((await api.post(`/api/v1/admin/subscriptions/${id}/run-now`)).status()).toBe(200);
  const number = await firstInvoiceOf(api, id);
  expect((await api.post("/api/v1/admin/dev/autopay")).status()).toBe(200);
  await expect
    .poll(async () => {
      const tries = (await (await api.get(`/api/v1/admin/payments/tries/${number}`)).json()) as {
        state: string;
        tries: unknown[];
      };
      return [tries.state, tries.tries.length];
    })
    .toEqual(["retrying", 1]);
  await api.dispose();

  // Staff, in another browser, find it first among what needs them on Home, which opens the invoice.
  const office = await browser.newContext();
  const admin = await office.newPage();
  await admin.goto("/admin/");
  await admin.getByLabel("Username").fill(ADMIN.username);
  await admin.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await admin.getByRole("button", { name: "Sign in" }).click();
  const needs = admin.locator(".list-group-item").filter({ hasText: `Autopay failed for ${name}` });
  await expect(needs).toContainText(new RegExp(`${number} · \\$[\\d.,]+ · declined once, next try \\w{3} \\d{1,2}`));

  // The customers list says it under the card autopay charges, in red.
  await admin.goto(`/admin/customers?status=autopay&q=${encodeURIComponent(name)}`);
  const listed = admin.getByRole("row").filter({ hasText: name }).locator('[data-test="autopay"]');
  await expect(listed).toContainText("Visa ••9995");
  await expect(listed).toContainText(/Declined once · next try \w{3} \d{1,2}/);
  await expect(listed.locator(".badge")).toHaveClass(/bg-danger-subtle/);

  // The invoice says what the bank said and when autopay tries again, and its Autopay card lists the try.
  await admin.goto("/admin/");
  await needs.getByRole("link", { name: "Open" }).click();
  await expect(admin).toHaveURL(`/admin/invoices/${number}`);
  const notice = admin.locator('[data-test="autopay-notice"]');
  await expect(notice).toContainText("Autopay was declined once: Your card has insufficient funds.");
  await expect(notice).toContainText("BillCycle tries again on");
  const card = admin.locator('[data-test="autopay-card"]');
  await expect(card).toContainText(/Try 1 of \d: declined\. Your card has insufficient funds\./);
  await expect(card).toContainText(/Try 2 of \d, on its own/);
  await expect(card.getByRole("button", { name: "Try now" })).toBeVisible();
  await expect(card.getByRole("button", { name: "Ask for a new card" })).toBeVisible();

  // Payments' Failed tab lists the try under the customer's name, and it opens its own page.
  await admin.goto("/admin/payments?show=failed");
  const tried = admin.getByRole("row").filter({ hasText: name });
  await expect(tried).toContainText("Your card has insufficient funds.");
  await tried.getByRole("link", { name: "ATT-1" }).click();
  await expect(admin).toHaveURL(`/admin/payments/tries/${number}/1`);
  await expect(admin.getByRole("heading", { level: 1 })).toContainText("Autopay try 1");
  await expect(admin.locator('[data-test="try-notice"]')).toContainText("No money moved.");

  // Search finds the invoice by its number, retrying, and the try, and offers to try the card again now, which the bank
  // declines again: a toast says so, and the invoice opens on the two tries.
  await admin.goto("/admin/");
  await admin.getByRole("button", { name: "Search customers, invoices, quotes…" }).click();
  const box = admin.getByRole("dialog", { name: "Search" });
  await expect(box).toBeVisible();
  await box.getByRole("combobox", { name: "Search" }).fill(number);
  await expect(box.getByRole("group", { name: "Invoices" })).toContainText(/autopay retrying, next try \w{3} \d{1,2}/);
  await expect(box.getByRole("group", { name: /^Payments/ })).toContainText(`Autopay try 1 for ${number}`);
  const doing = box.getByRole("group", { name: "Do something" });
  await expect(doing).toContainText(/Try the card again nowVisa ••9995 · \$[\d.,]+/);
  await expect(doing).toContainText("Ask Dana Whitlock for a new card");
  await doing.getByRole("option").filter({ hasText: "Try the card again now" }).click();
  await expect(box).toBeHidden();
  await expect(admin.locator(".toast").filter({ hasText: "Your card has insufficient funds." })).toBeVisible();
  await expect(admin).toHaveURL(`/admin/invoices/${number}`);
  await expect(notice).toContainText("Autopay was declined twice");

  // The customer replaces the card on Payment methods, which moves autopay to the new one.
  await page.goto("/payment-methods");
  await page.getByRole("button", { name: "Replace Visa ••9995" }).click();
  const replacing = page.getByRole("dialog", { name: "Replace Visa ••9995" });
  await expect(replacing.getByRole("switch", { name: "Use it for autopay" })).toBeChecked();
  await typeCard(page, "4242 4242 4242 4242");
  await replacing.getByRole("button", { name: "Save card" }).click();
  await expect(replacing).toBeHidden();
  await expect(page.locator(".bc-method").filter({ hasText: "Visa ••4242" })).toContainText("Autopay");

  // Try now charges the new card, which pays the invoice, by autopay.
  await admin.reload();
  await card.getByRole("button", { name: "Try now" }).click();
  await expect(
    admin.locator(".toast").filter({ hasText: /PAY-\d{4}-\d{4} charged: \$[\d.,]+ to Visa ••4242\./ }),
  ).toBeVisible();
  await expect(admin.locator(".alert-success")).toContainText("Paid by autopay on");
  await expect(notice).toHaveCount(0);
  // The customer's Invoices tab marks it as autopay's beside its status.
  await admin.goto(`/admin/customers/${slug}/invoices`);
  await expect(admin.getByRole("row").filter({ hasText: number }).locator('[data-test="by-autopay"]')).toBeVisible();
  await office.close();

  // The portal says autopay paid it, and names it by the month its run billed.
  await page.goto(`/invoices/${number}`);
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Paid");
  await expect(page.locator("main")).toContainText(", by autopay");
  await expect(page.locator("main")).toContainText("Autopay paid it");
  const month = new Intl.DateTimeFormat("en-US", { month: "long", year: "numeric", timeZone: "UTC" }).format(
    new Date(`${today}T00:00:00Z`),
  );
  await expect(page.locator("main")).toContainText(`Website care, ${month} · sent `);

  // Payments counts the payment as autopay's, over the card autopay charges, and its row says so.
  await page.goto("/payments");
  const byAutopay = page.locator(".bc-kpi").filter({ hasText: "By autopay" });
  await expect(byAutopay.locator(".val")).toHaveText("1 of 1");
  await expect(byAutopay.locator(".sub")).toHaveText("Visa ••4242");
  await expect(page.getByRole("row").filter({ hasText: number })).toContainText("Autopay");

  // The overview shows the subscription, whose Manage opens it, beside the payment, which says autopay made it.
  await page.goto("/");
  const subscription = page.locator('[data-test="subscription"]');
  await expect(subscription).toContainText("Website care");
  await expect(subscription.getByRole("link", { name: "Manage" })).toHaveAttribute("href", `/subscriptions/${id}`);
  const recent = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Recent payments" }) });
  await expect(recent).toContainText(" · autopay");

  // An invoice staff make by hand says it waits for the customer to pay it, as autopay pays the subscription's only.
  const byHand = await sendInvoice(slug, email, "Patient portal integration", 112_500);
  await page.goto(`/invoices/${byHand}`);
  await expect(page.locator("main")).toContainText(
    "Autopay pays your subscription invoices only, so this one waits for you to pay it.",
  );
});

// firstInvoiceOf waits for the first invoice of the subscription with id to be numbered, and returns its number. Another
// test's pass of the day's runs, in the other browser or a repeat of this one, may make this test's run as well, and
// this test's own pass then finds nothing due and comes back before the other has sent, and so numbered, the invoice.
async function firstInvoiceOf(api: APIRequestContext, id: number): Promise<string> {
  let number = "";
  await expect
    .poll(async () => {
      const read = (await (await api.get(`/api/v1/admin/subscriptions/${id}`)).json()) as {
        invoices: { number: string | null }[];
      };
      number = read.invoices[0]?.number ?? "";
      return number;
    })
    .toBeTruthy();
  return number;
}

// How many times autopay tries an invoice is a rule of Settings › Autopay & retries, one per install, and the tests on
// the shared server that autopay declines count its tries, so a test of the last try has a server to itself, with its
// first Admin, on a port no other test running at once has, where autopay tries once.
test.describe("on a server of its own", () => {
  let own: Started | undefined;

  test.beforeEach(async () => {
    own = await startWithAdmin(OWN_SERVERS + test.info().parallelIndex);
  });

  test.afterEach(async () => {
    await own?.stop();
  });

  const at = (path: string) => `${own!.address}${path}`;

  // inPortal signs the customer at email in to the portal of the test's own server, with a link emailed to them, as
  // they would.
  async function inPortal(page: Page, email: string): Promise<void> {
    const links = () => inbox(email, own!.log).filter((m) => m.subject === "Sign-in link");
    const seen = links().length;
    const api = await request.newContext({ baseURL: own!.address });
    expect((await api.post("/api/v1/portal/sign-in-links", { data: { email } })).status()).toBe(200);
    await api.dispose();
    await expect
      .poll(() => links().length, { message: `a sign-in link to ${email}`, timeout: 15_000 })
      .toBeGreaterThan(seen);
    const link = new RegExp(`${own!.address.replaceAll(".", "\\.")}/sign-in/link#[A-Za-z0-9_-]+`).exec(
      links().at(-1)!.text,
    );
    expect(link, "a sign-in link in the email").not.toBeNull();
    await openSignInLink(page, link![0]);
    await expect(page).toHaveURL(at("/"));
  }

  test("autopay's last try declined pauses it, and the portal and staff's pages say at which invoice", async ({
    page,
    browser,
  }) => {
    const email = "office@harborpine.example";
    const api = await request.newContext({ baseURL: own!.address });
    const signedIn = await api.post("/api/v1/admin/sessions", {
      data: { username: ADMIN.username, password: ADMIN.password },
    });
    expect(signedIn.status()).toBe(201);
    // Autopay tries each invoice once, with no day to try again.
    expect((await api.patch("/api/v1/admin/settings/autopay", { data: { retry_days: "" } })).status()).toBe(200);
    const added = await api.post("/api/v1/admin/customers", {
      data: { name: "Harbor & Pine Dental", contact: "Dana Whitlock", email },
    });
    expect(added.status()).toBe(201);
    const { slug } = (await added.json()) as { slug: string };
    const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
    const made = await api.post("/api/v1/admin/subscriptions", {
      data: {
        customer: slug,
        name: "Website care",
        lines: [{ description: "Website care, {month} {year}", quantity: 1000, unit_price: 9500 }],
        every_count: 1,
        every_unit: "months",
        on_day: 1,
        starts_on: firstOf(today, 1),
        terms_days: 15,
        ends: "never",
        send_itself: true,
      },
    });
    expect(made.status()).toBe(201);
    const { id } = (await made.json()) as { id: number };

    // The customer turns autopay on with a card the bank declines every charge to, for want of funds.
    await inPortal(page, email);
    await page.goto(at(`/subscriptions/${id}`));
    const autopay = page.locator('[data-test="autopay"]');
    await autopay.getByRole("button", { name: "Turn on autopay" }).click();
    const turning = page.getByRole("dialog", { name: "Pay Website care automatically" });
    await typeCard(page, "4000 0000 0000 9995");
    await turning.getByRole("button", { name: "Turn on autopay" }).click();
    await expect(turning).toBeHidden();
    await expect(autopay).toContainText("Autopay is on");

    // Run now issues its invoice, which autopay charges the day it is issued: the bank declines it, and as that was the
    // last try, autopay is paused until the customer chooses another method.
    expect((await api.post(`/api/v1/admin/subscriptions/${id}/run-now`)).status()).toBe(200);
    const number = await firstInvoiceOf(api, id);
    expect((await api.post("/api/v1/admin/dev/autopay")).status()).toBe(200);
    await expect
      .poll(async () => {
        const read = (await (await api.get(`/api/v1/admin/payments/autopay/${slug}`)).json()) as { status: string };
        return read.status;
      })
      .toBe("paused");
    await api.dispose();

    // The customer, back on the subscription's page, is told the last try at the invoice was declined: the card is not
    // gone. Their list of subscriptions says the same.
    await page.reload();
    await expect(autopay).toContainText("Autopay is waiting for a method");
    await expect(autopay).toContainText(
      `The last try at ${number} was declined. Choose another method, and autopay goes on paying each invoice.`,
    );
    await expect(autopay).not.toContainText("is gone");
    await page.goto(at("/subscriptions"));
    const column = page.locator('[data-test="subscription"] [data-test="autopay"]');
    await expect(column).toContainText("Paused");
    await expect(column).toContainText(`The last try at ${number} was declined`);

    // Staff, in another browser, find it paused on the customer's Overview, which says the last try at the invoice was
    // declined: the card is not gone.
    const office = await browser.newContext();
    const admin = await office.newPage();
    await admin.goto(at(`/admin/customers/${slug}`));
    await admin.getByLabel("Username").fill(ADMIN.username);
    await admin.getByLabel("Password", { exact: true }).fill(ADMIN.password);
    await admin.getByRole("button", { name: "Sign in" }).click();
    const card = admin
      .locator(".card")
      .filter({ has: admin.getByRole("heading", { level: 2, name: "Autopay", exact: true }) });
    await expect(card).toContainText("Paused, waiting for another method");
    await expect(card).toContainText(
      `The last try at ${number} was declined. It waits for Dana to choose another method in the portal.`,
    );
    await expect(card).not.toContainText("is gone");

    // Payment methods keeps the card, no longer on autopay, and its Autopay card says the same.
    await card.getByRole("link", { name: "Manage" }).click();
    await expect(admin).toHaveURL(at(`/admin/customers/${slug}/payment-methods`));
    await expect(admin.locator(".list-group-item").filter({ hasText: "Visa ••9995" })).toContainText(
      "Saved, not on autopay",
    );
    const staffCard = admin.locator('[data-test="autopay"]');
    await expect(staffCard).toContainText("Autopay is paused");
    await expect(staffCard).toContainText(
      `The last try at ${number} was declined, so it waits for Dana to choose another method in the portal. Until ` +
        "then, each invoice is emailed to pay.",
    );

    // So does the customer's form, under Billing.
    await admin.goto(at(`/admin/customers/${slug}/edit`));
    const billing = admin.locator('[data-test="autopay"]');
    await expect(billing).toContainText("Paused · waiting for another method");
    await expect(billing).toContainText(
      `The last try at ${number} was declined, so it waits for Dana to choose another method in the portal. Staff ` +
        "can turn it off.",
    );
    await office.close();
  });
});
