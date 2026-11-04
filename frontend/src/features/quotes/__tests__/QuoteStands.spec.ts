// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { HistoryEntry } from "@/features/invoices/api";
import type { Standing } from "@/features/quotes/api";
import QuoteStands from "@/features/quotes/components/QuoteStands.vue";
import { setBusinessZone } from "@/utils/dates";

beforeEach(() => vi.setSystemTime(new Date(2026, 11, 8, 12, 0)));
afterEach(() => vi.useRealTimers());

// entry is one thing done with the quote, by Alex Rivera, at a local time on a day of 2026.
const entry = (
  action: string,
  details: Record<string, unknown> = {},
  [month, day, hour]: [number, number, number] = [11, 8, 9],
  more: Partial<HistoryEntry> = {},
): HistoryEntry => ({
  occurred_at: new Date(2026, month, day, hour, 30).toISOString(),
  actor_kind: "staff",
  actor_name: "Alex Rivera",
  action,
  details,
  ...more,
});
const dana = { actor_kind: "customer" as const, actor_name: "Dana Whitlock" };
const system = { actor_kind: "system" as const, actor_name: "BillCycle" };

const said = (entries: HistoryEntry[], status: Standing = "pending", validUntil = "2026-12-30") =>
  mount(QuoteStands, { props: { entries, status, validUntil } })
    .findAll("li")
    .map((li) => [li.text().replace(li.get(".when").text(), ""), li.get(".when").text(), li.classes().join(" ")]);

describe("where a quote stands", () => {
  it("says who wrote, sent and viewed it, the latest first, as drawn", () => {
    expect(
      said([
        entry("quotes.viewed", { version: 1 }, [11, 1, 10], dana),
        entry(
          "quotes.sent",
          { to: ["office@harborpine.example", "dana@harborpine.example", "it@harborpine.example"] },
          [10, 30, 14],
        ),
        entry("quotes.draft_made", {}, [10, 30, 13]),
      ]),
    ).toEqual([
      ["Viewed by Dana Whitlock", "Dec 1, 10:30 AM", "accent"],
      ["Sent to office@harborpine.example and 2 others by Alex Rivera", "Nov 30, 2:30 PM", ""],
      ["Written by Alex Rivera", "Nov 30, 1:30 PM", ""],
    ]);
  });

  it("says the latest send was not viewed while nobody opened it since, and how long a reminder had left", () => {
    expect(
      said(
        [
          entry("quotes.reminded", { valid_until: "2026-12-03" }, [10, 26, 8], system),
          entry(
            "quotes.extended",
            { to: ["cody@redtail.example", "ap@redtail.example"], valid_until: "2026-12-03" },
            [10, 20, 9],
          ),
          entry("quotes.viewed", {}, [10, 5, 9], dana),
          entry("quotes.sent_again", { to: ["cody@redtail.example"] }, [10, 4, 9]),
        ],
        "expired",
        "2026-12-03",
      ),
    ).toEqual([
      ["Ran out, never approved", "Dec 3", "warn"],
      ["Reminder sent: a week left", "Nov 26, 8:30 AM", ""],
      [
        "Extended to Dec 3 and sent to cody@redtail.example and 1 other by Alex Rivera; not viewed yet",
        "Nov 20, 9:30 AM",
        "",
      ],
      ["Viewed by Dana Whitlock", "Nov 5, 9:30 AM", "accent"],
      ["Sent again to cody@redtail.example by Alex Rivera", "Nov 4, 9:30 AM", ""],
    ]);
  });

  it("names who sent a reminder from the page, by the days left, and passes over what it has no words for", () => {
    expect(
      said([
        entry("quotes.reminded", { valid_until: "2026-12-11" }, [11, 8, 9]),
        entry("quotes.reminded", { valid_until: "2026-12-09" }, [11, 8, 9]),
        entry("quotes.reminded", { valid_until: "2026-12-08" }, [11, 8, 9]),
        entry("quotes.reminded", { valid_until: "2026-12-01" }, [11, 8, 9]),
        entry("quotes.reminded", {}, [11, 8, 9], system),
        entry("quotes.link_renewed", { email: "dana@harborpine.example" }, [11, 8, 9], dana),
        entry("quotes.sent", { to: "nobody" }, [11, 7, 9]),
      ]).map(([words]) => words),
    ).toEqual([
      "Reminder sent by Alex Rivera: 3 days left",
      "Reminder sent by Alex Rivera: a day left",
      "Reminder sent by Alex Rivera: its last day",
      "Reminder sent by Alex Rivera: its last day",
      "Reminder sent: ",
      "Sent to  by Alex Rivera; not viewed yet",
    ]);
  });

  it("counts what a reminder had left from the day it went where the business is, wherever the browser is", () => {
    vi.setSystemTime(new Date("2026-12-12T12:00:00Z"));
    const reminded = [
      entry("quotes.reminded", { valid_until: "2026-12-16" }, undefined, {
        ...system,
        occurred_at: "2026-12-08T20:00:00Z",
      }),
    ];
    setBusinessZone("Pacific/Auckland");
    expect(said(reminded)).toEqual([["Reminder sent: a week left", "Dec 9, 9:00 AM", ""]]);
    setBusinessZone("America/New_York");
    expect(said(reminded)).toEqual([["Reminder sent: 8 days left", "Dec 8, 3:00 PM", ""]]);
  });
});
