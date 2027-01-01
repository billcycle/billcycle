// SPDX-License-Identifier: Apache-2.0
// The facts about the application that more than one file needs, written down once. Files in content/ import nothing,
// because the build and the scripts read them before Vite's @ alias exists.

export const app = {
  // Always BillCycle, one word with a capital B and C. It is the product's name and is never translated.
  name: "BillCycle",
  // The key the colour mode is kept under in the browser. The inline script in each page (index.html and admin.html)
  // reads the same one before the first paint.
  themeKey: "billcycle-theme",
  // The key the language somebody chose at the foot of the site's pages is kept under in the browser.
  languageKey: "billcycle-language",
  // The key admin's search box keeps what was opened lately under in the browser, followed by the staff member's ID, so
  // that two people sharing a browser each have their own.
  openedKey: "billcycle-opened",
  // The key the customers' sign-in page keeps the address it last asked for a link to under in the browser, for the page
  // the link opens to tell that it was asked for there (features/portal-signin/asked.ts).
  linkAskedKey: "billcycle-link-asked",
  // The fewest characters any password may have (services/password, MinLength), which a customer's and the first
  // Admin's are held to: a page counts them as they are typed, and says the rule. Staff's follow Settings › Staff
  // sign-in, as the session says it (stores/adminSession, rules).
  minPasswordLength: 12,
} as const;
