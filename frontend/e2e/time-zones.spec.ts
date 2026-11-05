// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Locator, type Page } from "@playwright/test";

import { inbox } from "./mail";
import { ADMIN, OWN_SERVERS } from "./server";
import { startWithAdmin, type Started } from "./start";

// Every time is written in the business's time zone, wherever the browser is. The business is in New York and the
// browsers here are in Tokyo, thirteen or fourteen hours ahead, so a time written by the browser's own clock is nowhere
// near the business's. An email sent to a customer is on Emails in admin, and on the customer's own Emails in the
// portal, at one New York time. A member of staff who chooses Central under Show times in, on Your profile, sees
// admin's an hour earlier from the moment it is saved, and still does once the page is read again; the customer's stay
// as they were. The zone the business keeps is one setting per install, which every test that reads an hour or a day
// goes by, so this one has a server to itself, with its first Admin, on a port no other test running at once has.
const BROWSER = "Asia/Tokyo";
const BUSINESS = "America/New_York";
const CENTRAL = "America/Chicago";
const EMAIL = "dana@kestrel.example";
const SUBJECT = "New invoice: Website care";

test.use({ timezoneId: BROWSER });

let server: Started | undefined;

test.beforeEach(async () => {
  server = await startWithAdmin(OWN_SERVERS + test.info().parallelIndex);
});

test.afterEach(async () => {
  await server?.stop();
  server = undefined;
});

const at = (path: string): string => `${server!.address}${path}`;

// timeIn is the time of day a moment was in a zone, as the pages write it: "9:41 AM".
function timeIn(zone: string, moment: string): string {
  return new Intl.DateTimeFormat("en-US", { timeZone: zone, hour: "numeric", minute: "2-digit" }).format(
    new Date(moment),
  );
}

// readsAt expects a list's row of the invoice's email to say it went at a moment as it was in zone, and not as it was
// in any other of the zones here.
async function readsAt(row: Locator, zone: string, moment: string): Promise<void> {
  await expect(row).toContainText(`, ${timeIn(zone, moment)}`);
  for (const other of [BROWSER, BUSINESS, CENTRAL].filter((z) => z !== zone)) {
    await expect(row).not.toContainText(`, ${timeIn(other, moment)}`);
  }
}
const row = (page: Page): Locator => page.getByRole("row").filter({ hasText: SUBJECT });

async function asAdmin(): Promise<APIRequestContext> {
  const api = await request.newContext({ baseURL: server!.address });
  const signedIn = await api.post("/api/v1/admin/sessions", {
    data: { username: ADMIN.username, password: ADMIN.password },
  });
  expect(signedIn.status()).toBe(201);
  return api;
}

// invoiced sends a new customer, whose contact is at EMAIL, an invoice, and returns when its email went.
async function invoiced(api: APIRequestContext): Promise<string> {
  const added = await api.post("/api/v1/admin/customers", {
    data: { name: "Kestrel Law", contact: "Dana Whitlock", email: EMAIL },
  });
  expect(added.status()).toBe(201);
  const { slug } = (await added.json()) as { slug: string };
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const made = await api.post("/api/v1/admin/invoices", {
    data: {
      customer: slug,
      send_to: [EMAIL],
      title: "Website care",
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
          details: "",
          quantity: 1000,
          unit_price: 9_500,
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
    data: { to: [EMAIL], subject: SUBJECT, message: "Here is this month's invoice." },
  });
  expect(sent.status()).toBe(200);
  // The outbox sends it a moment after it is queued.
  let went: string | null = null;
  await expect
    .poll(
      async () => {
        const listed = (await (await api.get(`/api/v1/admin/emails?q=${encodeURIComponent(EMAIL)}`)).json()) as {
          items: { subject: string; sent_at: string | null }[];
        };
        went = listed.items.find((e) => e.subject === SUBJECT)?.sent_at ?? null;
        return went;
      },
      { message: `the email to ${EMAIL} sent`, timeout: 15_000 },
    )
    .toBeTruthy();
  return went!;
}

// inPortal signs the customer in to the portal with a link emailed to them, as they would, and opens their Emails. The
// link was not asked for in this browser, so its page waits for a press.
async function inPortal(page: Page): Promise<void> {
  const links = () => inbox(EMAIL, server!.log).filter((m) => m.subject === "Sign-in link");
  const api = await request.newContext({ baseURL: server!.address });
  expect((await api.post("/api/v1/portal/sign-in-links", { data: { email: EMAIL } })).status()).toBe(200);
  await api.dispose();
  await expect
    .poll(() => links().length, { message: `a sign-in link to ${EMAIL}`, timeout: 15_000 })
    .toBeGreaterThan(0);
  const link = new RegExp(`${server!.address.replaceAll(".", "\\.")}/sign-in/link#[A-Za-z0-9_-]+`).exec(
    links().at(-1)!.text,
  );
  expect(link, "a sign-in link in the email").not.toBeNull();
  await page.goto(link![0]);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page).toHaveURL(at("/"));
  await page.goto(at("/emails"));
}

test("every time is the business's, wherever the browser is, and admin's are in the zone somebody chose for themselves", async ({
  page,
  browser,
}) => {
  const api = await asAdmin();
  const moved = await api.patch("/api/v1/admin/settings/general", { data: { time_zone: BUSINESS } });
  expect(moved.status()).toBe(200);
  const sentAt = await invoiced(api);
  await api.dispose();

  await page.goto(at("/admin/emails"));
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await readsAt(row(page), BUSINESS, sentAt);

  // The customer, in a browser of their own, in Tokyo too.
  const theirs = await browser.newContext({ locale: "en-US", timezoneId: BROWSER });
  const portal = await theirs.newPage();
  await inPortal(portal);
  const mail = (await (await portal.request.get(at("/api/v1/portal/emails"))).json()) as {
    sent: { subject: string; at: string }[];
  };
  const listedAt = mail.sent.find((s) => s.subject === SUBJECT)!.at;
  await readsAt(row(portal), BUSINESS, listedAt);

  // Your profile offers the business's zone first, and by its name. The page is changed at once, with nothing read
  // again: this browser signed in just now, which the card beside says by the clock.
  await page.goto(at("/admin/profile"));
  const zone = page.getByLabel("Show times in");
  await expect(zone).toHaveValue("");
  await expect(zone.locator("option").first()).toHaveText("The business's time zone (Eastern)");
  const session = (await (await page.request.get(at("/api/v1/admin/profile/sessions"))).json()) as {
    items: { created_at: string; current: boolean }[];
  };
  const signedInAt = session.items.find((s) => s.current)!.created_at;
  const here = page.getByRole("listitem").filter({ hasText: "You are here" });
  await expect(here).toContainText(`, ${timeIn(BUSINESS, signedInAt)}`);
  await zone.selectOption({ label: "Central" });
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("Saved.")).toBeVisible();
  await expect(here).toContainText(`, ${timeIn(CENTRAL, signedInAt)}`);

  // Every other page of admin's follows it, without being read again and once it has been.
  await page.getByRole("link", { name: "Emails", exact: true }).click();
  await readsAt(row(page), CENTRAL, sentAt);
  await page.reload();
  await readsAt(row(page), CENTRAL, sentAt);
  // Activity says what they changed.
  await page.goto(at("/admin/activity"));
  await expect(page.getByText("changed their time zone")).toBeVisible();

  // The customer's are the business's still.
  await portal.reload();
  await readsAt(row(portal), BUSINESS, listedAt);
  await theirs.close();
});
