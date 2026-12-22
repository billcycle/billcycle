// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import { keysIn, reachedFrom, said } from "@/__tests__/source";
import { admin } from "@/content/locales/en/admin";
import { site } from "@/content/locales/en/site";

// The words are in two parts, so that a customer's page carries none of admin's: the site's (site.ts), which admin's
// page has too, and those admin's page alone says (admin.ts). A word of admin's on the site's page would show its key
// there, and only there: every other test has the words of both.
const customers = said(site);
const admins = said(admin);

describe("the words of the site's page", () => {
  const page = reachedFrom("main.ts");

  it("are looked for in every file it carries, the pages it loads when they are visited among them", () => {
    const files = page.map(({ file }) => file);
    expect(files).toEqual(
      expect.arrayContaining(["App.vue", "router/routes.ts", "features/portal-pay/components/StripeField.vue"]),
    );
    expect(files).not.toContain("router/adminRoutes.ts");
  });

  it("are among the customers', whether their keys are written whole or put together", () => {
    const missing = page.flatMap(({ file, text }) => {
      const { whole, built } = keysIn(text);
      return [
        ...whole.filter((key) => admins.has(key)),
        ...[...admins.keys()].filter((key) => built.some((shape) => shape.test(key))),
      ].map((key) => `${key}, in ${file}`);
    });
    expect(missing).toEqual([]);
  });

  it("are not said over again among admin's", () => {
    expect([...admins.keys()].filter((key) => customers.has(key))).toEqual([]);
  });
});
