// SPDX-License-Identifier: Apache-2.0
import { expect, request, test, type APIRequestContext, type Page } from "@playwright/test";

import { ADDRESS, ADMIN } from "./server";

// Settings › Invoices & quotes through the real server: a new form for invoice numbers tried and put aside, which the
// row says would start with the next invoice; a setting saved, which stays saved; and the next invoice number raised,
// which no lower number can do, with the numbers it skipped on Activity. One server serves every test in both browsers
// (e2e/global-setup.ts), and these settings are one per install, so each browser saves a setting of its own, which it
// first puts back to its default where a try before this one left it saved, and the form of invoice numbers is never
// saved. The count is one per install too, and only goes up: where the other browser raises it first, a raise goes on
// from where the count then stands.

// Each browser's own: the setting it saves, by its row's title and the name the API knows it by, the default it starts
// from, the value it saves, and what Activity calls it.
const OWN = {
  chromium: {
    row: "Note on invoices",
    name: "invoice_note",
    start: "",
    value: "Thank you for your business. Questions about this invoice: accounts@larkspur.example",
    found: "accounts@larkspur.example",
    words: "note on invoices",
  },
  firefox: {
    row: "File name",
    name: "pdf_name",
    start: "{number} {customer}.pdf",
    value: "{number} {customer} invoice.pdf",
    found: "invoice.pdf",
    words: "PDF’s file name",
  },
} as const;

