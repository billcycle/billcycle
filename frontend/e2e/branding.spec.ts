// SPDX-License-Identifier: Apache-2.0
import { readFileSync } from "node:fs";
import { crc32, deflateSync } from "node:zlib";

import { expect, request, test, type APIRequestContext, type Locator, type Page } from "@playwright/test";

import { inbox } from "./mail";
import { ADMIN, OWN_SERVERS } from "./server";
import { openSignInLink } from "./signin";
import { startWithAdmin, type Started } from "./start";

// Settings › Branding through the real server: a PNG logo uploaded on its page heads the portal's bar and the sheet an
// emailed link opens, with Powered by BillCycle at the portal's foot; an SVG is drawn as a PNG in the browser before it
// is uploaded; a colour too faint holds Save until the shade the page offers is used, which the portal's buttons then
// take; Reset brings BillCycle's look back. And the proof of a yes given for a customer, attached in Approve for them,
// downloads from the quote's approval. The branding is the business's, on every page customers see, so each test has a
// server to itself, with its first Admin, on a port no other test running at once has.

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

// staff is the admin API of the test's own server, signed in as its first Admin, with the business named, as its
// logo is named by its name.
async function staff(): Promise<APIRequestContext> {
  const api = await request.newContext({ baseURL: server!.address });
  const signedIn = await api.post("/api/v1/admin/sessions", {
    data: { username: ADMIN.username, password: ADMIN.password },
  });
  expect(signedIn.status()).toBe(201);
  expect(
    (await api.patch("/api/v1/admin/settings/general", { data: { business_name: "Larkspur Studio" } })).status(),
  ).toBe(200);
  return api;
}

async function signIn(page: Page): Promise<void> {
  await page.goto(at("/admin"));
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Staff sign-in" })).toHaveCount(0);
}

// png is a PNG of width by height pixels of one colour, drawn here rather than read from a file of the repository's.
function png(width: number, height: number, [r, g, b]: [number, number, number]): Buffer {
  const chunk = (type: string, data: Buffer): Buffer => {
    const body = Buffer.concat([Buffer.from(type, "latin1"), data]);
    const length = Buffer.alloc(4);
    length.writeUInt32BE(data.length);
    const sum = Buffer.alloc(4);
    sum.writeUInt32BE(crc32(body));
    return Buffer.concat([length, body, sum]);
  };
  const head = Buffer.alloc(13);
  head.writeUInt32BE(width, 0);
  head.writeUInt32BE(height, 4);
  // Eight bits to a channel, red, green, blue and alpha, compressed as PNG compresses, unfiltered, not interlaced.
  head.set([8, 6, 0, 0, 0], 8);
  const row = Buffer.alloc(1 + width * 4);
  for (let x = 0; x < width; x++) {
    row.set([r, g, b, 255], 1 + x * 4);
  }
  const pixels = Buffer.concat(Array.from({ length: height }, () => row));
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk("IHDR", head),
    chunk("IDAT", deflateSync(pixels)),
    chunk("IEND", Buffer.alloc(0)),
  ]);
}

// row is a setting's row on Settings › Branding, found by its title.
function row(page: Page, title: string): Locator {
  return page.locator(".bc-set").filter({ has: page.getByRole("heading", { level: 3, name: title, exact: true }) });
}

// save saves Settings › Branding, and waits for it to say so.
async function save(page: Page): Promise<void> {
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("Saved.")).toBeVisible();
}

// served is whether img shows a picture /brand/ served, drawn: its file named for what it is and its bytes, and read.
async function served(img: Locator, purpose: string): Promise<void> {
  await expect(img).toHaveAttribute("src", new RegExp(`^/brand/${purpose}-[0-9a-f]{64}\\.png$`));
  await expect.poll(() => img.evaluate((i: HTMLImageElement) => i.complete && i.naturalWidth)).toBeGreaterThan(0);
}

// customer adds a customer of the test's own, emailed at an address no other test uses, and answers their slug and
// email.
async function customer(api: APIRequestContext, name: string): Promise<{ slug: string; email: string }> {
  const email = `${name.toLowerCase().replaceAll(/[^a-z]+/g, "-")}-${test.info().project.name}@branding.example`;
  const added = await api.post("/api/v1/admin/customers", { data: { name, contact: "Dana Whitlock", email } });
  expect(added.status()).toBe(201);
  return { slug: ((await added.json()) as { slug: string }).slug, email };
}

// mailedLink is the newest link to path in the email to email titled subject, which it waits for.
async function mailedLink(email: string, subject: string, path: string): Promise<string> {
  const titled = () => inbox(email, server!.log).filter((m) => m.subject === subject);
  await expect.poll(() => titled().length, { message: `${subject} to ${email}`, timeout: 15_000 }).toBeGreaterThan(0);
  const link = new RegExp(`${server!.address.replaceAll(".", "\\.")}${path}[A-Za-z0-9_-]+`).exec(titled().at(-1)!.text);
  expect(link, titled().at(-1)!.text).not.toBeNull();
  return link![0];
}

