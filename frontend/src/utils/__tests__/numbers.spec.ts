// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import { LANGUAGES } from "@/i18n/languages";
import { currencySymbol, money, moneyTyped, parseMoney } from "@/utils/money";
import {
  decimalMark,
  numberTyped,
  percentUnits,
  plainTyped,
  readNumber,
  readPercent,
  readPlain,
  readUnits,
  readWhole,
  typedPlain,
} from "@/utils/numbers";
import { parsePercent, parseThousandths, thousandthsShown, thousandthsTyped } from "@/utils/thousandths";

// Every language the pages can be in, and countries that write numbers another way than the rest of their language.
const LOCALES = [
  ...Object.keys(LANGUAGES),
  ...["de-AT", "de-CH", "es-AR", "es-CR", "es-MX", "es-US", "fr-CA", "fr-CH", "fr-MA", "it-CH", "nl-BE", "pl-PL"],
];

describe("an amount typed", () => {
  it.each<[string, string, string, number | null]>([
    // In the reader's own way.
    ["en", "1,234.50", "USD", 123450],
    ["en", "1,234", "USD", 123400],
    ["en", "12,345,678.90", "USD", 1234567890],
    ["de", "1.234,50", "EUR", 123450],
    ["de", "1.234", "EUR", 123400],
    ["de", "250,00", "EUR", 25000],
    ["fr", "1 234,50", "EUR", 123450],
    ["fr", "1\u202f234,50\u00a0€", "EUR", 123450],
    ["pl", "1234,50 zł", "PLN", 123450],
    ["pl", "12\u00a0345,50", "PLN", 1234550],
    ["de-CH", "1'234.50", "CHF", 123450],
    ["de-CH", "1’234.50", "CHF", 123450],
    ["es-MX", "1,234.50", "MXN", 123450],
    ["es", "1.234,50", "EUR", 123450],
    // Austria parts an amount with a point and any other number with a space, and either may be typed.
    ["de-AT", "1.234", "EUR", 123400],
    ["de-AT", "1 234", "EUR", 123400],
    // In another's, which can be read only one way.
    ["en", "250,00", "USD", 25000],
    ["en", "250,5", "USD", 25050],
    ["en", "1.234,50", "USD", 123450],
    ["en", "1 234,50", "USD", 123450],
    ["en", "1.234.567", "USD", 123456700],
    ["en", ",50", "USD", 50],
    ["en", "250,", "USD", 25000],
    ["de", "250.00", "EUR", 25000],
    ["de", "250.5", "EUR", 25050],
    ["de", "1,234.50", "EUR", 123450],
    ["de", "1'234.50", "EUR", 123450],
    ["fr", "250.00", "EUR", 25000],
    ["fr", "1.234,50", "EUR", 123450],
    ["es", "250.00", "EUR", 25000],
    ["pl", "250.00", "PLN", 25000],
    ["ja", "250,00", "USD", 25000],
    // What could be read two ways is read in the reader's own, and refused where that is no amount.
    ["en", "1.234", "USD", null],
    ["fr", "1.234", "EUR", null],
    ["fr", "1,234", "EUR", null],
    ["de", "1,234", "EUR", null],
    ["de-CH", "1,234", "CHF", null],
    // A yen has no part, so a mark in one can only part its thousands.
    ["ja", "1,234", "JPY", 1234],
    ["de", "1.234", "JPY", 1234],
    ["en", "1.234", "JPY", null],
    ["en", "1,20", "JPY", null],
    // Nobody parts a number that starts with a nought, nor in any other way than in threes.
    ["en", "0,500", "USD", null],
    ["en", "1,2,3", "USD", null],
    ["en", "12,34,567", "USD", null],
    ["en", "1,2345", "USD", null],
    ["en", "12 50", "USD", null],
    ["es", "5'50", "EUR", null],
    ["en", "1,234 567", "USD", null],
    ["en", "1,234.567,89", "USD", null],
    ["en", "1,234.5.6", "USD", null],
    ["de", "1.234.56", "EUR", null],
  ])("in %s as %j, in %s, is %j in minor units", (locale, typed, currency, want) => {
    expect(parseMoney(typed, currency, locale)).toBe(want);
  });

  it.each<[string, string, string, number | null]>([
    ["with the sign as the language writes it", "fr", "250 $US", 25000],
    ["with the sign as the currency's own country does", "fr", "250 $", 25000],
    ["with a sign that has a space in it", "fr-CA", "250,00 $ US", 25000],
    ["with its code", "it", "250,00 USD", 25000],
    ["with another currency's sign", "de", "250,00 €", null],
    ["with more than the sign", "en", "$250 a month", null],
    ["below nothing", "de", "\u2212250,00", null],
    ["as a power, which is no digit", "en", "5²", null],
  ])("%s, in %s as %j, is %j", (_, locale, typed, want) => {
    expect(parseMoney(typed, "USD", locale)).toBe(want);
  });

  it.each<[string, string, string, number]>([
    ["wide digits, sign and marks", "ja", "￥１２，３４５", 12345],
    ["a wide space at the end", "ja", "１２３\u3000", 123],
    ["the keyboard's own comma", "ja", "1、234", 1234],
  ])("on a keyboard for Japanese with %s, in %s as %j, is %j yen", (_, locale, typed, want) => {
    expect(parseMoney(typed, "JPY", locale)).toBe(want);
  });

  it("with the full stop of a keyboard for Chinese has it for its decimal mark", () => {
    expect(parseMoney("12。5", "CNY", "zh-CN")).toBe(1250);
  });
});

