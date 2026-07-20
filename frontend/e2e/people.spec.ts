// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { inbox } from "./mail";
import { ADDRESS, ADMIN } from "./server";

// A customer's people, each with their own role, through the real server. Staff add a bookkeeper on a customer's People
// tab whose address signs in for another customer already: the bookkeeper is invited, and signing in from the sign-in
// page chooses between the two, switches from one to the other on the account card, pays, and meets No access on
// Payment methods, at the address asked for; staff view the portal as the bookkeeper through What Jamie sees. Somebody
// who approves quotes approves one in the portal, and cannot pay; somebody who gets copies alone is sent no sign-in
// link; and staff take them off, while the contact stays. One server serves every test in both browsers
// (e2e/global-setup.ts), so each test's customers have names and addresses no other test uses.

// tag is this test's own, in either browser, on a retry included. It names this file as well, as a worker may run
// another file naming its customers by the browser and the worker alone (Harbor & Pine Dental, in customers.spec.ts).
function tag(): string {
  const info = test.info();
  return `people ${info.project.name} ${info.workerIndex} ${info.retry}`;
}
// mine is an address no other test uses.
const mine = (who: string): string => `${who}.${tag().replaceAll(" ", ".")}@people.example`;

// staff is the admin API, signed in as the Admin every test shares.
async function staff(): Promise<APIRequestContext> {
  const api = await request.newContext({ baseURL: ADDRESS });
  const signedIn = await api.post("/api/v1/admin/sessions", {
    data: { username: ADMIN.username, password: ADMIN.password },
  });
  expect(signedIn.status()).toBe(201);
  return api;
}

// addCustomer adds a customer, as staff do, whose contact is Dana Whitlock at email, and returns its slug.
async function addCustomer(api: APIRequestContext, name: string, email: string): Promise<string> {
  const added = await api.post("/api/v1/admin/customers", { data: { name, contact: "Dana Whitlock", email } });
  expect(added.status()).toBe(201);
  return ((await added.json()) as { slug: string }).slug;
}

// addPerson adds a person to the customer's people, as the People tab does, with what they get by email.
async function addPerson(
  api: APIRequestContext,
  customer: string,
  person: { name: string; email: string; role: string; firm?: string },
  gets: { invoices?: boolean; receipts?: boolean; quotes?: boolean; reminders?: boolean } = {},
): Promise<void> {
  const added = await api.post(`/api/v1/admin/customers/${customer}/people`, {
    data: {
      title: "",
      firm: "",
      invoices: false,
      receipts: false,
      quotes: false,
      reminders: false,
      ...person,
      ...gets,
    },
  });
  expect(added.status()).toBe(201);
}

// sendInvoice sends the customer an invoice dated today for one line of cents, due in 30 days, and returns its number.
async function sendInvoice(api: APIRequestContext, customer: string, email: string, title: string, cents: number) {
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const line = { kind: "item", product: "", details: "", quantity: 1000, taxable: false, discount_percent: 0 };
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
      lines: [{ ...line, description: title, unit_price: cents, discount_amount: 0 }],
    },
  });
  expect(made.status()).toBe(201);
  const { id } = (await made.json()) as { id: number };
  const sent = await api.post(`/api/v1/admin/invoices/drafts/${id}/send`, {
    data: { to: [email], subject: `New invoice: ${title}`, message: "Here is this month's invoice." },
  });
  expect(sent.status()).toBe(200);
  return ((await sent.json()) as { number: string }).number;
}

// network is an address of a network of its own, for each link a test asks for: the server takes only so many sign-in
// links from one network, and every test runs on this machine, which the server trusts as its proxy (e2e/start.ts).
let networks = 0;
function network(): string {
  const info = test.info();
  return `10.${info.project.name === "firefox" ? 6 : 5}.${info.workerIndex % 250}.${(networks++ % 250) + 1}`;
}

// askForLink asks for a sign-in link to email, as the sign-in page does.
async function askForLink(email: string): Promise<void> {
  const api = await request.newContext({ baseURL: ADDRESS, extraHTTPHeaders: { "X-Forwarded-For": network() } });
  expect((await api.post("/api/v1/portal/sign-in-links", { data: { email } })).status()).toBe(200);
  await api.dispose();
}

// signInLink is the newest sign-in link emailed to email, once it has come, which leads back to the server under test.
async function signInLink(email: string, seen = 0): Promise<string> {
  const links = () => inbox(email).filter((m) => m.subject === "Sign-in link");
  await expect
    .poll(() => links().length, { message: `a sign-in link to ${email}`, timeout: 15_000 })
    .toBeGreaterThan(seen);
  const link = new RegExp(`${ADDRESS.replaceAll(".", "\\.")}/sign-in/link#[A-Za-z0-9_-]+`).exec(links().at(-1)!.text);
  expect(link, "a sign-in link in the email").not.toBeNull();
  return link![0];
}

