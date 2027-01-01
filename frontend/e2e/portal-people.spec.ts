// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { inbox } from "./mail";
import { ADDRESS, ADMIN } from "./server";
import { openSignInLink } from "./signin";

// A customer's account owner chooses who signs in for the company, through the real server. Dana Whitlock, Harbor &
// Pine Dental's contact, adds Jamie Cole on the portal's People by the address Jamie pays another customer's invoices
// with already: Jamie is invited in Dana's name, and Dana's list has Jamie by the name Dana typed until Jamie comes.
// Signing in chooses between the two customers, and the list then says who Jamie is. Company details names the person
// at each address, and Emails what everyone else gets, which follows the addresses invoices go to: taking Jamie's
// address off takes Jamie's invoices with it, and Edit sends them again. Dana then takes Jamie off, with their address.
// One server serves every test in both browsers (e2e/global-setup.ts), so each test's customers have names and
// addresses no other test uses.

// tag is this test's own, in either browser, on a retry included. It names this file as well, as a worker may run
// another file naming its customers by the browser and the worker alone.
function tag(): string {
  const info = test.info();
  return `portal people ${info.project.name} ${info.workerIndex} ${info.retry}`;
}
// mine is an address no other test uses.
const mine = (who: string): string => `${who}.${tag().replaceAll(" ", ".")}@portal-people.example`;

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

// network is an address of a network of its own, for each link a test asks for: the server takes only so many sign-in
// links from one network, and every test runs on this machine, which the server trusts as its proxy (e2e/start.ts).
let networks = 0;
function network(): string {
  const info = test.info();
  return `10.${info.project.name === "firefox" ? 8 : 7}.${info.workerIndex % 250}.${(networks++ % 250) + 1}`;
}

// signIn signs the person at email in to the portal on page with a link emailed to them, as they would, and waits for
// the page the link opens.
async function signIn(page: Page, email: string): Promise<void> {
  const links = () => inbox(email).filter((m) => m.subject === "Sign-in link");
  const seen = links().length;
  const api = await request.newContext({ baseURL: ADDRESS, extraHTTPHeaders: { "X-Forwarded-For": network() } });
  expect((await api.post("/api/v1/portal/sign-in-links", { data: { email } })).status()).toBe(200);
  await api.dispose();
  await expect
    .poll(() => links().length, { message: `a sign-in link to ${email}`, timeout: 15_000 })
    .toBeGreaterThan(seen);
  const link = new RegExp(`${ADDRESS.replaceAll(".", "\\.")}/sign-in/link#[A-Za-z0-9_-]+`).exec(links().at(-1)!.text);
  expect(link, "a sign-in link in the email").not.toBeNull();
  await openSignInLink(page, link![0]);
}

// open goes to one of the account's own pages from the places down the left, and waits for its title.
async function open(page: Page, place: string, title = place): Promise<void> {
  await page.getByRole("navigation", { name: "Your account" }).getByRole("link", { name: place, exact: true }).click();
  await expect(page.getByRole("heading", { level: 1, name: title })).toBeVisible();
}

