// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { newEmail } from "./mail";
import { ADDRESS, ADMIN, OWN_SERVERS, PORT } from "./server";
import { startWithAdmin, type Started } from "./start";

// Settings › General, saved and read back through the real server, and a test of Sending mail, which the server writes
// to its log as a development server writes all email. One server serves every test in both browsers
// (e2e/global-setup.ts), and the business's settings are one per install, so the browsers never change the same
// setting: each changes its own, and reads back only what it changed. The time zone is not changed there: every test
// that reads an hour or a day where the business is would see it move, a send scheduled for 8:00 AM read as 6:00 AM, so
// the test that changes it has a server to itself (ownServer), with its first Admin, on a port no other test running at
// once has.

// Each browser's own: the setting it changes, its value, and the zone it moves to.
const OWN = {
  chromium: { row: "Legal name", value: "Harbor & Pine LLC", zone: "America/Chicago", name: "Central" },
  firefox: { row: "Tax number", value: "EIN 12-3456789", zone: "America/Los_Angeles", name: "Pacific" },
} as const;

function own(): (typeof OWN)[keyof typeof OWN] {
  return OWN[test.info().project.name as keyof typeof OWN];
}

async function signIn(page: Page, user: string, password: string): Promise<void> {
  await page.getByLabel("Username").fill(user);
  await page.getByLabel("Password", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

// row is a setting's row, found by its title.
function row(page: Page, title: string) {
  return page.locator(".bc-set").filter({ has: page.getByRole("heading", { level: 3, name: title, exact: true }) });
}

async function asAdmin(): Promise<APIRequestContext> {
  const api = await request.newContext({ baseURL: ADDRESS });
  expect(
    (
      await api.post("/api/v1/admin/sessions", { data: { username: ADMIN.username, password: ADMIN.password } })
    ).status(),
  ).toBe(201);
  return api;
}

// ownServer is the server a test has to itself, stopped after it, whatever became of the test.
let ownServer: Started | undefined;

test.afterEach(async () => {
  await ownServer?.stop();
  ownServer = undefined;
});

test("an Admin changes a detail of the business, and it stays changed", async ({ page }) => {
  const mine = own();
  await page.goto("/admin/settings");
  await signIn(page, ADMIN.username, ADMIN.password);
  // Settings opens at its first section.
  await expect(page).toHaveURL("/admin/settings/general");
  await expect(page.getByRole("heading", { level: 2, name: "General" })).toBeVisible();

  const setting = row(page, mine.row);
  await setting.getByRole("textbox").fill(mine.value);
  await expect(setting).toHaveClass(/dirty/);
  await expect(setting.locator(".src")).toContainText("Not saved yet");
  await expect(page.locator(".bc-savebar")).toContainText("1 unsaved change");
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("Saved.")).toBeVisible();
  await expect(setting.locator(".src")).toHaveText(/^Set by Robin Hale, \w{3} \d{1,2}$/);
  await expect(page.getByRole("button", { name: "Save changes" })).toBeDisabled();

  await page.reload();
  await expect(row(page, mine.row).getByRole("textbox")).toHaveValue(mine.value);
});

test("a setting's control stays near its words in a wide window, and leaves them room in a narrow one", async ({
  page,
}) => {
  await page.goto("/admin/settings/general");
  await signIn(page, ADMIN.username, ADMIN.password);
  const setting = row(page, "Legal name");
  const words = setting.getByText("Printed on documents, above the address.");
  await expect(words).toBeVisible();
  for (const width of [2560, 1920, 1280, 1024]) {
    await page.setViewportSize({ width, height: 900 });
    const from = (await words.boundingBox())!;
    const to = (await setting.getByRole("textbox").boundingBox())!;
    expect(to.x - from.x, `from the words to the control, ${width} wide`).toBeLessThan(480);
    expect(from.width, `room for the words, ${width} wide`).toBeGreaterThan(240);
  }
});

test("a new time zone is saved once the Admin has read what moves with it", async ({ page }) => {
  const mine = own();
  ownServer = await startWithAdmin(OWN_SERVERS + test.info().parallelIndex);
  await page.goto(`${ownServer.address}/admin/settings/general`);
  await signIn(page, ADMIN.username, ADMIN.password);
  const zone = row(page, "Time zone");
  await zone.getByRole("combobox").selectOption(mine.zone);
  await page.getByRole("button", { name: "Save changes" }).click();

  const dialog = page.getByRole("dialog", { name: `Change the time zone to ${mine.name}?` });
  await expect(dialog).toBeVisible();
  await expect(dialog).toContainText(`ends at midnight ${mine.name}`);
  // Put aside, nothing is saved, and the change waits.
  await dialog.getByRole("button", { name: "Cancel" }).click();
  await expect(dialog).toBeHidden();
  await expect(zone).toHaveClass(/dirty/);

  await page.getByRole("button", { name: "Save changes" }).click();
  await dialog.getByRole("button", { name: `Change to ${mine.name}` }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByText("Saved.")).toBeVisible();
  await expect(zone.getByRole("combobox")).toHaveValue(mine.zone);
  await expect(zone).not.toHaveClass(/dirty/);
});

test("what the server refuses is said under the setting, and nothing is saved", async ({ page }) => {
  await page.goto("/admin/settings/general");
  await signIn(page, ADMIN.username, ADMIN.password);
  const website = row(page, "Website");
  const before = await website.getByRole("textbox").inputValue();
  await website.getByRole("textbox").fill("harbor pine");
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(website.getByRole("textbox")).toHaveClass(/is-invalid/);
  await expect(website.locator(".invalid-feedback")).toContainText("website");

  await page.getByRole("button", { name: "Discard" }).click();
  await expect(website.getByRole("textbox")).toHaveValue(before);
  await expect(website.locator(".invalid-feedback")).toHaveCount(0);
});

test("a Viewer sees the business's settings and cannot change them", async ({ browser }) => {
  const admin = await asAdmin();
  const username = `viewer-${test.info().project.name}-${test.info().workerIndex}-${test.info().retry}`;
  const added = await admin.post("/api/v1/admin/team", {
    data: { name: "Dana Vale", username, email: `${username}@example.com`, role: "viewer" },
  });
  expect(added.status()).toBe(201);
  const temporary = ((await added.json()) as { temporary_password: string }).temporary_password;
  await admin.dispose();
  // Their first sign-in, from a browser of their own, chooses their password.
  const password = "meadow-copper-signal-62";
  const first = await request.newContext({ baseURL: ADDRESS });
  expect((await first.post("/api/v1/admin/sessions", { data: { username, password: temporary } })).status()).toBe(201);
  expect((await first.put("/api/v1/admin/first-password", { data: { password } })).status()).toBe(200);
  await first.dispose();

  const context = await browser.newContext({ baseURL: ADDRESS, locale: "en-US" });
  const page = await context.newPage();
  await page.goto("/admin/settings/general");
  await signIn(page, username, password);
  await expect(page).toHaveURL("/admin/settings/general");
  await expect(page.getByRole("textbox", { name: "Business name" })).toBeDisabled();
  await expect(page.getByText("Your role can look at these settings, not change them.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Save changes" })).toHaveCount(0);
  await context.close();
});

