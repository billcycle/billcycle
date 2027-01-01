// SPDX-License-Identifier: Apache-2.0
// Reports for the tests of the Reports page, as the API sends them: of this year, on Dec 6, 2026, in dollars, the
// business's one currency, each adding up as the server's do.

import type { Aging, Fees, Methods, Of, Recurring, Revenue, Span, Tax, Time, Way } from "@/features/reports/api";

const MONTHS = Array.from({ length: 12 }, (_, i) => `2026-${String(i + 1).padStart(2, "0")}`);

// year is this year, as the server works it out where the business is: Jan 1 to the end of December.
export const year: Span = {
  name: "this-year",
  from: "2026-01-01",
  to: "2026-12-31",
  months: MONTHS,
  quarters: ["2026-Q1", "2026-Q2", "2026-Q3", "2026-Q4"],
};

// lastYear is last year, which is over.
export const lastYear: Span = {
  name: "last-year",
  from: "2025-01-01",
  to: "2025-12-31",
  months: MONTHS.map((m) => m.replace("2026", "2025")),
  quarters: ["2025-Q1", "2025-Q2", "2025-Q3", "2025-Q4"],
};

const of = (more: Partial<Of> = {}): Of => ({
  today: "2026-12-06",
  period: year,
  currency: "USD",
  currencies: ["USD"],
  ...more,
});

// revenue is $24,360.00 billed on 41 invoices, $2,000.00 a month and $2,360.00 in December, and $18,700.50 collected,
// with Harbor & Pine Dental billed the most and Kestrel Law still owing.
export const revenue = (more: Partial<Revenue> = {}): Revenue => ({
  ...of(),
  billed: { amount: 2_436_000, count: 41 },
  collected: { amount: 1_870_050, count: 37 },
  open: 565_950,
  days_to_pay: 12.4,
  months: MONTHS.map((month, i) => ({
    month,
    billed: i < 11 ? 200_000 : 236_000,
    collected: i < 11 ? 150_000 : 220_050,
  })),
  top: [
    { slug: "harbor-pine-dental", name: "Harbor & Pine Dental", invoices: 12, billed: 1_100_000, open: 0 },
    { slug: "kestrel-law", name: "Kestrel Law", invoices: 8, billed: 550_000, open: 120_000 },
  ],
  ...more,
});

// aging is $5,659.50 owed on six invoices: $3,000.00 not yet due, and Kestrel Law's two and Osprey's one overdue.
export const aging = (more: Partial<Aging> = {}): Aging => ({
  ...of({ period: null }),
  spans: [
    { amount: 300_000, count: 3 },
    { amount: 120_000, count: 1 },
    { amount: 44_000, count: 1 },
    { amount: 0, count: 0 },
    { amount: 101_950, count: 1 },
  ],
  outstanding: { amount: 565_950, count: 6 },
  overdue: { amount: 265_950, count: 3 },
  late: [
    {
      number: "INV-2026-0281",
      title: "Charter season",
      customer: "Osprey Charter Services",
      slug: "osprey-charter",
      due_on: "2026-09-04",
      days: 93,
      balance: 101_950,
    },
    {
      number: "INV-2026-0402",
      title: "",
      customer: "Kestrel Law",
      slug: "kestrel-law",
      due_on: "2026-10-20",
      days: 47,
      balance: 44_000,
    },
    {
      number: "INV-2026-0455",
      title: "Retainer",
      customer: "Kestrel Law",
      slug: "kestrel-law",
      due_on: "2026-11-21",
      days: 15,
      balance: 120_000,
    },
  ],
  customers: [
    {
      slug: "osprey-charter",
      name: "Osprey Charter Services",
      spans: [0, 0, 0, 0, 101_950],
      overdue: 101_950,
      total: 101_950,
    },
    {
      slug: "kestrel-law",
      name: "Kestrel Law",
      spans: [100_000, 120_000, 44_000, 0, 0],
      overdue: 164_000,
      total: 264_000,
    },
    {
      slug: "harbor-pine-dental",
      name: "Harbor & Pine Dental",
      spans: [200_000, 0, 0, 0, 0],
      overdue: 0,
      total: 200_000,
    },
  ],
  ...more,
});

// way is what came one way.
export const way = (method: string, provider: string, more: Partial<Way> = {}): Way => ({
  method,
  provider,
  payments: 0,
  amount: 0,
  autopay: 0,
  fees: 0,
  kept: 0,
  kept_of: 0,
  not_known: 0,
  disputes: 0,
  ...more,
});

