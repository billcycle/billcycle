// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import { money } from "@/utils/money";

describe("money as the pages write it", () => {
  it.each([
    ["nothing, in dollars", 0, "USD", "en-US", "$0.00"],
    ["cents, in dollars", 123450, "USD", "en-US", "$1,234.50"],
    ["euros, to an American reader", 0, "EUR", "en-US", "€0.00"],
    ["yen, which have no minor units", 500, "JPY", "en-US", "¥500"],
    ["dollars, to a French reader", 123450, "USD", "fr-FR", "1 234,50 $US"],
  ])("writes %s", (_, minor, currency, locale, want) => {
    // A French amount is spaced with narrow no-break spaces, which are compared as plain ones.
    expect(money(minor, currency, locale).replace(/[\u202f\u00a0]/g, " ")).toBe(want);
  });
});
