// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { inbox } from "./mail";
import { pdfText } from "./pdf";
import { ADMIN, OWN_SERVERS } from "./server";
import { openSignInLink } from "./signin";
import { startWithAdmin, type Started } from "./start";

// Custom fields through the real server: the drawing's four added on Settings › Custom fields, from its empty state, in
// the window it adds them with, the invoice's PO number required while the customer's PO required is yes; PO required
// set on a customer's form; and an invoice to them, which Send refuses without a PO number and sends with one, its PDF
// printing it among the facts. Then a field the customer may change in the portal, filled in on Company details, which
// staff then see as theirs. The fields are the business's, shown on every form that has them, so each test has a server
// to itself, with its first Admin, on a port no other test running at once has.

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

// A field as the window adds it: on a record, of a type, with its choices, where it shows, and whether it is required
// and when.
interface Adding {
  on: string;
  type: string;
  name: string;
  choices?: string[];
  shows?: string[];
  required?: string;
}

// add adds a field in the Add a field window, from the page's Add a field, and waits for the list to say so.
async function add(page: Page, f: Adding): Promise<void> {
  await page.getByRole("button", { name: "Add a field" }).first().click();
  const win = page.getByRole("dialog", { name: "Add a field" });
  await expect(win).toBeVisible();
  await win.getByLabel("On", { exact: true }).selectOption({ label: f.on });
  await win.getByLabel("Type").selectOption({ label: f.type });
  await win.getByLabel("Name").fill(f.name);
  if (f.choices) {
    await win.getByLabel("Choices").fill(f.choices.join("\n"));
  }
  for (const place of f.shows ?? []) {
    await win.getByLabel(place, { exact: true }).check();
  }
  if (f.required) {
    await win.getByLabel("Required", { exact: true }).check();
    await win.getByRole("combobox", { name: "When it is required" }).selectOption({ label: f.required });
  }
  await win.getByRole("button", { name: "Add field" }).click();
  await expect(toast(page, `${f.name} added.`)).toBeVisible();
  await expect(win).toBeHidden();
}

test("the drawn fields are added, and an invoice to a customer who needs a PO goes only with its PO number", async ({
  page,
}) => {
  // Settings › Custom fields, with none yet.
  await signIn(page);
  await page.goto(at("/admin/settings/custom-fields"));
  await expect(page.getByRole("heading", { level: 2, name: "Custom fields" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "No custom fields yet" })).toBeVisible();

  // The drawing's four, each from the window.
  await add(page, { on: "Customers", type: "Yes or no", name: "PO required" });
  await add(page, {
    on: "Customers",
    type: "One of a list",
    name: "Account manager",
    choices: ["Alex Rivera", "Sam Ortiz", "Priya Nair"],
  });
  await add(page, { on: "Customers", type: "Date", name: "Contract renews" });
  await add(page, {
    on: "Invoices",
    type: "Text",
    name: "PO number",
    shows: ["On PDF documents", "In the portal", "In emails, as a variable"],
    required: "When PO required is yes",
  });

  // Listed as drawn: each under its record, with its type and where it shows.
  const row = (name: string) => page.locator("tbody tr").filter({ has: page.getByText(name, { exact: true }) });
  await expect(page.locator("tbody th[scope=rowgroup]")).toHaveText(["On customers", "On invoices"]);
  await expect(row("PO required")).toContainText("Yes or no");
  await expect(row("PO required")).toContainText("Staff only");
  await expect(row("Account manager")).toContainText("One of: Alex Rivera, Sam Ortiz, Priya Nair");
  await expect(row("Contract renews")).toContainText("Date");
  await expect(row("PO number")).toContainText("Required when the customer's PO required is yes");
  await expect(row("PO number")).toContainText("PDF, portal and emails");

  // A customer who needs a PO on every invoice, as their form sets it, which says what that does.
  const api = await staff();
  const email = `kestrel-${test.info().project.name}@fields.example`;
  const added = await api.post("/api/v1/admin/customers", {
    data: { name: "Kestrel Law", contact: "Maya Brooks", email },
  });
  expect(added.status()).toBe(201);
  const { slug } = (await added.json()) as { slug: string };
  await page.goto(at(`/admin/customers/${slug}/edit`));
  const poRequired = page.getByLabel("PO required");
  await expect(poRequired).toHaveValue("no");
  await expect(page.getByText("When yes, an invoice cannot be sent without a PO number.")).toBeVisible();
  await poRequired.selectOption({ label: "Yes" });
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByRole("status")).toContainText("Saved Kestrel Law.");
  const fields = page.locator("[data-test=custom-fields]");
  await expect(fields).toContainText("PO required");
  await expect(fields).toContainText("Yes");
  await expect(page.locator(".bc-tl")).toContainText(`${ADMIN.name} changed the PO required`);

  // A draft to them, which Send refuses without a PO number, saying why.
  const draft = await api.post("/api/v1/admin/invoices", {
    data: {
      customer: slug,
      send_to: [email],
      title: "Contract review",
      issued_on: new Date().toISOString().slice(0, 10),
      terms_days: 15,
      lines: [{ description: "Contract review", quantity: 1000, unit_price: 90000 }],
    },
  });
  expect(draft.status()).toBe(201);
  const { id } = (await draft.json()) as { id: number };
  await page.goto(at(`/admin/invoices/drafts/${id}`));
  const po = page.getByLabel("PO number");
  await expect(po).toHaveValue("");
  await expect(po).toHaveAttribute("required", "");
  await page.locator(".bc-head").getByRole("button", { name: "Send", exact: true }).click();
  const sending = page.getByRole("dialog", { name: "Send the invoice to Kestrel Law" });
  await sending.getByRole("button", { name: "Send invoice" }).click();
  await expect(sending.locator(".alert-danger")).toHaveText("PO number is required: Kestrel Law's PO required is yes.");
  await sending.getByRole("button", { name: "Cancel" }).click();
  await expect(sending).toBeHidden();

  // With one, it goes, and its page and its PDF print it among the facts.
  await po.fill("PO-4471");
  await page.locator(".bc-head").getByRole("button", { name: "Send", exact: true }).click();
  await sending.getByRole("button", { name: "Send invoice" }).click();
  await expect(page).toHaveURL(/\/admin\/invoices\/INV-\d{4}-0001$/);
  const number = decodeURIComponent(new URL(page.url()).pathname.split("/").at(-1)!);
  const sheet = page.getByRole("article", { name: `Invoice ${number}` });
  await expect(sheet).toContainText("PO number");
  await expect(sheet).toContainText("PO-4471");
  const pdf = await api.get(`/api/v1/admin/invoices/${encodeURIComponent(number)}/pdf`);
  expect(pdf.status()).toBe(200);
  expect(pdfText(await pdf.body())).toMatch(/PO number ?PO-4471/);
  await api.dispose();
});

