// SPDX-License-Identifier: Apache-2.0
import { createI18n } from "vue-i18n";

import { site } from "@/content/locales/en/site";
import { languageOf, type Language } from "@/i18n/languages";
import { pluralRules } from "@/i18n/plurals";

// The translator. Every word a person reads is looked up by its key, so that a language is a folder of words in
// content/locales and no component changes for it.
//
// English is built into the page, as what a word missing from another language is said in, and the first thing there is
// to say. Every other language is fetched when somebody reads it (setLocale). The customers' pages have the words of
// their own alone; admin's page adds admin's to them (i18n/admin.ts), in English and in every other language.
//
// The locale is a language with the country it is read in where that is known, "es-MX": the words are Spanish's, and
// numbers, amounts and days are written as Mexico writes them, by whatever takes the locale from here (utils/money.ts,
// utils/dates.ts).
//
// The instance is made here, one layer above the words and below everything else (scripts/check-structure.mjs), so
// that code with no component to ask, such as the API client's words for a server that cannot be reached, translates
// through t below. Components use vue-i18n's useI18n(), which reaches this same instance once main.ts installs it.

export type Messages = typeof site;

// Words are a language's, by their keys, as a words file nests them.
type Words = Record<string, unknown>;

export const i18n = createI18n<[Messages], string, false>({
  // Composition mode, the only one written for Vue 3.
  legacy: false,
  locale: "en",
  fallbackLocale: "en",
  // A copy, as the words given to the page after these (addWords) are written in among them.
  messages: { en: structuredClone(site) },
  pluralRules,
  // A word another language lacks is said in English without a warning: a test lists them all (i18n/__tests__). A key
  // English lacks is a mistake of ours.
  missing: (locale, key) => {
    if (locale === "en") {
      console.warn(`no words for ${key}`);
    }
  },
  fallbackWarn: false,
});

// t translates outside a component, in the language the interface is in.
export const t = i18n.global.t;

// The files of words to fetch for each language, one from each part of the interface this page has, and what is being
// fetched or has been.
const files = new Map<string, (() => Promise<Words>)[]>();
const fetched = new Map<Language, Promise<void>>();

// addWords gives the page the words of one more part of the interface: english, and the file of each other language,
// by its path (content/locales/<language>/<part>.json).
export function addWords(english: Words, others: Record<string, () => Promise<Words>>): void {
  i18n.global.mergeLocaleMessage("en", english);
  for (const [path, load] of Object.entries(others)) {
    const language = path.split("/").at(-2)!;
    files.set(language, [...(files.get(language) ?? []), load]);
  }
}

addWords({}, import.meta.glob<Words>("@/content/locales/*/site.json", { import: "default" }));

// loadWords fetches the words of a language once, so that they are there to be said: every other language than the
// page's own is said this way, as a customer's document is in admin. It fails when they cannot be fetched, and asked
// again, tries again.
export function loadWords(language: Language): Promise<void> {
  let words = fetched.get(language);
  if (!words) {
    words = Promise.all((files.get(language) ?? []).map((load) => load())).then(
      (parts) => parts.forEach((part) => i18n.global.mergeLocaleMessage(language, part)),
      (e: unknown) => {
        fetched.delete(language);
        throw e;
      },
    );
    fetched.set(language, words);
  }
  return words;
}

// asked numbers the changes of locale, so that words arriving late do not undo a newer one.
let asked = 0;

// setLocale turns the page to a locale, once its words are here. When they cannot be fetched the page stays as it is.
export async function setLocale(locale: string): Promise<void> {
  const mine = ++asked;
  await loadWords(languageOf(locale));
  if (mine === asked) {
    i18n.global.locale.value = locale;
    // What the browser goes by to read the page aloud, to break its lines and to offer to translate it.
    document.documentElement.lang = locale;
  }
}
