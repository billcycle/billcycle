// SPDX-License-Identifier: Apache-2.0
import { onTestFinished } from "vitest";

import { i18n } from "@/i18n";

// readIn has the test that calls it read the pages in locale, as the server writes the page (<html lang>), and the
// next one in English again. The words stay English's while nobody fetches the language's own, which a page with
// somebody signed in does: a test of one reads it in "en-PL", in English with numbers as Poland writes them. Of
// Germany, Unicode changes its mind: in one release English there writes money with a point, and in the next without.
export function readIn(locale: string): void {
  const was = document.documentElement.lang;
  document.documentElement.lang = locale;
  i18n.global.locale.value = locale;
  onTestFinished(() => {
    document.documentElement.lang = was;
    i18n.global.locale.value = "en";
  });
}
