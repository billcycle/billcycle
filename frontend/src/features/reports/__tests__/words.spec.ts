// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";
import { createApp, defineComponent, h } from "vue";

import type { Change, Fees, Span } from "@/features/reports/api";
import { useReportWords } from "@/features/reports/composables/useReportWords";
import { useWayWords } from "@/features/reports/composables/useWayWords";
import { feeWays } from "@/features/reports/feeWays";
import { i18n } from "@/i18n";

import { fees, lastYear, online, way, year } from "./reports";

// inPage is what a composable gives a page, as one that uses it has it.
function inPage<T>(use: () => T): T {
  let got: T | null = null;
  const app = createApp(
    defineComponent({
      setup() {
        got = use();
        return () => h("div");
      },
    }),
  );
  app.use(i18n);
  app.mount(document.createElement("div"));
  return got!;
}

const TODAY = "2026-12-06";
const quarter: Span = {
  name: "this-quarter",
  from: "2026-10-01",
  to: "2026-12-31",
  months: ["2026-10", "2026-11", "2026-12"],
  quarters: ["2026-Q4"],
};
const twelve: Span = {
  name: "last-12-months",
  from: "2025-07-01",
  to: "2026-06-30",
  months: ["2025-07", "2025-08", "2025-09", "2025-10", "2025-11", "2025-12"].concat(
    ["01", "02", "03", "04", "05", "06"].map((m) => `2026-${m}`),
  ),
  quarters: ["2025-Q3", "2025-Q4", "2026-Q1", "2026-Q2"],
};

describe("a report's words", () => {
  it.each<[string, Span, string, string, string]>([
    ["this year", year, "Jan 1 to Dec 6, 2026", "2026", "2026, by month · December so far"],
    ["last year", lastYear, "Jan 1 to Dec 31, 2025", "2025", "2025, by month"],
    ["this quarter", quarter, "Oct 1 to Dec 6, 2026", "Q4 2026", "Q4 2026, by month · December so far"],
    [
      "the last 12 months",
      twelve,
      "Jul 1, 2025 to Jun 30, 2026",
      "Jul 2025 to Jun 2026",
      "Jul 2025 to Jun 2026, by month",
    ],
  ])("say %s from its first day to its last, by name, and over a chart", (_, s, span, name, byMonth) => {
    const words = inPage(useReportWords);
    expect(words.span(s, TODAY)).toBe(span);
    expect(words.periodName(s)).toBe(name);
    expect(words.byMonth(s, TODAY)).toBe(byMonth);
  });

  it("say a period alone over a chart, with the month so far while it runs on", () => {
    const words = inPage(useReportWords);
    expect(words.soFar(year, TODAY)).toBe("2026 · December so far");
    expect(words.soFar(lastYear, TODAY)).toBe("2025");
  });

  it("say figures, shares, rates and days in the reader's language", () => {
    const words = inPage(useReportWords);
    expect(words.amount(-4_063, "USD")).toBe("−$40.63");
    expect(words.amount(150_000, "JPY")).toBe("¥150,000");
    expect(words.count(1234)).toBe("1,234");
    expect(words.share(1, 3)).toBe("33%");
    expect(words.share(5, 0)).toBe("0%");
    expect(words.rate(30_300, 1_000_000)).toBe("3.03%");
    expect(words.rate(1, 0)).toBe("0.00%");
    expect(words.days(12)).toBe("12.0");
    expect(words.month("2026-01")).toBe("Jan");
    expect(words.quarter("2026-Q3")).toBe("Q3 2026");
    expect(words.whole("last-12-months")).toBe("12 months");
    expect(words.when("last-12-months")).toBe("in the last 12 months");
    expect(words.tenths(3.8)).toBe("3.8%");
    expect(words.tenths(0)).toBe("0.0%");
  });

  it("say a day with its year when it is not the report's, and what happened to a subscription on it", () => {
    const words = inPage(useReportWords);
    expect(words.day("2026-01-15", TODAY)).toBe("Jan 15");
    expect(words.day("2027-01-01", TODAY)).toBe("Jan 1, 2027");
    expect(words.day("2026-01-15", "2027-03-01")).toBe("Jan 15, 2026");
    const change = (kind: Change["kind"], ends_on: string | null = null): Change => ({
      on: "2026-03-03",
      kind,
      amount: 0,
      ends_on,
      subscription: 1,
      name: "Managed IT",
      status: "active",
      customer: "Kestrel Law",
    });
    expect(words.happened(change("started"), TODAY)).toBe("Started Mar 3");
    expect(words.happened(change("paused"), TODAY)).toBe("Paused Mar 3");
    expect(words.happened(change("paused", "2027-01-01"), TODAY)).toBe("Paused Mar 3, until Jan 1, 2027");
    expect(words.happened(change("resumed"), TODAY)).toBe("Resumed Mar 3");
    expect(words.happened(change("changed"), TODAY)).toBe("Changed Mar 3");
    expect(words.happened(change("cancelled", "2026-03-31"), TODAY)).toBe("Cancelled Mar 3, ends Mar 31");
    expect(words.happened(change("ended"), TODAY)).toBe("Ended Mar 3");
  });
});

