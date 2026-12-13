// SPDX-License-Identifier: Apache-2.0
import { readFileSync } from "node:fs";
import path from "node:path";

import { expect, test } from "@playwright/test";

import { LANGUAGES } from "../src/i18n/languages";
import { ADMIN, OWN_SERVERS } from "./server";
import { startWithAdmin, type Started } from "./start";

// The languages of the pages, through the real server. An Admin offers English, German and French in Settings ›
// General; the portal's sign-in page, in a browser that asks for German, is in German, and in the French somebody
// chooses at its foot, which stays after a reload; and Your profile turns admin to the Spanish the Admin chooses there,
// though customers are not offered it. The languages offered are one setting per install, which would change what
// other tests read, so the test has a server to itself.

let server: Started | undefined;

test.beforeEach(async () => {
  server = await startWithAdmin(OWN_SERVERS + test.info().parallelIndex);
});

test.afterEach(async () => {
  await server?.stop();
});

// said is what a language's words say for key, as its pages say it.
function said(language: string, part: "site" | "admin", key: string): string {
  const file = path.resolve(import.meta.dirname, `../src/content/locales/${language}/${part}.json`);
  const words = key
    .split(".")
    .reduce<unknown>(
      (at, name) => (at as Record<string, unknown> | undefined)?.[name],
      JSON.parse(readFileSync(file, "utf8")),
    );
  expect(words, `${language}/${part}.json's words for ${key}`).toEqual(expect.any(String));
  return words as string;
}

test("customers read the pages in a language the business offers, and staff read admin in theirs", async ({
  browser,
  page,
}) => {
  await page.goto(`${server!.address}/admin/settings/general`);
  await page.getByLabel("Username").fill(ADMIN.username);
  await page.getByLabel("Password", { exact: true }).fill(ADMIN.password);
  await page.getByRole("button", { name: "Sign in" }).click();

  // Three are offered. English is the one new customers are written to in, which stays.
  const offered = [LANGUAGES.en, LANGUAGES.de, LANGUAGES.fr];
  for (const name of Object.values(LANGUAGES).filter((n) => !offered.includes(n as (typeof offered)[number]))) {
    await page.getByRole("checkbox", { name, exact: true }).uncheck();
  }
  await expect(page.getByRole("checkbox", { name: LANGUAGES.en, exact: true })).toBeDisabled();
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("Saved.")).toBeVisible();

  const german = await browser.newContext({ baseURL: server!.address, locale: "de-DE" });
  const reader = await german.newPage();
  await reader.goto("/sign-in");
  const title = (language: string) =>
    reader.getByRole("heading", { name: said(language, "site", "portalSignIn.title") });
  await expect(title("de")).toBeVisible();
  const choice = reader.locator("footer select");
  await expect(choice).toHaveValue("de");
  await expect(choice.locator("option")).toHaveText(offered);
  await choice.selectOption("fr");
  await expect(title("fr")).toBeVisible();
  await reader.reload();
  await expect(title("fr")).toBeVisible();
  await expect(choice).toHaveValue("fr");
  await german.close();

  await page.goto(`${server!.address}/admin/profile`);
  const details = page.locator("form.card").filter({ has: page.getByRole("heading", { name: "Details" }) });
  await details.getByLabel("Language").selectOption("es");
  await details.getByRole("button", { name: "Save changes" }).click();
  const heading = page.getByRole("heading", { level: 1, name: said("es", "admin", "profile.title") });
  await expect(heading).toBeVisible();
  await expect(page.getByText(said("es", "admin", "profile.saved"))).toBeVisible();
  await page.reload();
  await expect(heading).toBeVisible();
});
