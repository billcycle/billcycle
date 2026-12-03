// SPDX-License-Identifier: Apache-2.0
// Quotes for the tests, as the API sends them: the drawing's Northwind Cycles draft, Harbor & Pine Dental's quote
// waiting on them, Maple Street Yoga's approved one, and Hilltop Animal Hospital's declined one.

import { billed, choices } from "@/features/invoices/__tests__/invoices";
import type { Figures, Listed, Quote, QuotePage } from "@/features/quotes/api";

export const northwind: Listed = {
  number: "QUO-2026-0093",
  status: "draft",
  title: "Online store, wholesale portal",
  customer: { slug: "northwind-cycles", name: "Northwind Cycles" },
  issued_on: "2026-12-05",
  valid_until: "2027-01-04",
  currency: "USD",
  total: 405000,
  monthly_total: 15000,
  deposit_percent: 0,
  sent_on: "",
  viewed_at: null,
};

export const harbor: Listed = {
  number: "QUO-2026-0090",
  status: "pending",
  title: "Second office: network, phones and website",
  customer: { slug: "harbor-pine-dental", name: "Harbor & Pine Dental" },
  issued_on: "2026-11-30",
  valid_until: "2026-12-30",
  currency: "USD",
  total: 913895,
  monthly_total: 39000,
  deposit_percent: 0,
  sent_on: "2026-11-30",
  viewed_at: "2026-12-01T12:00:00Z",
};

export const maple: Listed = {
  number: "QUO-2026-0091",
  status: "approved",
  title: "Website care and setup",
  customer: { slug: "maple-street-yoga", name: "Maple Street Yoga" },
  issued_on: "2026-12-01",
  valid_until: "2026-12-31",
  currency: "USD",
  total: 60000,
  monthly_total: 7900,
  deposit_percent: 0,
  sent_on: "2026-12-01",
  viewed_at: "2026-12-02T14:00:00Z",
};

export const hilltop: Listed = {
  number: "QUO-2026-0087",
  status: "declined",
  title: "Office network refresh",
  customer: { slug: "hilltop-animal-hospital", name: "Hilltop Animal Hospital" },
  issued_on: "2026-11-09",
  valid_until: "2026-12-09",
  currency: "USD",
  total: 609000,
  monthly_total: 0,
  deposit_percent: 0,
  sent_on: "2026-11-09",
  viewed_at: null,
};

export const figures: Figures = {
  waiting: {
    count: 3,
    once: [{ currency: "USD", amount: 2117895 }],
    monthly: [{ currency: "USD", amount: 48500 }],
  },
  approved: {
    count: 46,
    once: [
      { currency: "USD", amount: 14320250 },
      { currency: "CAD", amount: 120000 },
    ],
    monthly: [{ currency: "USD", amount: 79000 }],
  },
  decided: 89,
  drafts: 1,
  newest: northwind,
};

// quoteList is a page of the list as the API sends it, the drawing's counts and figures with it.
export function quoteList(items: Listed[], over: Partial<QuotePage> = {}): QuotePage {
  return {
    items,
    total: items.length,
    limit: 50,
    offset: 0,
    counts: { all: 93, draft: 1, pending: 3, approved: 46, declined: 14, expired: 29, this_year: 93 },
    customers: [
      { slug: "harbor-pine-dental", name: "Harbor & Pine Dental" },
      { slug: "northwind-cycles", name: "Northwind Cycles" },
    ],
    figures,
    today: "2026-12-08",
    ...over,
  };
}

// at is a moment of 2026 where the tests run, as the API sends one.
const at = (month: number, day: number, hour: number, minute: number): string =>
  new Date(2026, month, day, hour, minute).toISOString();

// sentQuote is Harbor & Pine Dental's quote as its page shows it on December 8, as drawn: written and sent on November
// 30 by Alex Rivera to three addresses, and viewed by Dana Whitlock the day after; valid until December 30, with the
// link staff copy.
export function sentQuote(more: Partial<Quote> = {}): Quote {
  return {
    number: "QUO-2026-0090",
    status: "pending",
    today: "2026-12-08",
    customer: { slug: "harbor-pine-dental", name: "Harbor & Pine Dental" },
    send_to: ["office@harborpine.example", "dana@harborpine.example", "it@harborpine.example"],
    title: "Second office: network, phones and website",
    issued_on: "2026-11-30",
    valid_until: "2026-12-30",
    currency: "USD",
    note: "",
    prepared_by: { id: 3, name: "Alex Rivera" },
    lines: [
      {
        kind: "item",
        product: "",
        description: "Network setup",
        details: "",
        quantity: 1000,
        unit_price: 913_895,
        taxable: false,
        discount_percent: 0,
        discount_amount: 0,
        monthly: false,
        amount: 913_895,
      },
      {
        kind: "item",
        product: "",
        description: "Managed IT",
        details: "",
        quantity: 1000,
        unit_price: 39_000,
        taxable: false,
        discount_percent: 0,
        discount_amount: 0,
        monthly: true,
        amount: 39_000,
      },
    ],
    taxes: [],
    subtotal: 913_895,
    tax_total: 0,
    total: 913_895,
    monthly_total: 39_000,
    one_time_as: "invoice",
    deposit_percent: 0,
    deposit: 0,
    monthly_as: "own",
    subscription: null,
    signed_copy: true,
    decision: null,
    started: null,
    created_by: "Alex Rivera",
    created_at: at(10, 30, 13, 40),
    updated_at: at(10, 30, 14, 15),
    version: 1,
    sent_at: at(10, 30, 14, 15),
    sent_by: "Alex Rivera",
    sent_on: "2026-11-30",
    sent_as: {
      business: choices.business,
      customer: billed,
      show_rates: false,
      tax_heading: false,
      foot_note: "",
      language: "en",
      paying: null,
      fields: [],
      customer_fields: [],
    },
    viewed_at: at(11, 1, 10, 24),
    viewed_by: "Dana Whitlock",
    reminded_at: null,
    link: "https://billing.fjordworks.example/q/0090-Lk4d",
    stands: [
      {
        occurred_at: at(11, 1, 10, 24),
        actor_kind: "customer",
        actor_name: "Dana Whitlock",
        action: "quotes.viewed",
        details: { number: "QUO-2026-0090", version: 1 },
      },
      {
        occurred_at: at(10, 30, 14, 15),
        actor_kind: "staff",
        actor_name: "Alex Rivera",
        action: "quotes.sent",
        details: {
          number: "QUO-2026-0090",
          to: ["office@harborpine.example", "dana@harborpine.example", "it@harborpine.example"],
        },
      },
      {
        occurred_at: at(10, 30, 13, 40),
        actor_kind: "staff",
        actor_name: "Alex Rivera",
        action: "quotes.draft_made",
        details: { number: "QUO-2026-0090" },
      },
    ],
    fields: {},
    ...more,
  };
}
