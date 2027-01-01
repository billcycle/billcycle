// SPDX-License-Identifier: Apache-2.0
// The calls Reports makes, with what they answer (api/v1/admin/reports). Every amount is in minor units of the
// report's currency, never converted, and every rate of tax is the percentage written out ("6.5").

import { call } from "@/api/http";
import type { Billing } from "@/features/projects/api";
import type { Tab } from "@/features/subscriptions/api";

// The reports, as the tabs name them, in the order they are drawn.
export const reports = ["revenue", "aging", "mrr", "methods", "tax", "fees", "time"] as const;
export type Report = (typeof reports)[number];

// The periods a report but Aging and Time is of, in the order the Period select offers them; this year when none is
// asked.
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

// Of is what a report is of (ofResponse): the day it is where the business is, the period (null for Aging and Time,
// which are of today), the currency, and every currency there is anything to report in, the business's first.
export interface Of {
  today: string;
  period: Span | null;
  currency: string;
  currencies: string[];
}

// Sum is what some invoices, payments or subscriptions come to, and how many there are.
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
// and what those came to (kept_of), how many it has yet to say of (not_known), which count for nothing kept, and what it
// kept besides for their disputes (disputes).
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
  disputes: number;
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

// TaxRate is the tax at one rate (rateResponse): kind is state, local (a town's), place (a tax of another country, whose
// region is the place's code: GB, CA-QC) or rate (a named rate's).
export interface TaxRate {
  kind: "state" | "local" | "place" | "rate";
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

// Tax is the tax collected on the invoices paid over the period, or charged on those issued over it, as counts says an
// invoice's tax counts now, less the credit notes' (taxResponse), counted being how many invoices that is; and how tax
// is worked out now: by is location or one_rate.
export interface Tax extends Of {
  by: "location" | "one_rate";
  counts: "paid" | "issued";
  collected: number;
  taxable: number;
  sales: number;
  invoices: number;
  counted: number;
  to_collect: number;
  rates: TaxRate[];
  quarters: { quarter: string; invoices: number; sales: number; taxable: number; tax: number }[];
  regions: {
    country: string;
    region: string;
    taxes: { name: string; rate: string }[];
    locals: { town: string; rate: string }[];
  }[];
  // VAT in the European Union as it is charged now: the country whose rate every customer there pays, with its rate, or
  // "" while each pays their own country's; null when it is not charged.
  eu: { country: string; rate: string } | null;
  named: { name: string; rate: string; default: boolean }[];
  // The customers who account for a tax themselves (reversedResponse): the tax, of the place whose code region is, the
  // Tax ID their invoices were under, and what those that count in the period billed that it would have been charged on.
  reversed: {
    slug: string;
    name: string;
    tax_id: string;
    region: string;
    tax: string;
    invoices: number;
    billed: number;
  }[];
  exempt: { slug: string; name: string; certificate: string; invoices: number; billed: number }[];
}

// Fee is a fee's terms (feeResponse): whether it is charged, its percent, and its fixed part in minor units.
export interface Fee {
  on: boolean;
  percent: number;
  fixed: number;
}

// Fees is the processing fees customers paid over the period against what the providers kept (feesResponse), what the
// providers kept besides for disputes, and the fees customers pay now: by card through card_provider, and from a PayPal
// account through paypal_provider while PayPal is offered.
export interface Fees extends Of {
  fees: number;
  kept: number;
  not_known: number;
  disputes: number;
  months: { month: string; fees: number; kept: number }[];
  ways: Way[];
  terms: { card_provider: string; card: Fee; paypal_provider: string; paypal: boolean; paypal_fee: Fee };
}

// Change is a change to a subscription's monthly recurring (recurringChangeResponse): the day it happened, its kind,
// what it gained each month, or below zero what it lost (a cancellation's, what it will lose once it ends), a
// cancellation's last day or a pause's end (null for neither, and for a pause with no end), and the subscription: its
// ID, its name, where it stands now (cancelled while it runs to its end) and its customer's name.
export interface Change {
  on: string;
  kind: "started" | "paused" | "resumed" | "changed" | "cancelled" | "ended";
  amount: number;
  ends_on: string | null;
  subscription: number;
  name: string;
  status: Tab;
  customer: string;
}

// Recurring is monthly recurring over the period (recurringResponse): at its end, or today while it runs, from how many
// subscriptions, and how many of them charge themselves (null for a period over before today); what the period gained
// and lost, each from how many subscriptions; how many cancelled still run, to be lost once they end, and the last day
// the last of them runs to; what was recurring the day before the period began, and churn, what the period lost of it
// as a percentage to the tenth (null with nothing to lose); each month, whose figures are null while it is to come;
// and the changes, the oldest first.
export interface Recurring extends Of {
  monthly: number;
  subscriptions: number;
  autopay: number | null;
  gained: Sum;
  lost: Sum;
  ending: number;
  ends_by: string | null;
  base: Sum;
  churn: number | null;
  months: { month: string; monthly: number | null; subscriptions: number | null; gained: number; lost: number }[];
  changes: Change[];
}

// TimeProject is a project as Time lists it (timeProjectResponse): how it is billed, its customer's name ("" for an
// internal project), the minutes logged on it and its budget's (null for none), what of its time is still to invoice
// (null but by the hour), and what its invoices billed of its time or its milestones (null for an internal project).
export interface TimeProject {
  id: number;
  name: string;
  billing: Billing;
  customer: string;
  logged: number;
  budget: number | null;
  not_invoiced: number | null;
  invoiced: number | null;
}

// Time is the time logged and invoiced (timeResponse): the minutes the team logged this week and those billable; what
// the billable time on projects by the hour still to invoice comes to, in how many minutes; what the invoices sent this
// year billed of time, in how many minutes, and of milestones; the projects in the currency under way and done this
// year; and each person's time this week.
export interface Time extends Of {
  minutes: number;
  billable: number;
  not_invoiced: number;
  unbilled: number;
  from_time: number;
  from_time_minutes: number;
  milestones: number;
  projects: TimeProject[];
  people: { name: string; minutes: number; billable: number }[];
}

// What each report answers, by its name.
export interface Answers {
  revenue: Revenue;
  aging: Aging;
  mrr: Recurring;
  methods: Methods;
  tax: Tax;
  fees: Fees;
  time: Time;
}

// query is the report's address with what it is asked of: the period, which Aging and Time take none of, and the
// currency, each left out when not chosen.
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

export const getMrr = (period: string, currency: string): Promise<Recurring> =>
  call("GET", `/admin/reports/mrr${query(period, currency)}`);

export const getTime = (currency: string): Promise<Time> => call("GET", `/admin/reports/time${query("", currency)}`);