// The ways online: Stripe kept 3.03% on cards and 0.45% on bank accounts, and PayPal 3.69%.
export const online = [
  way("card", "stripe", {
    payments: 20,
    amount: 1_000_000,
    autopay: 6,
    fees: 30_000,
    kept: 30_300,
    kept_of: 1_000_000,
  }),
  way("bank_account", "stripe", { payments: 5, amount: 400_000, autopay: 2, kept: 1_800, kept_of: 400_000 }),
  way("paypal", "paypal", { payments: 3, amount: 120_000, fees: 4_200, kept: 4_428, kept_of: 120_000 }),
];

// methods is the $18,700.50 collected, $15,200.00 of it online and $3,500.50 in checks staff recorded.
export const methods = (more: Partial<Methods> = {}): Methods => ({
  ...of(),
  collected: { amount: 1_870_050, count: 37 },
  online: 1_520_000,
  by_staff: 350_050,
  autopay: { amount: 600_000, count: 8 },
  ways: [...online, way("check", "", { payments: 9, amount: 350_050 })],
  brands: [
    { brand: "visa", payments: 12, amount: 600_000 },
    { brand: "mastercard", payments: 6, amount: 300_000 },
    { brand: "", payments: 2, amount: 100_000 },
  ],
  ...more,
});

// tax is by where the customer is: Vermont's 6% with Burlington's 1%, and Maine's 5.5%, less a credit note's, with
// Mapleton Library Foundation exempt.
export const tax = (more: Partial<Tax> = {}): Tax => ({
  ...of(),
  by: "location",
  counts: "paid",
  collected: 102_312,
  taxable: 1_623_854,
  sales: 1_870_050,
  invoices: 30,
  counted: 30,
  to_collect: 10_230,
  rates: [
    {
      kind: "state",
      region: "VT",
      town: "",
      name: "",
      rate: "6",
      registration: "SUT-0042871",
      invoices: 28,
      taxable: 1_600_000,
      collected: 96_000,
      to_collect: 9_600,
    },
    {
      kind: "local",
      region: "VT",
      town: "Burlington",
      name: "",
      rate: "1",
      registration: "",
      invoices: 10,
      taxable: 500_000,
      collected: 5_000,
      to_collect: 630,
    },
    {
      kind: "state",
      region: "ME",
      town: "",
      name: "",
      rate: "5.5",
      registration: "",
      invoices: 2,
      taxable: 23_854,
      collected: 1_312,
      to_collect: 0,
    },
  ],
  quarters: [
    { quarter: "2026-Q1", invoices: 7, sales: 450_000, taxable: 400_000, tax: 25_000 },
    { quarter: "2026-Q2", invoices: 8, sales: 460_000, taxable: 400_000, tax: 25_000 },
    { quarter: "2026-Q3", invoices: 7, sales: 470_000, taxable: 400_000, tax: 26_000 },
    { quarter: "2026-Q4", invoices: 8, sales: 490_050, taxable: 423_854, tax: 26_312 },
  ],
  regions: [
    {
      country: "US",
      region: "VT",
      taxes: [{ name: "", rate: "6" }],
      locals: [
        { town: "Burlington", rate: "1" },
        { town: "Winooski", rate: "1" },
      ],
    },
    { country: "US", region: "ME", taxes: [{ name: "", rate: "5.5" }], locals: [] },
    { country: "US", region: "NH", taxes: [{ name: "", rate: "0" }], locals: [] },
  ],
  eu: null,
  named: [],
  reversed: [],
  exempt: [
    {
      slug: "mapleton-library",
      name: "Mapleton Library Foundation",
      certificate: "EX-2231",
      invoices: 2,
      billed: 159_000,
    },
  ],
  ...more,
});

// oneRate is the same business taxing at one rate everywhere, its default named Sales tax.
export const oneRate = (more: Partial<Tax> = {}): Tax =>
  tax({
    by: "one_rate",
    rates: [
      {
        kind: "rate",
        region: "",
        town: "",
        name: "Sales tax",
        rate: "6",
        registration: "",
        invoices: 30,
        taxable: 1_623_854,
        collected: 102_312,
        to_collect: 10_230,
      },
    ],
    regions: [],
    named: [
      { name: "Sales tax", rate: "6", default: true },
      { name: "Reduced", rate: "2.5", default: false },
    ],
    exempt: [],
    ...more,
  });

// fees is $342.00 of fees customers paid, on cards through Stripe and with PayPal, against the $365.28 the providers
// kept, with customers paying 3% on cards and 3.5% with PayPal.
export const fees = (more: Partial<Fees> = {}): Fees => ({
  ...of(),
  fees: 34_200,
  kept: 36_528,
  not_known: 0,
  disputes: 0,
  months: MONTHS.map((month, i) => ({ month, fees: i === 11 ? 34_200 : 0, kept: i === 11 ? 36_528 : 0 })),
  ways: online,
  terms: {
    card_provider: "stripe",
    card: { on: true, percent: 3, fixed: 0 },
    paypal_provider: "paypal",
    paypal: true,
    paypal_fee: { on: true, percent: 3.5, fixed: 0 },
  },
  ...more,
});

