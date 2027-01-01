// SPDX-License-Identifier: Apache-2.0
import { readFile } from "node:fs/promises";
import { inflateRawSync } from "node:zlib";

import { expect, test, type Download, type Locator, type Page } from "@playwright/test";

import { importSample, staff } from "./importing";
import { ADMIN, OWN_SERVERS } from "./server";
import { startWithAdmin, type Started } from "./start";

// Exporting from Settings › Import & export through the real server, as an Admin keeping a copy of everything, or
// sending a period to the accountant, does. Export everything starts at once while the sign-in is recent, and its bar
// stands where the button was until it is made; Earlier exports then lists it, kept for a day, with Download: a ZIP of
// a CSV file of each kind of record, in the lists' columns, the PDF of every document sent, in a folder for each kind,
// and the import file of everything. For your accountant refuses a period that ends before it starts, and exports one
// as five CSV files: the invoices issued in it, the late fees added in it, the payments received in it, and the credit
// notes and refunds it holds.
//
// What is exported is the sample, which an import brings only into an empty BillCycle, so each test has a server to
// itself, with its first Admin, on a port no other test running at once has.

let server: Started | undefined;

test.beforeEach(async () => {
  server = await startWithAdmin(OWN_SERVERS + test.info().parallelIndex);
});

test.afterEach(async () => {
  await server?.stop();
});

