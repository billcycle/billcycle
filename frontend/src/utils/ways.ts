// SPDX-License-Identifier: Apache-2.0
// The ways an invoice can be paid online, named in a sentence as the PDF names them.

import { t } from "@/i18n";

// joined is words as one, as the PDF joins them, with no comma before the last ("a", "a or b", "a, b or c"); last is
// the key of the words that put the last one on.
function joined(words: string[], last: "invoices.sheet.or" | "invoices.and"): string {
  return words.length < 2
    ? words.join("")
    : t(last, { first: words.slice(0, -1).join(", "), last: words[words.length - 1] });
}

// either is ways as one, any of which will do: "card, PayPal or bank account".
export const either = (ways: string[]): string => joined(ways, "invoices.sheet.or");

// every is ways as one, all of them: "card, PayPal and bank account".
export const every = (ways: string[]): string => joined(ways, "invoices.and");

// wayNames are the ways methods ("card", "paypal", "bank_account") name, as a sentence says them: "card", "PayPal",
// "bank account".
export const wayNames = (methods: string[]): string[] => methods.map((m) => t(`invoices.sheet.way.${m}`));
