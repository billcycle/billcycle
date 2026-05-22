// SPDX-License-Identifier: Apache-2.0
// Quotes for the tests, as the API sends them: the drawing's Northwind Cycles draft, Harbor & Pine Dental's quote
// waiting on them, Maple Street Yoga's approved one, and Hilltop Animal Hospital's declined one.

import type { Figures, Listed, QuotePage } from "@/features/quotes/api";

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