// portal signs the customer at email in to the portal with a link emailed to them, as they would.
async function portal(page: Page, api: APIRequestContext, email: string): Promise<void> {
  expect((await api.post("/api/v1/portal/sign-in-links", { data: { email } })).status()).toBe(200);
  await openSignInLink(page, await mailedLink(email, "Sign-in link", "/sign-in/link#"));
  await expect(page).toHaveURL(at("/"));
}

// The portal's primary button, and its colour as the browser draws it.
const primary = (page: Page) =>
  page
    .locator(".btn-primary")
    .first()
    .evaluate((b) => getComputedStyle(b).backgroundColor);

test("a PNG logo heads the portal's bar and a link's sheet, with Powered by BillCycle at the foot", async ({
  page,
}) => {
  const api = await staff();
  await signIn(page);
  await page.goto(at("/admin/settings/branding"));
  const logo = row(page, "Logo");
  await expect(logo).toContainText("On documents now, until you upload yours");
  await logo.locator('input[type="file"]').setInputFiles({
    name: "larkspur.png",
    mimeType: "image/png",
    buffer: png(480, 120, [0x5b, 0x2a, 0x86]),
  });
  await expect(logo.getByRole("img", { name: "Your logo" })).toBeVisible();
  await save(page);

  // The sheet an emailed link opens heads with it.
  const { slug, email } = await customer(api, "Harbor Pine Dental");
  const { today } = (await (await api.get("/api/v1/admin/invoices/choices")).json()) as { today: string };
  const { id } = (await (
    await api.post("/api/v1/admin/invoices", {
      data: {
        customer: slug,
        send_to: [email],
        title: "Website care",
        issued_on: today,
        terms_days: 30,
        lines: [{ description: "Website care", quantity: 1000, unit_price: 95_000 }],
      },
    })
  ).json()) as { id: number };
  const sent = await api.post(`/api/v1/admin/invoices/drafts/${id}/send`, {
    data: { to: [email], subject: "New invoice: Website care", message: "Here it is." },
  });
  expect(sent.status()).toBe(200);
  await page.goto(await mailedLink(email, "New invoice: Website care", "/i/"));
  const sheetLogo = page.locator(".bc-sheet-logo img");
  await expect(sheetLogo).toHaveAttribute("alt", "Larkspur Studio");
  await served(sheetLogo, "logo");
  const poweredBy = { name: "Powered by BillCycle, on GitHub (opens in a new tab)" };
  const project = "https://github.com/billcycle/billcycle";
  await expect(page.locator(".bc-sheet-foot").getByRole("link", poweredBy)).toHaveAttribute("href", project);

  // The portal's bar wears it in BillCycle's place, and its foot says it is powered by BillCycle, whose page it links to.
  await portal(page, api, email);
  const barLogo = page.locator("header.bc-pbar .bc-own-logo img.for-light");
  await expect(barLogo).toHaveAttribute("alt", "Larkspur Studio");
  await served(barLogo, "logo");
  await expect(page.locator("footer.bc-pfoot").getByTitle("Powered by BillCycle")).toBeVisible();
  await expect(page.locator("footer.bc-pfoot").getByRole("link", poweredBy)).toHaveAttribute("href", project);
  await api.dispose();
});

test("an SVG logo is drawn as a PNG in the browser, and only the PNG is uploaded", async ({ page }) => {
  const api = await staff();
  await signIn(page);
  await page.goto(at("/admin/settings/branding"));
  const svg =
    '<svg xmlns="http://www.w3.org/2000/svg" width="600" height="150" viewBox="0 0 600 150">' +
    '<rect width="600" height="150" rx="24" fill="#5B2A86"/><circle cx="75" cy="75" r="45" fill="#FFFFFF"/></svg>';
  const uploaded = page.waitForResponse((r) => r.url().endsWith("/api/v1/admin/settings/branding/files"));
  await row(page, "Logo")
    .locator('input[type="file"]')
    .setInputFiles({ name: "larkspur.svg", mimeType: "image/svg+xml", buffer: Buffer.from(svg) });
  const answer = await uploaded;
  expect(answer.status()).toBe(201);
  // A PNG, named as one, drawn 1200 pixels wide and as tall as its shape says. (Chromium keeps a form's file out of
  // the request Playwright sees, so the server's answer is what shows what was sent.)
  expect(await answer.json()).toMatchObject({
    purpose: "logo",
    name: "larkspur.png",
    content_type: "image/png",
    width: 1200,
    height: 300,
  });
  await expect(row(page, "Logo").getByRole("img", { name: "Your logo" })).toBeVisible();
  await save(page);
  await page.goto(at("/sign-in"));
  await served(page.locator(".bc-own-logo img.for-light"), "logo");
  await api.dispose();
});