test("a test of Sending mail is written to the server's log, and says so", async ({ page }) => {
  // An address no other test sends to, in either browser, on a retry included.
  const to = `test-${test.info().project.name}-${test.info().workerIndex}-${test.info().retry}@example.com`;
  await page.goto("/admin/settings/mail");
  await signIn(page, ADMIN.username, ADMIN.password);
  await expect(page.getByRole("heading", { level: 2, name: "Sending mail" })).toBeVisible();
  await page.getByRole("textbox", { name: "Send a test to" }).fill(to);
  await page.getByRole("button", { name: "Send a test" }).click();
  await expect(page.getByText("Written to the server's log.")).toBeVisible();

  const email = await newEmail(to);
  expect(email.subject).toBe("A test from BillCycle");
  expect(email.text).toContain(`${ADMIN.name} sent this test from Settings › Sending mail`);
});

// The domain check, on a server of its own (ownServer), whose mail server it sets: a development server's stand-in
// answers in place of DNS, as drawn, whatever the names.
test("Your domain is checked once there is a server, again with a selector, and when asked", async ({ page }) => {
  ownServer = await startWithAdmin(OWN_SERVERS + test.info().parallelIndex);
  await page.goto(`${ownServer.address}/admin/settings/mail`);
  await signIn(page, ADMIN.username, ADMIN.password);
  const domain = row(page, "Your domain");
  await expect(domain).toContainText("Whether example.com lets this server send as billing@example.com.");
  await expect(domain).toContainText("Checked once a server is set");

  // A server, tried and saved, is checked as it is saved.
  await page.getByRole("textbox", { name: "Server", exact: true }).fill("mail.example.com");
  await page.getByRole("button", { name: "Send a test" }).click();
  await expect(page.getByText("Written to the server's log.")).toBeVisible();
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("Saved.", { exact: true })).toBeVisible();
  await expect(domain.locator("li")).toHaveText([
    "SPF allows mail.example.com",
    "DKIM needs the selector your mail server signs with: set it below",
    "DMARC is p=none: mail that fails is delivered anyway",
  ]);
  await expect(domain.locator(".src")).toContainText("a stand-in answered, not DNS");

  // The selector it signs with, once saved, finds its key; until then Check again waits for the save.
  await domain.getByRole("textbox", { name: "The DKIM selector" }).fill("s1");
  await expect(domain.locator(".src")).toContainText("Not saved yet");
  await expect(domain.getByRole("button", { name: "Check again" })).toBeDisabled();
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(domain.locator("li").nth(1)).toHaveText("DKIM signs with the key in DNS");
  await expect(domain.locator(".src")).toHaveText(/^Checked today, \d{1,2}:\d{2}\s[AP]M/);

  await domain.getByRole("button", { name: "Check again" }).click();
  await expect(domain.getByRole("button", { name: "Check again" })).toBeEnabled();
  await expect(domain.locator("li").first()).toHaveText("SPF allows mail.example.com");
});

