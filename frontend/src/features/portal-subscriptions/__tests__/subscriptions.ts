// SPDX-License-Identifier: Apache-2.0
// Harbor & Pine Dental's subscriptions as the portal's pages are given them, on December 13, 2026.

import type { NextLine, PortalSubscription, SubscriptionInvoice } from "@/features/portal-subscriptions/api";

export const today = "2026-12-13";

export const line = (description: string, amount: number, once = false): NextLine => ({
  kind: "item",
  product: "",
  description,
  details: "",
  quantity: 1000,
  unit_price: amount,
  taxable: true,
  discount_percent: 0,
  discount_amount: 0,
  amount,
  once,
});

// care bills every month on the 1st, charging itself while autopay is on, and has paid eleven invoices this year, all
// by autopay.
export const care: PortalSubscription = {
  id: 7,
  name: "Website care",
  status: "active",
  currency: "USD",
  every_count: 1,
  every_unit: "months",
  on_day: 1,
  starts_on: "2024-03-01",
  ends_on: null,
  paused_until: null,
  amount: 95000,
  charge_itself: true,
  next: {
    on: "2027-01-01",
    due_on: "2027-01-16",
    lines: [line("Website care, January 2027", 95000)],
    subtotal: 95000,
    taxes: [],
    total: 95000,
  },
  paid: { count: 11, total: 1045000, autopay: 11 },
  cancel_ends: "2026-12-31",
  cancelled: null,
  forgone: null,
  pending: null,
  waiting: [],
  quote: null,
};

// hosting starts in January, every quarter on the 15th, with Vermont's sales tax on it.
export const hosting: PortalSubscription = {
  ...care,
  id: 9,
  name: "Hosting",
  status: "scheduled",
  every_count: 3,
  on_day: 15,
  starts_on: "2027-01-15",
  amount: 30000,
  next: {
    on: "2027-01-15",
    due_on: "2027-01-30",
    lines: [line("Hosting, January to March", 32000), { ...line("Loyalty discount", -2000), kind: "discount" }],
    subtotal: 30000,
    taxes: [
      { kind: "state", region: "VT", town: "", name: "", rate: "6", base: 30000, amount: 1800, registration: "" },
    ],
    total: 31800,
  },
  paid: { count: 0, total: 0, autopay: 0 },
};

// support is paused until February, and ends at the end of June.
export const support: PortalSubscription = {
  ...care,
  id: 11,
  name: "Support hours",
  status: "paused",
  starts_on: "2025-09-01",
  ends_on: "2027-06-30",
  paused_until: "2027-02-01",
  amount: 10000,
  next: { ...care.next!, on: "2027-02-01", due_on: "2027-02-16", lines: [line("Support", 10000)], total: 10000 },
  paid: { count: 1, total: 10000, autopay: 0 },
};

// old has ended.
export const old: PortalSubscription = {
  ...care,
  id: 3,
  name: "Old plan",
  status: "ended",
  starts_on: "2023-06-01",
  ends_on: "2025-05-31",
  amount: 5000,
  next: null,
  paid: { count: 0, total: 0, autopay: 0 },
};

// paid is an invoice of care's, paid on day by way.
export const paid = (
  number: string,
  runOn: string,
  day: string,
  way: SubscriptionInvoice["paid_with"],
): SubscriptionInvoice => ({
  number,
  run_on: runOn,
  issued_on: runOn,
  due_on: runOn,
  standing: "paid",
  total: 95000,
  balance: 0,
  paid_on: day,
  paid_with: way,
});
