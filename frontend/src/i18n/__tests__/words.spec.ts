// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";
import { createI18n } from "vue-i18n";

import { said } from "@/__tests__/source";
import { admin } from "@/content/locales/en/admin";
import { site } from "@/content/locales/en/site";
import { LANGUAGES, type Language } from "@/i18n/languages";
import { pluralRules } from "@/i18n/plurals";

// Every other language's words are files made from what its translators wrote, which no type holds to English's: a text
// with a name English does not give it would show the name, and one with too few forms the wrong one, or nothing. A key
// a language lacks is no fault, as it is said in English until it is translated: they are counted, for whoever runs
// this to see how far each language is.
type Words = Record<string, unknown>;
const files = import.meta.glob<Words>("@/content/locales/*/*.json", { eager: true, import: "default" });
const parts = { site: said(site), admin: said(admin) };
const languages = Object.keys(LANGUAGES).filter((language) => language !== "en") as Language[];
const wordsOf = (language: Language, part: string): Words =>
  Object.entries(files).find(([path]) => path.endsWith(`/${language}/${part}.json`))?.[1] ?? {};

// A character with a meaning of its own is written {'|'} to be said as it is.
const plain = (text: string): string => text.replaceAll(/\{'[^']*'\}/g, "");
const names = (text: string): string[] => [
  ...new Set([...plain(text).matchAll(/\{\s*(\w+)\s*\}/g)].map((name) => name[1]!)),
];
const forms = (text: string): number => plain(text).split("|").length;

// How many forms a language has for a word that English says in two, "one | many" (i18n/plurals.ts). One English says in
// three has a form for none before them in every language. A language with the one form may give a word three all the
// same, "none | one | any", where one of a thing has words of its own.
const counted: Partial<Record<Language, number>> = { pl: 3, ko: 1, ja: 1, "zh-CN": 1 };
const due = (language: Language, english: number): number =>
  english === 1 ? 1 : (counted[language] ?? 2) + english - 2;
const counts = (language: Language, given: number, english: number): boolean =>
  given === due(language, english) || (counted[language] === 1 && english > 1 && given === 3);

describe.each(languages)("the words in %s", (language) => {
  it("say what English says, with the names it gives them, in the forms the language counts in", () => {
    const wrong: string[] = [];
    const lacking: string[] = [];
    for (const [part, english] of Object.entries(parts)) {
      const theirs = said(wordsOf(language, part));
      for (const [key, text] of theirs) {
        const meant = english.get(key);
        if (meant === undefined) {
          wrong.push(`${part} ${key}: English has no such words`);
          continue;
        }
        if (names(text).sort().join() !== names(meant).sort().join()) {
          wrong.push(`${part} ${key}: names ${names(text).join() || "nothing"}, and English ${names(meant).join()}`);
        }
        if (!counts(language, forms(text), forms(meant))) {
          wrong.push(`${part} ${key}: ${forms(text)} forms, not ${due(language, forms(meant))}`);
        }
      }
      const missing = [...english.keys()].filter((key) => !theirs.has(key)).length;
      lacking.push(`${missing} of ${part}'s ${english.size}`);
    }
    console.info(`${LANGUAGES[language]} lacks ${lacking.join(" and ")}`);
    expect(wrong).toEqual([]);
  });

  it("can be put into sentences", () => {
    const wrong: string[] = [];
    for (const part of Object.keys(parts)) {
      const words = wordsOf(language, part);
      const messages = { [language]: words } as never;
      const { t } = createI18n<false>({ legacy: false, locale: language, messages, pluralRules }).global;
      for (const [key, text] of said(words)) {
        try {
          t(key, Object.fromEntries(names(text).map((name) => [name, "1"])));
        } catch (e) {
          wrong.push(`${part} ${key}: ${String(e).split("\n")[0]!}`);
        }
      }
    }
    expect(wrong).toEqual([]);
  });
});