// staffSignIn signs the Admin in at the page they asked for.
async function staffSignIn(page: Page, at: string): Promise<void> {
  await page.goto(at);
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

test("a bookkeeper added for a second customer chooses, switches, pays, and meets No access", async ({
  page,
  browser,
}) => {
  const api = await staff();
  const bluebird = `Bluebird Bakery ${tag()}`;
  const harbor = `Harbor & Pine Dental ${tag()}`;
  const jamie = mine("jamie");
  // Jamie Cole of Cole Bookkeeping pays Bluebird Bakery's invoices already.
  const bluebirdSlug = await addCustomer(api, bluebird, mine("bluebird"));
  await addPerson(
    api,
    bluebirdSlug,
    { name: "Jamie Cole", email: jamie, role: "pays", firm: "Cole Bookkeeping" },
    { invoices: true, receipts: true },
  );
  const bread = await sendInvoice(api, bluebirdSlug, mine("bluebird"), "Bread, December", 65_000);
  const harborSlug = await addCustomer(api, harbor, mine("dana"));
  const cleanings = await sendInvoice(api, harborSlug, mine("dana"), "Cleanings, December", 42_000);

  // Staff add Jamie on Harbor & Pine's People tab, by the same address: the bookkeeper is invited, and the row names
  // the customer Jamie pays for already.
  await staffSignIn(page, `/admin/customers/${harborSlug}/people`);
  await expect(page.getByRole("heading", { level: 1, name: harbor })).toBeVisible();
  await expect(page.getByRole("link", { name: /^People/ })).toHaveAttribute("aria-current", "page");
  const people = page.locator(".card").filter({ has: page.getByRole("heading", { name: "People", exact: true }) });
  await expect(people.getByRole("row").filter({ hasText: "Dana Whitlock" })).toContainText("Account owner");
  await people.getByRole("button", { name: "Add a person" }).click();
  const adding = page.getByRole("dialog", { name: "Add a person" });
  await adding.getByRole("textbox", { name: "Name" }).fill("Jamie Cole");
  await adding.getByRole("textbox", { name: "Email" }).fill(jamie.toUpperCase());
  await adding.getByLabel("Title (optional)").fill("Outside bookkeeper");
  await expect(adding.getByRole("radio", { name: /^Pays invoices/ })).toBeChecked();
  await adding.getByRole("button", { name: "Send invitation" }).click();
  await expect(adding).toBeHidden();
  await expect(page.getByRole("status")).toContainText(
    `Added Jamie Cole. An invitation to sign in is on its way to ${jamie}.`,
  );
  const jamiesRow = people.getByRole("row").filter({ hasText: "Jamie Cole" });
  await expect(jamiesRow).toContainText(`${jamie} · Outside bookkeeper, Cole Bookkeeping`);
  await expect(jamiesRow).toContainText("Pays invoices");
  await expect(jamiesRow).toContainText("Not yet");
  await expect(jamiesRow).toContainText(`Also pays for ${bluebird}, with the same sign-in · What Jamie sees`);
  // The second invitation Jamie has, after Bluebird Bakery's, names Harbor & Pine.
  const invitations = () => inbox(jamie).filter((m) => /^Welcome to .+ billing$/.test(m.subject));
  await expect.poll(() => invitations().length, { message: `an invitation to ${jamie}`, timeout: 15_000 }).toBe(2);
  expect(invitations()[1]!.text).toContain("Hi Jamie,");
  expect(invitations()[1]!.text).toContain(`has set up a billing account for ${harbor}.`);

  // Signing in from the sign-in page, Jamie chooses which customer to open, each with what it owes.
  const theirs = await browser.newContext({ locale: "en-US" });
  const bookkeeper = await theirs.newPage();
  await askForLink(jamie);
  await bookkeeper.goto(await signInLink(jamie));
  await expect(bookkeeper).toHaveURL("/accounts");
  await expect(bookkeeper.getByRole("heading", { level: 1, name: "Choose an account" })).toBeVisible();
  await expect(bookkeeper.getByText("Signed in as Jamie Cole, Cole Bookkeeping.")).toBeVisible();
  const accounts = bookkeeper.locator(".list-group-item-action");
  await expect(accounts).toHaveCount(2);
  await expect(accounts.nth(0)).toContainText(`${bluebird}$650.00 due`);
  await expect(accounts.nth(1)).toContainText(`${harbor}$420.00 due`);
  await accounts.nth(1).click();

  // Harbor & Pine's overview is the bookkeeper's, and the menus leave out what a bookkeeper cannot open.
  await expect(bookkeeper).toHaveURL("/");
  await expect(bookkeeper.getByRole("heading", { level: 1, name: "Hello, Jamie" })).toBeVisible();
  await expect(bookkeeper.getByText(`Paying for ${harbor} · Cole Bookkeeping`)).toBeVisible();
  await expect(bookkeeper.locator('[data-test="one-sign-in"]')).toHaveText(
    /^You pay for 2 customers (of .+ )?with this one sign-in, and each sees only its own account\. Switch between them from the account card\.$/,
  );
  await expect(bookkeeper.getByRole("row", { name: new RegExp(cleanings) })).toContainText("$420.00");
  const places = bookkeeper.getByRole("navigation", { name: "Your account" });
  await expect(places.getByRole("link", { name: "Payments" })).toBeVisible();
  for (const name of ["Quotes", "Payment methods", "Company details"]) {
    await expect(places.getByRole("link", { name })).toHaveCount(0);
  }

  // The account card switches to Bluebird Bakery, whose overview is then drawn.
  await bookkeeper.getByRole("button", { name: new RegExp(`Switch account`) }).click();
  const menu = bookkeeper.locator(".dropdown-menu.show");
  await expect(menu.getByRole("button", { name: new RegExp(harbor) })).toHaveAttribute("aria-current", "true");
  await menu.getByRole("button", { name: new RegExp(bluebird) }).click();
  await expect(bookkeeper.getByText(`Paying for ${bluebird} · Cole Bookkeeping`)).toBeVisible();
  await expect(bookkeeper.getByRole("row", { name: new RegExp(bread) })).toContainText("$650.00");

  // Jamie pays it all with Pay all.
  await bookkeeper.getByRole("link", { name: /^Pay all, / }).click();
  await expect(bookkeeper).toHaveURL("/pay");
  await bookkeeper.getByLabel("Card number").fill("4242 4242 4242 4242");
  await bookkeeper.getByLabel("Expiry").fill("12 / 30");
  await bookkeeper.getByLabel("Security code").fill("123");
  await bookkeeper.getByLabel("ZIP code").fill("04101");
  await bookkeeper.getByRole("button", { name: /^Pay / }).click();
  await expect(bookkeeper).toHaveURL(/\/paid\/PAY-\d{4}-\d{4}$/);
  await expect(bookkeeper.getByRole("heading", { name: "Payment received" })).toBeVisible();

  // Payment methods is not the bookkeeper's to open: No access says so at the address asked for, and leads on.
  await bookkeeper.goto("/payment-methods");
  await expect(bookkeeper.getByRole("heading", { level: 1, name: "You can't open this page" })).toBeVisible();
  await expect(bookkeeper.getByText(`You're signed in as Jamie Cole for ${bluebird}.`)).toContainText(
    "Your sign-in lets you see and pay invoices, but not change payment methods.",
  );
  await expect(bookkeeper.getByText("Dana Whitlock decides what each person can do.")).toBeVisible();
  await expect(bookkeeper).toHaveURL("/payment-methods");
  await bookkeeper.getByRole("link", { name: "Go to invoices" }).click();
  await expect(bookkeeper).toHaveURL("/invoices");
  await theirs.close();

  // Staff see Jamie's visit, and view the portal as Jamie sees it, Harbor & Pine's alone.
  await page.reload();
  await expect(jamiesRow).not.toContainText("Not yet");
  await jamiesRow.getByRole("button", { name: "What Jamie sees" }).click();
  await expect(page).toHaveURL("/");
  const strip = page.locator(".bc-imp");
  await expect(strip).toContainText(`Viewing as ${harbor}. You see what Jamie Cole sees.`);
  await expect(page.getByText(`Paying for ${harbor} · Cole Bookkeeping`)).toBeVisible();
  await expect(page.getByRole("button", { name: /Switch account/ })).toHaveCount(0);
  await strip.getByRole("button", { name: "Stop viewing" }).click();
  await expect(page).toHaveURL(`/admin/customers/${harborSlug}`);
  await api.dispose();
});

test("somebody who approves quotes approves one, somebody who gets copies cannot sign in, and is taken off", async ({
  page,
  browser,
}) => {
  const api = await staff();
  const maple = `Maple Street Yoga ${tag()}`;
  const hannah = mine("hannah");
  const nora = mine("nora");
  const desk = mine("desk");
  const slug = await addCustomer(api, maple, hannah);
  await addPerson(api, slug, { name: "Nora Fields", email: nora, role: "quotes" }, { quotes: true });
  await addPerson(api, slug, { name: "Front desk", email: desk, role: "email" }, { invoices: true });
  // The front desk asks for a sign-in link first, which never comes: they cannot sign in.
  await askForLink(desk);

  // A quote waits for Maple Street Yoga.
  const { today, days } = (await (await api.get("/api/v1/admin/quotes/choices")).json()) as {
    today: string;
    days: number;
  };
  const until = new Date(Date.parse(`${today}T00:00:00Z`) + days * 86_400_000).toISOString().slice(0, 10);
  const made = await api.post("/api/v1/admin/quotes", {
    data: {
      customer: slug,
      send_to: [hannah],
      title: "Studio photos",
      issued_on: today,
      valid_until: until,
      note: "",
      prepared_by: 0,
      lines: [
        {
          kind: "item",
          product: "",
          details: "",
          quantity: 1000,
          taxable: false,
          discount_percent: 0,
          description: "Studio photos",
          unit_price: 45_000,
          discount_amount: 0,
        },
      ],
      one_time_as: "invoice",
      monthly_as: "own",
      signed_copy: false,
    },
  });
  expect(made.status()).toBe(201);
  const { number } = (await made.json()) as { number: string };
  const sent = await api.post(`/api/v1/admin/quotes/${number}/send`, {
    data: { to: [hannah], subject: "Quote: Studio photos", message: "Here is our quote.", attach_pdf: false },
  });
  expect(sent.status()).toBe(200);

  // Nora signs in, with one customer to open, and approves it from the overview.
  const theirs = await browser.newContext({ locale: "en-US" });
  const approver = await theirs.newPage();
  await askForLink(nora);
  await approver.goto(await signInLink(nora));
  await expect(approver).toHaveURL("/");
  // Maple Street Yoga has no invoice yet, so is welcomed.
  await expect(approver.getByRole("heading", { level: 1, name: "Welcome, Nora" })).toBeVisible();
  const places = approver.getByRole("navigation", { name: "Your account" });
  await expect(places.getByRole("link", { name: /^Quotes/ })).toBeVisible();
  for (const name of ["Payments", "Subscriptions", "Payment methods", "Company details"]) {
    await expect(places.getByRole("link", { name })).toHaveCount(0);
  }
  const waiting = approver.locator('[data-test="waiting"]');
  await waiting.getByRole("link", { name: /^Review/ }).click();
  await expect(approver).toHaveURL(`/quotes/${number}`);
  await approver.getByRole("button", { name: "Approve", exact: true }).click();
  const approving = approver.getByRole("dialog", { name: `Approve ${number}` });
  await expect(approving.getByRole("textbox", { name: "Your full name" })).toHaveValue("Nora Fields");
  await approving.getByLabel("I approve this quote and accept the terms").check();
  await approving.getByRole("button", { name: "Approve quote" }).click();
  await expect(approving).toBeHidden();
  await expect(approver.getByRole("status")).toContainText(/Approved\. .+ told, and the invoice is on its way\./);

  // Paying is not Nora's: No access says what her sign-in lets her do.
  await approver.goto("/pay");
  await expect(approver.getByRole("heading", { level: 1, name: "You can't open this page" })).toBeVisible();
  await expect(approver.getByText(`You're signed in as Nora Fields for ${maple}.`)).toContainText(
    "Your sign-in lets you see invoices and quotes, and approve or decline quotes, but not pay invoices.",
  );
  await theirs.close();

  // No sign-in link went to the front desk, which gets copies by email alone.
  expect(inbox(desk).filter((m) => m.subject === "Sign-in link")).toHaveLength(0);

  // Staff take the front desk off in Edit; the contact has no Edit, and stays.
  await staffSignIn(page, `/admin/customers/${slug}/people`);
  const people = page.locator(".card").filter({ has: page.getByRole("heading", { name: "People", exact: true }) });
  const deskRow = people.getByRole("row").filter({ hasText: "Front desk" });
  await expect(deskRow).toContainText("Email only");
  await expect(deskRow).toContainText("Can't sign in");
  await expect(people.getByRole("row").filter({ hasText: "Nora Fields" })).toContainText("Approves quotes");
  const contactRow = people.getByRole("row").filter({ hasText: "Dana Whitlock" });
  await expect(contactRow.getByRole("button", { name: /^Edit/ })).toHaveCount(0);
  await deskRow.getByRole("button", { name: "Edit Front desk" }).click();
  const editing = page.getByRole("dialog", { name: "Edit Front desk" });
  await expect(editing.getByRole("textbox", { name: "Email" })).toBeDisabled();
  await editing.getByRole("button", { name: "Remove" }).click();
  await expect(editing).toBeHidden();
  await expect(page.getByRole("status")).toContainText(`Took Front desk off ${maple}’s people.`);
  await expect(deskRow).toHaveCount(0);
  const listed = (await (await api.get(`/api/v1/admin/customers/${slug}/people`)).json()) as {
    items: { id: number; contact: boolean }[];
  };
  const contact = listed.items.find((p) => p.contact)!;
  expect((await api.delete(`/api/v1/admin/customers/${slug}/people/${contact.id}`)).status()).toBe(409);
  await api.dispose();
});