test("a customer fills in a field of theirs on Company details, which staff then see", async ({ page }) => {
  // The field the drawing adds as its example: in the portal, and theirs to change there.
  const api = await staff();
  const field = await api.post("/api/v1/admin/custom-fields", {
    data: {
      on: "customer",
      kind: "one_of",
      name: "Preferred contact",
      choices: ["Email", "Phone", "Text message"],
      in_portal: true,
      in_emails: true,
      customer_edits: true,
    },
  });
  expect(field.status()).toBe(201);
  const email = `harbor-${test.info().project.name}@fields.example`;
  const added = await api.post("/api/v1/admin/customers", {
    data: { name: "Harbor & Pine Dental", contact: "Dana Whitlock", email },
  });
  expect(added.status()).toBe(201);
  const { slug } = (await added.json()) as { slug: string };

  // Signed in to the portal with a link emailed to them.
  const links = () => inbox(email, server!.log).filter((m) => m.subject === "Sign-in link");
  expect((await api.post("/api/v1/portal/sign-in-links", { data: { email } })).status()).toBe(200);
  await expect.poll(() => links().length, { message: `a sign-in link to ${email}`, timeout: 15_000 }).toBe(1);
  const link = new RegExp(`${server!.address.replaceAll(".", "\\.")}/sign-in/link#[A-Za-z0-9_-]+`).exec(
    links()[0]!.text,
  )?.[0];
  expect(link, links()[0]!.text).toBeTruthy();
  await openSignInLink(page, link!);
  await expect(page).toHaveURL(at("/"));

  // Company details asks for it, unset, and shows it in the box as invoices will print it once chosen.
  await page.goto(at("/account"));
  const preferred = page.getByLabel("Preferred contact");
  await expect(preferred).toHaveValue("");
  const box = page.getByTestId("bill-to");
  await expect(box).not.toContainText("Preferred contact");
  await preferred.selectOption({ label: "Phone" });
  await expect(box).toContainText("Preferred contact: Phone");
  const status = page.locator(".card-footer [role=status]");
  await expect(status).toHaveText("1 change not saved yet");
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText(/^Saved\. Invoices from now on show your changes, and .+ been told\.$/)).toBeVisible();
  await expect(status).toContainText("Saved today at");
  await page.reload();
  await expect(preferred).toHaveValue("Phone");

  // Staff see what they chose, and that they chose it.
  const customer = (await (await api.get(`/api/v1/admin/customers/${slug}`)).json()) as {
    fields: Record<string, unknown>;
  };
  expect(customer.fields).toEqual({ preferred_contact: "Phone" });
  const { items } = (await (await api.get(`/api/v1/admin/customers/${slug}/activity`)).json()) as {
    items: { actor_kind: string; action: string; details: { fields?: string[] } }[];
  };
  expect(items[0]).toMatchObject({
    actor_kind: "customer",
    action: "customers.changed",
    details: { fields: ["Preferred contact"] },
  });
  await api.dispose();
});
