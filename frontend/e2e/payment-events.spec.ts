// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { typeCard } from "./card";
import { pdfText } from "./pdf";
import { ADMIN, OWN_SERVERS } from "./server";
import { startWithAdmin, type Started } from "./start";

// Payment events through the real server, with the development stand-in's test cards and its dashboard. A payment's
// event is processed as it comes, and a card whose bank disputes the payment leaves it Disputed, which Home tells of.
// With the stand-in out of reach, refunds made in its dashboard fail to process, and once the waits between their tries have passed (hurried
// through the stand-in's routes, as they take half an hour), they wait for staff: on the rail, on Home and on Failed.
// The stand-in back, one is replayed, and both refunds are on the payment; the other, with nothing left to do, is marked
// handled. Putting the stand-in out of reach would fail any other test paying meanwhile, so this one has a server to
// itself, with its first Admin, on a port no other test running at once has. A dispute lost, then decided for the
// business after all, keeps its loss on the payment, marked Reversed with the day its money came back, and on the
// customer's statement, the money going and coming back. Each dispute's payment says what the stand-in kept for it.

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

// owing sends the customer at slug an invoice dated today for one line of cents, due in 30 days, and answers its number
// and the link staff copy for the customer, which pays it without signing in.
async function owing(
  api: APIRequestContext,
  slug: string,
  title: string,
  cents: number,
): Promise<{ number: string; link: string }> {
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const made = await api.post("/api/v1/admin/invoices", {
    data: {
      customer: slug,
      send_to: ["dana@harborpine.example"],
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
    data: {
      to: ["dana@harborpine.example"],
      subject: `New invoice: ${title}`,
      message: "Here is this month's invoice.",
    },
  });
  expect(sent.status()).toBe(200);
  const { number } = (await sent.json()) as { number: string };
  const { staff_link } = (await (await api.get(`/api/v1/admin/invoices/${number}`)).json()) as { staff_link: string };
  expect(staff_link, "the link staff copy for the customer").toMatch(/\/i\/[A-Za-z0-9_-]+$/);
  return { number, link: staff_link };
}

// pays pays the invoice numbered invoice at its link, by the card numbered card, good until the end of 2030, as
// whoever has the link would, and answers the payment's number.
async function pays(page: Page, api: APIRequestContext, invoice: { number: string; link: string }, card: string) {
  await page.goto(invoice.link);
  await page.getByRole("button", { name: /^Pay \$/ }).click();
  await expect(page.getByText(`Paying ${invoice.number}`)).toBeVisible();
  await typeCard(page, card);
  await page.getByRole("button", { name: /^Pay \$/ }).click();
  await expect(page.getByText("Paid. Thank you.")).toBeVisible();
  const { payments } = (await (await api.get(`/api/v1/admin/invoices/${invoice.number}`)).json()) as {
    payments: { number: string }[];
  };
  expect(payments).toHaveLength(1);
  return payments[0]!.number;
}

// events are the payment events on All, the latest first, each as its type and status.
async function events(api: APIRequestContext): Promise<string[]> {
  const { items } = (await (await api.get("/api/v1/admin/payment-events")).json()) as {
    items: { type: string; status: string }[];
  };
  return items.map((e) => `${e.type} ${e.status}`);
}

test("payment events are processed as they come, and one that failed is replayed or marked handled", async ({
  page,
}) => {
  const api = await staff();
  const added = await api.post("/api/v1/admin/customers", {
    data: { name: "Harbor Pine Dental", contact: "Dana Whitlock", email: "dana@harborpine.example" },
  });
  expect(added.status()).toBe(201);
  const { slug } = (await added.json()) as { slug: string };
  const care = await owing(api, slug, "Managed IT & website care", 120_000);
  const laptops = await owing(api, slug, "Laptop replacements", 80_000);

  // One payment goes through, and the other's card holder's bank disputes it at once; each event is processed as it
  // comes, the dispute's moments after its payment's.
  const paid = await pays(page, api, care, "4242 4242 4242 4242");
  const disputed = await pays(page, api, laptops, "4000 0000 0000 0259");
  await expect
    .poll(() => events(api), { message: "the events processed", timeout: 15_000 })
    .toEqual([
      "charge.dispute.created processed",
      "payment_intent.succeeded processed",
      "payment_intent.succeeded processed",
    ]);

  // Staff see them on Payment events, and the dispute on its payment.
  await page.goto(at("/admin/payment-events"));
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Payment events" })).toBeVisible();
  const rows = page.locator("tbody tr");
  await expect(rows).toHaveCount(3);
  await expect(rows.nth(0)).toContainText("charge.dispute.created");
  await expect(rows.nth(0)).toContainText("A customer disputed a payment");
  await expect(rows.nth(0)).toContainText("Harbor Pine Dental · $800.00");
  await expect(rows.nth(0)).toContainText("Processed");
  await expect(rows.nth(2)).toContainText("A payment went through");
  await expect(rows.nth(2)).toContainText("Processed");
  await page.goto(at(`/admin/payments/${disputed}`));
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Disputed");
  await expect(page.getByText("Stripe stand-in: charge.dispute.created")).toBeVisible();
  await expect(page.getByText("Stripe stand-in confirmed it: payment_intent.succeeded")).toBeVisible();
  // The money says what the stand-in kept for the dispute, as Stripe keeps its fee when a chargeback takes the money.
  await expect(page.locator("[data-test=dispute-kept]")).toHaveText(
    "What the Stripe stand-in kept for the dispute−$15.00",
  );

  // With the stand-in out of reach, two refunds made in its dashboard fail to process, and once their waits have
  // passed, they wait for staff.
  expect((await api.put("/api/v1/admin/dev/outage", { data: { on: true } })).status()).toBe(204);
  for (const amount of [20_000, 5_000]) {
    const refunded = await api.post(`/api/v1/admin/dev/payments/${paid}/events`, { data: { kind: "refund", amount } });
    expect(refunded.status()).toBe(204);
  }
  await expect
    .poll(
      async () => {
        expect((await api.post("/api/v1/admin/dev/payment-events/tries")).status()).toBe(200);
        return ((await (await api.get("/api/v1/admin/payment-events/failed")).json()) as { count: number }).count;
      },
      { message: "both refunds out of tries", timeout: 15_000 },
    )
    .toBe(2);

  // The rail counts them, and Home asks for a look at each.
  await page.goto(at("/admin"));
  const rail = page.locator(".bc-admin-rail").getByRole("link", { name: /^Payment events/ });
  await expect(rail).toContainText("2");
  const attention = page.locator(".card").filter({ hasText: "A payment event failed to process" });
  await expect(attention.getByText("A payment event failed to process")).toHaveCount(2);
  await expect(attention).toContainText("Stripe stand-in · charge.refunded");
  // It tells of the dispute too, leading to the payment.
  const dispute = attention.locator(".list-group-item").filter({ hasText: "Harbor Pine Dental disputed a payment" });
  await expect(dispute).toContainText(`${disputed} · $800.00 · disputed today`);
  await dispute.getByRole("link", { name: "Open" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toContainText(disputed);
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Disputed");

  // On Failed, the first refund's event says why it failed, and that nothing more is tried until it is replayed.
  await rail.click();
  await page
    .getByRole("navigation", { name: "Payment events" })
    .getByRole("link", { name: /^Failed/ })
    .click();
  await expect(rows).toHaveCount(2);
  await rows
    .nth(1)
    .getByRole("link", { name: /charge\.refunded/ })
    .click();
  const panel = page.getByRole("dialog");
  await expect(panel).toBeVisible();
  await expect(panel).toContainText("Third try failed: The payment provider could not be reached.");
  await expect(panel).toContainText("No more tries until it is replayed.");

  // The stand-in back, a replay processes it, and both refunds are on the payment.
  expect((await api.put("/api/v1/admin/dev/outage", { data: { on: false } })).status()).toBe(204);
  await panel.getByRole("button", { name: "Replay" }).click();
  await expect(page.getByText(`The refund is now on ${paid}.`)).toBeVisible();
  await expect(panel).toContainText("Processed");
  await panel.getByRole("button", { name: "Close" }).click();
  await expect(panel).toBeHidden();
  await expect(rows).toHaveCount(1);
  await expect(rail).toContainText("1");

  // The other refund, already on the payment with the first's replay, is marked handled, and nothing waits.
  await rows
    .nth(0)
    .getByRole("link", { name: /charge\.refunded/ })
    .click();
  await expect(panel).toBeVisible();
  await panel.getByRole("button", { name: "Mark as handled" }).click();
  await expect(page.getByText("Marked as handled.")).toBeVisible();
  await panel.getByRole("button", { name: "Close" }).click();
  await expect(page.getByText("Nothing failed")).toBeVisible();
  await expect(rail.locator(".bc-count")).toHaveCount(0);
  await page.getByRole("navigation", { name: "Payment events" }).getByRole("link", { name: /^All/ }).click();
  await expect(rows.filter({ hasText: "Replayed today" })).toHaveCount(1);
  await expect(rows.filter({ hasText: "Marked handled" })).toHaveCount(1);

  await page.goto(at(`/admin/payments/${paid}`));
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Part refunded");
  const refunds = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Refunds" }) });
  await expect(refunds).toContainText("$200.00");
  await expect(refunds).toContainText("$50.00");
  await api.dispose();
});

test("a lost dispute the bank reverses stays on the payment, marked Reversed, and the statement shows both", async ({
  page,
}) => {
  const api = await staff();
  const added = await api.post("/api/v1/admin/customers", {
    data: { name: "Harbor Pine Dental", contact: "Dana Whitlock", email: "dana@harborpine.example" },
  });
  expect(added.status()).toBe(201);
  const { slug } = (await added.json()) as { slug: string };
  const laptops = await owing(api, slug, "Laptop replacements", 80_000);
  const paid = await pays(page, api, laptops, "4242 4242 4242 4242");

  // The card holder's bank disputes it, decides for them, and then, late, for the business.
  for (const kind of ["dispute", "dispute_lost", "dispute_reversed"]) {
    const done = await api.post(`/api/v1/admin/dev/payments/${paid}/events`, { data: { kind } });
    expect(done.status(), kind).toBe(204);
  }
  await expect
    .poll(() => events(api), { message: "the events processed", timeout: 15_000 })
    .toContain("charge.dispute.funds_reinstated processed");

  // The payment stands as it came in, all of it to refund; the loss stays in Refunds, marked Reversed.
  await page.goto(at(`/admin/payments/${paid}`));
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Succeeded");
  const refunds = page.locator(".card").filter({ has: page.getByRole("heading", { name: "Refunds" }) });
  await expect(refunds.locator(".list-group-item")).toHaveCount(1);
  await expect(refunds.locator(".list-group-item")).toContainText("Dispute lost");
  await expect(refunds.locator(".bc-badge")).toHaveText("Reversed");
  await expect(refunds.locator("[data-test=refund-reversed]")).toContainText(/^Reversed .+: the money came back$/);
  await expect(refunds).toContainText("can still be refunded.");
  await expect(page.locator(".alert-secondary")).toHaveCount(0);
  // What the stand-in kept for the dispute stays, as Stripe keeps its fee outside Mexico however a dispute ends.
  await expect(page.locator("[data-test=dispute-kept]")).toHaveText(
    "What the Stripe stand-in kept for the dispute−$15.00",
  );
  const payment = (await (await api.get(`/api/v1/admin/payments/${paid}`)).json()) as {
    amount: number;
    fee: number;
    refundable: number;
  };
  expect(payment.refundable, "what can still go back").toBe(payment.amount + payment.fee);
  const invoice = (await (await api.get(`/api/v1/admin/invoices/${laptops.number}`)).json()) as { status: string };
  expect(invoice.status, "the invoice the loss had left owing").toBe("paid");

  // The statement shows the money going back, and coming back.
  const statement = await api.get(`/api/v1/admin/customers/${slug}/statement`);
  expect(statement.status()).toBe(200);
  const said = pdfText(await statement.body());
  expect(said).toContain(`Refund of ${paid}`);
  expect(said).toContain(`Refund of ${paid} reversed`);
  await api.dispose();
});
