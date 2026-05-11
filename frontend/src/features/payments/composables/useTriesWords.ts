// SPDX-License-Identifier: Apache-2.0
// The words staff's pages say of autopay's tries at an invoice: how many times the bank declined ("twice"), what each
// try came to, and what comes after the last, as the subscriptions list, a subscription's page and the invoice's say
// them.

import { useI18n } from "vue-i18n";

import type { AutopayTry, InvoiceAutopay } from "@/features/payments/api";
import { useSubscriptionWords } from "@/features/subscriptions/composables/useSubscriptionWords";
import { calendarDay, longDay } from "@/utils/dates";

export function useTriesWords() {
  const { t, te } = useI18n();
  const { ordinal } = useSubscriptionWords();

  // How many times the bank declined: once, twice, or a number of times.
  const times = (n: number): string =>
    n === 1 ? t("autopayTries.once") : n === 2 ? t("autopayTries.twice") : t("autopayTries.times", { n });

  // What a try came to, in the bank's words for one declined, and who tried it now, which follows the bank's sentence,
  // or the words that end none of their own.
  function result(tr: AutopayTry): string {
    const sentence = tr.status === "failed" && tr.reason !== "";
    const said =
      tr.status === "failed"
        ? sentence
          ? t("autopayTries.declined", { reason: tr.reason })
          : t("autopayTries.declinedBare")
        : tr.status === "succeeded"
          ? t("autopayTries.paid")
          : t("autopayTries.working");
    if (!tr.by) {
      return said;
    }
    return t(sentence ? "autopayTries.triedBy" : "autopayTries.triedByBare", { result: said, who: tr.by });
  }

  // The latest try the bank declined, whose words the notices give.
  const lastDeclined = (a: InvoiceAutopay): AutopayTry | undefined =>
    a.tries.filter((tr) => tr.status === "failed").at(-1);

  // A try's place among them, in words while there are few ("third"), and numbered past them ("11th").
  const nth = (n: number): string => (te(`autopayTries.nth.n${n}`) ? t(`autopayTries.nth.n${n}`) : ordinal(n));

  // What becomes of the invoice after the last try, named by its place ("the fourth"), as Settings › Autopay & retries
  // says now.
  const after = (a: InvoiceAutopay): string =>
    t(a.after_last === "uncollectible" ? "autopayTries.afterUncollectible" : "autopayTries.afterKept", {
      nth: nth(a.of),
      customer: a.customer.name,
    });

  // What the list's notice says comes next: the next try, the one after, and whether the contact was asked.
  function comesNext(next: string, then: string, contact: string, asked: boolean): string {
    if (!next) {
      return t("autopayTries.noneLeft");
    }
    const day = longDay(next);
    const key = then ? (asked ? "againThenAsked" : "againThen") : asked ? "againAsked" : "again";
    return t(`autopayTries.${key}`, { next: day, then: then ? calendarDay(then) : "", contact });
  }

  return { times, result, lastDeclined, nth, after, comesNext };
}