describe("a number typed that is no amount", () => {
  it.each<[string, string, number | null]>([
    ["en", "1,250", 1_250_000],
    ["en", "1.250", 1250],
    ["en", "2,5", 2500],
    ["en", "0,500", 500],
    ["de", "2.5", 2500],
    ["de", "1.250", 1_250_000],
    ["de", "0.500", 500],
    ["fr", "1.250", 1250],
    ["fr", "1 250,125", 1_250_125],
    ["en", "1,2345", null],
  ])("to three places, in %s as %j, is %j thousandths", (locale, typed, want) => {
    expect(parseThousandths(typed, locale)).toBe(want);
  });

  it.each<[string, string, number | null]>([
    ["en", "7.5", 7.5],
    ["en", "7,5", 7.5],
    ["de", "7,5", 7.5],
    ["de", "7.5", 7.5],
    ["en", ".5", 0.5],
    ["pl", "0,3333", 0.3333],
    ["en", "1,200", 1200],
    ["de", "1.200", 1200],
    ["en", "three", null],
    ["en", "", null],
  ])("whatever places it has, in %s as %j, is %j", (locale, typed, want) => {
    expect(readNumber(typed, locale)).toBe(want);
  });

  it.each<[string, string, string | null]>([
    ["de", "6,5", "6.5"],
    ["de", "6.5", "6.5"],
    ["de", "1.250,5", "1250.5"],
    ["en", ",5", "0.5"],
    ["en", "6.", "6"],
    ["en", "007", "007"],
    ["en", "1.2345", null],
    ["en", "a tenth", null],
  ])("as the API writes one, in %s as %j, is %j", (locale, typed, want) => {
    expect(readPlain(typed, 3, locale)).toBe(want);
  });

  // A percentage is never in the thousands, so 9.975 is itself in German too. It keeps however many places it has, for
  // the server to say it has too many.
  it.each<[string, string | null]>([
    ["6.5", "6.5"],
    ["6,5", "6.5"],
    ["9.975", "9.975"],
    ["9,975", "9.975"],
    [" 6.5% ", "6.5"],
    ["6,5 %", "6.5"],
    ["6,5\u00a0%", "6.5"],
    ["６．５％", "6.5"],
    ["2.99999", "2.99999"],
    ["1.250,5", "1250.5"],
    ["%", null],
    ["5%%", null],
    ["a tenth", null],
  ])("as a percentage, typed %j, is %j in every language", (typed, want) => {
    expect(readPercent(typed)).toBe(want);
  });

  it("as a percentage is counted in thousandths of one, or whole", () => {
    expect(["12.5", "12,5 %", "9.975", "9,975", "1.2345", ""].map(parsePercent)).toEqual([
      12_500,
      12_500,
      9_975,
      9_975,
      null,
      null,
    ]);
    expect(["25", "25 %", "２５", "2.5"].map((s) => percentUnits(s, 0))).toEqual([25, 25, 25, null]);
  });

  it("in a box of a list is its digits, or stays as typed with no comma that would make two of it", () => {
    expect(["7", " 7 ", "７", "1,250", "1,5", "a week", ""].map((s) => readWhole(s, "en"))).toEqual([
      "7",
      "7",
      "7",
      "1250",
      "1.5",
      "a week",
      "",
    ]);
  });

  it("is counted whole where it has no part, on any keyboard, and refused with one", () => {
    expect(["14", "１４", "1,250", " 7 ", "0450"].map((s) => readUnits(s, 0, "en"))).toEqual([14, 14, 1250, 7, 450]);
    expect(["1.5", "", "99999999999999999", "-1"].map((s) => readUnits(s, 0, "en"))).toEqual([null, null, null, null]);
  });
});

