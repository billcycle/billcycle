// SPDX-License-Identifier: Apache-2.0
import { expect, test } from "@playwright/test";

// The binary serves the interface built into it: the front page draws, the colour choice holds across a reload, and an
// address that leads nowhere says so. These hold for every page that comes later, so they are tested once here.

test("the front page is the interface, in the mode the system prefers until another is chosen", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "dark" });
  await page.goto("/");
  await expect(page).toHaveTitle("BillCycle");
  await expect(page.getByRole("heading", { level: 1, name: "BillCycle" })).toBeVisible();
  await expect(page.locator("html")).toHaveAttribute("data-bs-theme", "dark");

  const colour = page.getByRole("group", { name: "Colour" });
  await expect(colour.getByRole("button", { name: "System" })).toHaveAttribute("aria-pressed", "true");
  await colour.getByRole("button", { name: "Light" }).click();
  await expect(page.locator("html")).toHaveAttribute("data-bs-theme", "light");

  // The choice is applied before the first paint on the next load, by index.html's own script.
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("data-bs-theme", "light");
  await expect(colour.getByRole("button", { name: "Light" })).toHaveAttribute("aria-pressed", "true");
});

test("an address that leads nowhere says so, with a way back", async ({ page }) => {
  await page.goto("/invoices/INV-2026-9999");
  await expect(page.getByRole("heading", { level: 1, name: "Page not found" })).toBeVisible();
  await expect(page).toHaveTitle("Page not found · BillCycle");
  await page.getByRole("link", { name: "Go to your account" }).click();
  await expect(page).toHaveURL("/");
});

test("the skip link is the first thing a keyboard reaches, and goes to the page", async ({ page }) => {
  await page.goto("/");
  await page.keyboard.press("Tab");
  const skip = page.getByRole("link", { name: "Skip to the content" });
  await expect(skip).toBeFocused();
  await skip.press("Enter");
  await expect(page.locator("#main")).toBeFocused();
});
