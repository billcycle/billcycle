// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import type { Cancelled, Status, SubscriptionPage, Tab, Unit } from "@/features/subscriptions/api";
import { monthName } from "@/utils/dates";
import { money } from "@/utils/money";

// Schedule is how often a subscription runs, as each of the API's answers has it.
export interface Schedule {
  every_count: number;
  every_unit: Unit;
  on_day: number;
}

// The badge's tone for each status, as the drawing colours them: green while it runs, blue until its first run, amber
// while paused or cancelled, and muted once ended.
const TONES: Record<Tab, "ok" | "accent" | "warn" | undefined> = {
  active: "ok",
  scheduled: "accent",
  paused: "warn",
  cancelled: "warn",
  ended: undefined,
};

// standing is where a subscription stands as its badge says it: cancelled while its customer's cancellation runs to its
// day, which its status, active, does not say; otherwise its status.
export function standing(s: { status: Status; cancelled: Pick<Cancelled, "ends_on"> | null }): Tab {
  return s.cancelled && s.status !== "ended" ? "cancelled" : s.status;
}

// owedMonth is the month whose invoice a cancelled subscription leaves owed, by the run that made it, as "December's
// invoice" names it; or "" when that invoice is not among those its page lists.
export function owedMonth(page: SubscriptionPage): string {
  const number = page.owed?.number;
  const made = number ? page.invoices.find((i) => i.number === number) : undefined;
  return made ? monthName(made.run_on) : "";
}

// useSubscriptionWords says a subscription in the drawing's words: where it stands; how often it runs ("Every month, on
// the 1st", "Every quarter, on the 15th", "Every 2 weeks"), and as the portal says it after an amount ("every month, on
// the 1st"); what an amount is billed for ("a month", "a quarter", "every 2 weeks"); and how often, as the Details card
// says it ("Month, on the 1st"). Every three months is a quarter, as the drawing names it. The day of the month is said
// only for a schedule in months or years, which runs on it.
export function useSubscriptionWords() {
  const { t, locale } = useI18n();

  const status = (s: Tab): string => t(`subscriptions.statuses.${s}`);
  const tone = (s: Tab): "ok" | "accent" | "warn" | undefined => TONES[s];

  // ordinal is a day of the month as the language counts it: "1st", "22nd", "31st".
  const ordinal = (n: number): string =>
    t(`subscriptions.ordinal.${new Intl.PluralRules(locale.value, { type: "ordinal" }).select(n)}`, { n });

  const quarter = (s: Schedule): boolean => s.every_unit === "months" && s.every_count === 3;
  const onDay = (s: Schedule): boolean => (s.every_unit === "months" || s.every_unit === "years") && s.on_day > 0;
  const onThe = (s: Schedule, words: string): string =>
    onDay(s) ? t("subscriptions.onThe", { every: words, day: ordinal(s.on_day) }) : words;

  const every = (s: Schedule): string =>
    onThe(
      s,
      quarter(s)
        ? t("subscriptions.every.quarter")
        : t(`subscriptions.every.${s.every_unit}`, { n: s.every_count }, s.every_count),
    );

  const everyAfter = (s: Schedule): string =>
    onThe(
      s,
      quarter(s)
        ? t("subscriptions.everyAfter.quarter")
        : t(`subscriptions.everyAfter.${s.every_unit}`, { n: s.every_count }, s.every_count),
    );

  const per = (s: Schedule): string =>
    quarter(s)
      ? t("subscriptions.per.quarter")
      : t(`subscriptions.per.${s.every_unit}`, { n: s.every_count }, s.every_count);

  // detailsEvery is how often, as the Details card says it: a month, a quarter or a year by its name alone, and any
  // other schedule as the list says it.
  function detailsEvery(s: Schedule): string {
    if (quarter(s)) {
      return onThe(s, t("subscriptions.detailsEvery.quarter"));
    }
    if (s.every_count === 1 && (s.every_unit === "months" || s.every_unit === "years")) {
      return onThe(s, t(`subscriptions.detailsEvery.${s.every_unit === "months" ? "month" : "year"}`));
    }
    return every(s);
  }

  // amountPer is an amount with what it is billed for: "$950.00 a month".
  const amountPer = (minor: number, currency: string, s: Schedule): string =>
    t("subscriptions.amountPer", { amount: money(minor, currency, locale.value), per: per(s) });

  const amount = (minor: number, currency: string): string => money(minor, currency, locale.value);

  // period is what one period of the schedule is called, as a cancellation runs to the end of one: "month", "quarter"
  // or "year", and "period" for any other.
  function period(s: Schedule): string {
    if (s.every_count === 1 && (s.every_unit === "months" || s.every_unit === "years")) {
      return t(`subscriptions.period.${s.every_unit === "months" ? "month" : "year"}`);
    }
    return quarter(s) ? t("subscriptions.period.quarter") : t("subscriptions.period.other");
  }

  return { status, tone, ordinal, every, everyAfter, per, detailsEvery, amountPer, amount, period };
}
