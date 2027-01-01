// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import { isLanguage, languageName, languageOf, localeOf } from "@/i18n/languages";

describe("the languages", () => {
  it.each([
    ["en", "en"],
    ["es-MX", "es"],
    ["fr-CA", "fr"],
    ["pt-BR", "pt-BR"],
    ["zh-CN", "zh-CN"],
    // Portugal's Portuguese and Taiwan's Chinese are not among them, nor is Swedish.
    ["pt-PT", "en"],
    ["zh-TW", "en"],
    ["sv", "en"],
    ["", "en"],
  ])("%s is read in %s", (locale, language) => {
    expect(languageOf(locale)).toBe(language);
  });

  it.each([
    ["es", "MX", "es-MX"],
    ["de", "", "de"],
    ["en", "GB", "en"],
    ["pt-BR", "PT", "pt-BR"],
    ["zh-CN", "SG", "zh-CN"],
    ["", "", "en"],
  ])("%s in the country %s is the locale %s", (language, country, locale) => {
    expect(localeOf(language, country)).toBe(locale);
  });

  it("are named as their own readers name them, and one that is not known by its tag", () => {
    expect([languageName("ja"), languageName("pt-BR"), languageName("sv")]).toEqual([
      "日本語",
      "Português (Brasil)",
      "sv",
    ]);
  });

  it("are not whatever else an object has a name for", () => {
    expect([isLanguage("de"), isLanguage("toString"), isLanguage("")]).toEqual([true, false, false]);
  });
});