test("an Admin sees how the server stands, with the level the environment sets locked", async ({ page }) => {
  await page.goto("/admin/settings/server");
  await signIn(page, ADMIN.username, ADMIN.password);
  await expect(page.getByRole("heading", { level: 2, name: "Server", exact: true })).toBeVisible();
  const card = (title: string) =>
    page.locator("section.card").filter({ has: page.getByRole("heading", { level: 2, name: title, exact: true }) });
  // An item is found by its name alone: what a worker last did can name another worker (the mail worker's "Sent:
  // Autopay is on for your subscription", from a test running beside this one), and any word of an item would find two.
  const item = (title: string, name: string) =>
    card(title)
      .locator(".list-group-item")
      .filter({ has: page.getByText(name, { exact: true }) });
  await expect(item("Health", "Database")).toContainText("Its tables are up to date.");
  await expect(item("Health", "Mail")).toContainText("Running");
  await expect(card("Workers").locator(".list-group-item")).toHaveCount(10);
  await expect(item("Workers", "Subscriptions")).toContainText("Daily at 6:00 AM.");
  // The domain check ran as the server started: with no mail server, nothing needs a look.
  await expect(item("Workers", "Domain check")).toContainText("Daily at 6:00 AM.");
  await expect(item("Workers", "Domain check")).toContainText("Nothing needs a look");
  await expect(item("Workers", "Milestones")).toContainText("Daily at 6:00 AM.");
  await expect(item("Workers", "Autopay")).toContainText("Daily at 7:00 AM.");
  await expect(item("Workers", "Reminders and late fees")).toContainText("Daily at 7:00 AM.");
  await expect(item("Workers", "Card expiry")).toContainText("Daily at 9:00 AM.");
  await expect(item("Workers", "Payment events")).toContainText("As events arrive.");
  await expect(item("Workers", "Scheduled sends")).toContainText("Every minute.");
  await page.getByRole("button", { name: "Check now" }).click();
  await expect(item("Health", "Database")).toContainText("Running");

  // The server under test is given LOG_LEVEL, which decides the level: the page shows it locked, and where it is set.
  const level = row(page, "Log level");
  await expect(level.getByRole("combobox")).toBeDisabled();
  await expect(level.locator(".src")).toContainText("LOG_LEVEL");
  await expect(row(page, "Listen address").getByRole("textbox")).toHaveValue(`127.0.0.1:${PORT}`);
});

// When each daily worker runs is one per install, and a time gone by has the worker run within the minute, so this test
// has a server to itself (ownServer).
test("an Admin sets when the daily workers run, and each says so", async ({ page }) => {
  ownServer = await startWithAdmin(OWN_SERVERS + test.info().parallelIndex);
  await page.goto(`${ownServer.address}/admin/settings/server`);
  await signIn(page, ADMIN.username, ADMIN.password);
  const worker = (name: string) =>
    page.locator(".list-group-item").filter({ has: page.getByText(name, { exact: true }) });
  await expect(worker("Subscriptions")).toContainText("Daily at 6:00 AM.");
  const subscriptions = row(page, "Subscriptions");
  await expect(subscriptions.locator(".src")).toHaveText("Default: 6:00 AM");

  await subscriptions.getByRole("combobox").selectOption("12:00 AM");
  await row(page, "Card expiry").getByRole("combobox").selectOption("6:30 PM");
  await expect(page.locator(".bc-savebar")).toContainText("2 unsaved changes");
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("Saved.", { exact: true })).toBeVisible();
  await expect(subscriptions.locator(".src")).toContainText("default 6:00 AM");
  await expect(worker("Subscriptions")).toContainText("Daily at 12:00 AM.");
  await expect(worker("Card expiry")).toContainText("Daily at 6:30 PM.");

  await page.reload();
  await expect(subscriptions.getByRole("combobox")).toHaveValue("00:00");
  await expect(row(page, "Autopay").getByRole("combobox")).toHaveValue("07:00");
  await page.goto(`${ownServer.address}/admin/activity`);
  await expect(
    page.getByText(/changed the time subscriptions run and time card expiry reminders go out/),
  ).toBeVisible();
});