test("a colour too faint holds Save until the shade offered is used, which the portal's buttons then take", async ({
  page,
}) => {
  const api = await staff();
  await signIn(page);
  await page.goto(at("/admin/settings/branding"));
  const colour = row(page, "Accent colour").getByRole("textbox");
  await colour.fill("#20C997");
  await colour.blur();
  const faint = page.getByRole("alert").filter({ hasText: "Too faint on light pages." });
  await expect(faint).toContainText("The nearest shade that passes is #197F64");
  await expect(page.getByRole("button", { name: "Save changes" })).toBeDisabled();
  await faint.getByRole("button", { name: "Use #197F64" }).click();
  await expect(colour).toHaveValue("#197F64");
  await expect(faint).toHaveCount(0);
  await save(page);

  // A page of the portal's, its primary button in the shade.
  await page.goto(at("/sign-in"));
  await expect.poll(() => primary(page)).toBe("rgb(25, 127, 100)");
  await api.dispose();
});

test("Reset brings BillCycle's logo and signal blue back", async ({ page }) => {
  const api = await staff();
  const kept = await api.post("/api/v1/admin/settings/branding/files", {
    multipart: {
      purpose: "logo",
      file: { name: "larkspur.png", mimeType: "image/png", buffer: png(480, 120, [0x5b, 0x2a, 0x86]) },
    },
  });
  expect(kept.status()).toBe(201);
  const { id } = (await kept.json()) as { id: number };
  expect((await api.patch("/api/v1/admin/settings/branding", { data: { logo: id, accent: "#197F64" } })).status()).toBe(
    200,
  );
  await page.goto(at("/sign-in"));
  await served(page.locator(".bc-own-logo img.for-light"), "logo");
  await expect.poll(() => primary(page)).toBe("rgb(25, 127, 100)");

  await signIn(page);
  await page.goto(at("/admin/settings/branding"));
  for (const title of ["Logo", "Accent colour"]) {
    await row(page, title).getByRole("button", { name: "Reset" }).click();
  }
  await expect(row(page, "Logo")).toContainText("On documents now, until you upload yours");
  await expect(row(page, "Accent colour").getByRole("textbox")).toHaveValue("#2F5BFF");
  await save(page);

  await page.goto(at("/sign-in"));
  await expect(page.locator(".bc-own-logo")).toHaveCount(0);
  await expect(page.getByRole("img", { name: "BillCycle" }).first()).toBeVisible();
  await expect.poll(() => primary(page)).toBe("rgb(47, 91, 255)");
  await api.dispose();
});

test("the proof of a yes given for a customer is attached as it is approved, and downloads from the approval", async ({
  page,
}) => {
  const api = await staff();
  const { slug, email } = await customer(api, "Kestrel Law");
  const { today, days } = (await (await api.get("/api/v1/admin/quotes/choices")).json()) as {
    today: string;
    days: number;
  };
  const until = new Date(`${today}T12:00:00Z`);
  until.setUTCDate(until.getUTCDate() + days);
  const made = await api.post("/api/v1/admin/quotes", {
    data: {
      customer: slug,
      send_to: [email],
      title: "Contract review",
      issued_on: today,
      valid_until: until.toISOString().slice(0, 10),
      note: "",
      prepared_by: 0,
      lines: [
        {
          kind: "item",
          product: "",
          details: "",
          description: "Contract review",
          quantity: 1000,
          unit_price: 90_000,
          taxable: false,
          discount_percent: 0,
          discount_amount: 0,
        },
      ],
      one_time_as: "later",
    },
  });
  expect(made.status()).toBe(201);
  const { number } = (await made.json()) as { number: string };
  const sent = await api.post(`/api/v1/admin/quotes/${number}/send`, {
    data: { to: [email], subject: "Quote: Contract review", message: "Here is our quote.", attach_pdf: false },
  });
  expect(sent.status()).toBe(200);

  // Approved for them by email, with the email it came in as its proof.
  await signIn(page);
  await page.goto(at(`/admin/quotes/${number}`));
  await page.getByRole("button", { name: "Approve for them" }).click();
  const approving = page.getByRole("dialog", { name: "Approve for Kestrel Law" });
  await expect(approving.getByText("Proof (optional)")).toBeVisible();
  await expect(approving.locator(".bc-upload")).toHaveText("Attach the email or the signed page");
  const yes = "From: Dana Whitlock <dana@kestrel.example>\r\nSubject: Re: Quote\r\n\r\nYes, go ahead.\r\n";
  await approving
    .locator('input[type="file"]')
    .setInputFiles({ name: "Re Quote.eml", mimeType: "message/rfc822", buffer: Buffer.from(yes) });
  await expect(approving.locator(".bc-upload")).toHaveText("Re Quote.eml");
  await approving.getByRole("button", { name: "Mark approved" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(`${number}Approved`);

  // The approval lists it, and it downloads as it came.
  const approval = page.locator('[data-test="approval"]');
  await expect(approval).toContainText("Proof");
  const downloading = page.waitForEvent("download");
  await approval.getByRole("link", { name: "Re Quote.eml" }).click();
  const download = await downloading;
  expect(download.suggestedFilename()).toBe("Re Quote.eml");
  expect(readFileSync(await download.path()).toString("latin1")).toBe(yes);
  await api.dispose();
});
