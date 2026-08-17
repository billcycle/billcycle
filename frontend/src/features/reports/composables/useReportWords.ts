// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import type { Change, Period, Span } from "@/features/reports/api";
import { calendarDay, dayAndYear, monthAndYear, monthDay, monthName } from "@/utils/dates";
import { money } from "@/utils/money";

// useReportWords says a report's figures as the tabs write them: amounts in the report's currency, counts and shares in
// the reader's language, and the period it is of, as a line ends with it ("this year"), from its first day to its last
// ("Jan 1 to Dec 6, 2026"), by name ("2026", "Q4 2026"), and as the line over a chart by month ("2026, by month ·
// December so far").
export function useReportWords() {
  const { t, locale } = useI18n();

  // amount is an amount in minor units of the report's currency: "$1,156.25", "−$40.63".
  const amount = (minor: number, currency: string): string => money(minor, currency, locale.value);

  // count is a number of things: "1,234".
  const count = (n: number): string => new Intl.NumberFormat(locale.value).format(n);

  // share is a part of a whole as a whole percentage, as the drawing rounds it: "44%"; nothing of nothing is 0%.
  const share = (part: number, whole: number): string =>
    new Intl.NumberFormat(locale.value, { style: "percent", maximumFractionDigits: 0 }).format(
      whole ? part / whole : 0,
    );

  // rate is a part of a whole to two places, as what a provider kept is said: "3.03%".
  const rate = (part: number, whole: number): string =>
    new Intl.NumberFormat(locale.value, {
      style: "percent",
      minimumFractionDigits: 2,
      maximumFractionDigits: 2,
    }).format(whole ? part / whole : 0);

  // tenths is a percentage the server worked out to the tenth, as churn is said: "3.8%", "0.0%".
  const tenths = (n: number): string =>
    new Intl.NumberFormat(locale.value, {
      style: "percent",
      minimumFractionDigits: 1,
      maximumFractionDigits: 1,
    }).format(n / 100);

  // days is how many days on average invoices took to be paid, to a tenth: "12.4".
  const days = (n: number): string =>
    new Intl.NumberFormat(locale.value, { minimumFractionDigits: 1, maximumFractionDigits: 1 }).format(n);

  // when is the period as a line ends with it: "this year", "in the last 12 months".
  const when = (p: Period): string => t(`reports.when.${p}`);

  // last is the last day a period has figures for: its last, or today while it runs on.
  const last = (s: Span, today: string): string => (s.to < today ? s.to : today);

  // span is a period from its first day to the last it has figures for: "Jan 1 to Dec 6, 2026", or with both years
  // when they differ, "Dec 1, 2025 to Nov 30, 2026".
  function span(s: Span, today: string): string {
    const to = last(s, today);
    const from = s.from.slice(0, 4) === to.slice(0, 4) ? monthDay(s.from) : dayAndYear(s.from);
    return t("reports.span", { from, to: dayAndYear(to) });
  }

  // periodName is a period by name, as a chart's label says it: a year by its number, "2026"; this quarter by its own,
  // "Q4 2026"; and the last twelve months from the first to the last, "Jan 2026 to Dec 2026".
  function periodName(s: Span): string {
    if (s.name === "this-year" || s.name === "last-year") {
      return s.from.slice(0, 4);
    }
    if (s.name === "this-quarter" && s.quarters[0]) {
      return quarter(s.quarters[0]);
    }
    const lastMonth = s.months.at(-1) ?? s.to.slice(0, 7);
    return t("reports.months", { from: monthAndYear(s.from), to: monthAndYear(`${lastMonth}-01`) });
  }

  // byMonth is the line over a chart of the period by month: "2026, by month", with the month so far while the period
  // runs on, "2026, by month · December so far".
  function byMonth(s: Span, today: string): string {
    const period = periodName(s);
    return today <= s.to ? t("reports.soFar", { period, month: monthName(today) }) : t("reports.byMonth", { period });
  }

  // soFar is the line over a chart that names its period alone: "2026 · December so far", or "2025" once it is over.
  function soFar(s: Span, today: string): string {
    const period = periodName(s);
    return today <= s.to ? t("reports.soFarAlone", { period, month: monthName(today) }) : period;
  }

  // day is a day as the pages write it, with its year when it is not the year of the report's today: "Jan 15", "Jan 1,
  // 2027".
  const day = (d: string, today: string): string => calendarDay(d, new Date(Number(today.slice(0, 4)), 6, 1));

  // happened is what happened to a subscription's monthly recurring, on the day it did, as What changed says it:
  // "Started Jan 15", "Paused Mar 3, until Jan 1, 2027", "Cancelled Dec 4, ends Dec 31".
  function happened(c: Change, today: string): string {
    const on = day(c.on, today);
    if (c.kind === "paused" && c.ends_on) {
      return t("reports.mrr.happened.pausedUntil", { day: on, until: day(c.ends_on, today) });
    }
    if (c.kind === "cancelled") {
      return t("reports.mrr.happened.cancelled", { day: on, ends: day(c.ends_on ?? c.on, today) });
    }
    return t(`reports.mrr.happened.${c.kind}`, { day: on });
  }

  // month is a month the server names (2026-01) as a table's row says it: "Jan".
  const month = (m: string): string => monthName(`${m}-01`, "short");

  // quarter is a quarter the server names (2026-Q1) as a table's row says it: "Q1 2026".
  const quarter = (q: string): string => t("reports.quarter", { n: q.slice(6), year: q.slice(0, 4) });

  // whole is what the row under a table by month or quarter calls the period it adds up: "Year", "Quarter" or "12
  // months".
  const whole = (p: Period): string => t(`reports.wholes.${p}`);

  return {
    amount,
    count,
    share,
    rate,
    tenths,
    days,
    when,
    last,
    span,
    periodName,
    byMonth,
    soFar,
    day,
    happened,
    month,
    quarter,
    whole,
  };
}