describe("a field's number, to be changed", () => {
  it("has the reader's decimal mark and no more places than it needs", () => {
    expect(["en", "de", "fr", "de-CH", "es-MX"].map((l) => numberTyped(2.9, 2, l))).toEqual([
      "2.9",
      "2,9",
      "2,9",
      "2.9",
      "2.9",
    ]);
    expect([numberTyped(3, 2, "de"), numberTyped(12500, 2, "de"), numberTyped(1.239, 2, "en")]).toEqual([
      "3",
      "12500",
      "1.24",
    ]);
    expect(["en", "de", "pl", "ja"].map(decimalMark)).toEqual([".", ",", ",", "."]);
  });

  it("keeps every digit of one the API wrote, and shows what is no number as it is", () => {
    expect(plainTyped("9.975", "de")).toBe("9,975");
    expect(plainTyped("9.975", "en")).toBe("9.975");
    expect(plainTyped("-123456789012345678.12345678", "fr")).toBe("-123456789012345678,12345678");
    expect(["6", "", "PO-1.5", "1.2.3"].map((s) => plainTyped(s, "de"))).toEqual(["6", "", "PO-1.5", "1.2.3"]);
  });

  it("is typed the same on every keyboard", () => {
    expect(typedPlain("１．５％\u3000’")).toBe("1.5% '");
  });
});

// What a page writes, in a field or in a sentence, is read back as what it was, in every language: otherwise somebody
// who opened a window and saved it unchanged, or who copied an amount off the page, would change it.
describe.each(LOCALES)("what the pages write in %s", (locale) => {
  const AMOUNTS = [0, 1, 29, 100, 25000, 99999, 100000, 123450, 1234567, 100000000, 123456789];

  it("in a field is read back the same", () => {
    for (const currency of ["USD", "EUR", "CHF", "HUF", "JPY", "PLN", "CAD"]) {
      for (const n of AMOUNTS) {
        const typed = moneyTyped(n, currency, locale);
        expect(parseMoney(typed, currency, locale), `${typed} ${currency}`).toBe(n);
      }
    }
    for (const n of [0, 1, 125, 500, 1000, 2500, 9250, 1_000_000, 1_250_000, 1_250_125, 12_345_678]) {
      const typed = thousandthsTyped(n, locale);
      expect(parseThousandths(typed, locale), typed).toBe(n);
    }
    for (const n of [0, 0.5, 2.9, 3, 9.75, 12.25, 1250]) {
      const typed = numberTyped(n, 2, locale);
      expect(readNumber(typed, locale), typed).toBe(n);
    }
    for (const plain of ["0", "4", "6.5", "9.975", "8.875", "100", "0.125"]) {
      const typed = plainTyped(plain, locale);
      expect(readPercent(typed), typed).toBe(plain);
    }
  });

  it("with the thousands parted and the currency's sign is read as it reads", () => {
    for (const currency of ["USD", "EUR", "CHF", "HUF", "JPY", "PLN", "CAD", "BRL"]) {
      for (const n of AMOUNTS) {
        const said = money(n, currency, locale);
        expect(parseMoney(said, currency, locale), said).toBe(n);
      }
      expect(currencySymbol(currency, locale)).not.toBe("");
    }
    for (const n of [1000, 1_250_000, 12_345_000_000]) {
      const said = thousandthsShown(n, locale);
      expect(parseThousandths(said, locale), said).toBe(n);
    }
  });

  it("in English's way is never read a hundred times over, nor in German's", () => {
    for (const typed of ["250.00", "250,00", "1,234.50", "1.234,50"]) {
      expect(parseMoney(typed, "EUR", locale), typed).toBe(typed.startsWith("250") ? 25000 : 123450);
    }
  });
});
