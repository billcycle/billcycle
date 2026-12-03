// SPDX-License-Identifier: Apache-2.0
// Customers for the tests of the customer pages, as the API sends them.

import type { Account, Choices, Customer, Entry, Listed, Note, Person } from "@/features/customers/api";

// harbor is a customer in Maine, with a second address for their invoices, who pays Maine's sales tax.
export const harbor: Customer = {
  slug: "harbor-pine-dental",
  name: "Harbor & Pine Dental",
  contact: "Dana Whitfield",
  email: "billing@harborpine.example",
  send_to: ["billing@harborpine.example", "dana@harborpine.example"],
  quotes_to: ["billing@harborpine.example", "dana@harborpine.example"],
  phone: "(207) 555-0186",
  tax_id: "47-2918360",
  address_line1: "88 Commercial Street",
  address_line2: "Suite 2",
  city: "Portland",
  region: "ME",
  postcode: "04101",
  country: "US",
  terms_days: 15,
  currency: "USD",
  language: "en",
  since: "2026-12-07",
  added_by: "Sam Ortiz",
  archived_at: null,
  created_at: "2026-12-07T14:00:00Z",
  updated_at: "2026-12-07T14:00:00Z",
  tax_exempt: false,
  exemption_certificate: "",
  exemption_expires: "",
  reminders: true,
  late_fees: true,
  fees: true,
  portal: {
    standing: "visited",
    at: "2026-12-04T19:12:00Z",
    contact: { standing: "visited", at: "2026-12-04T19:12:00Z", password: false },
    people: 1,
    signers: 1,
  },
  tax: {
    by: "location",
    rates: [{ kind: "state", region: "ME", town: "", name: "", rate: "5.5" }],
    none: "",
    bad_number: false,
  },
};

// juniper is a customer with only the name and the email they were added with.
export const juniper: Customer = {
  ...harbor,
  slug: "juniper-ridge-veterinary",
  name: "Juniper Ridge Veterinary",
  contact: "",
  email: "office@juniper.example",
  send_to: ["office@juniper.example"],
  phone: "",
  tax_id: "",
  address_line1: "",
  address_line2: "",
  city: "",
  region: "",
  postcode: "",
  country: "",
  terms_days: 0,
  portal: {
    standing: "never",
    at: null,
    contact: { standing: "never", at: null, password: false },
    people: 1,
    signers: 1,
  },
  tax: { by: "location", rates: [], none: "no_place", bad_number: false },
};

// harborListed and juniperListed are those customers as the list shows them: Harbor owes, some of it late, and Juniper
// owes nothing. Neither has a subscription or is on autopay.
export const harborListed: Listed = {
  ...harbor,
  owed: [{ currency: "USD", total: 360750 }],
  overdue: [{ currency: "USD", total: 120000 }],
  credit: 0,
  subscription: null,
  autopay: { status: "off", method: null, failing: null },
};
export const juniperListed: Listed = {
  ...juniper,
  owed: [],
  overdue: [],
  credit: 0,
  subscription: null,
  autopay: { status: "off", method: null, failing: null },
};

// harborAccount is where harbor stands on December 8: two invoices open, the older late, and the year's balance.
export const harborAccount: Account = {
  today: "2026-12-08",
  currency: "USD",
  owed: [{ currency: "USD", total: 360750 }],
  late: [{ currency: "USD", total: 120000 }],
  billed: [{ currency: "USD", total: 945000 }],
  open: [
    {
      number: "INV-2026-0001",
      title: "Website care, October",
      status: "overdue",
      issued_on: "2026-10-21",
      due_on: "2026-11-20",
      currency: "USD",
      total: 120000,
      balance: 120000,
      clearing: 0,
    },
    {
      number: "INV-2026-0003",
      title: "Patient portal integration",
      status: "due",
      issued_on: "2026-12-08",
      due_on: "2027-01-07",
      currency: "USD",
      total: 240750,
      balance: 240750,
      clearing: 0,
    },
  ],
  next_due: "2027-01-07",
  overdue: 1,
  history: {
    from: "2025-12-08",
    to: "2026-12-08",
    opening: 0,
    steps: [
      { on: "2026-10-21", balance: 120000 },
      { on: "2026-12-08", balance: 360750 },
    ],
  },
  subscription: null,
};

