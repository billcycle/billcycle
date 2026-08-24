// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext } from "@playwright/test";

import { ADMIN, OWN_SERVERS } from "./server";
import { startWithAdmin, type Started } from "./start";

// Paying an imported invoice online, through the real server. An invoice imported was sent before BillCycle had it, so
// no link to it was ever made: its page says so, and staff make one there, which is how its customer comes to pay it
// online. The development server's stand-in takes payments from the start, so nothing is connected after the import:
// the payment goes through it as one through Stripe would once Stripe is connected.
//
// An import goes only into an empty BillCycle, and fills it, so each test has a server to itself, with its first Admin,
// on a port no other test running at once has.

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

// Imported is an import as the API answers it, as much of it as the test reads.
interface Imported {
  id: number;
  status: string;
  dry_run_key: string;
}

// importSample imports the sample file as Settings › Import & export does, through the API: upload, a dry run, and
// Import now with the dry run's key, each run followed until it ends.
async function importSample(api: APIRequestContext): Promise<void> {
  const sample = await api.get("/api/v1/admin/import-samples/billcycle-import.zip");
  expect(sample.status()).toBe(200);
  const uploaded = await api.post("/api/v1/admin/imports", {
    multipart: {
      source: "file",
      file: { name: "billcycle-import.zip", mimeType: "application/zip", buffer: await sample.body() },
    },
  });
  expect(uploaded.status()).toBe(201);
  const { id } = (await uploaded.json()) as Imported;
  const until = async (status: string): Promise<Imported> => {
    let got: Imported | undefined;
    await expect
      .poll(
        async () => {
          got = (await (await api.get(`/api/v1/admin/imports/${id}`)).json()) as Imported;
          return got.status;
        },
        { message: `import ${id} ${status}`, timeout: 30_000 },
      )
      .toBe(status);
    return got!;
  };
  await until("counted");
  expect((await api.post(`/api/v1/admin/imports/${id}/dry-runs`, { data: { leave: [] } })).status()).toBe(200);
  const { dry_run_key: key } = await until("ready");
  expect((await api.post(`/api/v1/admin/imports/${id}/runs`, { data: { key } })).status()).toBe(200);
  await until("imported");
}

test("staff make a link to an imported invoice, which its customer pays by card without signing in", async ({
  page,
  browser,
}) => {
  const api = await staff();
  await importSample(api);
  await api.dispose();

  // The invoice came across due, sent before BillCycle had it: no link to it has been made yet, so staff make one.
  await page.goto(at("/admin/invoices/INV-2026-0013"));
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page).toHaveTitle("INV-2026-0013 · BillCycle");
  await expect(page.getByText("Harbor & Pine Dental").first()).toBeVisible();
  await expect(page.getByText("No link to it has been made yet.")).toBeVisible();
  await page.getByRole("button", { name: "Make a new link" }).click();
  await expect(page.locator(".toast", { hasText: "A new link is ready to copy." })).toBeVisible();
  const shown = (await page.locator(".bc-code .user-select-all").textContent())!.trim();
  expect(shown).toMatch(/^127\.0\.0\.1:\d+\/i\/[A-Za-z0-9_-]+$/);

  // Whoever has the link pays it there by card, without signing in.
  const customer = await browser.newContext({ locale: "en-US" });
  const paying = await customer.newPage();
  await paying.goto(`http://${shown}`);
  await expect(paying.getByText("INV-2026-0013").first()).toBeVisible();
  await paying.getByRole("button", { name: "Pay $1,604.10" }).click();
  await expect(paying.getByText("Paying INV-2026-0013")).toBeVisible();
  await paying.getByLabel("Card number").fill("4242 4242 4242 4242");
  await paying.getByLabel("Expiry").fill("12 / 30");
  await paying.getByLabel("Security code").fill("123");
  await paying.getByLabel("ZIP code").fill("04101");
  await paying.getByRole("button", { name: /^Pay \$/ }).click();
  await expect(paying.getByText("Paid. Thank you.")).toBeVisible();
  await customer.close();

  // Staff see it paid.
  await page.reload();
  await expect(page).toHaveTitle("INV-2026-0013 · BillCycle");
  await expect(page.getByText("Paid in full", { exact: true })).toBeVisible();
});
