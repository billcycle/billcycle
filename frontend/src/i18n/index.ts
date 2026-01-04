// SPDX-License-Identifier: Apache-2.0
import { createI18n } from "vue-i18n";

import { en } from "@/content/locales/en";

// The translator. Every word a person reads is looked up by its key, so that a language is a file of words in
// content/locales and no component changes for it. English is the only one until the others are written, and it is
// what a word missing from another language falls back to.
//
// The instance is made here, one layer above the words and below everything else (scripts/check-structure.mjs), so
// that code with no component to ask, such as the API client's words for a server that cannot be reached, translates
// through t below. Components use vue-i18n's useI18n(), which reaches this same instance once main.ts installs it.

export type Messages = typeof en;

export const i18n = createI18n<[Messages], "en", false>({
  // Composition mode, the only one written for Vue 3.
  legacy: false,
  locale: "en",
  fallbackLocale: "en",
  messages: { en },
});

// t translates outside a component, in the language the interface is in.
export const t = i18n.global.t;
