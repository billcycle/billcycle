// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import {
  currencyPlaces,
  currencySymbol,
  money,
  moneyChange,
  moneyNumber,
  moneyShort,
  moneyTyped,
  moneyWhole,
  parseMoney,
} from "@/utils/money";

// A French amount is spaced with narrow no-break spaces, which are compared as plain ones.
const plain = (s: string): string => s.replace(/[\u202f\u00a0]/g, " ");

describe("a currency's places", () => {
  it("are two, and none for the yen, as the server has them", () => {
    expect(["USD", "EUR", "HUF", "TWD", "JPY", "KRW"].map(currencyPlaces)).toEqual([2, 2, 2, 2, 0, 0]);
  });
});

describe("money as the pages write it", () => {
  it.each([
    ["nothing, in dollars", 0, "USD", "en-US", "$0.00"],
    ["cents, in dollars", 123450, "USD", "en-US", "$1,234.50"],
    ["euros, to an American reader", 0, "EUR", "en-US", "€0.00"],
    ["yen, which have no minor units", 500, "JPY", "en-US", "¥500"],
    ["forints, whatever places the browser gives them", 100000, "HUF", "en-US", "HUF 1,000.00"],
    ["forints, to a German reader", 123456, "HUF", "de-DE", "1.234,56 HUF"],
    ["dollars, to a French reader", 123450, "USD", "fr-FR", "1 234,50 $US"],
    ["an amount taken off, with the minus sign", -22100, "USD", "en-US", "\u2212$221.00"],
    ["yen taken off", -500, "JPY", "en-US", "\u2212¥500"],
    ["euros taken off, to a French reader", -123450, "EUR", "fr-FR", "\u22121 234,50 €"],
  ])("writes %s", (_, minor, currency, locale, want) => {
    expect(plain(money(minor, currency, locale))).toBe(want);
  });

  it.each([
    ["dollars", "USD", "en-US", "$"],
    ["Canadian dollars, to an American reader", "CAD", "en-US", "CA$"],
    ["euros, to a French reader", "EUR", "fr-FR", "€"],
  ])("gives the sign of %s", (_, currency, locale, want) => {
    expect(currencySymbol(currency, locale)).toBe(want);
  });
});

describe("money as a change, and to the whole", () => {
  it.each([
    ["a gain, with the plus sign", 95000, "USD", "en-US", "+$950.00"],
    ["a loss, with the minus sign", -50000, "USD", "en-US", "\u2212$500.00"],
    ["no change, with no sign", 0, "USD", "en-US", "$0.00"],
    ["nothing lost, with no sign", -0, "USD", "en-US", "$0.00"],
    ["yen gained", 500, "JPY", "en-US", "+¥500"],
    ["forints gained", 100000, "HUF", "en-US", "+HUF 1,000.00"],
    ["euros lost, to a French reader", -123450, "EUR", "fr-FR", "\u22121 234,50 €"],
  ])("writes %s", (_, minor, currency, locale, want) => {
    expect(plain(moneyChange(minor, currency, locale))).toBe(want);
  });

  it.each([
    ["dollars and cents, rounded", 1965850, "USD", "en-US", "$19,659"],
    ["nothing", 0, "USD", "en-US", "$0"],
    ["yen, which have no minor units", 50000, "JPY", "en-US", "¥50,000"],
    ["forints, which have two places", 1965850, "HUF", "en-US", "HUF 19,659"],
    ["dollars taken off", -1965812, "USD", "en-US", "\u2212$19,658"],
  ])("writes %s whole", (_, minor, currency, locale, want) => {
    expect(plain(moneyWhole(minor, currency, locale))).toBe(want);
  });
});

describe("money written short, on a chart's axis", () => {
  it.each([
    ["nothing", 0, "USD", "en-US", "$0"],
    ["hundreds", 95000, "USD", "en-US", "$950"],
    ["thousands, with a small k", 200000, "USD", "en-US", "$2k"],
    ["a thousand and a quarter", 125000, "USD", "en-US", "$1.3k"],
    ["millions", 120000000, "USD", "en-US", "$1.2M"],
    ["yen, which have no minor units", 50000, "JPY", "en-US", "¥50k"],
    ["forints, which have two places", 200000, "HUF", "en-US", "HUF 2k"],
    ["Canadian dollars, to an American reader", 1950000, "CAD", "en-US", "CA$20k"],
    ["thousands taken off, with the minus sign", -200000, "USD", "en-US", "\u2212$2k"],
    ["thousands in Spanish, in its own way", 125000, "USD", "es", "1,3 mil US$"],
    ["thousands in Dutch, whose K is a capital", 125000, "USD", "nl", "US$ 1,3K"],
  ])("writes %s", (_, minor, currency, locale, want) => {
    expect(plain(moneyShort(minor, currency, locale))).toBe(want);
  });
});

describe("money in a price field", () => {
  it.each([
    ["dollars", 125000, "USD", "en-US", "1250.00"],
    ["nothing", 0, "USD", "en-US", "0.00"],
    ["yen", 500, "JPY", "en-US", "500"],
    ["forints", 100000, "HUF", "en-US", "1000.00"],
    ["euros, to a French reader", 8550, "EUR", "fr-FR", "85,50"],
  ])("shows %s to be changed", (_, minor, currency, locale, want) => {
    expect(moneyTyped(minor, currency, locale)).toBe(want);
  });

  it.each([
    ["dollars", 123450, "USD", "1234.50"],
    ["nothing", 0, "USD", "0.00"],
    ["yen", 500, "JPY", "500"],
    ["forints", 100000, "HUF", "1000.00"],
    ["an amount taken off", -4063, "USD", "-40.63"],
  ])("writes %s for a spreadsheet", (_, minor, currency, want) => {
    expect(moneyNumber(minor, currency)).toBe(want);
  });

  it.each<[string, string, string, string, number | null]>([
    ["whole dollars", "85", "USD", "en-US", 8500],
    ["dollars and cents", "85.50", "USD", "en-US", 8550],
    ["one place of cents", "85.5", "USD", "en-US", 8550],
    ["cents alone", ".29", "USD", "en-US", 29],
    ["a fraction that would round", "0.29", "USD", "en-US", 29],
    ["the sign and the thousands", " $1,250.00 ", "USD", "en-US", 125000],
    ["nothing", "0", "USD", "en-US", 0],
    ["yen", "1,200", "JPY", "en-US", 1200],
    ["forints", "1,000", "HUF", "en-US", 100000],
    ["forints with their places", "1000.50", "HUF", "en-US", 100050],
    ["euros, as a French reader types them", "1 250,50 €", "EUR", "fr-FR", 125050],
    ["more places than cents", "85.505", "USD", "en-US", null],
    ["places the yen has not", "12.5", "JPY", "en-US", null],
    ["less than nothing", "-5", "USD", "en-US", null],
    ["two decimal marks", "8.5.0", "USD", "en-US", null],
    ["words", "eighty", "USD", "en-US", null],
    ["nothing typed", "", "USD", "en-US", null],
    ["a decimal mark alone", ".", "USD", "en-US", null],
    ["more than a number can hold", "99999999999999999", "USD", "en-US", null],
  ])("reads %s", (_, typed, currency, locale, want) => {
    expect(parseMoney(typed, currency, locale)).toBe(want);
  });
});
