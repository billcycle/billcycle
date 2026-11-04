// SPDX-License-Identifier: Apache-2.0
import type { Page } from "@playwright/test";

// openSignInLink opens a sign-in link emailed to somebody, on a page of their browser, and presses Sign in, as they
// would where the link was not asked for: the page it opens says whom it is for, and waits. One asked for on the
// sign-in page of the same browser signs in by itself (e2e/portal.spec.ts has both).
export async function openSignInLink(page: Page, link: string): Promise<void> {
  await page.goto(link);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
}
