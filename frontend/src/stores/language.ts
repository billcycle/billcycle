// SPDX-License-Identifier: Apache-2.0
// The language the page is in, and the country its numbers and days are written for.
//
// The page starts in the one the server wrote into it (<html lang>), which is the first this browser asks for of those
// the business offers its customers, or of every one there is in admin (api/ui). Once it is known who is reading, it is
// theirs: a customer's own, in which they get their documents and emails too, or the one a member of staff chose on
// Your profile. Somebody who chooses another at the foot of the site's pages reads that one in this browser from then
// on, whoever they sign in as, and nothing else of theirs changes with it.

import { acceptHMRUpdate, defineStore } from "pinia";
import { computed, ref } from "vue";

import { app } from "@/content/app";
import { setLocale } from "@/i18n";
import { isLanguage, languageOf, localeOf } from "@/i18n/languages";

// Reader is who is reading, as far as the language goes: their language, "" for a member of staff who has chosen none,
// and the country they are in, "" for one that is not known.
export interface Reader {
  language: string;
  country: string;
}

function stored(): string {
  try {
    const value = localStorage.getItem(app.languageKey) ?? "";
    return isLanguage(value) ? value : "";
  } catch {
    // Private browsing throws on localStorage: nothing was chosen.
    return "";
  }
}

// here is the country the browser says it is read in, where it reads the language too: "AT" for German in a browser
// that asks for de-AT.
function here(language: string): string {
  for (const tag of navigator.languages) {
    const [first, ...rest] = tag.split("-");
    if (first === language) {
      return rest.find((part) => /^[A-Z]{2}$/.test(part)) ?? "";
    }
  }
  return "";
}

export const useLanguageStore = defineStore("language", () => {
  // start is what the server wrote into the page, and reader who is reading it, null while that is not known.
  const start = document.documentElement.lang || "en";
  const reader = ref<Reader | null>(null);
  // browsers is the language of start where the browser asks for it, which a list offers as the browser's own: "" when
  // it asks for none BillCycle writes in, and the page is in English for want of another, or lists none at all.
  const primary = (tag: string) => tag.split("-")[0];
  const asks = (navigator.languages ?? []).some((tag) => primary(tag) === primary(start));
  const browsers = asks ? languageOf(start) : "";
  // chosen is what somebody chose at the foot of the site's pages in this browser, "" for nothing. Admin's page has no
  // such choice (choosable), and goes by none made on the site's.
  const chosen = ref("");
  const choosable = ref(false);

  // locale is what the page is to be in.
  const locale = computed(() => {
    const language = chosen.value || reader.value?.language;
    return language ? localeOf(language, reader.value?.country || here(language)) : start;
  });
  // language is the language of it, by which a list of them marks the one in use.
  const language = computed(() => languageOf(locale.value));

  // turned is the last change of language, for the page to wait for before it is first drawn. A language whose words
  // cannot be fetched leaves the page in the one it is in.
  let turned: Promise<void> = Promise.resolve();
  function turn(): Promise<void> {
    turned = setLocale(locale.value).catch(() => undefined);
    return turned;
  }
  function settled(): Promise<void> {
    return turned;
  }

  // init starts the page in its language. site is the site's page, whose foot offers the choice.
  function init(site: boolean): Promise<void> {
    choosable.value = site;
    chosen.value = site ? stored() : "";
    return turn();
  }

  // read says who is reading, as the session is known, changes or ends (null).
  function read(by: Reader | null): void {
    reader.value = by;
    void turn();
  }

  // choose reads the site in another language in this browser from now on. "" gives the choice up, for the reader's own.
  function choose(to: string): Promise<void> {
    chosen.value = to;
    try {
      if (to === "") {
        localStorage.removeItem(app.languageKey);
      } else {
        localStorage.setItem(app.languageKey, to);
      }
    } catch {
      // Not remembered; it still applies to this page.
    }
    return turn();
  }

  return { language, locale, chosen, choosable, browsers, init, read, choose, settled };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(useLanguageStore, import.meta.hot));
}
