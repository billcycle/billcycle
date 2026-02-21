// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { HistoryEntry } from "@/features/invoices/api";
import InvoiceHistory from "@/features/invoices/components/InvoiceHistory.vue";

beforeEach(() => vi.setSystemTime(new Date(2026, 11, 8, 12, 0)));
afterEach(() => vi.useRealTimers());

// entry is one thing that happened to the invoice, by Sam Ortiz, at a local time on a day of December 2026.
const entry = (action: string, details: Record<string, unknown> = {}, day = 8, more: Partial<HistoryEntry> = {}) => ({
  occurred_at: new Date(2026, 11, day, 9, 30).toISOString(),
  actor_kind: "staff" as const,
  actor_name: "Sam Ortiz",
  action,
  details,
  ...more,
});

const said = (entries: HistoryEntry[]) =>
  mount(InvoiceHistory, { props: { entries } })
    .findAll("li")
    .map((li) => [li.text().replace(li.get(".when").text(), ""), li.get(".when").text(), li.classes().join(" ")]);

describe("what happened to an invoice", () => {
  it("says each thing in words, with when under it, sent in blue and voided in red", () => {
    expect(
      said([
        entry("invoices.link_renewed", { email: "dana@harborpine.example" }, 8, {
          actor_kind: "customer",
          actor_name: "Dana Whitfield",
        }),
        entry("invoices.voided", { reason: "Sent twice." }, 7),
        entry("invoices.sent_again", { to: ["dana@harborpine.example"] }, 2),
        entry(
          "invoices.sent",
          { to: ["billing@harborpine.example", "dana@harborpine.example", "ap@harborpine.example"] },
          1,
        ),
      ]),
    ).toEqual([
      ["Fresh link sent to dana@harborpine.example", "Today, 9:30 AM", "accent"],
      ["Voided by Sam Ortiz: Sent twice.", "Yesterday, 9:30 AM", "danger"],
      ["Sent again to dana@harborpine.example", "Dec 2, 9:30 AM", "accent"],
      ["Sent to billing@harborpine.example and 2 others", "Dec 1, 9:30 AM", "accent"],
    ]);
  });

  it("says who scheduled one BillCycle sent later, and leaves out its sending scheduled and called off", () => {
    const system = { actor_kind: "system" as const, actor_name: "BillCycle" };
    expect(
      said([
        entry("invoices.sent", { to: ["dana@harborpine.example"], scheduled_by: "Sam Ortiz" }, 8, system),
        entry("invoices.not_sent", { problem: "Harbor & Pine Dental is archived." }, 7, system),
        entry("invoices.scheduled", { at: "2026-12-08T08:00" }, 6),
        entry("invoices.unscheduled", { at: "2026-12-07T08:00" }, 5),
      ]),
    ).toEqual([["Sent to dana@harborpine.example, as Sam Ortiz scheduled it", "Today, 9:30 AM", "accent"]]);
  });

  it("says each reminder by how long until the invoice was due or since, in amber once it was overdue", () => {
    const system = { actor_kind: "system" as const, actor_name: "BillCycle" };
    expect(
      said([
        entry("invoices.reminded", { step: "after", days: 14 }, 8, system),
        entry("invoices.reminded", { step: "after", days: 1 }, 7, system),
        entry("invoices.reminded", { step: "before", days: 1 }, 5, system),
        entry("invoices.reminded", { step: "before", days: 3 }, 3, system),
        entry("invoices.reminded", { step: "after", days: 0 }, 2, system),
        entry("invoices.reminded", { step: "before", days: "3" }, 2, system),
      ]),
    ).toEqual([
      ["Reminder sent: 14 days overdue", "Today, 9:30 AM", "warn"],
      ["Reminder sent: 1 day overdue", "Yesterday, 9:30 AM", "warn"],
      ["Reminder sent: due tomorrow", "Dec 5, 9:30 AM", ""],
      ["Reminder sent: due in 3 days", "Dec 3, 9:30 AM", ""],
    ]);
  });

  it("says who sent a reminder by hand, which alone falls on the due date itself", () => {
    const system = { actor_kind: "system" as const, actor_name: "BillCycle" };
    expect(
      said([
        entry("invoices.reminded", { step: "after", days: 3 }, 8),
        entry("invoices.reminded", { step: "after", days: 1 }, 8),
        entry("invoices.reminded", { step: "before", days: 0 }, 8),
        entry("invoices.reminded", { step: "before", days: 1 }, 8),
        entry("invoices.reminded", { step: "before", days: 5 }, 8),
        entry("invoices.reminded", { step: "before", days: 0 }, 8, system),
        entry("invoices.reminded", { step: "before", days: -1 }, 8),
      ]).map(([words, , tone]) => `${words} (${tone})`),
    ).toEqual([
      "Reminder sent by Sam Ortiz: 3 days overdue (warn)",
      "Reminder sent by Sam Ortiz: 1 day overdue (warn)",
      "Reminder sent by Sam Ortiz: due today ()",
      "Reminder sent by Sam Ortiz: due tomorrow ()",
      "Reminder sent by Sam Ortiz: due in 5 days ()",
      "Reminder sent: due today ()",
    ]);
  });

  it("leaves out changes to the draft, what is not about the invoice, and what it has no words for", () => {
    expect(
      said([
        entry("invoices.draft_changed"),
        entry("customers.changed"),
        entry("invoices.toMore"),
        entry("invoices.paid"),
        entry("invoices"),
        entry("invoices.draft_made"),
      ]),
    ).toEqual([["Created by Sam Ortiz", "Today, 9:30 AM", ""]]);
  });

  it("reads details that are not what the action records as missing", () => {
    expect(
      said([
        entry("invoices.sent", { to: "dana@harborpine.example" }),
        entry("invoices.sent", { to: [7, "dana@harborpine.example"] }),
        entry("invoices.voided", { reason: 12 }),
        entry("invoices.link_renewed", { email: null }),
      ]).map(([words]) => words),
    ).toEqual(["Sent to ", "Sent to dana@harborpine.example", "Voided by Sam Ortiz: ", "Fresh link sent to "]);
  });
});
