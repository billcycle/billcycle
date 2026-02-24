// SPDX-License-Identifier: Apache-2.0
import { expect, request, test } from "@playwright/test";

import { newEmail } from "./mail";
import { ADDRESS, ADMIN } from "./server";

// Signing in to the portal through the real server. A customer's contact asks for a link at the sign-in page, reads it
// in their email (the server's log, as a development server writes email), and opens it to their account. The link
// works once: opened again, it says so with the address filled in, to send another in one click. The page answers alike
// for an address nobody has, and a wrong password says only that the two do not match. One server serves every test in
// both browsers (e2e/global-setup.ts), so each test's customer has an address no other test uses.

// mine is an address no other test uses, in either browser, on a retry included.
function mine(who: string): string {
  const info = test.info();
  return `${who}.${info.project.name}.${info.workerIndex}.${info.retry}@harborpine.example`;
}

// addCustomer adds a customer, as staff do, whose contact is Dana Whitlock at email.
async function addCustomer(name: string, email: string): Promise<void> {
  const api = await request.newContext({ baseURL: ADDRESS });
  const signedIn = await api.post("/api/v1/admin/sessions", {
    data: { username: ADMIN.username, password: ADMIN.password },
  });
  expect(signedIn.status()).toBe(201);
  const added = await api.post("/api/v1/admin/customers", { data: { name, contact: "Dana Whitlock", email } });
  expect(added.status()).toBe(201);
  await api.dispose();
}

// signInLink is the link to sign in in an email, which leads back to the server under test.
function signInLink(text: string): string {
  const link = new RegExp(`${ADDRESS.replaceAll(".", "\\.")}/sign-in/link#[A-Za-z0-9_-]+`).exec(text)?.[0];
  if (!link) {
    throw new Error(`there is no sign-in link in:\n${text}`);
  }
  return link;
}

test("a customer signs in to the portal with a link emailed to them, which works once", async ({ page, browser }) => {
  const email = mine("dana");
  await addCustomer(`Harbor & Pine Dental ${test.info().project.name} ${test.info().workerIndex}`, email);

  // The account asks who is there first.
  await page.goto("/");
  await expect(page).toHaveURL("/sign-in");
  await expect(page.getByRole("heading", { level: 1, name: "Sign in" })).toBeVisible();
  await page.getByLabel("Email").fill(` ${email.toUpperCase()} `);
  await page.getByRole("button", { name: "Email me a sign-in link" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Check your email" })).toBeVisible();
  await expect(page.getByText("a sign-in link is on its way. It works once, within 15 minutes")).toBeVisible();

  const mail = await newEmail(email);
  expect(mail.subject).toBe("Sign-in link");
  expect(mail.text).toContain("Hi Dana,");
  const link = signInLink(mail.text);

  // Opened, it signs in, and leaves for the account in place of itself.
  await page.goto(link);
  await expect(page).toHaveURL("/");
  await expect(page.getByRole("heading", { level: 1, name: "BillCycle" })).toBeVisible();
  // Signed in, the sign-in page goes on to the account.
  await page.goto("/sign-in");
  await expect(page).toHaveURL("/");

  // In another browser, the same link says it has run out, with the address it went to, to send another.
  const elsewhere = await browser.newContext();
  const other = await elsewhere.newPage();
  await other.goto(link);
  await expect(other).toHaveURL("/sign-in?link=expired");
  await expect(other.getByRole("alert")).toContainText("That sign-in link has expired.");
  await expect(other.getByLabel("Email")).toHaveValue(email);
  await other.getByRole("button", { name: "Email me a new link" }).click();
  await expect(other.getByRole("heading", { level: 1, name: "Check your email" })).toBeVisible();
  await expect(other).toHaveURL("/sign-in");
  await newEmail(email, 1);
  await elsewhere.close();
});

test("the sign-in page says nothing of who is a customer", async ({ page }) => {
  await page.goto("/sign-in");
  await page.getByLabel("Email").fill(mine("nobody"));
  await page.getByRole("button", { name: "Email me a sign-in link" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Check your email" })).toBeVisible();
  await page.getByRole("button", { name: "Use a different email" }).click();

  // A password for an address nobody has is answered as a wrong one is.
  await page.getByRole("button", { name: "Sign in with a password" }).click();
  await page.getByLabel("Email").fill(mine("nobody"));
  await page.getByLabel("Password").fill("harbor-pine-front-desk");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page.getByRole("alert")).toHaveText(
    "That email and password do not match. Check both, or email yourself a sign-in link.",
  );
  await expect(page.getByLabel("Password")).toHaveValue("");
});
