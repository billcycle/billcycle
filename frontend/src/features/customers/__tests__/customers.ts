// SPDX-License-Identifier: Apache-2.0
// Customers for the tests of the customer pages, as the API sends them.

import type { Choices, Customer, Entry, Listed, Note } from "@/features/customers/api";

// harbor is a customer in Maine, with a second address for their invoices, who pays Maine's sales tax.
export const harbor: Customer = {
  slug: "harbor-pine-dental",
  name: "Harbor & Pine Dental",
  contact: "Dana Whitfield",
  email: "billing@harborpine.example",
  send_to: ["billing@harborpine.example", "dana@harborpine.example"],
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
  portal: { standing: "visited", at: "2026-12-04T19:12:00Z", password: false },
  tax: { by: "location", rates: [{ kind: "state", region: "ME", town: "", name: "", rate: "5.5" }], none: "" },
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
  portal: { standing: "never", at: null, password: false },
  tax: { by: "location", rates: [], none: "no_place" },
};

// harborListed and juniperListed are those customers as the list shows them: Harbor owes, some of it late, and Juniper
// owes nothing.
export const harborListed: Listed = {
  ...harbor,
  owed: [{ currency: "USD", total: 360750 }],
  overdue: [{ currency: "USD", total: 120000 }],
};
export const juniperListed: Listed = { ...juniper, owed: [], overdue: [] };

// choices are what the form offers a business that bills everyone in US dollars.
export const choices: Choices = {
  currencies: ["USD"],
  choose: false,
  currency: "USD",
  languages: ["en"],
  language: "en",
  terms: [0, 7, 15, 30, 45, 60],
  terms_days: 15,
  countries: ["CA", "GB", "US"],
  us_regions: ["ME", "NH", "VT"],
  ask_certificate: true,
  reminders: { before: true, after: [3, 7, 14] },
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
