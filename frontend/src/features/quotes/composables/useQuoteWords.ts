// SPDX-License-Identifier: Apache-2.0
// How Quotes says what a quote comes to and where it stands, in the person's language.

import { useI18n } from "vue-i18n";

import type { Speech } from "@/composables/useDocumentLanguage";
import type { Standing, Sum } from "@/features/quotes/api";
import { money } from "@/utils/money";

export function useQuoteWords({ t, locale }: Speech = useI18n()) {
  // amount is minor units of currency as money is written: "$4,050.00".
  const amount = (minor: number, currency: string): string => money(minor, currency, locale.value);
  // amounts is what quotes come to in each currency they are in, the business's first: "$4,050.00 + €900.00".
  const amounts = (sums: Sum[]): string => sums.map((s) => amount(s.amount, s.currency)).join(" + ");
  const status = (s: Standing): string => t(`quotes.statuses.${s}`);
  // The badge's colour: the brand kit has one for pending, approved and declined; a draft and an expired quote take
  // its muted frame.
  const stamp = (s: Standing): "pending" | "approved" | "declined" | undefined =>
    s === "pending" || s === "approved" || s === "declined" ? s : undefined;

  return { amount, amounts, status, stamp };
}