// choices are what the form offers a business that bills everyone in US dollars, and takes cards, PayPal and bank
// accounts online, autopay charging each.
export const choices: Choices = {
  currencies: ["USD"],
  choose: false,
  currency: "USD",
  languages: ["en"],
  language: "en",
  terms: [0, 7, 15, 30, 45, 60],
  terms_days: 15,
  countries: ["CA", "GB", "US"],
  regions: { US: ["ME", "NH", "VT"], CA: ["ON", "QC"] },
  ask_certificate: true,
  reminders: { before: true, after: [3, 7, 14] },
  late_fee: null,
  card_fee: null,
  paypal_fee: null,
  invite: true,
  saving: {
    USD: { ways: ["card", "paypal", "bank_account"], autopay: ["card", "paypal", "bank_account"] },
  },
};

// The notes on harbor: one pinned, one not.
export const notes: Note[] = [
  {
    id: 2,
    author_name: "Sam Ortiz",
    body: "Call Dana before any on-site visit.",
    pinned: true,
    created_at: "2026-12-07T15:00:00Z",
  },
  {
    id: 1,
    author_name: "Alex Rivera",
    body: "The second office opens in February.",
    pinned: false,
    created_at: "2026-12-06T15:00:00Z",
  },
];

// entry is one thing that happened with harbor.
export const entry = (id: number, action: string, more: Partial<Entry> = {}): Entry => ({
  id,
  occurred_at: "2026-12-07T15:00:00Z",
  actor_kind: "staff",
  actor_name: "Sam Ortiz",
  action,
  details: {},
  ...more,
});

// Harbor & Pine Dental's people, as its People tab lists them, as drawn: Dana Whitfield, the contact, who owns the
// account; Dr. Nora Fields, who approves quotes; Jamie Cole of Cole Bookkeeping, who pays the invoices, and pays two
// other customers' with the same sign-in; and the front desk, who gets copies of the invoices alone.
const person = (id: number, over: Partial<Person>): Person => ({
  id,
  name: "",
  email: "",
  firm: "",
  title: "",
  role: "pays",
  contact: false,
  signs_in: true,
  invoices: false,
  receipts: false,
  quotes: false,
  reminders: false,
  visited_at: null,
  also: [],
  ...over,
});
export const danaPerson = person(1, {
  name: "Dana Whitfield",
  email: "billing@harborpine.example",
  title: "Office manager",
  role: "owner",
  contact: true,
  invoices: true,
  receipts: true,
  quotes: true,
  reminders: true,
  visited_at: "2026-12-06T14:12:00Z",
});
export const noraPerson = person(2, {
  name: "Dr. Nora Fields",
  email: "nora@harborpine.example",
  title: "Practice owner",
  role: "quotes",
  quotes: true,
  visited_at: "2026-12-01T16:00:00Z",
});
export const jamiePerson = person(3, {
  name: "Jamie Cole",
  email: "jamie.cole@bookkeeping.example",
  firm: "Cole Bookkeeping",
  title: "Outside bookkeeper",
  invoices: true,
  receipts: true,
  reminders: true,
  visited_at: "2026-11-02T15:30:00Z",
  also: [
    { slug: "bluebird-bakery", name: "Bluebird Bakery", role: "pays" },
    { slug: "ember-oak-bistro", name: "Ember & Oak Bistro", role: "owner" },
  ],
});
export const frontDesk = person(4, {
  name: "Front desk",
  email: "frontdesk@harborpine.example",
  role: "email",
  signs_in: false,
  invoices: true,
});
export const harborPeople = (): Person[] => [danaPerson, noraPerson, jamiePerson, frontDesk];