// RECURRING is each month of this year's monthly recurring: $2,350.00 from three subscriptions on Jan 1; Osprey's
// started in January; Harbor & Pine's paused in March; Kestrel Law's raised in June; Mapleton's started and ended in
// July; and Kestrel Law's cancelled in December, to run to the month's end, so not yet lost.
const RECURRING = [
  { monthly: 280_000, subscriptions: 4, gained: 45_000, lost: 0 },
  { monthly: 280_000, subscriptions: 4, gained: 0, lost: 0 },
  { monthly: 230_000, subscriptions: 3, gained: 0, lost: 50_000 },
  { monthly: 230_000, subscriptions: 3, gained: 0, lost: 0 },
  { monthly: 230_000, subscriptions: 3, gained: 0, lost: 0 },
  { monthly: 250_000, subscriptions: 3, gained: 20_000, lost: 0 },
  { monthly: 250_000, subscriptions: 3, gained: 30_000, lost: 30_000 },
  ...Array.from({ length: 5 }, () => ({ monthly: 250_000, subscriptions: 3, gained: 0, lost: 0 })),
];

// recurring is that year on Dec 6: $2,500.00 from three subscriptions, two on autopay, $950.00 gained from three and
// $800.00 lost from two, with Kestrel Law's ending on Dec 31.
export const recurring = (more: Partial<Recurring> = {}): Recurring => ({
  ...of(),
  monthly: 250_000,
  subscriptions: 3,
  autopay: 2,
  gained: { amount: 95_000, count: 3 },
  lost: { amount: 80_000, count: 2 },
  ending: 1,
  ends_by: "2026-12-31",
  base: { amount: 235_000, count: 3 },
  churn: 34,
  months: MONTHS.map((month, i) => ({ month, ...RECURRING[i]! })),
  changes: [
    {
      on: "2026-01-15",
      kind: "started",
      amount: 45_000,
      ends_on: null,
      subscription: 4,
      name: "Managed IT",
      status: "active",
      customer: "Osprey Charter Services",
    },
    {
      on: "2026-03-03",
      kind: "paused",
      amount: -50_000,
      ends_on: "2027-01-01",
      subscription: 2,
      name: "Website care",
      status: "paused",
      customer: "Harbor & Pine Dental",
    },
    {
      on: "2026-06-01",
      kind: "changed",
      amount: 20_000,
      ends_on: null,
      subscription: 1,
      name: "Managed IT",
      status: "cancelled",
      customer: "Kestrel Law",
    },
    {
      on: "2026-07-10",
      kind: "started",
      amount: 30_000,
      ends_on: null,
      subscription: 5,
      name: "Hosting",
      status: "ended",
      customer: "Mapleton Library Foundation",
    },
    {
      on: "2026-07-31",
      kind: "ended",
      amount: -30_000,
      ends_on: null,
      subscription: 5,
      name: "Hosting",
      status: "ended",
      customer: "Mapleton Library Foundation",
    },
    {
      on: "2026-12-04",
      kind: "cancelled",
      amount: -85_000,
      ends_on: "2026-12-31",
      subscription: 1,
      name: "Managed IT",
      status: "cancelled",
      customer: "Kestrel Law",
    },
  ],
  ...more,
});

// time is a week of 46.75 hours, 32.75 of them billable, by Sam and Lee; $1,156.25 of time still to invoice in 9.25
// hours; $10,665.00 invoiced from 79 hours this year and $12,000.00 of milestones; and three projects: the office move
// by the hour, the client portal at a fixed price and over its budget, and internal tooling.
export const time = (more: Partial<Time> = {}): Time => ({
  ...of({ period: null }),
  minutes: 2805,
  billable: 1965,
  not_invoiced: 115_625,
  unbilled: 555,
  from_time: 1_066_500,
  from_time_minutes: 4740,
  milestones: 1_200_000,
  projects: [
    {
      id: 1,
      name: "Office move",
      billing: "hourly",
      customer: "Kestrel Law",
      logged: 1110,
      budget: 1440,
      not_invoiced: 103_125,
      invoiced: 135_000,
    },
    {
      id: 2,
      name: "Client portal",
      billing: "fixed",
      customer: "Kestrel Law",
      logged: 2400,
      budget: 2100,
      not_invoiced: null,
      invoiced: 1_200_000,
    },
    {
      id: 3,
      name: "Internal tooling",
      billing: "internal",
      customer: "",
      logged: 600,
      budget: null,
      not_invoiced: null,
      invoiced: null,
    },
  ],
  people: [
    { name: "Sam Ortiz", minutes: 1110, billable: 840 },
    { name: "Lee Chen", minutes: 1695, billable: 1125 },
  ],
  ...more,
});
