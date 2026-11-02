// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { ADMIN, OWN_SERVERS } from "./server";
import { startWithAdmin, type Started } from "./start";

// Pages in a window with little room, which slide sideways as a whole when anything on them is wider than it: admin's
// bar beside the rail, over the page of a customer with a long name. Each test has a server to itself, with its first
// Admin, on a port no other test running at once has.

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

// addCustomer adds a customer, as staff do, and returns its slug.
async function addCustomer(api: APIRequestContext, name: string, email: string): Promise<string> {
  const added = await api.post("/api/v1/admin/customers", { data: { name, contact: "Dana Whitlock", email } });
  expect(added.status()).toBe(201);
  return ((await added.json()) as { slug: string }).slug;
}

// fits expects the page to be no wider than its window.
async function fits(page: Page): Promise<void> {
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth), {
      message: `how much wider ${page.url()} is than its window`,
    })
    .toBe(0);
}

test("in a window narrow for a rail and a bar, the search field gives up room, then a long name is cut short", async ({
  page,
}) => {
  const api = await staff();
  const short = await addCustomer(api, "Bluebird Bakery", "rosa@narrow.example");
  const long = await addCustomer(
    api,
    "Harbor & Pine Dental and Orthodontics of Greater Nashville",
    "dana@narrow.example",
  );
  await page.setViewportSize({ width: 1000, height: 800 });
  await page.goto(at("/admin"));
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Staff sign-in" })).toHaveCount(0);

  const here = page.getByRole("navigation", { name: "Breadcrumb" }).locator('[aria-current="page"]');
  const cut = () => here.evaluate((e) => e.scrollWidth > e.clientWidth);
  const account = page.getByRole("button", { name: ADMIN.name });
  for (const [slug, name, isCut] of [
    [short, "Bluebird Bakery", false],
    [long, "Harbor & Pine Dental and Orthodontics of Greater Nashville", true],
  ] as const) {
    await page.goto(at(`/admin/customers/${slug}`));
    await expect(here).toHaveText(name);
    expect(await cut(), `${name} cut short`).toBe(isCut);
    await expect(account).toBeInViewport({ ratio: 1 });
    await fits(page);
  }
});
