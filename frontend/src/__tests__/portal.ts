// SPDX-License-Identifier: Apache-2.0
// Somebody signed in to the portal, for the tests of the site's pages, and where their customer stands, as the API sends
// them. The day is the drawing's, December 6, 2026.

import type { PayOffer, PortalOverview } from "@/stores/portalAccount";
import type { PortalSession } from "@/stores/portalSession";

// dana is Harbor & Pine Dental's contact, signed in to its portal.
export const dana: PortalSession = {
  person: { name: "Dana Whitlock", first_name: "Dana", email: "office@harborpine.example" },
  customer: { name: "Harbor & Pine Dental", since: "2023-04-11", currency: "USD", language: "en" },
  viewing: null,
};

// viewed is Harbor & Pine Dental's portal as staff see it, viewing it as Dana does from the customer's page in admin.
export const viewed: PortalSession = {
  ...dana,
  viewing: { back: "/admin/customers/harbor-pine-dental", ends_at: "2026-12-06T15:02:00Z" },
};

// owing is Harbor & Pine Dental owing two invoices, neither late, as the drawing has it: the balance rose in November
// and again this month, after an invoice of last spring was voided.
export const owing: PortalOverview = {
  today: "2026-12-06",
  currency: "USD",
  owed: [{ currency: "USD", total: 429480 }],
  open: [
    {
      number: "INV-2026-0406",
      title: "Workstation replacements",
      issued_on: "2026-11-18",
      due_on: "2026-12-18",
      currency: "USD",
      total: 233730,
      balance: 233730,
      clearing: 0,
    },
    {
      number: "INV-2026-0435",
      title: "Patient portal integration, November",
      issued_on: "2026-12-03",
      due_on: "2027-01-02",
      currency: "USD",
      total: 195750,
      balance: 195750,
      clearing: 0,
    },
  ],
  next_due: "2026-12-18",
  overdue_since: "",
  overdue: 0,
  invoiced: true,
  history: {
    from: "2025-12-06",
    to: "2026-12-06",
    opening: 0,
    steps: [
      { on: "2026-03-02", balance: 40000 },
      { on: "2026-04-10", balance: 0 },
      { on: "2026-11-18", balance: 233730 },
      { on: "2026-12-03", balance: 429480 },
    ],
  },
};

// late is Ember & Oak Bistro owing two invoices, both late, and one carried over from before the year.
export const late: PortalOverview = {
  ...owing,
  owed: [{ currency: "USD", total: 34000 }],
  open: [
    {
      number: "INV-2026-0388",
      title: "Website & reservations, October",
      issued_on: "2026-10-15",
      due_on: "2026-11-14",
      currency: "USD",
      total: 17000,
      balance: 17000,
      clearing: 0,
    },
    {
      number: "INV-2026-0371",
      title: "Website & reservations, September",
      issued_on: "2026-09-15",
      due_on: "2026-11-20",
      currency: "USD",
      total: 17000,
      balance: 17000,
      clearing: 0,
    },
  ],
  next_due: "",
  overdue_since: "2026-11-14",
  overdue: 2,
  history: { from: "2025-12-06", to: "2026-12-06", opening: 17000, steps: [{ on: "2026-10-15", balance: 34000 }] },
};

// paid is Harbor & Pine Dental owing nothing, having been sent invoices that were voided.
export const paid: PortalOverview = {
  ...owing,
  owed: [],
  open: [],
  next_due: "",
  history: {
    from: "2025-12-06",
    to: "2026-12-06",
    opening: 0,
    steps: [
      { on: "2026-03-02", balance: 40000 },
      { on: "2026-04-10", balance: 0 },
    ],
  },
};

// fresh is a customer who has not been sent an invoice yet.
export const fresh: PortalOverview = {
  ...paid,
  invoiced: false,
  history: { from: "2025-12-06", to: "2026-12-06", opening: 0, steps: [] },
};

// offered is what Harbor & Pine Dental can pay online while it owes the two invoices of owing: all of it, by card, with
// the drawing's 3% card fee, and no part payments.
export const offered: PayOffer = {
  ready: true,
  currency: "USD",
  owed: 429480,
  invoices: [
    { number: "INV-2026-0406", owed: 233730 },
    { number: "INV-2026-0435", owed: 195750 },
  ],
  methods: ["card"],
  card_fee: { percent: 3, fixed: 0 },
  paypal_fee: { percent: 0, fixed: 0 },
  least: 0,
};