// signIn opens path on the test's own server and signs in there as its first Admin.
async function signIn(page: Page, path: string): Promise<void> {
  await page.goto(`${server!.address}${path}`);
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

// unzip is each file a ZIP the server made holds, by its name, read from the central directory that ends it. Only as
// much of the format is read as the server's own ZIPs need: no comment after the directory, and each file stored or
// deflated.
function unzip(zip: Buffer): Map<string, Buffer> {
  const end = zip.subarray(zip.length - 22);
  expect(end.readUInt32LE(0)).toBe(0x06054b50);
  const files = new Map<string, Buffer>();
  let at = end.readUInt32LE(16);
  for (let n = end.readUInt16LE(10); n > 0; n--) {
    // A file's entry in the directory: where its own header is, and how long its data is.
    const method = zip.readUInt16LE(at + 10);
    const size = zip.readUInt32LE(at + 20);
    const named = zip.readUInt16LE(at + 28);
    const local = zip.readUInt32LE(at + 42);
    const name = zip.toString("utf8", at + 46, at + 46 + named);
    // The data follows the file's own header, its name and its extra field.
    const start = local + 30 + zip.readUInt16LE(local + 26) + zip.readUInt16LE(local + 28);
    const data = zip.subarray(start, start + size);
    files.set(name, method === 8 ? inflateRawSync(data) : data);
    at += 46 + named + zip.readUInt16LE(at + 30) + zip.readUInt16LE(at + 32);
  }
  return files;
}

// listed is the line under an export's name in its place under Earlier exports: the day it was made, who started it,
// and until when it is kept, which is this time tomorrow, and later today once midnight has passed since.
function listed(place: Locator): Locator {
  return place.locator("div.text-body-secondary");
}

// kept is how listed reads for an export Robin Hale started that was made today and is kept.
const kept = /^[A-Z][a-z]{2} \d{1,2}, \d{4} · Robin Hale · until (tomorrow, )?\d{1,2}:\d{2} [AP]M$/;

// saved is what the Download link in an export's place under Earlier exports saves.
async function saved(page: Page, place: Locator): Promise<{ file: Download; files: Map<string, Buffer> }> {
  const downloading = page.waitForEvent("download");
  await place.getByRole("link", { name: "Download" }).click();
  const file = await downloading;
  return { file, files: unzip(await readFile((await file.path())!)) };
}

// lines are a CSV file's lines, the last ended as the others are.
function lines(csv: Buffer | undefined): string[] {
  expect(csv, "the CSV file").toBeDefined();
  const text = csv!.toString("utf8");
  expect(text.endsWith("\r\n")).toBe(true);
  return text.slice(0, -2).split("\r\n");
}

// exporting imports the sample into the test's own server, and opens Settings › Import & export there as its first
// Admin, who has just signed in: its Export section's three rows.
async function exporting(page: Page): Promise<{ everything: Locator; accountant: Locator; earlier: Locator }> {
  await importSample(await staff(server!.address));
  await signIn(page, "/admin/settings/data");
  await expect(page).toHaveTitle("Import & export · BillCycle");
  return {
    everything: page.locator("[data-test=export-everything]"),
    accountant: page.locator("[data-test=export-accountant]"),
    earlier: page.locator("[data-test=earlier-exports]"),
  };
}

test("an Admin exports everything, and downloads it", async ({ page }) => {
  const { everything, earlier } = await exporting(page);
  await expect(everything).toContainText("Only Admins");
  await expect(earlier).toContainText("None yet");

  // The sign-in is recent, so the export starts at once, its bar where the button was, saying who started it.
  await everything.getByRole("button", { name: "Export everything" }).click();
  await expect(everything.getByRole("progressbar", { name: "Making the export" })).toBeVisible();
  await expect(everything.getByRole("status")).toContainText("It is kept for 24 hours.");
  await expect(everything).toContainText("Started by Robin Hale just now");

  // Made, it is listed under Earlier exports, kept until this time tomorrow, and the button is back.
  const all = earlier.locator("li").filter({ hasText: "Everything" });
  await expect(listed(all)).toHaveText(kept, { timeout: 30_000 });
  await expect(everything.getByRole("button", { name: "Export everything" })).toBeVisible();
  await expect(everything.getByRole("progressbar")).toHaveCount(0);

  // It holds a CSV file of each kind of record, in the lists' columns, the PDF of every document sent, in a folder for
  // each kind, each named as Settings › Invoices & quotes names its PDF, and the import file of everything.
  const { file, files } = await saved(page, all);
  expect(file.suggestedFilename()).toMatch(/^billcycle-export-\d{4}-\d{2}-\d{2}\.zip$/);
  const names = [...files.keys()];
  expect(names.filter((name) => !name.includes("/"))).toEqual([
    "customers.csv",
    "invoices.csv",
    "payments.csv",
    "refunds.csv",
    "quotes.csv",
    "credit-notes.csv",
    "subscriptions.csv",
    "products.csv",
    "projects.csv",
    "time.csv",
    "billcycle-import.zip",
  ]);
  expect(lines(files.get("customers.csv"))).toHaveLength(1 + 8);
  const invoices = lines(files.get("invoices.csv"));
  expect(invoices[0]).toBe('\uFEFF"Invoice","Title","Customer","Issued","Due","Currency","Total","Balance","Status"');
  expect(invoices).toContain(
    '"INV-2026-0010","Network upgrade","Juniper Ridge Veterinary","2026-11-20","2026-12-05","USD","1142.30","1142.30",' +
      '"Overdue"',
  );
  expect(invoices).toHaveLength(1 + 20);
  const pdfs = names.filter((name) => name.includes("/"));
  const folders = new Map<string, number>();
  for (const name of pdfs) {
    const folder = name.split("/")[0]!;
    folders.set(folder, (folders.get(folder) ?? 0) + 1);
  }
  expect([...folders]).toEqual([
    ["invoices", 19],
    ["quotes", 4],
    ["receipts", 13],
    ["credit-notes", 3],
  ]);
  expect(pdfs).toEqual(
    expect.arrayContaining([
      "invoices/INV-2026-0013 Harbor & Pine Dental.pdf",
      "quotes/QUO-2026-0007 Harbor & Pine Dental.pdf",
      "receipts/RCT-2025-0388 Harbor & Pine Dental.pdf",
      "credit-notes/CN-2026-0001 Kestrel Law.pdf",
    ]),
  );
  for (const name of pdfs) {
    expect(files.get(name)!.subarray(0, 5).toString("latin1"), name).toBe("%PDF-");
  }
  expect(files.get("billcycle-import.zip")!.subarray(0, 4).toString("latin1")).toBe("PK\u0003\u0004");
});

test("an Admin exports a period for the accountant", async ({ page }) => {
  const { accountant, earlier } = await exporting(page);
  await expect(accountant).toContainText("This year so far, unless you change it");

  // A period that ends before it starts is refused, under Until.
  await accountant.getByLabel("From").fill("2026-11-30");
  await accountant.getByLabel("Until").fill("2026-11-01");
  await accountant.getByRole("button", { name: "Export the period" }).click();
  await expect(accountant.getByLabel("Until")).toHaveClass(/is-invalid/);
  await expect(accountant.locator(".invalid-feedback")).toHaveText(
    "Until is before From: a period ends on or after the day it starts.",
  );

  // November is exported, and listed by its month: made as soon as it is asked for, a month's records being few, so
  // that its bar may not show at all.
  await accountant.getByLabel("From").fill("2026-11-01");
  await accountant.getByLabel("Until").fill("2026-11-30");
  await accountant.getByRole("button", { name: "Export the period" }).click();
  await expect(accountant.locator(".invalid-feedback")).toHaveCount(0);
  const november = earlier.locator("li").filter({ hasText: /^For your accountant, November( 2026)?/ });
  await expect(listed(november)).toHaveText(kept, { timeout: 30_000 });
  await expect(accountant.getByRole("button", { name: "Export the period" })).toBeVisible();

  // It holds the invoices issued in November, the void one too, the payments received in it, the refund made in it,
  // and no late fee or credit note, as none was added or issued then, each amount in its own currency.
  const period = await saved(page, november);
  expect(period.file.suggestedFilename()).toBe("billcycle-accountant-2026-11-01-to-2026-11-30.zip");
  expect([...period.files.keys()]).toEqual([
    "invoices.csv",
    "late-fees.csv",
    "payments.csv",
    "credit-notes.csv",
    "refunds.csv",
  ]);
  expect(lines(period.files.get("invoices.csv"))).toEqual([
    '\uFEFF"Invoice","Title","Customer","Issued","Due","Currency","Subtotal","Tax","Total","Balance","Status"',
    '"INV-2026-0010","Network upgrade","Juniper Ridge Veterinary","2026-11-20","2026-12-05","USD","1080.00","62.30",' +
      '"1142.30","1142.30","Overdue"',
    '"INV-2026-0009","","Copperline Logistics","2026-11-15","2026-12-15","USD","1450.00","0.00","1450.00","1000.00",' +
      '"Overdue"',
    '"INV-2026-0015","","Bluebird Bakery","2026-11-02","2026-11-17","USD","650.00","0.00","650.00","","Void"',
    '"INV-2026-0014","","Bluebird Bakery","2026-11-01","2026-11-16","USD","650.00","0.00","650.00","0.00","Paid"',
  ]);
  expect(lines(period.files.get("payments.csv"))).toEqual([
    '\uFEFF"Payment","Receipt","Customer","Date","How it came","Method","Currency","Amount","Fee","Status",' +
      '"Clears about","Why it failed","Provider\'s fee","Provider\'s fee currency","Dispute fee","Dispute fee currency"',
    '"PAY-2026-0010","RCT-2026-0010","Bluebird Bakery","2026-11-02","Recorded by Robin Hale","Card","USD","650.00",' +
      '"0.00","Refunded","","","","","",""',
    '"PAY-2026-0009","RCT-2026-0009","Bluebird Bakery","2026-11-01","Recorded by Robin Hale","Card","USD","650.00",' +
      '"0.00","Succeeded","","","","","",""',
  ]);
  expect(lines(period.files.get("late-fees.csv"))).toEqual([
    '\uFEFF"Invoice","Customer","Added","Currency","Late fee","Tax","Total","Status"',
  ]);
  expect(lines(period.files.get("credit-notes.csv"))).toEqual([
    '\uFEFF"Credit note","Customer","Issued","Invoice","Currency","Subtotal","Tax","Total","Unused","Status","Reason"',
  ]);
  expect(lines(period.files.get("refunds.csv"))).toEqual([
    '\uFEFF"Refund of","Customer","Date","To","Currency","Amount","Why","By"',
    '"PAY-2026-0010","Bluebird Bakery","2026-11-03","By hand","USD","650.00","November\'s website and online ordering ' +
      'was billed twice, and paid twice by card: the second payment went back.","Robin Hale"',
  ]);
});
