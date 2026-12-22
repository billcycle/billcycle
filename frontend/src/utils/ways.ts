// SPDX-License-Identifier: Apache-2.0
// The ways an invoice can be paid online, named in a sentence as the PDF names them.

import { i18n, t } from "@/i18n";
import { inRow } from "@/utils/lists";

// joined is words as one, as the PDF joins them, with no comma before the last ("a", "a or b", "a, b or c"); last is
// the key of the words that put the last one on. It is said in the page's language, or in a document's.
function joined(words: string[], last: "invoices.sheet.or" | "invoices.and", locale: string): string {
  return words.length < 2
    ? words.join("")
    : t(last, { first: inRow(words.slice(0, -1), locale), last: words[words.length - 1] }, { locale });
}

// either is ways as one, any of which will do: "card, PayPal or bank account".
export const either = (ways: string[], locale = i18n.global.locale.value): string =>
  joined(ways, "invoices.sheet.or", locale);

// every is ways as one, all of them: "card, PayPal and bank account".
export const every = (ways: string[], locale = i18n.global.locale.value): string =>
  joined(ways, "invoices.and", locale);

// wayNames are the ways methods ("card", "paypal", "bank_account") name, as a sentence says them: "card", "PayPal",
// "bank account".
export const wayNames = (methods: string[]): string[] => methods.map((m) => t(`invoices.sheet.way.${m}`));
