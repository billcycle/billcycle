// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import { cardFee, feeTerms } from "@/utils/fees";

// The same cases as the server's, which works the fee out the same way (services/payments/online_test.go).
describe("cardFee", () => {
  it.each([
    ["3% of the drawing's two invoices", 3, 0, 429480, 12884],
    ["a percent and a fixed part", 2.9, 30, 10000, 320],
    ["a half goes up", 3, 0, 50, 2],
    ["less than a half goes down", 2.5, 0, 10, 0],
    ["a fixed part alone", 0, 50, 10000, 50],
    ["a percent a float cannot hold exactly", 2.95, 0, 100000, 2950],
    ["nothing paid costs nothing", 3, 30, 0, 0],
    ["no fee", 0, 0, 10000, 0],
  ])("%s", (_, percent, fixed, amount, want) => {
    expect(cardFee(percent, fixed, amount)).toBe(want);
  });
});

// The terms as a page names them: a percent alone, a percent and a fixed amount, or a fixed amount alone, in the
// payment's currency.
describe("feeTerms", () => {
  it.each([
    ["a percent alone", 3, 0, "USD", "3%"],
    ["a percent to two places", 2.95, 0, "USD", "2.95%"],
    ["a percent and a fixed amount", 2.9, 30, "USD", "2.9% + $0.30"],
    ["a fixed amount alone", 0, 50, "USD", "$0.50"],
    ["in another currency", 2.9, 30, "EUR", "2.9% + €0.30"],
  ])("%s", (_, percent, fixed, currency, want) => {
    expect(feeTerms(percent, fixed, currency, "en-US")).toBe(want);
  });
});
