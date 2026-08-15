// SPDX-License-Identifier: Apache-2.0
// The calls Reports makes, with what they answer (api/v1/admin/reports). Every amount is in minor units of the
// report's currency, never converted, and every rate of tax is the percentage written out ("6.5").

import { call } from "@/api/http";

// The reports, as the tabs name them, in the order they are drawn.
export const reports = ["revenue", "aging", "methods", "tax", "fees"] as const;
export type Report = (typeof reports)[number];

// The periods a report but Aging is of, in the order the Period select offers them; this year when none is asked.
export const periods = ["this-year", "last-12-months", "this-quarter", "last-year"] as const;
export type Period = (typeof periods)[number];

// Span is a period as the server worked it out where the business is (periodResponse): its first and last days, both
// included, and its months (2026-01) and quarters (2026-Q1), the first first. It runs to the end of its last month.
export interface Span {
  name: Period;
  from: string;
  to: string;
  months: string[];
  quarters: string[];
}

// Of is what a report is of (ofResponse): the day it is where the business is, the period (null for Aging, which is of
// today), the currency, and every currency there is anything to report in, the business's first.
export interface Of {
  today: string;
  period: Span | null;
  currency: string;
  currencies: string[];
}

// Sum is what some invoices or payments come to, and how many there are.
export interface Sum {
  amount: number;
  count: number;
}

// Revenue is what was billed and collected over the period (revenueResponse): what is still open on its invoices, the
// days invoices took to be paid on average (null when none was paid), each month, and the customers billed the most.
export interface Revenue extends Of {
  billed: Sum;
  collected: Sum;
  open: number;
  days_to_pay: number | null;
  months: { month: string; billed: number; collected: number }[];
  top: { slug: string; name: string; invoices: number; billed: number; open: number }[];
}

// Aging is what is owed today by how late it is (agingResponse): each span (not yet due, 1–30 days, 31–60, 61–90, over
// 90), in all and overdue, the invoices overdue, the longest first, and each customer who owes anything.
export interface Aging extends Of {
  spans: Sum[];
  outstanding: Sum;
  overdue: Sum;
  late: {
    number: string;
    title: string;
    customer: string;
    slug: string;
    due_on: string;
    days: number;
    balance: number;
  }[];
  customers: { slug: string; name: string; spans: number[]; overdue: number; total: number }[];
}

// Way is what came one way (wayResponse): a method, through the provider named ("" for staff), in how many payments,
// how many autopay charged, the fees customers paid on top, what the provider kept of the payments whose fee it said
// and what those came to (kept_of), and how many it has yet to say of (not_known), which count for nothing kept.
export interface Way {
  method: string;
  provider: string;
  payments: number;
  amount: number;
  autopay: number;
  fees: number;
  kept: number;
  kept_of: number;
  not_known: number;
}

// Methods is how customers paid over the period (methodsResponse).
export interface Methods extends Of {
  collected: Sum;
  online: number;
  by_staff: number;
  autopay: Sum;
  ways: Way[];
  brands: { brand: string; payments: number; amount: number }[];
}

// TaxRate is the tax at one rate (rateResponse): kind is state, local (a town's) or rate (a named rate's).
export interface TaxRate {
  kind: "state" | "local" | "rate";
  region: string;
  town: string;
  name: string;
  rate: string;
  registration: string;
  invoices: number;
  taxable: number;
  collected: number;
  to_collect: number;
}

// Tax is the sales tax collected on the invoices paid over the period, less the credit notes' (taxResponse), and how tax
// is worked out now: by is location or one_rate.
export interface Tax extends Of {
  by: "location" | "one_rate";
  collected: number;
  taxable: number;
  sales: number;
  invoices: number;
  paid: number;
  to_collect: number;
  rates: TaxRate[];
  quarters: { quarter: string; invoices: number; sales: number; taxable: number; tax: number }[];
  regions: { region: string; rate: string; locals: { town: string; rate: string }[] }[];
  named: { name: string; rate: string; default: boolean }[];
  exempt: { slug: string; name: string; certificate: string; invoices: number; billed: number }[];
}

// Fee is a fee's terms (feeResponse): whether it is charged, its percent, and its fixed part in minor units.
export interface Fee {
  on: boolean;
  percent: number;
  fixed: number;
}

// Fees is the processing fees customers paid over the period against what the providers kept (feesResponse), and the
// fees customers pay now: by card through card_provider, and from a PayPal account through paypal_provider while PayPal
// is offered.
export interface Fees extends Of {
  fees: number;
  kept: number;
  not_known: number;
  months: { month: string; fees: number; kept: number }[];
  ways: Way[];
  terms: { card_provider: string; card: Fee; paypal_provider: string; paypal: boolean; paypal_fee: Fee };
}

// What each report answers, by its name.
export interface Answers {
  revenue: Revenue;
  aging: Aging;
  methods: Methods;
  tax: Tax;
  fees: Fees;
}

// query is the report's address with what it is asked of: the period, which Aging takes none of, and the currency, each
// left out when not chosen.
function query(period: string, currency: string): string {
  const q = new URLSearchParams();
  if (period) {
    q.set("period", period);
  }
  if (currency) {
    q.set("currency", currency.toLowerCase());
  }
  const s = q.toString();
  return s ? `?${s}` : "";
}

export const getRevenue = (period: string, currency: string): Promise<Revenue> =>
  call("GET", `/admin/reports/revenue${query(period, currency)}`);

export const getAging = (currency: string): Promise<Aging> => call("GET", `/admin/reports/aging${query("", currency)}`);

export const getMethods = (period: string, currency: string): Promise<Methods> =>
  call("GET", `/admin/reports/methods${query(period, currency)}`);

export const getTax = (period: string, currency: string): Promise<Tax> =>
  call("GET", `/admin/reports/tax${query(period, currency)}`);

export const getFees = (period: string, currency: string): Promise<Fees> =>
  call("GET", `/admin/reports/fees${query(period, currency)}`);
