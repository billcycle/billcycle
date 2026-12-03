// SPDX-License-Identifier: Apache-2.0
// Credit notes for the tests, as the API sends them: the drawing's Summit Peak HOA, whose credit note is kept as
// credit, Brightwater Orthodontics, whose was applied in full to the next invoice sent, and Willow Creek Vineyard, whose
// was refunded to the card they paid with.

import type {
  CreditNote,
  CreditNoteList,
  Customer,
  Holding,
  InvoiceChoice,
  Listed,
  Paid,
  Worked,
} from "@/features/credit-notes/api";
import type { Tax } from "@/features/invoices/api";

export const summit: Customer = {
  slug: "summit-peak-hoa",
  name: "Summit Peak HOA",
  contact: "Gerald Fitch",
  email: "board@summitpeak.example",
  send_to: ["board@summitpeak.example"],
  country: "US",
  region: "VT",
};

export const brightwater: Customer = {
  slug: "brightwater-orthodontics",
  name: "Brightwater Orthodontics",
  contact: "Dr. Kim Tran",
  email: "office@brightwaterortho.example",
  send_to: ["office@brightwaterortho.example"],
  country: "US",
  region: "NH",
};

export const willow: Customer = {
  slug: "willow-creek-vineyard",
  name: "Willow Creek Vineyard",
  contact: "Anna Bauer",
  email: "anna@willowcreekwine.example",
  send_to: ["anna@willowcreekwine.example"],
  country: "US",
  region: "VT",
};

export const oldMill: Customer = {
  slug: "old-mill-brewing",
  name: "Old Mill Brewing Co.",
  contact: "Theo Marsh",
  email: "theo@oldmillbrewing.example",
  send_to: ["theo@oldmillbrewing.example"],
  country: "US",
  region: "VT",
};

// kept is CN-2026-0007, $150.00 kept as Summit Peak HOA's credit.
export const kept: Listed = {
  number: "CN-2026-0007",
  status: "open",
  reason: "Community website down Nov 12–14",
  issued_on: "2026-12-02",
  currency: "USD",
  amount: 15_000,
  total: 15_000,
  unused: 15_000,
  customer: summit,
  applied: [],
  refunds: [],
  voided_on: "",
  taken_back: 0,
};

// used is CN-2026-0001, all $221.00 of it applied to INV-2026-0068 as that invoice was sent.
export const used: Listed = {
  number: "CN-2026-0001",
  status: "applied",
  reason: "Duplicate seat billed in January",
  issued_on: "2026-02-10",
  currency: "USD",
  amount: 22_100,
  total: 22_100,
  unused: 0,
  customer: brightwater,
  applied: [
    { invoice: "INV-2026-0068", on: "2026-03-01", at: "2026-03-01T11:00:00Z", amount: 22_100, by: "", how: "sent" },
  ],
  refunds: [],
  voided_on: "",
  taken_back: 0,
};

// mastercard is Willow Creek Vineyard's payment by Mastercard ••8812, which their credit note went back through.
export const mastercard: Paid = {
  number: "PAY-2026-0301",
  method: "card",
  reference: "",
  card: "mastercard",
  bank: "",
  last4: "8812",
  online: true,
  received_on: "2026-10-02",
  payer_email: "",
};

// check is Summit Peak HOA's check 3134, recorded by hand, which their credit note can go back through.
export const check: Paid = {
  number: "PAY-2026-0412",
  method: "check",
  reference: "3134",
  card: "",
  bank: "",
  last4: "",
  online: false,
  received_on: "2026-11-20",
  payer_email: "",
};

// paypal is Blue Heron Inn's payment with PayPal, from stay@blueheroninn.example, which their credit note can go back
// through.
export const paypal: Paid = {
  number: "PAY-2026-0418",
  method: "paypal",
  reference: "",
  card: "",
  bank: "",
  last4: "",
  online: true,
  received_on: "2026-12-03",
  payer_email: "stay@blueheroninn.example",
};

