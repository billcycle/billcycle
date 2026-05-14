// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import type { LateFeeRule } from "@/features/invoices/api";
import { useInvoiceWords } from "@/features/invoices/composables/useInvoiceWords";
import { useTaxWords } from "@/features/taxes/composables/useTaxWords";

// useLateFeeWords says the late fee's rule as an invoice's terms state it and as the pages that name it say it, in the
// words the PDF prints the terms in, so that the sentence the editor shows in the terms box is the one the invoice
// prints once it is sent: "A late fee of 1.5% a month, at least $25.00, is added from 14 days after the due date." A
// rule of no percent is a fixed fee, said as its smallest; one of no smallest fee says none. "A month" is a rule of
// every 30 days, near enough to say so; a rule of one fee at most adds it once, which is the fee alone.
export function useLateFeeWords() {
  const { t } = useI18n();
  const words = useInvoiceWords();
  const tax = useTaxWords();

  // fee is what each fee is: the percent, or the smallest fee for a rule of no percent.
  const fee = (r: LateFeeRule, currency: string): string =>
    r.percent === 0 ? words.amount(r.smallest, currency) : tax.percent(String(r.percent));

  // every is the fee with how often the rule adds it: "1.5% a month", "1.5% every 14 days", "1.5% every day".
  function every(r: LateFeeRule, currency: string): string {
    const f = fee(r, currency);
    if (r.most === 1) {
      return f;
    }
    return r.every === 30
      ? t("lateFeeRule.month", { fee: f })
      : t("lateFeeRule.every", { fee: f, n: r.every }, r.every);
  }

  // least is whether the rule says its smallest fee beside its percent.
  const least = (r: LateFeeRule): boolean => r.percent > 0 && r.smallest > 0;

  // rule is how much the fee is and how often, as a page names it: "1.5% a month, at least $25.00".
  const rule = (r: LateFeeRule, currency: string): string =>
    least(r)
      ? t("lateFeeRule.least", { rule: every(r, currency), least: words.amount(r.smallest, currency) })
      : every(r, currency);

  // after is when the first fee comes: "14 days".
  const after = (r: LateFeeRule): string => t("lateFeeRule.days", { n: r.after }, r.after);

  // most is how many fees an invoice takes at most: "at most 3 times", or "once".
  const most = (r: LateFeeRule): string => t("lateFeeRule.most", { n: r.most }, r.most);

  // sentence is the rule as an invoice's terms state it, after when payment is due.
  const sentence = (r: LateFeeRule, currency: string): string =>
    least(r)
      ? t("lateFeeRule.termsLeast", {
          rule: every(r, currency),
          least: words.amount(r.smallest, currency),
          after: after(r),
        })
      : t("lateFeeRule.terms", { rule: every(r, currency), after: after(r) });

  return { rule, after, most, sentence };
}
