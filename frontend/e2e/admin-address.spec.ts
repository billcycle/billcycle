// SPDX-License-Identifier: Apache-2.0
import { expect, test } from "@playwright/test";

import { ADMIN, OWN_SERVERS } from "./server";
import { startWithAdmin, type Started } from "./start";

// Admin at an address and a listener of its own (ADMIN_ADDR and ADMIN_PUBLIC_URL), on a server of its own, whose site
// and admin are two names a browser shares no cookie between.
let server: Started;

test.beforeEach(async () => {
  const place = test.info().parallelIndex;
  server = await startWithAdmin(OWN_SERVERS + place, OWN_SERVERS + 25 + place);
});

test.afterEach(() => server.stop());

test("admin is at its own address and not on the site, and views the portal across the two", async ({ page }) => {
  // The site has no admin: no page, and no API.
  const gone = await page.goto(`${server.address}/admin/sign-in`);
  expect(gone?.status()).toBe(404);
  await expect(page.getByRole("heading", { level: 1, name: "Page not found" })).toBeVisible();
  expect((await page.request.get(`${server.address}/api/v1/admin/business`)).status()).toBe(404);
  expect((await page.request.get(`${server.admin}/api/v1/portal/session`)).status()).toBe(404);

  // Admin is at the root of its own, and sends a customer at the wrong door to the site's.
  await page.goto(`${server.admin}/customers`);
  await expect(page).toHaveURL(`${server.admin}/sign-in?next=/customers`);
  await expect(page.getByRole("link", { name: "Customers sign in here" })).toHaveAttribute(
    "href",
    `${server.address}/sign-in`,
  );
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page).toHaveURL(`${server.admin}/customers`);

  // View as customer opens the portal at the site's address, with no ticket left in the address.
  const added = await page.request.post(`${server.admin}/api/v1/admin/customers`, {
    data: { name: "Harbor & Pine Dental", contact: "Dana Whitlock", email: "office@harborpine.example" },
  });
  expect(added.ok()).toBe(true);
  const { slug } = (await added.json()) as { slug: string };
  const customer = `${server.admin}/customers/${slug}`;
  await page.goto(customer);
  await page.getByRole("button", { name: "View as customer" }).click();
  await expect(page).toHaveURL(`${server.address}/`);
  const strip = page.locator(".bc-imp");
  await expect(strip).toContainText("Viewing as Harbor & Pine Dental. You see what Dana Whitlock sees.");
  await expect(page.getByRole("heading", { level: 1, name: "Welcome, Dana" })).toBeVisible();

  // It goes on from page to page, as any session does, until Stop viewing goes back to the customer in admin.
  await page.goto(`${server.address}/invoices`);
  await expect(strip).toBeVisible();
  await strip.getByRole("button", { name: "Stop viewing" }).click();
  await expect(page).toHaveURL(customer);
  await expect(page.locator(".bc-tl")).toContainText(`${ADMIN.name} viewed the portal as Dana Whitlock`);

  // The emails admin shows have the business's logo from the site's address, which admin's pages may draw.
  const invited = await page.request.post(`${server.admin}/api/v1/admin/customers/${slug}/sign-in-links`);
  expect(invited.ok()).toBe(true);
  await page.goto(`${server.admin}/emails`);
  await page
    .getByRole("row", { name: /office@harborpine\.example/ })
    .locator("td")
    .first()
    .click();
  await page.getByRole("link", { name: "See the message" }).click();
  const logo = page.frameLocator("iframe.bc-mail-frame").locator("img").first();
  await expect(logo).toHaveAttribute("src", new RegExp(`^${server.address}/brand/`));
  await expect.poll(() => logo.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0);

  // The view over, the portal asks who is there; and a page opened with no ticket says how to start one.
  await page.goto(`${server.address}/`);
  await expect(page).toHaveURL(`${server.address}/sign-in`);
  await page.goto(`${server.address}/sign-in/view#used`);
  await expect(page.getByRole("heading", { level: 1, name: "The portal could not be opened" })).toBeVisible();
});
