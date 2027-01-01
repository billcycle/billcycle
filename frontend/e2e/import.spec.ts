// SPDX-License-Identifier: Apache-2.0
import { readFile } from "node:fs/promises";

import { expect, request, test, type Page } from "@playwright/test";

import { importSample, staff } from "./importing";
import { inbox } from "./mail";
import { ADMIN, OWN_SERVERS } from "./server";
import { startWithAdmin, type Started } from "./start";

// Importing BillCycle's own file through the real server, as somebody moving in from another system does on their
// first day. The empty Subscriptions and Projects pages and Settings › Custom fields offer an Admin the import, and
// Home's setup list leads them to it; they download the sample file there and upload it, see what it holds, do a dry
// run that writes nothing, import it, and read Done. The overview then says what came across, and the sample's quote,
// credit notes, subscription and fixed price project open with what the file said of them. Undo takes everything back
// out while the sign-in is recent, and the overview says that too. Billing, who may not import, is offered no import on
// the pages that start empty, and has no Import & export under Settings.
//
// After the import, the links the earlier system emailed, which the file carries, open the same invoices and quotes in
// BillCycle, until Settings › Customer portal's Revoke every link stops them with every other link, when they offer a
// fresh one; and Customers, filtered to those who never signed in, invites them all to the portal at once.
//
// An import goes only into an empty BillCycle, and fills it, so each test has a server to itself, with its first Admin,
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