function own(): (typeof OWN)[keyof typeof OWN] {
  return OWN[test.info().project.name as keyof typeof OWN];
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

async function signIn(page: Page): Promise<void> {
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();
}

// row is a setting's row, found by its title.
function row(page: Page, title: string) {
  return page.locator(".bc-set").filter({ has: page.getByRole("heading", { level: 3, name: title, exact: true }) });
}

const toast = (page: Page, text: string) => page.locator(".toast").filter({ hasText: text });

// next is the number the next invoice takes, as the server counts it now.
async function next(api: APIRequestContext): Promise<number> {
  const answer = await api.get("/api/v1/admin/counters");
  expect(answer.status()).toBe(200);
  const { items } = (await answer.json()) as { items: { kind: string; next: number }[] };
  return items.find((c) => c.kind === "invoice")!.next;
}

test("staff try a new form for invoice numbers and put it aside, and a setting they save stays saved", async ({
  page,
}) => {
  const mine = own();
  const api = await asAdmin();
  expect((await api.patch("/api/v1/admin/settings/invoicing", { data: { [mine.name]: mine.start } })).status()).toBe(
    200,
  );
  await api.dispose();

  await page.goto("/admin/settings/invoicing");
  await signIn(page);
  await expect(page.getByRole("heading", { level: 2, name: "Invoices & quotes" })).toBeVisible();
  await expect(page).toHaveTitle("Invoices & quotes · BillCycle");
  await expect(
    page.getByRole("navigation", { name: "Settings" }).getByRole("link", { name: "Invoices & quotes" }),
  ).toHaveAttribute("aria-current", "page");

  // A new form, which the row says would start with the next invoice, put aside unsaved.
  const numbers = row(page, "Invoice numbers");
  const form = numbers.getByRole("textbox", { name: "Invoice numbers, form" });
  const note = page.getByRole("note").filter({ hasText: "Invoices already sent keep their numbers." });
  await expect(form).toHaveValue("INV-{year}-{number}");
  await expect(numbers).toContainText(/Next: INV-\d{4}-\d{4,}/);
  await form.fill("{year}-{number}");
  await numbers.getByRole("combobox", { name: "Digits" }).selectOption({ label: "5 digits" });
  await expect(numbers).toHaveClass(/dirty/);
  await expect(numbers).toContainText(/Next: \d{4}-\d{5,}/);
  await expect(note).toHaveText(/The new form starts with the next one, \d{4}-\d{5,}\.$/);
  await expect(page.locator(".bc-savebar")).toContainText("1 unsaved change");
  await page.getByRole("button", { name: "Discard" }).click();
  await expect(form).toHaveValue("INV-{year}-{number}");
  await expect(note).toHaveCount(0);

  // The browser's own setting, saved, and still saved when the page is read again.
  const setting = row(page, mine.row);
  await setting.getByRole("textbox").fill(mine.value);
  await expect(setting).toHaveClass(/dirty/);
  await expect(setting.locator(".src")).toContainText("Not saved yet");
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(toast(page, "Saved.")).toBeVisible();
  await expect(setting.locator(".src")).toContainText(new RegExp(`by ${ADMIN.name}, \\w{3} \\d{1,2}`));
  await expect(page.getByRole("button", { name: "Save changes" })).toBeDisabled();
  await page.reload();
  await expect(row(page, mine.row).getByRole("textbox")).toHaveValue(mine.value);

  // Activity has the change, found by what was saved: the other tests' entries fill more than a page.
  await page.goto("/admin/activity");
  await page.getByRole("searchbox", { name: "Find in activity" }).fill(mine.found);
  await expect(page).toHaveURL(/q=/);
  await expect(
    page
      .locator(".list-group-item-action")
      .filter({ hasText: `${ADMIN.name} changed the ${mine.words}` })
      .first(),
  ).toBeVisible();
});

test("the next invoice number is raised, never lowered, and Activity says which numbers it skipped", async ({
  page,
}) => {
  const api = await asAdmin();
  await page.goto("/admin/settings/invoicing");
  await signIn(page);
  const nextRow = row(page, "Next invoice number");
  await expect(nextRow).toContainText(/INV-\d{4}-\d{4,}/);

  await nextRow.getByRole("button", { name: "Raise it" }).click();
  const dialog = page.getByRole("dialog", { name: "Raise the next invoice number" });
  const field = dialog.getByLabel("Next number");
  await expect(field).toBeFocused();
  await expect(dialog).toContainText(
    /The next invoice will be INV-\d{4}-\d{4,}\. A number can go up, never down, so none is used twice\./,
  );
  await expect(dialog.locator(".input-group-text")).toHaveText(/^INV-\d{4}-$/);

  // A number no higher than the next is refused, and the refusal says where the count stands: 1 never is higher.
  await field.fill("1");
  await dialog.getByRole("button", { name: "Raise it" }).click();
  await expect(dialog.locator(".invalid-feedback")).toHaveText(
    /^The next invoice is already INV-\d{4}-\d{4,}: a number can go up, never down\.$/,
  );

  // Raised past where the count stands, which the other browser may have moved since the page read it; where it moves
  // it again first, the raise is refused, and goes on from there. Each try waits for its own answer, not the window.
  let to = 0;
  await expect(async () => {
    to = (await next(api)) + 64;
    await field.fill(String(to));
    const answered = page.waitForResponse(
      (r) => r.request().method() === "PUT" && r.url().includes("/api/v1/admin/counters/invoice"),
    );
    await dialog.getByRole("button", { name: /^Raise to \d+$/ }).click();
    expect((await answered).status()).toBe(200);
  }).toPass({ timeout: 20_000 });
  await api.dispose();
  await expect(dialog).toBeHidden();

  const raised = toast(page, "The next invoice is now");
  await expect(raised).toContainText(new RegExp(`The next invoice is now INV-\\d{4}-0*${to}\\.`));
  const number = /INV-\d{4}-\d+/.exec((await raised.textContent()) ?? "")![0];
  await expect(nextRow).toContainText(number);
  await expect(nextRow.locator(".src")).toHaveText(new RegExp(`^Raised by ${ADMIN.name}, \\w{3} \\d{1,2}$`));
  await expect(row(page, "No gaps").locator(".src")).toContainText(/\d+ skipped on purpose$/);

  // Activity has the raise, and the numbers it skipped, up to the one before it.
  await page.goto("/admin/activity");
  await page.getByRole("searchbox", { name: "Find in activity" }).fill(number);
  await expect(page).toHaveURL(new RegExp(`q=${number}`));
  await expect(
    page
      .locator(".list-group-item-action")
      .filter({ hasText: `${ADMIN.name} raised the next invoice number to ${number}` })
      .first(),
  ).toContainText(new RegExp(`INV-\\d{4}-\\d+ to INV-\\d{4}-0*${to - 1} skipped on purpose`));
});
