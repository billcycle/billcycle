// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";
import { createApp, defineComponent, h } from "vue";

import type { Cancelled, Unit } from "@/features/subscriptions/api";
import {
  owedMonth,
  standing,
  useSubscriptionWords,
  type Schedule,
} from "@/features/subscriptions/composables/useSubscriptionWords";
import { i18n } from "@/i18n";

import { issued, subscription } from "./subscriptions";

// The words, as a page that uses them has them.
function words(): ReturnType<typeof useSubscriptionWords> {
  let got: ReturnType<typeof useSubscriptionWords> | null = null;
  const app = createApp(
    defineComponent({
      setup() {
        got = useSubscriptionWords();
        return () => h("div");
      },
    }),
  );
  app.use(i18n);
  app.mount(document.createElement("div"));
  return got!;
}

const every = (count: number, unit: Unit, day = 0): Schedule => ({ every_count: count, every_unit: unit, on_day: day });

describe("a subscription's facts in words", () => {
  it("say where it stands, in the badge's tone the drawing gives it", () => {
    const w = words();
    expect([w.status("active"), w.status("scheduled"), w.status("paused"), w.status("ended")]).toEqual([
      "Active",
      "Scheduled",
      "Paused",
      "Ended",
    ]);
    expect([w.tone("active"), w.tone("scheduled"), w.tone("paused"), w.tone("ended")]).toEqual([
      "ok",
      "accent",
      "warn",
      undefined,
    ]);
    // One its customer cancelled is amber until it ends, and then ended, as any other.
    expect([w.status("cancelled"), w.tone("cancelled")]).toEqual(["Cancelled", "warn"]);
  });

  it("say one its customer cancelled stands cancelled until it ends, whatever its status says", () => {
    const x: Cancelled = { at: "2026-12-05T14:12:00Z", by: "Dana Whitlock", reason: "", ends_on: "2026-12-31" };
    expect([
      standing({ status: "active", cancelled: x }),
      standing({ status: "ended", cancelled: x }),
      standing({ status: "active", cancelled: null }),
      standing({ status: "paused", cancelled: null }),
    ]).toEqual(["cancelled", "ended", "active", "paused"]);
  });

  it("name one period of a schedule, as a cancellation runs to the end of one", () => {
    const w = words();
    expect(
      [
        every(1, "months", 1),
        every(3, "months", 1),
        every(1, "years", 1),
        every(2, "weeks"),
        every(2, "months", 1),
      ].map(w.period),
    ).toEqual(["month", "quarter", "year", "period", "period"]);
  });

  it("name the month whose invoice a cancelled one leaves owed, by the run that made it, when its page lists it", () => {
    const owed = { number: "INV-2026-0398", payable: 24_000, due_on: "2026-12-16" };
    const listed = [issued(398, "2026-12-01"), issued(377, "2026-11-01")];
    expect([
      owedMonth(subscription({ owed, invoices: listed })),
      owedMonth(subscription({ owed: { ...owed, number: "INV-2026-0377" }, invoices: listed })),
      owedMonth(subscription({ owed: { ...owed, number: "INV-2026-0100" }, invoices: listed })),
      owedMonth(subscription({ owed: null, invoices: listed })),
    ]).toEqual(["December", "November", "", ""]);
  });

  it("count the days of the month as the language does", () => {
    const w = words();
    expect([1, 2, 3, 4, 11, 12, 13, 21, 22, 23, 28, 31].map(w.ordinal)).toEqual([
      "1st",
      "2nd",
      "3rd",
      "4th",
      "11th",
      "12th",
      "13th",
      "21st",
      "22nd",
      "23rd",
      "28th",
      "31st",
    ]);
  });

  it("say how often it runs, with the day of the month for months and years, and every three months a quarter", () => {
    const w = words();
    expect(
      [
        every(1, "months", 1),
        every(2, "months", 15),
        every(3, "months", 15),
        every(1, "years", 1),
        every(2, "years", 31),
        every(1, "days"),
        every(10, "days"),
        every(1, "weeks"),
        every(2, "weeks"),
        // A month with no day kept is said without one.
        every(1, "months"),
      ].map(w.every),
    ).toEqual([
      "Every month, on the 1st",
      "Every 2 months, on the 15th",
      "Every quarter, on the 15th",
      "Every year, on the 1st",
      "Every 2 years, on the 31st",
      "Every day",
      "Every 10 days",
      "Every week",
      "Every 2 weeks",
      "Every month",
    ]);
  });

  it("say how often it runs after an amount, as the portal does, in the same way", () => {
    const w = words();
    expect(
      [every(1, "months", 1), every(3, "months", 15), every(2, "years", 31), every(1, "days"), every(2, "weeks")].map(
        w.everyAfter,
      ),
    ).toEqual([
      "every month, on the 1st",
      "every quarter, on the 15th",
      "every 2 years, on the 31st",
      "every day",
      "every 2 weeks",
    ]);
  });

  it("say what an amount is billed for, after it", () => {
    const w = words();
    expect(
      [
        every(1, "months", 1),
        every(3, "months", 1),
        every(6, "months", 1),
        every(1, "years", 1),
        every(2, "weeks"),
      ].map((s) => w.amountPer(95_000, "USD", s)),
    ).toEqual([
      "$950.00 a month",
      "$950.00 a quarter",
      "$950.00 every 6 months",
      "$950.00 a year",
      "$950.00 every 2 weeks",
    ]);
    expect([w.per(every(1, "days")), w.per(every(3, "days")), w.per(every(1, "weeks"))]).toEqual([
      "a day",
      "every 3 days",
      "a week",
    ]);
    expect(w.amount(219_600, "EUR")).toBe("€2,196.00");
  });

  it("say how often as Details does: a month, a quarter or a year by its name alone", () => {
    const w = words();
    expect(
      [
        every(1, "months", 1),
        every(3, "months", 15),
        every(1, "years", 31),
        every(2, "months", 1),
        every(2, "weeks"),
        every(2, "years", 1),
      ].map(w.detailsEvery),
    ).toEqual([
      "Month, on the 1st",
      "Quarter, on the 15th",
      "Year, on the 31st",
      "Every 2 months, on the 1st",
      "Every 2 weeks",
      "Every 2 years, on the 1st",
    ]);
  });
});