describe("the ways' words", () => {
  it("name a provider, the way through it, and a card's brand, or say them as they are when unknown", () => {
    const ways = inPage(useWayWords);
    expect(ways.provider("dev_paypal")).toBe("PayPal stand-in");
    expect(ways.provider("square")).toBe("square");
    expect(ways.through("stripe")).toBe("Through Stripe");
    expect(ways.through("")).toBe("Recorded by staff");
    expect(ways.brand("amex")).toBe("American Express");
    expect(ways.brand("elo")).toBe("elo");
    expect(ways.brand("")).toBe("Other cards");
  });

  it.each([
    ["one provider's one way", [online[1]!], "Stripe kept 0.45% on bank accounts"],
    ["two providers", online, "Stripe kept 3.03% on cards and 0.45% on bank accounts, and PayPal kept 3.69%"],
    [
      "three providers, their cards first",
      [online[2]!, way("card", "dev", { kept: 290, kept_of: 10_000 }), online[0]!],
      "Stripe stand-in kept 2.90% on cards, Stripe kept 3.03% on cards, and PayPal kept 3.69%",
    ],
    ["no provider that has said what it kept", [way("card", "stripe", { not_known: 3 }), way("check", "")], ""],
  ])("say what %s kept", (_, ways, line) => {
    expect(inPage(useWayWords).keptLine(ways)).toBe(line);
  });

  it.each([
    ["no provider", online, ""],
    [
      "one provider, each of its ways once",
      [way("card", "stripe", { disputes: 1_500 }), way("bank_account", "stripe", { disputes: 1_500 })],
      "Stripe kept $30.00 more for disputes.",
    ],
    [
      "two providers",
      [way("card", "stripe", { disputes: 1_500 }), way("paypal", "paypal", { disputes: 2_000 })],
      "Stripe kept $15.00 more for disputes, and PayPal kept $20.00 more for disputes.",
    ],
    [
      "three providers",
      [
        way("card", "stripe", { disputes: 1_500 }),
        way("card", "dev", { disputes: 1_500 }),
        way("paypal", "paypal", { disputes: 2_000 }),
      ],
      "Stripe kept $15.00 more for disputes, Stripe stand-in kept $15.00 more for disputes, and PayPal kept $20.00 more for disputes.",
    ],
    ["staff, who recorded no dispute", [way("check", "", { disputes: 1_500 })], ""],
  ])("say what %s kept for disputes", (_, ways, line) => {
    expect(inPage(useWayWords).disputesLine(ways, "USD")).toBe(line);
  });

  it("say what customers pay now on each way", () => {
    const ways = inPage(useWayWords);
    const terms: Fees["terms"] = {
      card_provider: "stripe",
      card: { on: true, percent: 2.9, fixed: 30 },
      paypal_provider: "paypal",
      paypal: true,
      paypal_fee: { on: false, percent: 3.5, fixed: 0 },
    };
    expect(ways.paysOn(way("card", "stripe"), terms, "USD")).toBe("2.9% + $0.30");
    expect(ways.paysOn(way("bank_account", "stripe"), terms, "USD")).toBe("No fee");
    expect(ways.paysOn(way("paypal", "paypal"), terms, "USD")).toBe("No fee");
    expect(ways.paysOn(way("card", "dev"), terms, "USD")).toBe("—");
    expect(ways.paysOn(way("paypal", "paypal"), { ...terms, paypal: false }, "USD")).toBe("—");
    expect(ways.paysOn(way("paypal", "dev_paypal"), terms, "USD")).toBe("—");
  });
});

describe("the ways Fees collected lists", () => {
  it("are the ways the providers take now, each though nothing came, then any other something came through", () => {
    const old = way("card", "dev", { payments: 2, amount: 20_000 });
    const listed = feeWays(fees({ ways: [old, online[2]!, online[0]!] }));
    expect(listed.map((w) => [w.method, w.provider, w.payments])).toEqual([
      ["card", "stripe", 20],
      ["bank_account", "stripe", 0],
      ["paypal", "paypal", 3],
      ["card", "dev", 2],
    ]);
  });

  it("leave PayPal to the other ways while customers are not offered it", () => {
    const r = fees();
    const listed = feeWays({ ...r, terms: { ...r.terms, paypal: false } });
    expect(listed.map((w) => [w.method, w.provider])).toEqual([
      ["card", "stripe"],
      ["bank_account", "stripe"],
      ["paypal", "paypal"],
    ]);
    expect(feeWays({ ...r, ways: [], terms: { ...r.terms, paypal: false } })).toHaveLength(2);
  });
});
