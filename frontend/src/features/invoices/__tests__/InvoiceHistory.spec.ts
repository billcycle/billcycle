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
  mount(InvoiceHistory, { props: { entries, number: "INV-2026-0004", currency: "USD" } })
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

  it("says what a payment paid of this invoice, of all it paid, and how it came, in green", () => {
    // A payment recorded towards two invoices, this one the second.
    const recorded = (more: Record<string, unknown> = {}, day = 8) =>
      entry(
        "payments.recorded",
        {
          number: "PAY-2026-0001",
          currency: "USD",
          amount: 150000,
          method: "check",
          reference: "3134",
          invoices: [
            { number: "INV-2026-0003", amount: 100000 },
            { number: "INV-2026-0004", amount: 50000 },
          ],
          ...more,
        },
        day,
      );
    expect(
      said([
        recorded(),
        recorded({ method: "transfer", reference: "" }, 7),
        recorded({ method: "other", reference: "Paid at the front desk" }, 6),
        recorded({ currency: "CAD" }, 5),
      ]),
    ).toEqual([
      ["Paid $500.00 by Check 3134", "Today, 9:30 AM", "ok"],
      ["Paid $500.00 by Bank transfer", "Yesterday, 9:30 AM", "ok"],
      ["Paid $500.00 by Paid at the front desk", "Dec 6, 9:30 AM", "ok"],
      // The share is in the payment's currency, which is the invoice's.
      ["Paid CA$500.00 by Check 3134", "Dec 5, 9:30 AM", "ok"],
    ]);
    // A payment that says no currency is in the invoice's.
    const euros = mount(InvoiceHistory, {
      props: { entries: [recorded({ currency: undefined })], number: "INV-2026-0004", currency: "EUR" },
    });
    expect(euros.get("li").text()).toContain("Paid €500.00 by Check 3134");
  });

  it("says what of a payment made online went to it, by the card it was paid with, in green", () => {
    const online = entry(
      "payments.paid_online",
      {
        number: "PAY-2026-0002",
        currency: "USD",
        amount: 50000,
        method: "card",
        card: "mastercard",
        last4: "5100",
        invoices: [{ number: "INV-2026-0004", amount: 50000 }],
      },
      8,
    );
    expect(said([online])).toEqual([["Paid $500.00 by Mastercard ••5100", "Today, 9:30 AM", "ok"]]);
  });

  it("says who charged a payment to the customer's saved card or bank account", () => {
    const charged = (action: string, how: Record<string, unknown>) =>
      entry(
        action,
        {
          number: "PAY-2026-0005",
          currency: "USD",
          amount: 50000,
          charged: true,
          invoices: [{ number: "INV-2026-0004", amount: 50000 }],
          ...how,
        },
        8,
      );
    expect(said([charged("payments.paid_online", { method: "card", card: "visa", last4: "4242" })])).toEqual([
      ["Paid $500.00 by Visa ••4242, charged by Sam Ortiz", "Today, 9:30 AM", "ok"],
    ]);
    expect(
      said([charged("payments.bank_started", { method: "bank_account", bank: "Ledyard Bank", last4: "3307" })]),
    ).toEqual([["Payment started $500.00 by Ledyard Bank ••3307, charged by Sam Ortiz", "Today, 9:30 AM", "accent"]]);
  });

  it("says in blue that a bank payment towards it started, by what it brings and the bank it comes from", () => {
    const started = entry(
      "payments.bank_started",
      {
        number: "PAY-2026-0003",
        currency: "USD",
        amount: 50000,
        method: "bank_account",
        bank: "Ledyard Bank",
        last4: "3307",
        invoices: [{ number: "INV-2026-0004", amount: 50000 }],
      },
      8,
    );
    expect(said([started])).toEqual([["Payment started $500.00 by Ledyard Bank ••3307", "Today, 9:30 AM", "accent"]]);
  });

  it("says a bank payment that cleared paid it, in green, and one the bank returned came back, in red", () => {
    const bank = (action: string, day: number) =>
      entry(
        action,
        {
          number: "PAY-2026-0003",
          currency: "USD",
          amount: 50000,
          method: "bank_account",
          bank: "Ledyard Bank",
          last4: "3307",
          invoices: [{ number: "INV-2026-0004", amount: 50000 }],
          reason: "The account had too little money in it.",
        },
        day,
      );
    expect(said([bank("payments.returned", 8), bank("payments.cleared", 7)])).toEqual([
      ["Payment of $500.00 by Ledyard Bank ••3307 returned", "Today, 9:30 AM", "danger"],
      ["Paid $500.00 by Ledyard Bank ••3307", "Yesterday, 9:30 AM", "ok"],
    ]);
  });

  it("says in green what account credit paid of it, and who applied it or that it came off as it was sent", () => {
    const credit = (how: string, day: number, amount: unknown = 30000) =>
      entry(
        "payments.credit_applied",
        {
          number: "INV-2026-0004",
          customer: "Harbor & Pine Dental",
          amount,
          currency: "USD",
          from: [{ number: "PAY-2026-0002", amount: 30000 }],
          paid: false,
          left: 2000,
          how,
        },
        day,
        how === "sent" ? { actor_kind: "system", actor_name: "BillCycle" } : {},
      );
    expect(said([credit("staff", 8), credit("sent", 7), credit("staff", 6, "30000")])).toEqual([
      ["Paid $300.00 from account credit, applied by Sam Ortiz", "Today, 9:30 AM", "ok"],
      ["Paid $300.00 from account credit as it was sent", "Yesterday, 9:30 AM", "ok"],
    ]);
    // Its words are no action of an invoice's own.
    expect(said([entry("invoices.creditApplied"), entry("invoices.creditAtSend")])).toEqual([]);
  });

  it("says in amber each late fee added, by the rule it was worked out by, and who removed one", () => {
    const fee = (action: string, day: number, more: Record<string, unknown> = {}, by: Partial<HistoryEntry> = {}) =>
      entry(
        action,
        {
          number: "INV-2026-0004",
          title: "Website care, December",
          currency: "USD",
          fee_no: 1,
          added_on: "2026-12-05",
          amount: 2500,
          tax: 0,
          fee_total: 2500,
          total: 106369,
          rate: 1500,
          smallest: 2500,
          ...more,
        },
        day,
        by,
      );
    const system = { actor_kind: "system" as const, actor_name: "BillCycle" };
    expect(
      said([
        fee("invoices.late_fee_removed", 8),
        fee("invoices.late_fee_added", 7, { amount: 3006, smallest: 0, rate: 2250 }, system),
        fee("invoices.late_fee_added", 6, { rate: 0 }, system),
        fee("invoices.late_fee_added", 5, {}, system),
        fee("invoices.late_fee_added", 4, { amount: "2500" }, system),
      ]),
    ).toEqual([
      ["Late fee of $25.00 removed by Sam Ortiz", "Today, 9:30 AM", ""],
      ["Late fee of $30.06 added (2.25%)", "Yesterday, 9:30 AM", "warn"],
      ["Late fee of $25.00 added", "Dec 6, 9:30 AM", "warn"],
      ["Late fee of $25.00 added (1.5%, at least $25.00)", "Dec 5, 9:30 AM", "warn"],
    ]);
    // A rule it cannot read is no rule: the fee alone.
    expect(said([fee("invoices.late_fee_added", 8, { rate: "1500", smallest: null }, system)])).toEqual([
      ["Late fee of $25.00 added", "Today, 9:30 AM", "warn"],
    ]);
    // Its words are no action of an invoice's own.
    expect(
      said([entry("invoices.lateFeeAdded"), entry("invoices.lateFeeRule"), entry("invoices.lateFeeRemoved")]),
    ).toEqual([]);
  });

  it("says nothing of a payment that lists no share of this invoice it can read", () => {
    const recorded = (invoices: unknown) =>
      entry("payments.recorded", { currency: "USD", method: "cash", reference: "", invoices });
    expect(
      said([
        recorded([{ number: "INV-2026-0003", amount: 100000 }]),
        recorded([{ number: "INV-2026-0004", amount: "50000" }]),
        recorded([null, "INV-2026-0004", { amount: 50000 }]),
        recorded({ number: "INV-2026-0004", amount: 50000 }),
        recorded(undefined),
        recorded([{ number: "INV-2026-0004", amount: 50000 }]),
      ]).map(([words]) => words),
    ).toEqual(["Paid $500.00 by Cash"]);
  });

  it("says in amber what a refund took off this invoice, of which payment, and nothing of one that came off others alone", () => {
    // Money given back from a payment that paid two invoices: $200.00 off this one, the rest off the other.
    const refunded = (invoices: unknown, day = 8) =>
      entry(
        "payments.refunded",
        { number: "PAY-2026-0001", currency: "USD", amount: 50000, reason: "customer_asked", note: "", invoices },
        day,
      );
    expect(
      said([
        refunded([
          { number: "INV-2026-0004", amount: 20000 },
          { number: "INV-2026-0003", amount: 30000 },
        ]),
        refunded([{ number: "INV-2026-0003", amount: 50000 }], 7),
        refunded(undefined, 6),
      ]),
    ).toEqual([["Refunded $200.00 of PAY-2026-0001", "Today, 9:30 AM", "warn"]]);
    // Its words are no action of an invoice's own.
    expect(said([entry("invoices.refund")])).toEqual([]);
  });

  it("says autopay no longer charges the invoice after a refund the entry marks as stopping it there", () => {
    // Money given back from payments towards this invoice and another: autopay stopped at both, at the other alone,
    // and at neither, as it does at no invoice it charged itself.
    const refunded = (invoices: unknown, day: number) =>
      entry(
        "payments.refunded",
        { number: "PAY-2026-0001", currency: "USD", amount: 50000, reason: "customer_asked", note: "", invoices },
        day,
      );
    expect(
      said([
        refunded(
          [
            { number: "INV-2026-0004", amount: 20000, autopay: "stopped" },
            { number: "INV-2026-0003", amount: 30000, autopay: "stopped" },
          ],
          8,
        ),
        refunded(
          [
            { number: "INV-2026-0004", amount: 10000 },
            { number: "INV-2026-0003", amount: 40000, autopay: "stopped" },
          ],
          7,
        ),
        refunded([{ number: "INV-2026-0004", amount: 5000, autopay: "charged" }], 6),
      ]).map(([words]) => words),
    ).toEqual([
      "Refunded $200.00 of PAY-2026-0001, so autopay no longer charges the invoice",
      "Refunded $100.00 of PAY-2026-0001",
      "Refunded $50.00 of PAY-2026-0001",
    ]);
  });

  it("says what a lost dispute took back, autopay stopped at it, and what its reversal paid again, in green", () => {
    // The money a payment's lost dispute took off this invoice, with autopay still to charge it and not; the loss
    // reversed, the money paying it again; and one reversed after the invoice changed, which paid it nothing.
    const stripe = { actor_kind: "system" as const, actor_name: "Stripe" };
    const lost = (invoices: unknown, day: number) =>
      entry(
        "payments.refunded",
        { number: "PAY-2026-0001", currency: "USD", amount: 50000, reason: "dispute_lost", note: "", invoices },
        day,
        stripe,
      );
    const reversed = (invoices: unknown, day: number) =>
      entry(
        "payments.dispute_reversed",
        { number: "PAY-2026-0001", currency: "USD", amount: 50000, settled: invoices !== null, invoices },
        day,
        stripe,
      );
    expect(
      said([
        reversed(null, 9),
        reversed([{ number: "INV-2026-0004", amount: 50000, paid: true }], 8),
        lost([{ number: "INV-2026-0004", amount: 50000, autopay: "stopped" }], 7),
        lost([{ number: "INV-2026-0004", amount: 20000 }], 6),
      ]).map(([words, , tone]) => [words, tone]),
    ).toEqual([
      ["PAY-2026-0001's lost dispute was reversed, and $500.00 paid it again", "ok"],
      ["Dispute lost: $500.00 of PAY-2026-0001 went back, so autopay no longer charges the invoice", "warn"],
      ["Dispute lost: $200.00 of PAY-2026-0001 went back", "warn"],
    ]);
  });

  it("says (autopay) of a payment autopay made, as drawn, and who tried it now when staff did", () => {
    const system = { actor_kind: "system" as const, actor_name: "BillCycle" };
    const visa = { method: "card", card: "visa", last4: "4242" };
    const bank = { method: "bank_account", bank: "Ledyard Bank", last4: "3307" };
    const paidBy = (action: string, how: Record<string, unknown>, charged = false) =>
      entry(
        action,
        {
          number: "PAY-2026-0007",
          currency: "USD",
          amount: 95000,
          autopay: true,
          ...(charged ? { charged: true } : {}),
          invoices: [{ number: "INV-2026-0004", amount: 95000 }],
          ...how,
        },
        1,
        charged ? {} : system,
      );
    expect(
      said([
        paidBy("payments.paid_online", visa),
        paidBy("payments.paid_online", visa, true),
        paidBy("payments.bank_started", bank),
        paidBy("payments.bank_started", bank, true),
        paidBy("payments.cleared", bank),
        paidBy("payments.returned", bank),
      ]),
    ).toEqual([
      ["Paid $950.00 by Visa ••4242 (autopay)", "Dec 1, 9:30 AM", "ok"],
      ["Paid $950.00 by Visa ••4242 (autopay), tried now by Sam Ortiz", "Dec 1, 9:30 AM", "ok"],
      ["Payment started $950.00 by Ledyard Bank ••3307 (autopay)", "Dec 1, 9:30 AM", "accent"],
      ["Payment started $950.00 by Ledyard Bank ••3307 (autopay), tried now by Sam Ortiz", "Dec 1, 9:30 AM", "accent"],
      ["Paid $950.00 by Ledyard Bank ••3307 (autopay)", "Dec 1, 9:30 AM", "ok"],
      ["Payment of $950.00 by Ledyard Bank ••3307 returned", "Dec 1, 9:30 AM", "danger"],
    ]);
  });

  it("says in red each try autopay made that the bank declined, in the bank's words, and who tried one now", () => {
    const system = { actor_kind: "system" as const, actor_name: "BillCycle" };
    const declined = (attempt: number, reason: string, more: Record<string, unknown> = {}) => ({
      number: "INV-2026-0004",
      attempt,
      method: "card",
      card: "mastercard",
      last4: "5100",
      code: "insufficient_funds",
      reason,
      ...more,
    });
    expect(
      said([
        entry("payments.autopay_declined", declined(4, "", { charged: true }), 8),
        entry("payments.autopay_declined", declined(3, "Your card has insufficient funds.", { charged: true }), 7),
        entry("payments.autopay_declined", declined(2, ""), 5, system),
        entry("payments.autopay_declined", declined(1, "Your card has insufficient funds."), 2, system),
      ]),
    ).toEqual([
      ["Autopay tried Mastercard ••5100: declined. Tried now by Sam Ortiz.", "Today, 9:30 AM", "danger"],
      [
        "Autopay tried Mastercard ••5100: declined. Your card has insufficient funds. Tried now by Sam Ortiz.",
        "Yesterday, 9:30 AM",
        "danger",
      ],
      ["Autopay tried Mastercard ••5100: declined", "Dec 5, 9:30 AM", "danger"],
      ["Autopay tried Mastercard ••5100: declined. Your card has insufficient funds.", "Dec 2, 9:30 AM", "danger"],
    ]);
  });

  // Stripe words a payment the bank wants the customer to approve for its developers, and PayPal gives no words: the
  // card says it in BillCycle's.
  it("says in BillCycle's words a try the bank, or PayPal, wanted the customer to approve", () => {
    const system = { actor_kind: "system" as const, actor_name: "BillCycle" };
    const approve = (method: string, reason: string) => ({
      number: "INV-2026-0004",
      attempt: 1,
      method,
      card: method === "card" ? "mastercard" : "",
      last4: method === "card" ? "5100" : "",
      code: "authentication_required",
      reason,
      next: "",
    });
    expect(
      said([
        entry(
          "payments.autopay_declined",
          approve(
            "card",
            "This payment requires authentication. If the customer is off session, ask them to return to your application and complete the payment.",
          ),
          8,
          system,
        ),
        entry("payments.autopay_declined", approve("paypal", ""), 7, system),
      ]),
    ).toEqual([
      [
        "Autopay tried Mastercard ••5100: declined. The bank wants the customer to approve this payment themselves.",
        "Today, 9:30 AM",
        "danger",
      ],
      [
        "Autopay tried PayPal: declined. PayPal wants the customer to approve this payment themselves.",
        "Yesterday, 9:30 AM",
        "danger",
      ],
    ]);
  });

  it("says autopay stopped after its last try, by what became of the invoice, and who asked for another method", () => {
    const system = { actor_kind: "system" as const, actor_name: "BillCycle" };
    expect(
      said([
        entry("payments.autopay_gave_up", { state: "uncollectible", paused: true }, 8, system),
        entry("payments.autopay_gave_up", { state: "kept_due", paused: false }, 8, system),
        entry("payments.autopay_asked", { method: "bank_account", to: "dana@harborpine.example" }, 7),
        entry("payments.autopay_asked", { method: "card", to: "dana@harborpine.example" }, 6),
        entry("payments.autopay_asked", { method: "paypal", to: "dana@harborpine.example" }, 5),
        entry(
          "payments.autopay_asked",
          { method: "card", code: "authentication_required", to: "dana@harborpine.example" },
          4,
        ),
      ]),
    ).toEqual([
      [
        "Autopay stopped after its last try was declined: the invoice is marked uncollectible",
        "Today, 9:30 AM",
        "danger",
      ],
      ["Autopay stopped after its last try was declined: the invoice stays due", "Today, 9:30 AM", "danger"],
      ["Sam Ortiz asked dana@harborpine.example for another bank account", "Yesterday, 9:30 AM", "accent"],
      ["Sam Ortiz asked dana@harborpine.example for a new card", "Dec 6, 9:30 AM", "accent"],
      ["Sam Ortiz asked dana@harborpine.example to update PayPal", "Dec 5, 9:30 AM", "accent"],
      ["Sam Ortiz asked dana@harborpine.example to pay it from its link", "Dec 4, 9:30 AM", "accent"],
    ]);
  });

  it("says a subscription's run issued one it made, by the subscription's name", () => {
    const system = { actor_kind: "system" as const, actor_name: "BillCycle" };
    expect(
      said([
        entry("invoices.sent", { to: ["dana@harborpine.example"] }, 1, system),
        entry("invoices.draft_made", { subscription: "Managed IT & website care", run_on: "2026-12-01" }, 1, system),
      ]),
    ).toEqual([
      ["Sent to dana@harborpine.example", "Dec 1, 9:30 AM", "accent"],
      ["Issued by its subscription, Managed IT & website care", "Dec 1, 9:30 AM", ""],
    ]);
  });

  it("says one made from a project's time, and one of a fixed price's milestone", () => {
    const system = { actor_kind: "system" as const, actor_name: "BillCycle" };
    expect(
      said([
        entry("invoices.draft_made", { project: "Fleet dashboard", milestone: "Design" }, 2, system),
        entry("invoices.draft_made", { project: "Office move", minutes: 870 }, 1),
      ]),
    ).toEqual([
      ["Created by BillCycle for the milestone Design", "Dec 2, 9:30 AM", ""],
      ["Created by Sam Ortiz from project time", "Dec 1, 9:30 AM", ""],
    ]);
  });

  it("leaves out changes to the draft, what is not about the invoice, and what it has no words for", () => {
    expect(
      said([
        entry("invoices.draft_changed"),
        entry("customers.changed"),
        entry("invoices.toMore"),
        entry("invoices.payment"),
        entry("invoices.autopay"),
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
