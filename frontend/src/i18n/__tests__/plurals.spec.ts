// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import { i18n } from "@/i18n";
import { pluralRules } from "@/i18n/plurals";

// Each language's forms as its words write them, "none" first where a word has one, by the numbers that take them.
const asOne = {
  "one | many": { one: [0, 1, 1.5], many: [2, 5, 21] },
  "none | one | many": { none: [0], one: [1, 1.5], many: [2] },
};
const single = { "none | any": { none: [0], any: [1, 1.5, 2, 21] } };
const few = [2, 3, 4, 22, 34, 102, 1.5];
const many = [5, 11, 12, 13, 14, 20, 21, 25, 100, 112];
const forms: Record<string, Record<string, Record<string, number[]>>> = {
  fr: asOne,
  "pt-BR": asOne,
  pl: {
    "one | few | many": { one: [1], few, many: [0, ...many] },
    "none | one | few | many": { none: [0], one: [1], few, many },
  },
  ko: single,
  ja: single,
  "zh-CN": single,
};

describe.each(Object.entries(forms))("a number of things in %s", (language, words) => {
  it.each(Object.entries(words))('takes the form of "%s" that is said with it', (text, numbers) => {
    const names = text.split(" | ");
    for (const [form, taking] of Object.entries(numbers)) {
      for (const n of taking) {
        expect(names[pluralRules[language]!(n, names.length)], `${n}`).toBe(form);
      }
    }
  });
});

it("is counted so by the translator", () => {
  i18n.global.mergeLocaleMessage("pl", { test: { invoices: "{n} faktura | {n} faktury | {n} faktur" } });
  const said = (n: number): string => i18n.global.t("test.invoices", n, { locale: "pl" });
  expect([said(1), said(22), said(25)]).toEqual(["1 faktura", "22 faktury", "25 faktur"]);
});