// refunded is CN-2026-0006, all $210.00 of it refunded to Willow Creek Vineyard's Mastercard on November 27, as drawn.
export const refunded: Listed = {
  number: "CN-2026-0006",
  status: "refunded",
  reason: "Wine club page late for the fall release",
  issued_on: "2026-10-12",
  currency: "USD",
  amount: 21_000,
  total: 21_000,
  unused: 0,
  customer: willow,
  applied: [],
  refunds: [{ amount: 21_000, on: "2026-11-27", at: "2026-11-27T17:41:00Z", by: "Sam Ortiz", payment: mastercard }],
  voided_on: "",
  taken_back: 0,
};

export function noteList(items: Listed[], over: Partial<CreditNoteList> = {}): CreditNoteList {
  return {
    items,
    total: items.length,
    limit: 50,
    offset: 0,
    figures: {
      issued: { count: 7, amounts: [{ currency: "USD", amount: 167_100 }] },
      applied: { count: 5, amounts: [{ currency: "USD", amount: 131_100 }] },
      refunded: { count: 1, amounts: [{ currency: "USD", amount: 21_000 }] },
      held: { count: 1, amounts: [{ currency: "USD", amount: 15_000 }] },
    },
    today: "2026-12-08",
    ...over,
  };
}

// The drawing's row of Account credit: Summit Peak HOA's credit note, which comes off their invoice on January 1.
export const holding: Holding = {
  customer: summit,
  note: { number: "CN-2026-0007", reason: "Community website down Nov 12–14" },
  amount: 15_000,
  currency: "USD",
  next: { on: "2027-01-01", amount: 12_000 },
  use_on: "INV-2026-0432",
};

// The history of CN-2026-0007: issued by Sam Ortiz, and emailed a minute later.
export function creditNote(over: Partial<CreditNote> = {}): CreditNote {
  return {
    ...kept,
    taxable: false,
    tax_total: 0,
    taxes: [],
    invoice: "",
    issued_by: "Sam Ortiz",
    issued_at: "2026-12-02T19:29:00Z",
    voided_by: "",
    voided_at: null,
    next: { on: "2027-01-01", amount: 12_000 },
    use_on: "INV-2026-0432",
    back: null,
    history: [
      {
        occurred_at: "2026-12-02T19:30:00Z",
        actor_kind: "system",
        actor_name: "BillCycle",
        action: "credit_notes.emailed",
        details: { to: "board@summitpeak.example" },
      },
      {
        occurred_at: "2026-12-02T19:29:00Z",
        actor_kind: "staff",
        actor_name: "Sam Ortiz",
        action: "credit_notes.issued",
        details: {
          number: "CN-2026-0007",
          customer: "Summit Peak HOA",
          amount: 15_000,
          currency: "USD",
          reason: "Community website down Nov 12–14",
          to: ["board@summitpeak.example"],
        },
      },
    ],
    ...over,
  };
}

// Old Mill Brewing's rates, as the drawing's New credit note has them.
export const vermont: Tax = {
  kind: "state",
  region: "VT",
  town: "",
  name: "",
  rate: "6",
  base: 10_000,
  amount: 0,
  registration: "",
};
export const woodstock: Tax = {
  kind: "local",
  region: "VT",
  town: "Woodstock",
  name: "",
  rate: "1",
  base: 10_000,
  amount: 0,
  registration: "",
};

// Old Mill Brewing's two open invoices: INV-2026-0322, owing all of its $780.00, which had no tax, and INV-2026-0433.
export const fallMenu: InvoiceChoice = {
  number: "INV-2026-0322",
  title: "Website changes, fall menu",
  total: 78_000,
  taxed: false,
  balance: 78_000,
  clearing: 0,
  payable: 78_000,
  currency: "USD",
};
export const care: InvoiceChoice = {
  number: "INV-2026-0433",
  title: "Website care",
  total: 21_200,
  taxed: true,
  balance: 21_200,
  clearing: 0,
  payable: 21_200,
  currency: "USD",
};

export function worked(over: Partial<Worked> = {}): Worked {
  return {
    number: "CN-2026-0008",
    customer: null,
    invoices: [],
    invoice: null,
    currency: "",
    rates: [],
    none: "",
    amount: 0,
    tax_total: 0,
    total: 0,
    limit: 0,
    owes: 0,
    after: 0,
    back: null,
    ...over,
  };
}
