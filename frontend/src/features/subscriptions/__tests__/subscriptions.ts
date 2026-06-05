// SPDX-License-Identifier: Apache-2.0
// Subscriptions for the tests of the pages that show them, as the API sends them.

import type { Issued, Listed, SubscriptionList, SubscriptionPage } from "@/features/subscriptions/api";

// The business's day in every test: the clock is held at it too.
export const TODAY = "2026-12-08";
// MADE is 10:04 AM that day where the tests run, as the server would send it, so that it reads the same in every time
// zone.
export const MADE = new Date(2026, 11, 8, 10, 4).toISOString();

// listed is Harbor & Pine Dental's website care as the list shows it, $950.00 every month on the 1st, from January,
// with no invoice issued yet, and what more says.
export function listed(id: number, more: Partial<Listed> = {}): Listed {
  return {
    id,
    status: "scheduled",
    customer: { slug: "harbor-pine-dental", name: "Harbor & Pine Dental" },
    name: "Website care",
    currency: "USD",
    every_count: 1,
    every_unit: "months",
    on_day: 1,
    next_run_on: "2027-01-01",
    ends_on: null,
    amount: 95000,
    monthly: 95000,
    send_itself: true,
    charges: null,
    cancelled: null,
    this_year: 0,
    retrying: null,
    ...more,
  };
}

// subscriptionList is a page of subscriptions as the list reads it, counted as the items are, with the figures of
// none active and the first item's run next, unless more says otherwise.
export function subscriptionList(items: Listed[], more: Partial<SubscriptionList> = {}): SubscriptionList {
  const n = (status: string) => items.filter((s) => s.status === status).length;
  return {
    items,
    total: items.length,
    limit: 50,
    offset: 0,
    counts: {
      all: items.length,
      active: n("active"),
      scheduled: n("scheduled"),
      paused: n("paused"),
      ended: n("ended"),
      cancelled: items.filter((s) => s.cancelled && s.status !== "ended").length,
      failing: items.filter((s) => s.retrying).length,
    },
    figures: {
      currency: "USD",
      monthly: 0,
      active: 0,
      others: [],
      autopay_count: 0,
      autopay_monthly: 0,
      autopay_others: [],
      next: items[0]?.next_run_on
        ? { on: items[0].next_run_on, count: 1, amounts: [{ currency: items[0].currency, amount: items[0].amount }] }
        : null,
      cancelled: 0,
      cancelled_ends: null,
      failing: 0,
      soonest: null,
    },
    today: TODAY,
    ...more,
  };
}

// subscription is Harbor & Pine Dental's website care as its page and the editor read it: scheduled to start on
// January 1, $950.00 a month on Net 15, made by Sam Ortiz, with what more says.
export function subscription(more: Partial<SubscriptionPage> = {}): SubscriptionPage {
  return {
    id: 7,
    status: "scheduled",
    customer: { slug: "harbor-pine-dental", name: "Harbor & Pine Dental" },
    name: "Website care",
    currency: "USD",
    every_count: 1,
    every_unit: "months",
    on_day: 1,
    starts_on: "2027-01-01",
    next_run_on: "2027-01-01",
    ends: "never",
    ends_on: null,
    ends_after: null,
    terms_days: 15,
    send_itself: true,
    charge_itself: false,
    charges: null,
    autopay: "off",
    note: "",
    runs: 0,
    paused_until: null,
    paused_by: "",
    cancelled: null,
    lines: [
      {
        id: 41,
        kind: "item",
        product: "",
        description: "Website care, {month} {year}",
        details: "",
        quantity: 1000,
        unit_price: 95000,
        taxable: false,
        discount_percent: 0,
        discount_amount: 0,
        amount: 95000,
        starts_on: null,
      },
    ],
    amount: 95000,
    monthly: 95000,
    next: [
      { on: "2027-01-01", due_on: "2027-01-16", amount: 95000, once: 0 },
      { on: "2027-02-01", due_on: "2027-02-16", amount: 95000, once: 0 },
      { on: "2027-03-01", due_on: "2027-03-16", amount: 95000, once: 0 },
    ],
    today: TODAY,
    created_by: "Sam Ortiz",
    created_at: MADE,
    updated_at: MADE,
    waits: "",
    skip_to: null,
    invoices: [],
    this_year: { count: 0, total: 0 },
    owed: null,
    told: [],
    history: [
      {
        occurred_at: MADE,
        actor_kind: "staff",
        actor_name: "Sam Ortiz",
        action: "subscriptions.made",
        details: { name: "Website care", amount: 95000, currency: "USD", every_count: 1, every_unit: "months" },
      },
    ],
    retrying: null,
    made: null,
    ...more,
  };
}

// issued is the invoice the run on day made, as the subscription's page lists it: INV-2026-0{n}, $950.00, issued that
// day at 6:00 AM where the tests run and emailed then, due 15 days later, with what more says.
export function issued(n: number, day: string, more: Partial<Issued> = {}): Issued {
  const [y, m, d] = day.split("-").map(Number) as [number, number, number];
  const at = new Date(y, m - 1, d, 6, 0).toISOString();
  return {
    id: 100 + n,
    number: `INV-2026-0${n}`,
    standing: "due",
    run_on: day,
    issued_on: day,
    total: 95000,
    amount_paid: 0,
    paid_on: "",
    paid_with: null,
    created_at: at,
    sent_at: at,
    autopay: "",
    next_try: "",
    ...more,
  };
}