// What each browser changes of how customers pay with PayPal: the fee, whose words follow it, or whether PayPal is
// offered and accounts saved. Every test paying on the shared server is offered PayPal, at its fee, so this test has a
// server to itself (ownServer), with its first Admin, on a port no other test running at once has, which starts from
// BillCycle's own.
const PAYPAL = {
  chromium: {
    switches: [{ row: "Processing fee", name: "Fee on PayPal payments", on: true }],
    boxes: [
      { name: "Fee on PayPal payments, percent", value: "3.49" },
      { name: "Fee on PayPal payments, fixed amount", value: "0.25" },
    ],
    words: /^A 3\.49% \+ \$0\.25 processing fee is added to PayPal payments\./,
    changes: "1 unsaved change",
  },
  firefox: {
    switches: [
      { row: "PayPal", name: "Offer PayPal", on: false },
      { row: "Saved PayPal accounts", name: "Let customers save a PayPal account", on: false },
    ],
    boxes: [],
    words: /^A 3\.5% processing fee is added to PayPal payments\./,
    changes: "2 unsaved changes",
  },
} as const;

test("an Admin changes how customers pay with PayPal, and it stays changed", async ({ page }) => {
  const mine = PAYPAL[test.info().project.name as keyof typeof PAYPAL];
  ownServer = await startWithAdmin(OWN_SERVERS + test.info().parallelIndex);
  await page.goto(`${ownServer.address}/admin/settings/payments`);
  await signIn(page, ADMIN.username, ADMIN.password);
  const paypal = page
    .locator("section.card")
    .filter({ has: page.getByRole("heading", { level: 2, name: "PayPal", exact: true }) });
  await expect(paypal.getByText("PayPal accounts. PayPal moves the money.")).toBeVisible();
  const turn = (s: (typeof mine.switches)[number]) =>
    paypal
      .locator(".bc-set")
      .filter({ has: page.getByRole("heading", { level: 3, name: s.row, exact: true }) })
      .getByRole("switch", { name: s.name });

  for (const s of mine.switches) {
    await turn(s).setChecked(s.on);
  }
  for (const b of mine.boxes) {
    await page.getByRole("textbox", { name: b.name }).fill(b.value);
  }
  await expect(page.getByRole("textbox", { name: "PayPal fee wording" })).toHaveValue(mine.words);
  await expect(page.locator(".bc-savebar")).toContainText(mine.changes);
  await page.getByRole("button", { name: "Save changes" }).click();
  // Exactly, as Paying online's own words say "not saved." too.
  await expect(page.getByText("Saved.", { exact: true })).toBeVisible();

  await page.reload();
  for (const s of mine.switches) {
    await expect(turn(s)).toBeChecked({ checked: s.on });
  }
  for (const b of mine.boxes) {
    await expect(page.getByRole("textbox", { name: b.name })).toHaveValue(b.value);
  }
});

test("Check with PayPal says what it needs before PayPal is asked anything", async ({ page }) => {
  await page.goto("/admin/settings/payments");
  await signIn(page, ADMIN.username, ADMIN.password);
  const paypal = page
    .locator("section.card")
    .filter({ has: page.getByRole("heading", { level: 2, name: "PayPal", exact: true }) });
  const check = paypal.getByRole("button", { name: "Check with PayPal" });
  await expect(check).toBeDisabled();
  // A client ID alone is refused by the server, which never asks PayPal without a secret.
  await paypal.getByRole("textbox", { name: "Client ID" }).fill("AXq7ExampleClientID");
  await check.click();
  await expect(paypal.getByRole("alert")).toHaveText("PayPal's secret goes with the client ID.");
});
