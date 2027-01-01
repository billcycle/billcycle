// SPDX-License-Identifier: Apache-2.0
// The home page's answers, as tests give them: the first day, with nothing billed, and a normal day at Harbor & Pine
// Dental, Wednesday, December 9, 2026.
import type { Attention, Figures, Home } from "@/features/home/api";

const none = () => ({ total: 0, count: 0 });

// firstDay is what the home page's answer adds to the business and its setup before an invoice has gone out.
export function firstDay(): Pick<Home, "today" | "billed" | "figures" | "runs" | "attention"> {
  return {
    today: "2026-12-09",
    billed: false,
    figures: {
      outstanding: none(),
      overdue: none(),
      oldest_days: 0,
      collected: none(),
      by_month: Array<number>(12).fill(0),
      collected_by_month: Array<number>(12).fill(0),
      aging: Array.from({ length: 5 }, none),
      others: [],
      recurring: { monthly: 0, active: 0, autopay: 0, others: [] },
    },
    runs: [],
    attention: {
      overdue: [],
      more_overdue: 0,
      late_fees: [],
      more_late_fees: 0,
      not_sent: [],
      disputed: [],
      more_disputed: 0,
      lost_disputes: [],
      more_lost_disputes: 0,
      dispute_notes: [],
      more_dispute_notes: 0,
      cancelled: [],
      more_cancelled: 0,
      clearing: [],
      more_clearing: 0,
      autopay: [],
      more_autopay: 0,
    },
  };
}

// figures are a normal day's: three invoices open, two of them overdue, the oldest 45 days, billed in January, March and
// December, and collected in January, April and December, two payments in the last 30 days, all in US dollars; and
// $19,982.00 a month recurring from 37 subscriptions active, 19 of them on autopay.
export function figures(more: Partial<Figures> = {}): Figures {
  return {
    outstanding: { total: 1286250, count: 3 },
    overdue: { total: 611250, count: 2 },
    oldest_days: 45,
    collected: { total: 450000, count: 2 },
    by_month: [100000, 0, 500000, 0, 0, 0, 0, 0, 0, 0, 0, 1286250],
    collected_by_month: [100000, 0, 0, 500000, 0, 0, 0, 0, 0, 0, 0, 450000],
    aging: [{ total: 675000, count: 1 }, { total: 171250, count: 1 }, { total: 440000, count: 1 }, none(), none()],
    others: [],
    recurring: { monthly: 1998200, active: 37, autopay: 19, others: [] },
    ...more,
  };
}

// wildflower is Wildflower Florist's store hosting, which Ivy cancelled in the portal: it runs to December 31, and
// December's invoice is still to pay.
export const wildflower: Attention["cancelled"][number] = {
  subscription: {
    id: 4,
    name: "Online store hosting",
    currency: "USD",
    amount: 12500,
    every_count: 1,
    every_unit: "months",
    on_day: 1,
  },
  customer: { slug: "wildflower-florist", name: "Wildflower Florist" },
  ends_on: "2026-12-31",
  owed: { number: "INV-2026-0441", run_on: "2026-12-01" },
};

// farOverdue is Kestrel Law's invoice, 45 days overdue and reminded three times.
export const farOverdue: Attention["overdue"][number] = {
  number: "INV-2026-0042",
  customer: { slug: "kestrel-law", name: "Kestrel Law" },
  currency: "USD",
  total: 440000,
  due_on: "2026-10-25",
  days: 45,
  reminders: 3,
};

// copperlineFee is the late fee Copperline Logistics' invoice had on November 28, 22 days past its due date by now.
export const copperlineFee: Attention["late_fees"][number] = {
  number: "INV-2026-0358",
  customer: { slug: "copperline-logistics", name: "Copperline Logistics" },
  currency: "USD",
  amount: 2500,
  added_on: "2026-11-28",
  days: 22,
};

// notSent is a draft for Wren Bakery, scheduled for this morning and not sent, as the customer was archived since.
export const notSent: Attention["not_sent"][number] = {
  invoice_id: 7,
  customer: { slug: "wren-bakery", name: "Wren Bakery" },
  problem: "Wren Bakery is archived, so nothing is sent to them.",
  failed_at: "2026-12-09T13:00:00Z",
};

// disputedPayment is Driftwood Marine Supply's payment by card, which their bank disputed this morning: $220.00 toward
// an invoice and the card fee of $6.60 on top, all of it asked back.
export const disputedPayment: Attention["disputed"][number] = {
  number: "PAY-2026-0397",
  customer: { slug: "driftwood-marine-supply", name: "Driftwood Marine Supply" },
  currency: "USD",
  amount: 22660,
  provider: "stripe",
  disputed_at: "2026-12-09T14:02:00Z",
};

// lostDispute is Wren Bakery's payment by card whose dispute was lost today, all $480.00 of it gone back to their
// card.
export const lostDispute: Attention["lost_disputes"][number] = {
  number: "PAY-2026-0391",
  customer: { slug: "wren-bakery", name: "Wren Bakery" },
  currency: "USD",
  amount: 48000,
  provider: "stripe",
  lost_on: "2026-12-09",
};

// clearingPayment is $650.00 Bluebird Bakery started paying from their bank account on December 4, which their bank
// has yet to clear, as the drawing has it.
export const clearingPayment: Attention["clearing"][number] = {
  number: "PAY-2026-0412",
  customer: { slug: "bluebird-bakery", name: "Bluebird Bakery" },
  currency: "USD",
  amount: 65000,
  bank: "Ledyard Bank",
  last4: "3307",
  started_on: "2026-12-04",
};

// failingCharge is Atlas Fabrication's invoice, which autopay was declined at twice and tries again on December 9, as
// the drawing has it.
export const failingCharge: Attention["autopay"][number] = {
  number: "INV-2026-0434",
  customer: { slug: "atlas-fabrication", name: "Atlas Fabrication" },
  currency: "USD",
  amount: 125000,
  state: "retrying",
  tries: 2,
  next: "2026-12-09",
  paused: false,
};

// normalDay is the home page's answer on a normal day, with what is given set over it.
export function normalDay(more: Partial<Home> = {}): Home {
  return {
    business_name: "Harbor & Pine Dental",
    currency: "USD",
    time_zone: "America/New_York",
    setup: {
      business: true,
      payments: true,
      cards: true,
      provider: "stripe",
      live: true,
      keys: true,
      paypal: false,
      paypal_live: false,
      mail: true,
      from: "billing@harborpine.example",
      tested: true,
      team: 3,
      customers: 12,
    },
    today: "2026-12-09",
    billed: true,
    figures: figures(),
    runs: [],
    attention: {
      overdue: [farOverdue],
      more_overdue: 0,
      late_fees: [],
      more_late_fees: 0,
      not_sent: [notSent],
      disputed: [],
      more_disputed: 0,
      lost_disputes: [],
      more_lost_disputes: 0,
      dispute_notes: [],
      more_dispute_notes: 0,
      cancelled: [],
      more_cancelled: 0,
      clearing: [],
      more_clearing: 0,
      autopay: [],
      more_autopay: 0,
    },
    ...more,
  };
}
