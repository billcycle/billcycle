// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import { cardFee } from "@/utils/fees";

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