// signIn opens path in admin and signs in there as username.
async function signIn(page: Page, path: string, username: string, password: string): Promise<void> {
  await page.goto(at(path));
  await page.getByLabel("Username").fill(username);
  await page.getByLabel("Password", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

// rows are a table's rows, each as its cells read.
async function rows(page: Page): Promise<string[][]> {
  return page
    .locator("tbody tr")
    .evaluateAll((trs) => trs.map((tr) => [...tr.querySelectorAll("td")].map((td) => td.textContent!.trim())));
}

// row is the overview's row titled title.
function row(page: Page, title: string) {
  return page.locator(".bc-set").filter({ has: page.locator("h3").getByText(title, { exact: true }) });
}

test("an Admin imports the sample file from Home's first day, and undoes it", async ({ page }) => {
  await signIn(page, "/admin/subscriptions", ADMIN.username, ADMIN.password);

  // The empty Subscriptions page offers the import beside New subscription.
  await expect(page).toHaveTitle("Subscriptions · BillCycle");
  await expect(page.getByRole("heading", { name: "No subscriptions yet" })).toBeVisible();
  await expect(page.locator(".bc-empty").getByRole("link")).toHaveText([
    "New subscription",
    "Import from another system",
  ]);
  // So do the empty Projects page, beside New project, and Settings › Custom fields, beside Add a field, each saying
  // what an import brings of it.
  await page.goto(at("/admin/projects"));
  await expect(page).toHaveTitle("Projects · BillCycle");
  await expect(page.getByRole("heading", { name: "No projects yet" })).toBeVisible();
  await expect(page.locator(".bc-empty p")).toHaveText(
    "A project gathers the time logged for a customer, so it can be invoiced by the hour or by milestone. Projects and " +
      "tasks from another system come across when you import.",
  );
  await expect(page.locator(".bc-empty").getByRole("link")).toHaveText(["New project", "Import from another system"]);
  await page.goto(at("/admin/settings/custom-fields"));
  await expect(page).toHaveTitle("Custom fields · BillCycle");
  await expect(page.getByRole("heading", { name: "No custom fields yet" })).toBeVisible();
  await expect(page.locator(".bc-empty p")).toHaveText(
    "Add a field for what BillCycle has no place for, such as a purchase order number on invoices. Fields from " +
      "another system come across when you import.",
  );
  await expect(page.locator(".bc-empty").getByRole("button")).toHaveText(["Add a field"]);
  await expect(page.locator(".bc-empty").getByRole("link", { name: "Import from another system" })).toHaveAttribute(
    "href",
    "/admin/settings/data/import",
  );
  await page.goto(at("/admin/"));
  await expect(page).toHaveTitle("Home · BillCycle");

  // Home's setup list asks for the customers, until there is one, and leads to the import.
  const step = page.locator(".list-group-item").filter({ hasText: "Bring your customers" });
  await expect(step).toContainText("Import them from another system, or add the first by hand");
  await step.getByRole("link", { name: "Import" }).click();
  await expect(page).toHaveURL(at("/admin/settings/data/import"));
  await expect(page).toHaveTitle("Import & export · BillCycle");
  const steps = page.locator("[data-test=import-steps]");
  await expect(steps).toHaveAttribute("data-stage", "upload");

  // Upload the file: the sample, downloaded where the step says where an import file comes from.
  await page.getByText("Where an import file comes from").click();
  const download = page.waitForEvent("download");
  await page.getByRole("link", { name: "Download a sample file" }).click();
  const sample = await download;
  expect(sample.suggestedFilename()).toBe("billcycle-import.zip");
  await page.locator('input[type="file"]').setInputFiles({
    name: "billcycle-import.zip",
    mimeType: "application/zip",
    buffer: await readFile(await sample.path()),
  });
  await expect(page.getByText("billcycle-import.zip · chosen")).toBeVisible();
  // The sign-in is recent, so the file goes at once.
  await page.getByRole("button", { name: "Read and count" }).click();

  // What was found: each kind, how many, and what it becomes.
  await expect(steps).toHaveAttribute("data-stage", "counted", { timeout: 15_000 });
  await expect(page.getByRole("alert")).toContainText(
    /^Read billcycle-import\.zip\. Written by BillCycle's sample on [A-Z][a-z]+ \d+, 2026\.$/,
  );
  expect(await rows(page)).toEqual([
    ["", "Customers", "8", "Customers", "With their people, notes, terms and tax exemptions"],
    ["", "Invoices", "20", "Invoices", "Numbers kept, INV-2025-0418 to INV-2026-0017"],
    ["", "Payments", "13", "Payments", "With what each paid, and account credit"],
    ["", "Quotes", "5", "Quotes", "With their answers, and what an approval started"],
    ["", "Subscriptions", "9", "Subscriptions", "Each on its own schedule, from its next run"],
    ["", "Products", "6", "Products", "SKU, name, price, unit and tax"],
    ["", "Tax rates", "3", "Taxes", "Kept on the invoices, quotes and credit notes that used them"],
    ["", "Projects", "5", "Projects", "With their tasks and milestones"],
    ["", "Custom fields", "8", "Custom fields", "With their values"],
    ["", "Credit notes", "3", "Credit notes", "With their taxes, and where they were applied"],
    ["", "Refunds", "2", "Refunds", "Against the payments they gave back"],
    ["", "Time entries", "35", "Time", "With who logged it, and the invoice that billed it"],
  ]);
  // Leaving the customers out leaves out what needs them, whose boxes wait for them; brought back, all is as it was.
  await page.getByRole("checkbox", { name: "Bring customers" }).uncheck();
  await expect(page.getByRole("checkbox", { name: "Bring invoices" })).toBeDisabled();
  await expect(page.getByText("Invoices need their customers.")).toBeVisible();
  await page.getByRole("checkbox", { name: "Bring customers" }).check();
  await page.getByRole("checkbox", { name: "Bring invoices" }).check();
  await page.getByRole("checkbox", { name: "Bring payments" }).check();
  await page.getByRole("checkbox", { name: "Bring quotes" }).check();
  await page.getByRole("checkbox", { name: "Bring subscriptions" }).check();
  await page.getByRole("checkbox", { name: "Bring credit notes" }).check();
  await page.getByRole("checkbox", { name: "Bring refunds" }).check();
  await page.getByRole("checkbox", { name: "Bring projects" }).check();
  await page.getByRole("checkbox", { name: "Bring time entries" }).check();
  await page.getByRole("button", { name: "Do a dry run" }).click();

  // The dry run: ready, nothing written, and the totals as the file has them.
  await expect(steps).toHaveAttribute("data-stage", "ready", { timeout: 15_000 });
  await expect(page.getByRole("alert").first()).toHaveText(
    "Ready, and nothing written yet. The totals match the file's: $9,236.65 outstanding in 6 open invoices.",
  );
  await expect(page.getByRole("heading", { name: "Worth knowing before you import" })).toBeVisible();
  // Each year's numbers start again, and the sample's are 2026's.
  const worth = page.locator("[data-test=worth]");
  await expect(worth).toContainText(/The next invoice number goes on from INV-2026-0017: INV-\d{4}-0001\./);
  await expect(worth).toContainText(/The next quote number goes on from QUO-2026-0008: QUO-\d{4}-0001\./);
  await expect(worth).toContainText(/The next credit note number goes on from CN-2026-0003: CN-\d{4}-0001\./);
  await page.getByRole("button", { name: "Import now" }).click();

  // Done: what came across, and what to do next.
  await expect(steps).toHaveAttribute("data-stage", "imported", { timeout: 30_000 });
  await expect(page.locator("[data-test=imported]")).toHaveText(
    /^Imported in .+\. 8 customers, 20 invoices, 13 payments, 5 quotes and the rest\. The totals match\.$/,
  );
  await expect(page.locator(".list-group-item .fw-semibold")).toHaveText([
    "Stop the earlier system",
    "Check the subscriptions",
    "Invite customers to the portal",
    "Connect Stripe and PayPal",
  ]);

  // The overview says what came across, when and by whom, with Undo while nothing new has been added.
  await page.locator(".bc-sidenav").getByRole("link", { name: "Import & export" }).click();
  await expect(page).toHaveURL(at("/admin/settings/data"));
  await expect(page.locator("[data-test=comes]")).toHaveText(
    "Customers 8 · Invoices 20 · Payments 13 · Quotes 5 · Subscriptions 9 · Products 6 · Tax rates 3 · Projects 5 · " +
      "Custom fields 8 · Credit notes 3 · Refunds 2 · Time entries 35",
  );
  await expect(row(page, "What came across")).toContainText(/Imported [A-Z][a-z]{2} \d+, \d{4} by Robin Hale/);
  await expect(row(page, "Imported")).toContainText(
    "The totals matched the file's: $9,236.65 outstanding in 6 open invoices.",
  );
  await expect(page.getByText("Another import file goes only into an empty BillCycle.")).toBeVisible();
  await expect(page.getByRole("link", { name: "Start the import" })).toHaveCount(0);

  // What came across is BillCycle's now.
  await page.goto(at("/admin/customers"));
  await expect(page).toHaveTitle("Customers · BillCycle");
  await expect(page.getByRole("link", { name: "Harbor & Pine Dental" })).toBeVisible();

  // A quote, with the answer its customer gave through the link, and the invoice its approval made, which leaves
  // nothing of it to invoice.
  await page.goto(at("/admin/quotes/QUO-2026-0005"));
  await expect(page).toHaveTitle("QUO-2026-0005 · BillCycle");
  const approval = page.locator("[data-test=approval]");
  await expect(approval).toContainText("Dr. Elena Park");
  await expect(approval).toContainText("“Elena Park”");
  await expect(page.locator("[data-test=started]")).toContainText("INV-2026-0016");
  await expect(page.locator("[data-test=invoice-rest]")).toHaveCount(0);

  // Its credit note, applied to that invoice; and one given back through a payment by check, which was by hand.
  await page.goto(at("/admin/credit-notes/CN-2026-0002"));
  await expect(page).toHaveTitle("CN-2026-0002 · BillCycle");
  await expect(page.locator("[data-test=went]")).toHaveText("Applied in full to INV-2026-0016 on December 3, 2026.");
  await page.goto(at("/admin/credit-notes/CN-2026-0001"));
  await expect(page).toHaveTitle("CN-2026-0001 · BillCycle");
  await expect(page.locator("[data-test=refunded]")).toHaveText(
    "Refunded by hand on February 6, 2026. Nothing is left to use.",
  );

  // A subscription, with the invoices its runs made, which comes across charging nothing itself.
  await page.goto(at("/admin/subscriptions"));
  await expect(page).toHaveTitle("Subscriptions · BillCycle");
  await page
    .locator("tbody tr", { hasText: "Managed IT & website care" })
    .getByRole("link", { name: "Harbor & Pine Dental" })
    .click();
  await expect(page).toHaveTitle("Managed IT & website care · BillCycle");
  await expect(page.locator("tbody tr")).toContainText(["INV-2026-0013", "INV-2026-0001", "INV-2025-0431"]);
  const details = page.locator(".card", { has: page.getByRole("heading", { name: "Details" }) });
  await expect(details).toContainText("No; autopay is off");

  // A project at a fixed price, led by whoever imported it as the file's lead has no sign-in here, with its time and
  // its tasks, one done. Its first milestone was billed by the second line of an imported invoice, so it is billed and
  // not offered again; the next is drafted on its day, and the last waits for what it waits for.
  await page.goto(at("/admin/projects"));
  await expect(page).toHaveTitle("Projects · BillCycle");
  await page.getByRole("link", { name: "Fleet dashboard, version 2" }).click();
  await expect(page).toHaveTitle("Fleet dashboard, version 2 · BillCycle");
  await expect(page.locator(".bc-head .bc-sub")).toHaveText(
    "Copperline Logistics · Fixed price, $12,000.00 · led by Robin Hale",
  );
  const tile = (label: string) =>
    page.locator(".bc-kpi").filter({ has: page.locator(".lbl").getByText(label, { exact: true }) });
  await expect(tile("Price").locator(".val")).toHaveText("$12,000.00");
  await expect(tile("Price").locator(".sub")).toHaveText("$3,000.00 invoiced (25%)");
  await expect(tile("Hours").locator(".val")).toHaveText("71 of 90 h");
  await expect(tile("Hours").locator(".sub")).toHaveText("79% of the budget");
  await expect(tile("Still to invoice").locator(".val")).toHaveText("$9,000.00");
  const milestones = page.locator("[data-test=milestones] tbody tr");
  await expect(milestones.locator("td:first-child")).toHaveText(["Design", "Build", "Launch"]);
  await expect(milestones.locator("td:nth-child(4)")).toHaveText(["Billed", "Scheduled", "Pending"]);
  await expect(milestones.nth(0).getByRole("button", { name: "Invoice now" })).toHaveCount(0);
  await expect(milestones.nth(1).getByRole("button", { name: "Invoice now" })).toBeVisible();
  const tasks = page.locator("[data-test=tasks]");
  await expect(tasks.locator(".bc-sub")).toHaveText("1 of 3 done");
  await expect(tasks.getByRole("button", { name: "Design review with dispatch done" })).toHaveAttribute(
    "aria-pressed",
    "true",
  );
  await expect(tasks.getByRole("button", { name: "Driver sign-off done" })).toHaveAttribute("aria-pressed", "false");
  await expect(page.locator("[data-test=budget]")).toContainText("71 h logged");
  await expect(page.locator("[data-test=budget]")).toContainText("19 h left");

  // Undo, with the sign-in still recent, takes it all back out, and the overview says so.
  await page.goto(at("/admin/settings/data"));
  await expect(page).toHaveTitle("Import & export · BillCycle");
  await row(page, "Imported").getByRole("button", { name: "Undo the import" }).click();
  await expect(page.locator(".toast", { hasText: "The import was undone." })).toBeVisible({ timeout: 30_000 });
  await expect(page.locator("[data-test=comes]")).toHaveText(
    /^Nothing: the import of [A-Z][a-z]{2} \d+, \d{4} was undone$/,
  );
  await expect(row(page, "What came across")).toContainText(/Undone [A-Z][a-z]{2} \d+, \d{4} by Robin Hale/);
  await expect(page.getByRole("link", { name: "Start the import" })).toBeVisible();

  // BillCycle is empty again, and offers the import where it starts empty.
  await page.goto(at("/admin/customers"));
  await expect(page).toHaveTitle("Customers · BillCycle");
  await expect(page.getByRole("heading", { name: "No customers yet" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Import from another system" })).toHaveAttribute(
    "href",
    "/admin/settings/data/import",
  );
});

test("Billing is offered no import, and has no Import & export under Settings", async ({ page }) => {
  // Somebody on Billing, with a password of their own.
  const admin = await request.newContext({ baseURL: server!.address });
  expect(
    (
      await admin.post("/api/v1/admin/sessions", { data: { username: ADMIN.username, password: ADMIN.password } })
    ).status(),
  ).toBe(201);
  const added = await admin.post("/api/v1/admin/team", {
    data: { name: "Lee Chen", username: "lchen", email: "lee@example.com", role: "billing" },
  });
  expect(added.status()).toBe(201);
  const temporary = ((await added.json()) as { temporary_password: string }).temporary_password;
  await admin.dispose();
  const password = "harbor-quill-orbit-48";
  const first = await request.newContext({ baseURL: server!.address });
  expect(
    (await first.post("/api/v1/admin/sessions", { data: { username: "lchen", password: temporary } })).status(),
  ).toBe(201);
  expect((await first.put("/api/v1/admin/first-password", { data: { password } })).status()).toBe(200);
  await first.dispose();

  // Home's first day offers New invoice, and no import.
  await signIn(page, "/admin/", "lchen", password);
  await expect(page).toHaveTitle("Home · BillCycle");
  const billed = page.locator(".card", { has: page.getByRole("heading", { name: "Billed and collected" }) });
  await expect(billed.getByRole("link", { name: "New invoice" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Import from another system" })).toHaveCount(0);
  await expect(page.getByText("Bring your customers")).toHaveCount(0);

  // Nor do the empty Customers, Invoices and Subscriptions.
  await page.goto(at("/admin/customers"));
  await expect(page).toHaveTitle("Customers · BillCycle");
  await expect(page.getByRole("heading", { name: "No customers yet" })).toBeVisible();
  await expect(page.getByText("Add the first, with a name and an email; the rest can come later.")).toBeVisible();
  await expect(page.getByRole("link", { name: "Import from another system" })).toHaveCount(0);
  await page.goto(at("/admin/invoices"));
  await expect(page).toHaveTitle("Invoices · BillCycle");
  await expect(page.getByRole("heading", { name: "No invoices yet" })).toBeVisible();
  await expect(page.locator(".bc-empty").getByRole("link")).toHaveText(["New invoice", "New subscription"]);
  await page.goto(at("/admin/subscriptions"));
  await expect(page).toHaveTitle("Subscriptions · BillCycle");
  await expect(page.getByRole("heading", { name: "No subscriptions yet" })).toBeVisible();
  await expect(page.locator(".bc-empty").getByRole("link")).toHaveText(["New subscription"]);

  // Nor do the empty Projects and Custom fields, whose sentences leave the import out.
  await page.goto(at("/admin/projects"));
  await expect(page).toHaveTitle("Projects · BillCycle");
  await expect(page.getByRole("heading", { name: "No projects yet" })).toBeVisible();
  await expect(page.locator(".bc-empty p")).toHaveText(
    "A project gathers the time logged for a customer, so it can be invoiced by the hour or by milestone.",
  );
  await expect(page.locator(".bc-empty").getByRole("link")).toHaveText(["New project"]);
  await page.goto(at("/admin/settings/custom-fields"));
  await expect(page).toHaveTitle("Custom fields · BillCycle");
  await expect(page.getByRole("heading", { name: "No custom fields yet" })).toBeVisible();
  await expect(page.locator(".bc-empty p")).toHaveText(
    "Add a field for what BillCycle has no place for, such as a purchase order number on invoices.",
  );
  await expect(page.locator(".bc-empty").getByRole("button")).toHaveText(["Add a field"]);
  await expect(page.locator(".bc-empty").getByRole("link")).toHaveCount(0);

  // Settings lists no Import & export, and its address is not theirs to open.
  await page.goto(at("/admin/settings/general"));
  await expect(page).toHaveTitle("General · BillCycle");
  await expect(page.locator(".bc-sidenav").getByRole("link", { name: "Import & export" })).toHaveCount(0);
  await page.goto(at("/admin/settings/data/import"));
  await expect(page.getByRole("heading", { level: 1, name: "You can't open this page" })).toBeVisible();
});

test("an earlier system's links open the same invoice and quote after the import, until every link is revoked", async ({
  page,
  browser,
}) => {
  const api = await staff(server!.address);
  await importSample(api);
  await api.dispose();

  // Links still in the customers' inboxes, one by its path and one by its query, open the same invoices in BillCycle,
  // at a link of its own; and so does one to a quote.
  const customer = await browser.newContext({ locale: "en-US" });
  const holder = await customer.newPage();
  await holder.goto(at("/billing/invoices/view/5b7a2e9d4c18f603"));
  await expect(holder).toHaveTitle(/^Invoice INV-2026-0016 · /);
  await expect(holder).toHaveURL(/\/i\/[A-Za-z0-9_-]+$/);
  await expect(holder.getByText("Opened from your email link")).toBeVisible();
  await expect(holder.getByRole("article", { name: "Invoice INV-2026-0016" })).toContainText(
    "Juniper Ridge Veterinary",
  );
  await holder.goto(at("/index.cgi?page=invoice&key=2f9c4e7a1b6d8053"));
  await expect(holder).toHaveTitle(/^Invoice INV-2026-0009 · /);
  await expect(holder.getByRole("article", { name: "Invoice INV-2026-0009" })).toContainText("Copperline Logistics");
  await holder.goto(at("/billing/quotes/view/9e2b6d4a1f83c750"));
  await expect(holder).toHaveTitle(/^Quote QUO-2026-0007 · /);
  await expect(holder).toHaveURL(/\/q\/[A-Za-z0-9_-]+$/);

  // Revoke every link stops them, with every other link.
  await signIn(page, "/admin/settings/portal", ADMIN.username, ADMIN.password);
  await expect(page).toHaveTitle("Customer portal · BillCycle");
  const revoke = page
    .locator(".bc-set")
    .filter({ has: page.getByRole("heading", { level: 3, name: /^Revoke every link/ }) });
  await revoke.getByRole("button", { name: "Revoke every link" }).click();
  const dialog = page.getByRole("dialog", { name: "Revoke every link?" });
  await dialog.getByLabel("Why").fill("Moved from the earlier system");
  await dialog.getByRole("button", { name: "Revoke every link" }).click();
  await expect(dialog).toBeHidden();
  await expect(revoke).toContainText(`by ${ADMIN.name}`);

  // The same earlier link now says it has expired, and offers a fresh one.
  await holder.goto(at("/billing/invoices/view/5b7a2e9d4c18f603"));
  await expect(holder).toHaveTitle(/^This link has expired · /);
  await expect(holder.getByRole("heading", { name: "This link has expired" })).toBeVisible();
  await expect(holder.getByRole("button", { name: "Email me a new link" })).toBeVisible();
  await customer.close();
});

test("after the import, Customers invites everyone who never signed in to the portal at once", async ({ page }) => {
  const api = await staff(server!.address);
  await importSample(api);
  await api.dispose();

  // The seven customers on the lists came across never invited; the archived one is not among them.
  await signIn(page, "/admin/customers?portal=never", ADMIN.username, ADMIN.password);
  await expect(page).toHaveTitle("Customers · BillCycle");
  await expect(page.locator("tbody tr")).toHaveCount(7);
  await page.getByRole("button", { name: "Invite them to the portal" }).click();
  const dialog = page.getByRole("dialog", { name: "Invite 7 customers to the portal?" });
  await expect(dialog).toContainText(
    "Each one's billing contact gets an email with a link to sign in: 7 emails go now.",
  );
  await dialog.getByRole("button", { name: "Send 7 invitations" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.locator(".toast", { hasText: "7 invitations to the portal are on their way." })).toBeVisible();
  await expect(page.getByText("Nothing here matches. Try other filters.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Invite them to the portal" })).toHaveCount(0);

  // Each billing contact has the invitation, and the list finds them all invited.
  const invited = () =>
    inbox("frontdesk@juniperridge.example", server!.log).filter((m) => /^Welcome to .+ billing$/.test(m.subject));
  await expect.poll(() => invited().length, { message: "Juniper Ridge's invitation", timeout: 15_000 }).toBe(1);
  expect(invited()[0]!.text).toContain("has set up a billing account for Juniper Ridge Veterinary.");
  await page.getByRole("combobox", { name: "Portal" }).selectOption("invited");
  await expect(page).toHaveURL(/portal=invited/);
  await expect(page.locator("tbody tr")).toHaveCount(7);
});
