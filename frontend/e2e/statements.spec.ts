// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { emailTitled, inbox } from "./mail";
import { pdfText } from "./pdf";
import { ADDRESS, ADMIN } from "./server";
import { openSignInLink } from "./signin";

// A customer's statement by email, through the real server: staff send it from the balance on the customer's page, from
// the day they choose, after a look at its PDF. The email carries the PDF, and leads the contact, who sees the invoices
// in the portal, to them there. Once another invoice has gone, the PDF is still the one that was sent, opened from
// staff's Emails and from the customer's own. One server serves every test in both browsers (e2e/global-setup.ts), so the
// customer is the test's own.

// mine is what with the browser and the try, so that no other test, in either browser or on a retry, uses it.
const mine = (what: string): string =>
  `${what} ${test.info().project.name} ${test.info().workerIndex} ${test.info().retry}`;

// sent makes an invoice for customer dated today, sends it to email, and answers its number.
async function sent(api: APIRequestContext, customer: string, email: string, title: string): Promise<string> {
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const line = { kind: "item", product: "", description: title, details: "", quantity: 1000, unit_price: 120_000 };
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
      lines: [{ ...line, taxable: false, discount_percent: 0, discount_amount: 0 }],
    },
  });
  expect(made.status()).toBe(201);
  const { id } = (await made.json()) as { id: number };
  const answered = await api.post(`/api/v1/admin/invoices/drafts/${id}/send`, {
    data: { to: [email], subject: `New invoice: ${title}`, message: "Here is this month's invoice." },
  });
  expect(answered.status()).toBe(200);
  return ((await answered.json()) as { number: string }).number;
}

// said is what the PDF at the address of the link named name says, the link in the message shown on page.
async function said(page: Page, name: RegExp): Promise<string> {
  const link = page.frameLocator("iframe.bc-mail-frame").getByRole("link", { name });
  await expect(link).toHaveAttribute("href", /\/statements\/\d+$/);
  const pdf = await page.request.get((await link.getAttribute("href"))!);
  expect(pdf.status()).toBe(200);
  expect(pdf.headers()["content-type"]).toBe("application/pdf");
  return pdfText(await pdf.body());
}

