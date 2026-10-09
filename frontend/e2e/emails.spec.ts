// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { newEmail } from "./mail";
import { ADDRESS, ADMIN } from "./server";

// A failed email dealt with through the real server: an invoice sent to an address that can never exist, which the
// server under test refuses as a mail server would (MAIL_SENDER=log refuses .invalid); Sent's warning; the failure's
// record, with what can be done about it; Resend to another address, made the billing email, whose email reaches its
// inbox; the message as it was sent, on a page of its own, in a frame where nothing runs; and another failure marked
// handled. One server serves every test in both browsers (e2e/global-setup.ts), so each browser bills customers of its
// own, finds its failures by their addresses, and says nothing of which failure is the latest.

// mine is a name no other test uses, in either browser, on a retry included.
function mine(what: string): string {
  return `${what} ${test.info().project.name} ${test.info().workerIndex} ${test.info().retry}`;
}
const address = (who: string, domain: string) => `${mine(who).replaceAll(" ", "-").toLowerCase()}@${domain}`;

async function asAdmin(): Promise<APIRequestContext> {
  const api = await request.newContext({ baseURL: ADDRESS });
  expect(
    (
      await api.post("/api/v1/admin/sessions", { data: { username: ADMIN.username, password: ADMIN.password } })
    ).status(),
  ).toBe(201);
  return api;
}

async function signIn(page: Page): Promise<void> {
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

const toast = (page: Page, text: string | RegExp) => page.locator(".toast").filter({ hasText: text });

interface Bounce {
  slug: string;
  number: string;
  id: number;
}

// bounced adds a customer whose invoices go to email, and sends them an invoice of one line that is not taxed; it
// returns the customer, the invoice's number, and its email, once the server has refused it.
async function bounced(customer: string, email: string, title: string): Promise<Bounce> {
  const api = await asAdmin();
  const added = await api.post("/api/v1/admin/customers", {
    data: {
      name: customer,
      contact: "Dana Fields",
      email,
      address_line1: "12 Mill Street",
      city: "Riverton",
      region: "VT",
      postcode: "05401",
      country: "US",
    },
  });
  expect(added.status()).toBe(201);
  const { slug } = (await added.json()) as { slug: string };
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const made = await api.post("/api/v1/admin/invoices", {
    data: {
      customer: slug,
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
          description: "Website care",
          details: "",
          quantity: 1000,
          unit_price: 50_000,
          taxable: false,
          discount_percent: 0,
          discount_amount: 0,
        },
      ],
    },
  });
  expect(made.status()).toBe(201);
  const { id: draft } = (await made.json()) as { id: number };
  const sent = await api.post(`/api/v1/admin/invoices/drafts/${draft}/send`, {
    data: { to: [email], subject: `New invoice: ${title}`, message: "Here is this month's invoice." },
  });
  expect(sent.status()).toBe(200);
  const { number } = (await sent.json()) as { number: string };

  // The outbox tries it a moment after it is queued.
  let id = 0;
  await expect
    .poll(
      async () => {
        const listed = (await (
          await api.get(`/api/v1/admin/emails?q=${encodeURIComponent(email)}&limit=5`)
        ).json()) as { items: { id: number; status: string }[] };
        id = listed.items[0]?.id ?? 0;
        return listed.items[0]?.status;
      },
      { message: `the email to ${email} refused`, timeout: 15_000 },
    )
    .toBe("failed");
  await api.dispose();
  return { slug, number, id };
}

