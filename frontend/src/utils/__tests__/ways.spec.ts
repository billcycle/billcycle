// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import { either, every, wayNames } from "@/utils/ways";

describe("the ways to pay, in a sentence", () => {
  it.each([
    [[], "", ""],
    [["card"], "card", "card"],
    [["card", "bank account"], "card or bank account", "card and bank account"],
    [["card", "PayPal", "bank account"], "card, PayPal or bank account", "card, PayPal and bank account"],
  ])("joins %j with no comma before the last", (ways, any, all) => {
    expect(either(ways)).toBe(any);
    expect(every(ways)).toBe(all);
  });

  it("names each way a method is", () => {
    expect(wayNames(["card", "bank_account"])).toEqual(["card", "bank account"]);
    expect(wayNames(["card", "paypal", "bank_account"])).toEqual(["card", "PayPal", "bank account"]);
    expect(wayNames([])).toEqual([]);
  });
});