test("staff email a customer their statement, which stays as it was sent, for them and for the customer", async ({
  page,
  browser,
}) => {
  const name = mine("Harbor & Pine Dental, statements");
  const email = `${mine("statements").replaceAll(" ", ".")}@harborpine.example`;
  const api = await request.newContext({ baseURL: ADDRESS });
  const signedIn = await api.post("/api/v1/admin/sessions", {
    data: { username: ADMIN.username, password: ADMIN.password },
  });
  expect(signedIn.status()).toBe(201);
  const added = await api.post("/api/v1/admin/customers", { data: { name, contact: "Dana Whitlock", email } });
  expect(added.status()).toBe(201);
  const { slug } = (await added.json()) as { slug: string };
  const first = await sent(api, slug, email, "Website care, December");

  await page.goto(`/admin/customers/${slug}`);
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();

  // The window holds the email as the customer's template writes it, and the PDF as it would go.
  await page.getByRole("button", { name: "Send a statement" }).click();
  const sending = page.getByRole("dialog", { name: `Send a statement to ${name}` });
  await expect(sending.getByRole("button", { name: `Take off ${email}` })).toBeVisible();
  const subject = await sending.getByLabel("Subject").inputValue();
  expect(subject).toMatch(/^Your statement, [A-Z][a-z]+ \d{1,2}, \d{4}$/);
  await expect(sending.getByLabel("Message")).toHaveValue("Hi Dana,\n\nHere is your statement of account.");
  const from = sending.getByLabel("Starts on");
  const today = (await from.getAttribute("max"))!;
  await from.fill(today);
  const see = sending.getByRole("link", { name: "See the PDF" });
  await expect(see).toHaveAttribute("href", new RegExp(`/statement\\?from=${today}$`));
  const drawn = pdfText(await (await page.request.get((await see.getAttribute("href"))!)).body());
  expect(drawn).toContain(first);

  // Sent, in the words staff change it to, it is on the customer's page among what happened.
  await sending.getByLabel("Message").fill("Hi Dana,\n\nHere is where your account stands.");
  await sending.getByRole("button", { name: "Send statement" }).click();
  await expect(page.getByRole("status")).toContainText(`Sent the statement to ${email}.`);
  await expect(page.locator(".bc-tl")).toContainText(`${ADMIN.name} sent a statement`);
  const got = await emailTitled(email, subject);
  expect(got.text).toContain("Here is where your account stands.");
  expect(got.text).toContain(`${ADDRESS}/invoices`);
  expect(got.attachments).toEqual([expect.stringMatching(/^Statement-.+\.pdf$/)]);

  // The account moves on; what was sent does not.
  const second = await sent(api, slug, email, "Website care, January");
  await api.dispose();
  await page.goto("/admin/emails");
  await page.getByLabel("Find by subject, address or customer").fill(email);
  await page.getByLabel("Kind").selectOption({ label: "Invoices" });
  const row = page.locator("tbody tr").filter({ hasText: subject }).filter({ hasText: email });
  await expect(row).toContainText("Statement · ");
  await row.locator("td").first().click();
  await page.locator(".bc-panel").getByRole("link", { name: "See the message" }).click();
  await expect(page.locator(".bc-mail-head .subj")).toHaveText(subject);
  const kept = await said(page, /^Statement-.+\.pdf$/);
  expect(kept).toBe(drawn);
  expect(kept).not.toContain(second);

  // The customer finds it in the portal's Emails, with the same PDF.
  const theirs = await browser.newContext({ baseURL: ADDRESS });
  const portal = await theirs.newPage();
  const links = () => inbox(email).filter((m) => m.subject === "Sign-in link");
  const asked = await theirs.request.post("/api/v1/portal/sign-in-links", { data: { email } });
  expect(asked.status()).toBe(200);
  await expect.poll(() => links().length, { message: `a sign-in link to ${email}`, timeout: 15_000 }).toBe(1);
  await openSignInLink(portal, /\S+\/sign-in\/link#[A-Za-z0-9_-]+/.exec(links()[0]!.text)![0]);
  await expect(portal).toHaveURL("/");
  await portal.goto("/emails");
  await portal.locator("tbody tr").filter({ hasText: subject }).locator("td").first().click();
  await expect(portal.locator(".bc-mail-head .subj")).toHaveText(subject);
  expect(await said(portal, /^Statement-.+\.pdf$/)).toBe(drawn);
  await theirs.close();
});

test("staff send several customers their statements at once, from who owes on the Aging report", async ({ page }) => {
  const api = await request.newContext({ baseURL: ADDRESS });
  const signedIn = await api.post("/api/v1/admin/sessions", {
    data: { username: ADMIN.username, password: ADMIN.password },
  });
  expect(signedIn.status()).toBe(201);
  const owing: { name: string; email: string; subject: string }[] = [];
  for (const what of ["Kestrel Law", "Osprey Charter"]) {
    const name = mine(`${what}, statements at once`);
    const email = `${mine(`${what} at once`).replaceAll(" ", ".").toLowerCase()}@example.com`;
    const added = await api.post("/api/v1/admin/customers", { data: { name, contact: "Nora Fields", email } });
    expect(added.status()).toBe(201);
    const { slug } = (await added.json()) as { slug: string };
    await sent(api, slug, email, "Website care, December");
    const offered = await api.get(`/api/v1/admin/customers/${slug}/statement/outgoing`);
    owing.push({ name, email, subject: ((await offered.json()) as { subject: string }).subject });
  }
  await api.dispose();

  await page.goto("/admin/reports/aging?currency=usd");
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();

  // Everybody who owes is offered theirs, other tests' customers among them, so all are left out but these two.
  await page.getByRole("button", { name: "Send statements" }).click();
  const sending = page.getByRole("dialog", { name: "Send statements" });
  await sending.getByLabel("Choose every customer").check();
  await sending.getByLabel("Choose every customer").uncheck();
  await expect(sending.getByRole("button", { name: "Send statements" })).toBeDisabled();
  for (const { name } of owing) {
    await sending.getByLabel(`Choose ${name}`, { exact: true }).check();
  }
  await sending.getByRole("button", { name: "Send 2 statements" }).click();
  await expect(page.getByRole("status")).toContainText("Sent 2 statements.");

  // Each has their own, and neither is offered another today.
  for (const { email, subject } of owing) {
    const got = await emailTitled(email, subject);
    expect(got.text).toContain("Hi Nora,");
    expect(got.attachments).toEqual([expect.stringMatching(/^Statement-.+\.pdf$/)]);
  }
  await page.getByRole("button", { name: "Send statements" }).click();
  for (const { name } of owing) {
    await expect(sending.getByLabel(`Choose ${name}`, { exact: true })).toBeDisabled();
    await expect(sending.getByRole("row").filter({ hasText: name })).toContainText("Sent one today");
  }
});
