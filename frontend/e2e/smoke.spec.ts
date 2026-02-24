// SPDX-License-Identifier: Apache-2.0
import { expect, test } from "@playwright/test";

// The binary serves the interface built into it: both pages draw under the server's security policy, the colour choice
// holds across a reload, and an address that leads nowhere says so. These hold for every page that comes later, so they
// are tested once here.

// The two pages, the site's and admin's, each at its front page. Each front page, for nobody signed in, is its sign-in.
const pages = [
  { name: "the site's page", address: "/", heading: "Sign in" },
  { name: "admin's page", address: "/admin/", heading: "Staff sign-in" },
];

// Each page sets the colour mode with an inline script, which the server's policy allows by a hash it works out from the
// page as built, and no other inline script. A hash the server worked out other than as the browser does would block
// that script, and the browser would report it here.
for (const { name, address, heading } of pages) {
  test(`${name} runs under the security policy and breaks none of it`, async ({ page }) => {
    await page.addInitScript(() => {
      const seen: string[] = [];
      (window as unknown as { violations: string[] }).violations = seen;
      document.addEventListener("securitypolicyviolation", (e) => seen.push(`${e.violatedDirective} ${e.blockedURI}`));
    });
    const response = await page.goto(address);
    expect(response?.headers()["content-security-policy"]).toMatch(/(^|; )script-src 'self'( 'sha256-[^']+')+(;|$)/);
    await expect(page.getByRole("heading", { level: 1, name: heading })).toBeVisible();
    expect(await page.evaluate(() => (window as unknown as { violations: string[] }).violations)).toEqual([]);
  });
}

test("admin is a page of its own, under /admin, with every address under it", async ({ page }) => {
  for (const address of ["/admin", "/admin/"]) {
    await page.goto(address);
    // Nobody is signed in, so admin's front page is its sign-in.
    await expect(page.getByRole("heading", { level: 1, name: "Staff sign-in" })).toBeVisible();
    // The base its router reads, which the server writes into admin's page and into no other.
    await expect(page.locator('meta[name="billcycle-admin-base"]')).toHaveAttribute("content", "/admin/");
  }
  // A page that is not there says so to anybody, signed in or not.
  await page.goto("/admin/nothing/here");
  await expect(page.getByRole("heading", { level: 1, name: "Page not found" })).toBeVisible();
  await expect(page.locator('meta[name="billcycle-admin-base"]')).toHaveAttribute("content", "/admin/");
  // Its ways on stay in admin: its own words, and the logo, lead to admin's front page, and so to its sign-in.
  await page.getByRole("link", { name: "Go to the home page" }).click();
  await expect(page).toHaveURL(/\/admin\/sign-in\?next=/);
  await page.goto("/admin/nothing/here");
  await page.getByRole("link", { name: "BillCycle" }).click();
  await expect(page).toHaveURL(/\/admin\/sign-in\?next=/);

  // The site's page is not admin's, even at an address that begins as admin's does.
  await page.goto("/administrators");
  await expect(page.getByRole("heading", { level: 1, name: "Page not found" })).toBeVisible();
  await expect(page.locator('meta[name="billcycle-admin-base"]')).toHaveCount(0);
});

test("the front page asks a customer to sign in, in the mode the system prefers until another is chosen", async ({
  page,
}) => {
  await page.emulateMedia({ colorScheme: "dark" });
  await page.goto("/");
  await expect(page).toHaveURL("/sign-in");
  await expect(page).toHaveTitle("Sign in · BillCycle");
  await expect(page.getByRole("heading", { level: 1, name: "Sign in" })).toBeVisible();
  await expect(page.locator("html")).toHaveAttribute("data-bs-theme", "dark");

  const foot = page.locator("footer.bc-bare-foot");
  await foot.getByRole("button", { name: "Colour: System" }).click();
  await foot.getByRole("button", { name: "Light" }).click();
  await expect(page.locator("html")).toHaveAttribute("data-bs-theme", "light");

  // The choice is applied before the first paint on the next load, by index.html's own script.
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("data-bs-theme", "light");
  await expect(foot.getByRole("button", { name: "Colour: Light" })).toBeVisible();
});

test("an address that leads nowhere says so, with a way back", async ({ page }) => {
  await page.goto("/invoices/INV-2026-9999");
  await expect(page.getByRole("heading", { level: 1, name: "Page not found" })).toBeVisible();
  await expect(page).toHaveTitle("Page not found · BillCycle");
  // The account, which for nobody signed in is its sign-in, and the sign-in itself.
  await page.getByRole("link", { name: "Go to your account" }).click();
  await expect(page).toHaveURL("/sign-in");
  await page.goto("/invoices/INV-2026-9999");
  await page.getByRole("link", { name: "Sign in" }).click();
  await expect(page).toHaveURL("/sign-in");

  // The logo leads to the front page as well.
  await page.goto("/invoices/INV-2026-9999");
  await page.getByRole("link", { name: "BillCycle" }).click();
  await expect(page).toHaveURL("/sign-in");
});

test("a bare page's foot says whose it is, and keeps the colour mode in one button", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("/invoices/INV-2026-9999");
  // The business's name and how to reach it, which no test gives, so which BillCycle this is instead.
  const foot = page.locator("footer.bc-bare-foot");
  await expect(foot.locator(":scope > span")).toHaveText(/^BillCycle \S+$/);

  await foot.getByRole("button", { name: "Colour: System" }).click();
  await foot.getByRole("button", { name: "Dark" }).click();
  await expect(page.locator("html")).toHaveAttribute("data-bs-theme", "dark");
  await expect(foot.getByRole("button", { name: "Colour: Dark" })).toBeVisible();
});

test("the skip link is the first thing a keyboard reaches, and goes to the page", async ({ page }) => {
  await page.goto("/");
  // The front page asks who is signed in before it shows anything, so the keyboard waits for the page, as a person would.
  await expect(page.getByRole("heading", { level: 1, name: "Sign in" })).toBeVisible();
  await page.keyboard.press("Tab");
  const skip = page.getByRole("link", { name: "Skip to the content" });
  await expect(skip).toBeFocused();
  await skip.press("Enter");
  await expect(page.locator("#main")).toBeFocused();
});
