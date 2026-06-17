// SPDX-License-Identifier: Apache-2.0
import { expect, test } from "@playwright/test";

import { OWN_SERVERS } from "./server";
import { start, type Started } from "./start";

// Setting BillCycle up on its first start, in the browser, as somebody installing it does. The server the other tests
// share has its first Admin already, so each test here starts one of its own, on an empty database and on a port no
// other test running at once has, and stops it after.
let server: Started | undefined;

test.beforeEach(async () => {
  server = await start(OWN_SERVERS + test.info().parallelIndex);
});

test.afterEach(async () => {
  await server?.stop();
});

test("setup makes the first Admin, names the business and sets up mail, and BillCycle is ready", async ({ page }) => {
  const at = (path: string) => `${server!.address}${path}`;
  const card = page.locator(".bc-bare-card");

  // Every page of admin leads to setup while there is nobody to sign in as.
  await page.goto(at("/admin/settings/team"));
  await expect(page).toHaveURL(at("/admin/setup"));
  await expect(page.getByRole("heading", { level: 1, name: "Set up BillCycle" })).toBeVisible();
  await expect(card.getByText(/Open until \d/)).toBeVisible();
  await expect(card).toContainText("The database is connected. SQLite, billcycle.db, and empty until now.");

  await card.getByLabel("Your name").fill("Robin Hale");
  await card.getByLabel("Username").fill("RHale");
  await card.getByLabel("Email").fill("robin@example.com");
  await card.getByLabel("Password", { exact: true }).fill("orchard-signal-velvet-31");
  await card.getByLabel("Type it again").fill("orchard-signal-velvet-31");
  await card.getByRole("button", { name: "Continue" }).click();

  // The Admin is made, and signed in: the business, from their own email.
  await expect(page.getByRole("heading", { level: 2, name: "Your business" })).toBeVisible();
  await expect(card.getByText(/Open until \d/)).toHaveCount(0);
  await expect(card.getByLabel("Billing email")).toHaveValue("robin@example.com");
  await card.getByLabel("Business name").fill("Larkspur Studio");
  await card.getByRole("button", { name: "Continue" }).click();

  // Payments, Stripe and PayPal both left for later: this server takes them with the development stand-in.
  await expect(page.getByRole("heading", { level: 2, name: "Payments" })).toBeVisible();
  await expect(card.getByLabel("Card processing fee")).toHaveValue("0");
  await expect(card.getByLabel("PayPal processing fee")).toHaveValue("0");
  await card.getByRole("button", { name: "Skip for now" }).click();

  // Mail, tried before it is saved: this server writes email to its log.
  await expect(page.getByRole("heading", { level: 2, name: "Sending mail" })).toBeVisible();
  await expect(card.getByLabel("Send as")).toHaveAttribute("placeholder", "Larkspur Studio <robin@example.com>");
  await card.getByLabel("Mail server").fill("smtp.example.com");
  await card.getByRole("button", { name: "Send test" }).click();
  await expect(card.getByRole("status")).toContainText("Written to the server's log at");
  await card.getByRole("button", { name: "Continue" }).click();

  // What was set, as the server has it.
  await expect(page.getByRole("heading", { level: 1, name: "BillCycle is ready" })).toBeVisible();
  const done = card.locator(".list-group").first();
  await expect(done).toContainText("SQLite, billcycle.db, from the server's environment");
  await expect(done).toContainText("Robin Hale, signs in as rhale");
  await expect(done).toContainText("Larkspur Studio · US dollars");
  await expect(done).toContainText("The development stand-ins take them for Stripe and PayPal, and move no money");
  await expect(done).toContainText("From robin@example.com, test sent");
  await card.getByRole("link", { name: "Open BillCycle" }).click();
  await expect(page).toHaveURL(at("/admin/"));
  await expect(page.getByRole("heading", { level: 1, name: "Welcome to BillCycle" })).toBeVisible();

  // Setup is gone, for good: its page leads home, and the server makes nobody else.
  await page.goto(at("/admin/setup"));
  await expect(page).toHaveURL(at("/admin/"));
  const again = await page.request.post(at("/api/v1/admin/setup"), {
    data: { name: "Lee Chen", username: "lchen", email: "lee@example.com", password: "harbor-quill-orbit-48" },
  });
  expect(again.status()).toBe(404);
});
