// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { hoursTyped } from "@/features/projects/composables/useProjectWords";
import { AGES } from "@/features/reports/ages";
import type {
  Aging,
  Answers,
  Fees,
  Methods,
  Recurring,
  Report,
  Revenue,
  Span,
  Tax,
  Time,
  Way,
} from "@/features/reports/api";
import { useReportWords } from "@/features/reports/composables/useReportWords";
import { useWayWords } from "@/features/reports/composables/useWayWords";
import { feeWays } from "@/features/reports/feeWays";
import { useSubscriptionWords } from "@/features/subscriptions/composables/useSubscriptionWords";
import { useTaxWords } from "@/features/taxes/composables/useTaxWords";
import { monthAndYear } from "@/utils/dates";

// useReportCsv is a report as the rows of its CSV: what it is of, its figures, then each of its tables with its title,
// its columns and its total row, in the tab's words. Amounts are numbers a spreadsheet adds up, in the report's
// currency's places without its sign or thousands marks ("1234.50", "-40.63"), and what was lost is below zero; hours
// are numbers of hours to the hundredth ("9.25"); days are as the server writes them (2026-11-14), and months by name
// and year ("Jan 2026"), as a year's twelve are told apart that way. A month still to come has no figures.
export function useReportCsv() {
  const { t } = useI18n();
  const words = useReportWords();
  const ways = useWayWords();
  const payments = usePaymentWords();
  const tax = useTaxWords();
  const standing = useSubscriptionWords();

  // number is an amount in minor units of currency as a spreadsheet reads it.
  function number(minor: number, currency: string): string {
    const places = new Intl.NumberFormat("en", { style: "currency", currency }).resolvedOptions().maximumFractionDigits;
    return (minor / 10 ** (places ?? 2)).toFixed(places ?? 2);
  }
  const count = (n: number): string => String(n);
  const month = (m: string): string => monthAndYear(`${m}-01`);

  // section is a table: its title, its columns, its rows and its total row, then a line left empty.
  const section = (title: string, head: string[], rows: string[][], foot?: string[]): string[][] => [
    [title],
    head,
    ...rows,
    ...(foot ? [foot] : []),
    [],
  ];

  function revenue(r: Revenue): string[][] {
    const n = (minor: number): string => number(minor, r.currency);
    const span = r.period as Span;
    return [
      [t("reports.revenue.billed"), n(r.billed.amount)],
      [t("reports.invoicesHead"), count(r.billed.count)],
      [t("reports.revenue.collected"), n(r.collected.amount)],
      [t("reports.methods.payments"), count(r.collected.count)],
      [t("reports.revenue.ofBilled"), words.share(r.collected.amount, r.billed.amount)],
      [t("reports.revenue.openNow"), n(r.open)],
      [t("reports.revenue.daysToPay"), r.days_to_pay === null ? "" : r.days_to_pay.toFixed(1)],
      [],
      ...section(
        t("reports.revenue.top"),
        [
          t("reports.customer"),
          t("reports.invoicesHead"),
          t("reports.revenue.billed"),
          t("reports.share"),
          t("reports.revenue.openNow"),
        ],
        r.top.map((c) => [c.name, count(c.invoices), n(c.billed), words.share(c.billed, r.billed.amount), n(c.open)]),
      ),
      ...section(
        t("reports.figures"),
        [t("reports.month"), t("reports.revenue.billed"), t("reports.revenue.collected")],
        r.months.map((m) => [month(m.month), n(m.billed), n(m.collected)]),
        [words.whole(span.name), n(r.billed.amount), n(r.collected.amount)],
      ),
    ];
  }

  function aging(r: Aging): string[][] {
    const n = (minor: number): string => number(minor, r.currency);
    const ages = AGES.map((a) => t(`reports.ages.${a}`));
    return [
      [t("reports.aging.outstanding"), n(r.outstanding.amount)],
      [t("reports.aging.overdue"), n(r.overdue.amount)],
      [],
      ...section(
        t("reports.aging.byAge"),
        [t("reports.aging.age"), t("reports.invoicesHead"), t("reports.amount"), t("reports.share")],
        r.spans.map((s, i) => [ages[i]!, count(s.count), n(s.amount), words.share(s.amount, r.outstanding.amount)]),
        [
          t("reports.total"),
          count(r.outstanding.count),
          n(r.outstanding.amount),
          words.share(r.outstanding.amount, r.outstanding.amount),
        ],
      ),
      ...section(
        t("reports.aging.overdueFirst"),
        [
          t("reports.aging.invoice"),
          t("reports.aging.title"),
          t("reports.customer"),
          t("reports.aging.due"),
          t("reports.aging.daysLate"),
          t("reports.aging.balance"),
        ],
        r.late.map((i) => [i.number, i.title, i.customer, i.due_on, count(i.days), n(i.balance)]),
        [t("reports.total"), "", "", "", "", n(r.overdue.amount)],
      ),
      ...section(
        t("reports.aging.byCustomer"),
        [t("reports.customer"), ...ages, t("reports.aging.overdue"), t("reports.total")],
        r.customers.map((c) => [c.name, ...c.spans.map(n), n(c.overdue), n(c.total)]),
        [t("reports.total"), ...r.spans.map((s) => n(s.amount)), n(r.overdue.amount), n(r.outstanding.amount)],
      ),
    ];
  }

  // provider is the provider a way came through, as Fees collected's CSV names it, or that staff recorded it.
  const provider = (w: Way): string => (w.provider ? ways.provider(w.provider) : t("reports.recordedByStaff"));

  function methods(r: Methods): string[][] {
    const n = (minor: number): string => number(minor, r.currency);
    return [
      [t("reports.methods.collected"), n(r.collected.amount)],
      [t("reports.methods.online"), n(r.online)],
      [t("reports.methods.autopay"), n(r.autopay.amount)],
      [t("reports.methods.byStaff"), n(r.by_staff)],
      [],
      ...section(
        t("reports.methods.byMethod"),
        [
          t("reports.methods.method"),
          t("reports.fees.provider"),
          t("reports.methods.payments"),
          t("reports.amount"),
          t("reports.share"),
          t("reports.methods.byAutopay"),
          t("reports.feesCollected"),
          t("reports.providersFees"),
        ],
        r.ways.map((w) => [
          payments.methodName(w.method),
          provider(w),
          count(w.payments),
          n(w.amount),
          words.share(w.amount, r.collected.amount),
          count(w.autopay),
          n(w.fees),
          n(w.kept),
        ]),
        [
          t("reports.total"),
          "",
          count(r.collected.count),
          n(r.collected.amount),
          words.share(r.collected.amount, r.collected.amount),
          count(r.ways.reduce((s, w) => s + w.autopay, 0)),
          n(r.ways.reduce((s, w) => s + w.fees, 0)),
          n(r.ways.reduce((s, w) => s + w.kept, 0)),
        ],
      ),
      ...section(
        t("reports.methods.brands"),
        [t("reports.methods.brand"), t("reports.methods.payments"), t("reports.amount")],
        r.brands.map((b) => [ways.brand(b.brand), count(b.payments), n(b.amount)]),
      ),
    ];
  }

  function taxes(r: Tax): string[][] {
    const n = (minor: number): string => number(minor, r.currency);
    const span = r.period as Span;
    const where = (x: Tax["rates"][number]): string =>
      x.kind === "state"
        ? tax.state(x.region)
        : x.kind === "local"
          ? t("reports.csv.local", { town: x.town, state: tax.state(x.region) })
          : tax.inPlace(x);
    // What a figure is called by when tax counts, as the tab says it.
    const counted = (name: string): string => t(`reports.tax.counted.${r.counts}.${name}`);
    return [
      [counted("tax"), n(r.collected)],
      [t("reports.tax.taxable"), n(r.taxable)],
      [t("reports.tax.sales"), n(r.sales)],
      [t("reports.tax.toCollect"), n(r.to_collect)],
      [],
      ...section(
        r.by === "location" ? t("reports.tax.byRegion") : t("reports.tax.byRate"),
        [
          t("reports.tax.where"),
          t("reports.tax.registration"),
          t("reports.tax.rate"),
          t("reports.invoicesHead"),
          t("reports.tax.taxableHead"),
          counted("head"),
          t("reports.tax.toCollect"),
        ],
        r.rates.map((x) => [
          where(x),
          x.registration,
          tax.percent(x.rate),
          count(x.invoices),
          n(x.taxable),
          n(x.collected),
          n(x.to_collect),
        ]),
        [t("reports.total"), "", "", count(r.invoices), n(r.taxable), n(r.collected), n(r.to_collect)],
      ),
      ...(r.reversed.length > 0
        ? section(
            t("reports.tax.reversed"),
            [
              t("reports.customer"),
              t("reports.tax.reversedTaxId"),
              t("reports.tax.reversedTax"),
              t("reports.invoicesHead"),
              t("reports.tax.reversedBilled"),
            ],
            r.reversed.map((x) => [
              x.name,
              x.tax_id,
              tax.inPlace({ kind: "reverse", region: x.region, name: x.tax }),
              count(x.invoices),
              n(x.billed),
            ]),
          )
        : []),
      ...section(
        t("reports.tax.byQuarter"),
        [
          t("reports.tax.quarter"),
          counted("invoices"),
          t("reports.tax.sales"),
          t("reports.tax.taxableHead"),
          t("reports.tax.taxHead"),
        ],
        r.quarters.map((q) => [words.quarter(q.quarter), count(q.invoices), n(q.sales), n(q.taxable), n(q.tax)]),
        [words.whole(span.name), count(r.counted), n(r.sales), n(r.taxable), n(r.collected)],
      ),
      ...section(
        t("reports.tax.exempt"),
        [t("reports.customer"), t("reports.tax.certificate"), t("reports.invoicesHead"), t("reports.revenue.billed")],
        r.exempt.map((e) => [e.name, e.certificate, count(e.invoices), n(e.billed)]),
      ),
    ];
  }

  function fees(r: Fees): string[][] {
    const n = (minor: number): string => number(minor, r.currency);
    const span = r.period as Span;
    const rows = feeWays(r);
    return [
      [t("reports.feesCollected"), n(r.fees)],
      [t("reports.fees.providersFees"), n(r.kept)],
      [t("reports.fees.notCovered"), n(r.kept - r.fees)],
      [t("reports.fees.forDisputesHead"), n(r.disputes)],
      [],
      ...section(
        t("reports.fees.byProvider"),
        [
          t("reports.fees.provider"),
          t("reports.methods.method"),
          t("reports.methods.payments"),
          t("reports.fees.customersPay"),
          t("reports.feesCollected"),
          t("reports.providersFees"),
          t("reports.fees.difference"),
        ],
        rows.map((w) => [
          ways.provider(w.provider),
          payments.methodName(w.method),
          count(w.payments),
          ways.paysOn(w, r.terms, r.currency),
          n(w.fees),
          n(w.kept),
          n(w.fees - w.kept),
        ]),
        [
          t("reports.total"),
          "",
          count(rows.reduce((s, w) => s + w.payments, 0)),
          "",
          n(r.fees),
          n(r.kept),
          n(r.fees - r.kept),
        ],
      ),
      ...section(
        t("reports.figures"),
        [t("reports.month"), t("reports.feesCollected"), t("reports.fees.providersFees")],
        r.months.map((m) => [month(m.month), n(m.fees), n(m.kept)]),
        [words.whole(span.name), n(r.fees), n(r.kept)],
      ),
    ];
  }

  function recurring(r: Recurring): string[][] {
    const n = (minor: number): string => number(minor, r.currency);
    const span = r.period as Span;
    return [
      [t("reports.mrr.monthly"), n(r.monthly)],
      [t("reports.mrr.subscriptionsHead"), count(r.subscriptions)],
      [t("reports.mrr.new", { when: words.when(span.name) }), n(r.gained.amount)],
      [t("reports.mrr.lost"), n(-r.lost.amount)],
      [t("reports.mrr.churn"), r.churn === null ? "" : words.tenths(r.churn)],
      [],
      ...section(
        t("reports.mrr.changed"),
        [
          t("reports.customer"),
          t("reports.mrr.subscription"),
          t("reports.mrr.whatHappened"),
          t("reports.mrr.eachMonth"),
          t("reports.mrr.status"),
        ],
        r.changes.map((c) => [c.customer, c.name, words.happened(c, r.today), n(c.amount), standing.status(c.status)]),
      ),
      ...section(
        t("reports.mrr.byMonth"),
        [
          t("reports.month"),
          t("reports.mrr.recurring"),
          t("reports.mrr.subscriptionsHead"),
          t("reports.mrr.newHead"),
          t("reports.mrr.lostHead"),
        ],
        r.months.map((m) => [
          month(m.month),
          m.monthly === null ? "" : n(m.monthly),
          m.subscriptions === null ? "" : count(m.subscriptions),
          n(m.gained),
          n(-m.lost),
        ]),
        [words.whole(span.name), n(r.monthly), count(r.subscriptions), n(r.gained.amount), n(-r.lost.amount)],
      ),
    ];
  }

  function time(r: Time): string[][] {
    const n = (minor: number): string => number(minor, r.currency);
    const or = (v: number | null, say: (v: number) => string): string => (v === null ? "" : say(v));
    return [
      [t("reports.time.logged"), hoursTyped(r.minutes)],
      [t("reports.time.billable"), hoursTyped(r.billable)],
      [t("reports.time.notInvoiced"), n(r.not_invoiced)],
      [t("reports.time.unbilledHours"), hoursTyped(r.unbilled)],
      [t("reports.time.fromTime"), n(r.from_time)],
      [t("reports.time.fromTimeHours"), hoursTyped(r.from_time_minutes)],
      [t("reports.time.milestones"), n(r.milestones)],
      [],
      ...section(
        t("reports.time.projects"),
        [
          t("reports.time.project"),
          t("reports.time.customer"),
          t("reports.time.loggedHead"),
          t("reports.time.budget"),
          t("reports.time.notInvoicedHead"),
          t("reports.time.invoiced"),
        ],
        r.projects.map((p) => [
          p.name,
          p.customer || t("reports.time.internal"),
          hoursTyped(p.logged),
          hoursTyped(p.budget),
          or(p.not_invoiced, n),
          or(p.invoiced, n),
        ]),
      ),
      ...section(
        t("reports.time.share"),
        [t("reports.time.person"), t("reports.time.loggedHead"), t("reports.time.billable"), t("reports.share")],
        r.people.map((p) => [
          p.name,
          hoursTyped(p.minutes),
          hoursTyped(p.billable),
          words.share(p.billable, p.minutes),
        ]),
      ),
    ];
  }

  // rows is the CSV of the report named, under a line saying what it is: the report, the line under the page's title,
  // and the currency.
  function rows<R extends Report>(report: R, answer: Answers[R], sub: string): string[][] {
    const top = [[t(`reports.names.${report}`), sub, answer.currency], []];
    switch (report) {
      case "revenue":
        return [...top, ...revenue(answer as Revenue)];
      case "aging":
        return [...top, ...aging(answer as Aging)];
      case "mrr":
        return [...top, ...recurring(answer as Recurring)];
      case "methods":
        return [...top, ...methods(answer as Methods)];
      case "tax":
        return [...top, ...taxes(answer as Tax)];
      case "fees":
        return [...top, ...fees(answer as Fees)];
      default:
        return [...top, ...time(answer as Time)];
    }
  }

  // file is the CSV's name: the report, the last day it has figures for, and the currency, "revenue-2026-12-06-usd.csv".
  const file = (report: Report, answer: Answers[Report]): string =>
    t("reports.csv.file", {
      report,
      day: answer.period ? words.last(answer.period, answer.today) : answer.today,
      currency: answer.currency.toLowerCase(),
    });

  return { rows, file, number };
}