test("staff resend a failed invoice email to another address, made the billing email, and see the message", async ({
  page,
}) => {
  // Not the name the customers' test gives its customer: in the same browser, worker and try, the second would be
  // refused as a customer who has it already.
  const customer = mine("Copperline Logistics");
  const nowhere = address("dana", "copperline.invalid");
  const title = mine("Website care, December");
  const bounce = await bounced(customer, nowhere, title);

  // Sent warns of a failure (which, another browser's test may decide), and the search finds this one.
  await page.goto("/admin/emails");
  await signIn(page);
  await expect(page.getByRole("heading", { level: 1, name: "Emails" })).toBeVisible();
  await expect(page.getByRole("status").filter({ hasText: "could not be delivered." })).toBeVisible();
  await page.getByLabel("Find by subject, address or customer").fill(nowhere);
  const row = page.locator("tbody tr").filter({ hasText: nowhere });
  await expect(row).toHaveCount(1);
  await expect(row).toContainText(customer);
  await expect(row.locator(".bc-badge")).toHaveText("Failed");

  // Its record says why, and what can be done about it.
  await row.getByRole("link", { name: `New invoice: ${title}` }).click();
  const panel = page.locator(".bc-panel");
  await expect(panel.getByRole("button", { name: "Resend" })).toBeVisible();
  await expect(panel.getByRole("link", { name: "Change the address" })).toHaveAttribute(
    "href",
    `/admin/customers/${bounce.slug}/edit`,
  );
  await expect(panel.getByRole("button", { name: "Mark as handled" })).toBeVisible();
  await expect(panel.locator("dl")).toContainText(customer);
  await expect(panel.locator("dl")).toContainText("does not exist: MAIL_SENDER=log refuses .invalid");

  // Resent to another address, which takes the failed one's place among those the customer's invoices go to.
  const elsewhere = address("accounts", "copperline.example");
  await panel.getByRole("button", { name: "Resend" }).click();
  const dialog = page.getByRole("dialog", { name: "Resend the invoice" });
  const sendTo = dialog.getByLabel("Send to");
  // The window gives the address the focus once it has opened, and only then is what is typed kept.
  await expect(sendTo).toBeFocused();
  await expect(sendTo).toHaveValue(nowhere);
  const billing = dialog.getByLabel(`Make it the billing email for ${customer}`);
  await expect(billing).toBeDisabled();
  await sendTo.fill(elsewhere);
  await billing.check();
  await dialog.getByRole("button", { name: "Resend invoice" }).click();
  await expect(toast(page, `Sent ${bounce.number} again, to ${elsewhere}.`)).toBeVisible();
  await expect(dialog).toBeHidden();
  await expect(panel.locator("dl")).toContainText(`Sent again by ${ADMIN.name}, today`);
  await expect(panel.getByRole("button", { name: "Resend" })).toHaveCount(0);

  const again = await newEmail(elsewhere);
  expect(again.subject).toBe(`New invoice: ${title}`);
  const api = await asAdmin();
  const { send_to } = (await (await api.get(`/api/v1/admin/customers/${bounce.slug}`)).json()) as {
    send_to: string[];
  };
  expect(send_to).toEqual([elsewhere]);
  await api.dispose();

  // The record leads to the email that sent it again.
  await panel.getByRole("link", { name: "See the new email" }).click();
  await expect(panel.locator("dl")).toContainText(elsewhere);
  await page.goBack();
  await expect(panel.locator("dl")).toContainText(nowhere);

  // The message as it was sent: a mail app's head over the email, always light, in a frame where nothing runs and
  // whose button leads nowhere, as what opened the invoice was never kept.
  // What the browser complains of on the page: a frame the policy refused, say. The trace this suite records tries to
  // script inside the frame to picture it, which the sandbox refuses as it refuses anything (Chromium says so, and says
  // nothing with tracing off), so that refusal alone is not the page's.
  const problems: string[] = [];
  page.on("console", (m) => {
    if (m.type() === "error" && !/^Blocked script execution in 'about:srcdoc'/.test(m.text())) {
      problems.push(m.text());
    }
  });
  await panel.getByRole("link", { name: "See the message" }).click();
  await expect(page).toHaveURL(`${ADDRESS}/admin/emails/${bounce.id}`);
  const head = page.locator(".bc-mail-head");
  await expect(head).toContainText(`Dana Fields <${nowhere}>`);
  await expect(head.locator(".subj")).toHaveText(`New invoice: ${title}`);
  await expect(head).toContainText("Not kept, so its button leads nowhere here.");
  await expect(head.getByRole("link", { name: `Open ${bounce.number}` })).toHaveAttribute(
    "href",
    `/admin/invoices/${bounce.number}`,
  );
  // Read from the page, as the page reads it: the frame is the page's own origin, so nothing need run in it, and
  // nothing can, as the browser says of anything that tries.
  const message = page.locator("iframe.bc-mail-frame");
  const inside = () =>
    message.evaluate((el: HTMLIFrameElement) => {
      const doc = el.contentDocument!;
      return {
        said: doc.body?.textContent ?? "",
        links: [...doc.querySelectorAll("a")].map((a) => [a.textContent!.trim(), a.getAttribute("href")]),
        frame: el.getBoundingClientRect().height,
        message: doc.documentElement.getBoundingClientRect().height,
      };
    });
  await expect
    .poll(async () => (await inside()).links)
    .toEqual([
      ["View and pay invoice", null],
      ["Email settings", `${ADDRESS}/emails`],
    ]);
  const shown = await inside();
  expect(shown.said).toContain("Here is this month's invoice.");
  // Fitted to the message, so that the page scrolls rather than the frame.
  expect(shown.frame).toBeGreaterThan(400);
  expect(Math.abs(shown.frame - shown.message)).toBeLessThan(2);
  expect(problems).toEqual([]);

  // Its button leads nowhere: the message stays as it is.
  await page.frameLocator("iframe.bc-mail-frame").getByText("View and pay invoice").click();
  await expect(page).toHaveURL(`${ADDRESS}/admin/emails/${bounce.id}`);
  expect((await inside()).said).toContain("Here is this month's invoice.");
});

test("staff mark a failure dealt with some other way as handled", async ({ page }) => {
  const nowhere = address("front-desk", "kestrel.invalid");
  const bounce = await bounced(mine("Kestrel Law"), nowhere, mine("Retainer, December"));

  await page.goto(`/admin/emails?status=failed&email=${bounce.id}`);
  await signIn(page);
  const failed = page.locator("tbody tr").filter({ hasText: nowhere });
  await expect(failed).toHaveCount(1);
  await expect(failed.getByRole("button", { name: "Resend" })).toBeVisible();
  const panel = page.locator(".bc-panel");
  await panel.getByRole("button", { name: "Mark as handled" }).click();
  await expect(toast(page, "Marked as handled.")).toBeVisible();
  await expect(panel.locator("dl")).toContainText(`Marked as handled by ${ADMIN.name}, today`);
  await expect(panel.getByRole("button", { name: "Mark as handled" })).toHaveCount(0);
  // It leaves Failed, but stays among every email.
  await expect(failed).toHaveCount(0);
  await page.goto("/admin/emails");
  await page.getByLabel("Find by subject, address or customer").fill(nowhere);
  const row = page.locator("tbody tr").filter({ hasText: nowhere });
  await expect(row.locator(".bc-badge")).toHaveText("Failed");
  await expect(row).toContainText("Handled");
});
