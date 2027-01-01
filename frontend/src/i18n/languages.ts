// SPDX-License-Identifier: Apache-2.0
// The languages the interface can be read in, by the tags browsers and the server know them by (utils/languages.go),
// each by the name its own readers call it, whatever language a list of them is shown in: somebody looking for theirs
// reads no other. English comes first, and those not written in the Latin alphabet last, as a list offers them.

export const LANGUAGES = {
  en: "English",
  de: "Deutsch",
  es: "Español",
  fr: "Français",
  it: "Italiano",
  nl: "Nederlands",
  pl: "Polski",
  "pt-BR": "Português (Brasil)",
  ko: "한국어",
  ja: "日本語",
  "zh-CN": "简体中文",
} as const;

export type Language = keyof typeof LANGUAGES;

// isLanguage says whether tag is one of them.
export function isLanguage(tag: string): tag is Language {
  return Object.hasOwn(LANGUAGES, tag);
}

// languageName is a language by its own name, or by its tag when the interface does not know it, as one the server
// wrote in once.
export function languageName(tag: string): string {
  return isLanguage(tag) ? LANGUAGES[tag] : tag;
}

// languageOf is the language of a locale the interface can be in ("es" for es-MX, and "pt-BR" for pt-BR), and English
// for any other.
export function languageOf(locale: string): Language {
  if (isLanguage(locale)) {
    return locale;
  }
  const [first = ""] = locale.split("-");
  return isLanguage(first) ? first : "en";
}

// localeOf is language as it is read in country, a country's two letters or "" for one that is not known. The language
// gives the words, and the country how numbers, amounts and days are written, as Mexico writes 1,234.50 where Spain
// writes 1234,50 in the same Spanish. English is written one way everywhere, and a language that names its country
// itself as it is there. The server's is the same (utils.LocaleOf), so that a page and a PDF write alike.
export function localeOf(language: string, country = ""): string {
  return country === "" || language === "en" || language.includes("-") ? language || "en" : `${language}-${country}`;
}