test("an account owner adds a bookkeeper who signs in for two customers, sees whose each address is, and takes them off", async ({
  page,
  browser,
}) => {
  const api = await staff();
  const bluebird = `Bluebird Bakery ${tag()}`;
  const harbor = `Harbor & Pine Dental ${tag()}`;
  const dana = mine("dana");
  const jamie = mine("jamie");
  // Jamie Cole of Cole Bookkeeping pays Bluebird Bakery's invoices already.
  const bluebirdSlug = await addCustomer(api, bluebird, mine("bluebird"));
  const jamieAdded = await api.post(`/api/v1/admin/customers/${bluebirdSlug}/people`, {
    data: {
      name: "Jamie Cole",
      email: jamie,
      title: "",
      firm: "Cole Bookkeeping",
      role: "pays",
      invoices: true,
      receipts: true,
      quotes: false,
      reminders: true,
    },
  });
  expect(jamieAdded.status()).toBe(201);
  const harborSlug = await addCustomer(api, harbor, dana);
  const toast = (text: string) => page.locator(".toast").filter({ hasText: text });

  // Dana, Harbor & Pine's contact and so its account owner, finds People among the account's places.
  await signIn(page, dana);
  await expect(page).toHaveURL("/");
  await open(page, "People");
  await expect(page).toHaveURL("/people");
  await expect(page.getByText("Who can sign in for your company, and what each gets by email.")).toBeVisible();
  const people = page.locator(".card").filter({ has: page.getByRole("table") });
  await expect(people.getByRole("heading", { level: 2 })).toHaveText(`1 person at ${harbor}`);
  const danasRow = people.getByRole("row").filter({ hasText: "Dana Whitlock" });
  await expect(danasRow).toContainText("Dana Whitlock (you)");
  await expect(danasRow).toContainText("Account owner");
  await expect(danasRow.getByRole("button")).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "What each can do" })).toBeVisible();

  // Dana adds Jamie by the address Jamie signs in with for Bluebird Bakery. Jamie is invited, and the list has Jamie by
  // the name Dana typed, with nothing of who else Jamie is, until Jamie comes.
  await people.getByRole("button", { name: "Add someone" }).click();
  const adding = page.getByRole("dialog", { name: "Add someone" });
  await adding.getByRole("textbox", { name: "Name" }).fill("Jamie");
  await adding.getByRole("textbox", { name: "Email" }).fill(jamie);
  await expect(adding.getByRole("radio", { name: /^Pays invoices/ })).toBeChecked();
  await expect(adding.getByRole("checkbox", { name: "Quotes" })).not.toBeChecked();
  await adding.getByRole("button", { name: "Send invitation" }).click();
  await expect(adding).toBeHidden();
  await expect(toast(`Added Jamie. An invitation to sign in is on its way to ${jamie}.`)).toBeVisible();
  await expect(people.getByRole("heading", { level: 2 })).toHaveText(`2 people at ${harbor}`);
  const jamiesRow = people.getByRole("row").filter({ hasText: jamie });
  await expect(jamiesRow).toContainText("Pays invoices");
  await expect(jamiesRow).toContainText("Invoices, receipts and reminders");
  await expect(jamiesRow).toContainText("Not yet");
  await expect(jamiesRow).not.toContainText("Cole");
  await expect(jamiesRow.getByTestId("one-sign-in")).toHaveCount(0);
  await expect(people.locator(".card-footer")).toHaveCount(0);
  // The invitation, Jamie's second after Bluebird Bakery's, says who added Jamie, and for whom.
  const invitations = () => inbox(jamie).filter((m) => /^Welcome to .+ billing$/.test(m.subject));
  await expect.poll(() => invitations().length, { message: `an invitation to ${jamie}`, timeout: 15_000 }).toBe(2);
  expect(invitations()[1]!.text).toContain("Hi Jamie,");
  expect(invitations()[1]!.text).toMatch(new RegExp(`Dana Whitlock added you to the billing account .+ keeps for `));
  expect(invitations()[1]!.text).toContain(`keeps for ${harbor}.`);
  expect(invitations()[1]!.text).toContain(`Sent because Dana Whitlock at ${harbor} added you to its billing account`);

  // Jamie signs in, chooses between the two customers, and opens Harbor & Pine, whose People is not Jamie's to open.
  const theirs = await browser.newContext({ locale: "en-US" });
  const bookkeeper = await theirs.newPage();
  await signIn(bookkeeper, jamie);
  await expect(bookkeeper).toHaveURL("/accounts");
  await expect(bookkeeper.getByRole("heading", { level: 1, name: "Choose an account" })).toBeVisible();
  const accounts = bookkeeper.locator(".list-group-item-action");
  await expect(accounts).toHaveCount(2);
  await expect(accounts.nth(0)).toContainText(bluebird);
  await expect(accounts.nth(1)).toContainText(harbor);
  await accounts.nth(1).click();
  await expect(bookkeeper).toHaveURL("/");
  const places = bookkeeper.getByRole("navigation", { name: "Your account" });
  await expect(places.getByRole("link", { name: "Payments" })).toBeVisible();
  await expect(places.getByRole("link", { name: "People" })).toHaveCount(0);
  await theirs.close();

  // Company details names the person at each address invoices go to, and leads to People. Taking Jamie's address off
  // takes Jamie's invoices with it.
  await open(page, "Company details");
  const addresses = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Invoices and emails" }) });
  const listed = addresses.locator(".list-group-item");
  await expect(listed).toHaveCount(2);
  await expect(listed.filter({ hasText: dana }).locator(".small")).toHaveText("Dana Whitlock");
  await expect(listed.filter({ hasText: jamie }).locator(".small")).toHaveText("Jamie Cole");
  await expect(addresses.getByRole("link", { name: "People" })).toHaveAttribute("href", "/people");
  await addresses.getByRole("button", { name: `Remove ${jamie}, and stop sending invoices there` }).click();
  await expect(toast(`Invoices no longer go to ${jamie}.`)).toBeVisible();
  await expect(listed).toHaveCount(1);

  // Emails lists what everyone else gets beside Dana's own, with Change, which opens People.
  await open(page, "Emails");
  const everyone = page.getByTestId("everyone");
  await expect(everyone.getByRole("heading", { name: "Everyone else" })).toBeVisible();
  await expect(everyone.locator(".list-group-item")).toHaveCount(1);
  await expect(everyone.locator(".list-group-item")).toContainText("Jamie Cole");
  await expect(everyone.locator(".list-group-item")).toContainText("Receipts and reminders");
  await everyone.getByRole("link", { name: "Change" }).click();
  await expect(page).toHaveURL("/people");
  await expect(page.getByRole("heading", { level: 1, name: "People" })).toBeVisible();

  // Jamie came, and gets receipts and reminders now. The list says who Jamie is, and that Jamie signs in for other
  // customers too, without naming them.
  await expect(jamiesRow).not.toContainText("Not yet");
  await expect(jamiesRow).toContainText("Receipts and reminders");
  await expect(jamiesRow).toContainText("Jamie Cole");
  await expect(jamiesRow).toContainText("Cole Bookkeeping · one sign-in for every customer that adds them");
  await expect(people.locator(".card-footer")).toHaveText(
    new RegExp(
      `^Jamie Cole pays for other customers (of .+ )?too, and switches between them with the same sign-in\\. ` +
        `${harbor.replaceAll(".", "\\.")} sees only its own account, and Jamie sees here only what Pays invoices allows\\.$`,
    ),
  );

  // Edit sends Jamie's invoices again, Jamie's name staying the one Bluebird Bakery has for them too.
  await jamiesRow.getByRole("button", { name: "Edit Jamie Cole" }).click();
  const editing = page.getByRole("dialog", { name: "Edit Jamie Cole" });
  await expect(editing.getByRole("textbox", { name: "Name" })).toBeDisabled();
  await expect(editing.getByRole("textbox", { name: "Email" })).toBeDisabled();
  await expect(editing.getByRole("checkbox", { name: "Invoices" })).not.toBeChecked();
  await editing.getByRole("checkbox", { name: "Invoices" }).check();
  await editing.getByRole("button", { name: "Save" }).click();
  await expect(editing).toBeHidden();
  await expect(toast("Saved Jamie Cole.")).toBeVisible();
  await expect(jamiesRow).toContainText("Invoices, receipts and reminders");

  // Dana takes Jamie off, with Jamie's address, which Company details then leaves out.
  await jamiesRow.getByRole("button", { name: "Edit Jamie Cole" }).click();
  await editing.getByRole("button", { name: "Remove" }).click();
  await expect(editing).toBeHidden();
  await expect(toast("Jamie Cole is no longer one of your people.")).toBeVisible();
  await expect(people.getByRole("heading", { level: 2 })).toHaveText(`1 person at ${harbor}`);
  await expect(jamiesRow).toHaveCount(0);
  await open(page, "Company details");
  await expect(listed).toHaveCount(1);
  await expect(listed).toContainText(dana);

  // Staff see each change on the customer's Activity as Dana's.
  const { items } = (await (await api.get(`/api/v1/admin/customers/${harborSlug}/activity`)).json()) as {
    items: { actor_kind: string; actor_name: string; action: string }[];
  };
  expect(items.slice(0, 2)).toEqual([
    expect.objectContaining({
      actor_kind: "customer",
      actor_name: "Dana Whitlock",
      action: "customers.person_removed",
    }),
    expect.objectContaining({
      actor_kind: "customer",
      actor_name: "Dana Whitlock",
      action: "customers.person_changed",
    }),
  ]);
  await api.dispose();
});
