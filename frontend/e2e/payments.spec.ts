// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { emailTitled } from "./mail";
import { ADDRESS, ADMIN } from "./server";

// Payments recorded by hand, as staff record them: a check shared between a customer's open invoices on Record a
// payment, paying the oldest in full and part of the next, with its receipt emailed to the customer and opened from
// the email, and a transfer recorded on an invoice's own page, which pays it. One server serves every test in both
// browsers (e2e/global-setup.ts), so each test's customer is its own.

async function signIn(page: Page): Promise<void> {
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

// asAdmin is the API, signed in as the Admin the setup made.
async function asAdmin(): Promise<APIRequestContext> {
  const api = await request.newContext({ baseURL: ADDRESS });
  expect(
    (
      await api.post("/api/v1/admin/sessions", { data: { username: ADMIN.username, password: ADMIN.password } })
    ).status(),
  ).toBe(201);
  return api;
}

// literally is text as a regular expression that matches it and nothing else.
const literally = (text: string) => text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

// daysFrom is the day so many days after (or, less than none, before) a day, both written YYYY-MM-DD.
function daysFrom(day: string, days: number): string {
  const d = new Date(`${day}T12:00:00Z`);
  d.setUTCDate(d.getUTCDate() + days);
  return d.toISOString().slice(0, 10);
}

// customer adds a customer of the test's own, named for the browser, the worker and the try, and answers their slug,
// name and email.
async function customer(
  api: APIRequestContext,
  called: string,
): Promise<{ slug: string; name: string; email: string }> {
  const info = test.info();
  const name = `${called} ${info.project.name} ${info.workerIndex} ${info.retry}`;
  const email = `${name.replaceAll(" ", "-").toLowerCase()}@example.com`;
  const added = await api.post("/api/v1/admin/customers", { data: { name, email } });
  expect(added.status()).toBe(201);
  return { slug: ((await added.json()) as { slug: string }).slug, name, email };
}

// sent drafts an invoice of one line to the customer, dated issued on terms days' terms, for cents, sends it to their
// email, and answers the number sending gave it.
async function sent(
  api: APIRequestContext,
  to: { slug: string; email: string },
  title: string,
  issued: string,
  terms: number,
  cents: number,
): Promise<string> {
  const made = await api.post("/api/v1/admin/invoices", {
    data: {
      customer: to.slug,
      send_to: [to.email],
      title,
      issued_on: issued,
      terms_days: terms,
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
  const sending = await api.post(`/api/v1/admin/invoices/drafts/${id}/send`, {
    data: { to: [to.email], subject: `New invoice: ${title}`, message: "Here it is." },
  });
  expect(sending.status()).toBe(200);
  return ((await sending.json()) as { number: string }).number;
}

test("a check recorded on Record a payment pays a customer's oldest invoice in full and part of the next", async ({
  page,
}) => {
  // Sixty days ago on fifteen days' terms is late, and today's on thirty days' is not.
  const api = await asAdmin();
  const osprey = await customer(api, "Osprey Charters");
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const late = await sent(api, osprey, "Charter booking pages", daysFrom(today, -60), 15, 120_000);
  const due = await sent(api, osprey, "Website care", today, 30, 240_750);
  await api.dispose();

  // The customer page and search open it with the customer chosen.
  await page.goto(`/admin/payments/new?customer=${osprey.slug}`);
  await signIn(page);
  await expect(page.getByRole("heading", { level: 1, name: "Record a payment" })).toBeVisible();
  await expect(page.locator(".bc-head .bc-sub")).toHaveText(`From ${osprey.name}`);
  const open = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Open invoices" }) });
  await expect(open).toContainText(`${osprey.name}: 2 invoices, $3,607.50 owed`);

  // The amount is shared out the oldest first: all the late invoice owes, and the rest to the next.
  await page.getByLabel("Amount received").fill("1500.00");
  await expect(page.getByLabel(`Apply to ${late}`)).toHaveValue("1200.00");
  await expect(page.getByLabel(`Apply to ${due}`)).toHaveValue("300.00");
  await page.getByLabel("How").selectOption({ label: "Check" });
  await page.getByLabel("Reference").fill("3134");
  await expect(page.locator(".card").filter({ hasText: "What is still owed" })).toContainText(
    "$2,107.50 is still owed after this.",
  );
  // The receipt is emailed to where their invoices go, unless turned off.
  await expect(page.getByLabel(`Email a receipt to ${osprey.email}`)).toBeChecked();
  await page.getByRole("button", { name: "Record $1,500.00" }).click();

  // The payment's page: its number, from whom, when and how, and what it paid.
  await expect(page).toHaveURL(/\/admin\/payments\/PAY-\d{4}-\d{4,}$/);
  const number = decodeURIComponent(page.url().split("/").pop()!);
  await expect(page.getByRole("heading", { level: 1 })).toContainText(number);
  await expect(page.locator(".bc-head .bc-sub")).toContainText(`${osprey.name} ·`);
  await expect(page.locator(".bc-head .bc-sub")).toContainText(`Recorded by ${ADMIN.name}`);
  await expect(page.locator(".card").filter({ has: page.getByRole("heading", { name: "Details" }) })).toContainText(
    "3134",
  );
  const paid = page.locator(".card").filter({ has: page.getByRole("heading", { name: "What it paid" }) });
  await expect(paid.getByRole("row").filter({ hasText: late })).toContainText("$1,200.00");
  await expect(paid.getByRole("row").filter({ hasText: due })).toContainText("$300.00");

  // Its receipt, numbered as the payment, reaches the customer with its PDF; once it has gone, the payment's details
  // say where, and its trail says so. The invoices' own emails may still be on their way, so the receipt's is found by
  // its subject. The file is named as Settings › Invoices & quotes names PDFs, which the invoicing test in Firefox
  // saves with " invoice" before ".pdf" while the tests run.
  const receipt = number.replace(/^PAY/, "RCT");
  const mail = await emailTitled(osprey.email, "Receipt for your payment");
  expect(mail.attachments).toHaveLength(1);
  expect(mail.attachments[0]).toMatch(new RegExp(`^${literally(`${receipt} ${osprey.name}`)}( invoice)?\\.pdf$`));
  const details = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Details" }) });
  await expect(async () => {
    await page.reload();
    await expect(details).toContainText(`${receipt}, emailed to ${osprey.email}`, { timeout: 1_000 });
  }).toPass();
  await expect(page.locator(".bc-tl")).toContainText(`Receipt ${receipt} emailed to ${osprey.email}`);

  // The email's link opens the receipt's PDF in the browser's place, without signing in. A headless browser saves a
  // PDF rather than showing it, so the test stands a page in for it, and asks for the PDF itself.
  const link = new RegExp(`${ADDRESS.replaceAll(".", "\\.")}/r/[A-Za-z0-9_-]+`).exec(mail.text)?.[0];
  expect(link, mail.text).toBeTruthy();
  await page.route("**/api/v1/receipt-links/*/pdf", (route) =>
    route.fulfill({ contentType: "text/html", body: "<h1>The receipt</h1>" }),
  );
  await page.goto(link!);
  await expect(page.getByRole("heading", { name: "The receipt" })).toBeVisible();
  expect(page.url()).toMatch(/\/api\/v1\/receipt-links\/[A-Za-z0-9_-]+\/pdf$/);
  await page.unrouteAll();
  const pdf = await page.request.get(page.url());
  expect(pdf.headers()["content-type"]).toBe("application/pdf");
  expect((await pdf.body()).subarray(0, 5).toString()).toBe("%PDF-");

  // The late invoice is paid in full, by the check, which its Payments card lists.
  await page.goto(`/admin/invoices/${late}`);
  await expect(page.locator(".bc-head")).toContainText("Paid");
  const box = page
    .locator(".card")
    .filter({ has: page.locator(".bc-figure") })
    .first();
  await expect(box).toContainText("Paid in full");
  await expect(box.locator(".bc-figure")).toHaveText("$1,200.00");
  await expect(page.getByRole("alert").or(page.locator(".alert-success"))).toContainText("Paid by Check 3134");
  const payments = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Payments" }) });
  await expect(payments).toContainText("$1,200.00");
  await expect(page.getByRole("button", { name: "Send", exact: true })).toHaveCount(0);

  // The next is part paid, owing what is left.
  await page.goto(`/admin/invoices/${due}`);
  await expect(page.locator(".bc-head")).toContainText("Part paid");
  const owing = page
    .locator(".card")
    .filter({ has: page.locator(".bc-figure") })
    .first();
  await expect(owing).toContainText("Balance due");
  await expect(owing.locator(".bc-figure")).toHaveText("$2,107.50");

  // Payments lists it, found by its reference.
  await page.goto("/admin/payments");
  await page.getByRole("searchbox").fill("3134");
  await expect(page.getByRole("row").filter({ hasText: number })).toContainText(osprey.name);
});

test("a transfer recorded on an invoice's page pays it, and its link then says so", async ({ page }) => {
  const api = await asAdmin();
  const harbor = await customer(api, "Harbor Dental");
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const number = await sent(api, harbor, "Managed IT", today, 30, 95_000);
  await api.dispose();

  await page.goto(`/admin/invoices/${number}`);
  await signIn(page);
  await expect(page.getByRole("heading", { level: 1 })).toContainText(number);
  await expect(page.getByText("No payments yet.")).toBeVisible();

  // The window starts with the balance, today and a check; a transfer of all of it pays it.
  await page.getByRole("button", { name: "Record a payment" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Record a payment" });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByLabel("Amount")).toHaveValue("950.00");
  await expect(dialog).toContainText("Balance $950.00");
  await dialog.getByLabel("How").selectOption({ label: "Bank transfer" });
  await dialog.getByRole("button", { name: "Record $950.00" }).click();
  await expect(dialog).toBeHidden();

  // Paid: the box, the history and the Payments card say so, and it can no longer be voided or sent again.
  await expect(page.locator(".bc-head")).toContainText("Paid");
  const box = page
    .locator(".card")
    .filter({ has: page.locator(".bc-figure") })
    .first();
  await expect(box).toContainText("Paid in full");
  await expect(box).toContainText("by Bank transfer");
  await expect(page.locator(".card").filter({ has: page.getByRole("heading", { name: "History" }) })).toContainText(
    "Paid $950.00 by Bank transfer",
  );
  await expect(page.getByRole("button", { name: "More" })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Send", exact: true })).toHaveCount(0);

  // The customer's link opens it stamped Paid, with thanks.
  // The box shows the link without its scheme.
  const link = (await box.locator(".bc-code .user-select-all").textContent())!.trim();
  await page.goto(`http://${link}`);
  await expect(page.getByRole("heading", { name: "Paid. Thank you." })).toBeVisible();
  await expect(page.getByText("$950.00, paid in full on")).toBeVisible();
});
