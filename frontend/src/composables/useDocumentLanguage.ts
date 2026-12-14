// SPDX-License-Identifier: Apache-2.0
import { computed, type ComputedRef, type Ref, ref, watch } from "vue";
import type { ComposerTranslation } from "vue-i18n";

import { i18n, loadWords } from "@/i18n";
import { isLanguage, languageOf, localeOf, type Language } from "@/i18n/languages";

// Speech is what words are said with: a word by its key, whether there is one, and the locale numbers, amounts and days
// are written for. useI18n() is the page's, and useDocumentLanguage a document's, so that what makes words for both
// (useInvoiceWords and the like) takes either.
export interface Speech {
  t: ComposerTranslation;
  te: (key: string) => boolean;
  locale: Readonly<Ref<string>>;
}

// useDocumentLanguage says a document's words in the language it is written in, whatever language the page around it is
// in, with its numbers, amounts and days as its customer's country writes them, as its PDF has them (utils.LocaleOf). A
// member of staff who reads admin in English sees a German customer's invoice in German, as the customer does.
//
// A language the page has not needed yet is fetched when a document in it is first shown. Until its words are here, or
// when they cannot be fetched, the document is in the page's language, words and numbers alike, rather than half in
// each. One in the page's own language asks for nothing.
export function useDocumentLanguage(
  written: () => { language: string; country: string },
): Speech & { locale: ComputedRef<string> } {
  const page = i18n.global.locale;
  const here = ref(new Set<Language>());

  // wanted is the document's locale. One sent before BillCycle kept its language was written in English.
  const wanted = computed(() => {
    const { language, country } = written();
    return isLanguage(language) ? localeOf(language, country) : "en";
  });
  const locale = computed(() => {
    const language = languageOf(wanted.value);
    return language === languageOf(page.value) || here.value.has(language) ? wanted.value : page.value;
  });
  watch(
    [wanted, page],
    async ([to]) => {
      const language = languageOf(to);
      if (language !== languageOf(page.value)) {
        await loadWords(language).then(
          () => here.value.add(language),
          () => undefined,
        );
      }
    },
    { immediate: true },
  );

  // A word may be asked for with its names, with its count, with both or with neither, as the page's t takes them.
  const t = ((key: string, ...asked: (Record<string, unknown> | number)[]) => {
    const named = asked.find((a) => typeof a === "object") ?? {};
    const plural = asked.find((a) => typeof a === "number");
    return i18n.global.t(key, named, { locale: locale.value, plural });
  }) as ComposerTranslation;
  // A word the language lacks is there all the same, as it is said in English.
  const te = (key: string): boolean =>
    [locale.value, languageOf(locale.value), "en"].some((l) => i18n.global.te(key, l));

  return { t, te, locale };
}
