// SPDX-License-Identifier: Apache-2.0
// Invoices for the tests of the invoice pages, as the API sends them.

import type {
  Billed,
  Choices,
  CustomerRef,
  Draft,
  InvoicePage,
  Listed,
  PaidBy,
  Schedule,
  Sent,
  Worked,
} from "@/features/invoices/api";
import type { Opened } from "@/features/links/api";
import type { Product } from "@/features/products/api";

export const harborRef: CustomerRef = { slug: "harbor-pine-dental", name: "Harbor & Pine Dental" };
export const kestrelRef: CustomerRef = { slug: "kestrel-law", name: "Kestrel Law" };

// listedDraft is a draft to Harbor & Pine Dental, with a title, as the list shows it.
export const listedDraft: Listed = {
  id: 4,
  number: "",
  status: "draft",
  title: "Website care, December",
  customer: harborRef,
  issued_on: "2026-12-07",
  due_on: "2026-12-22",
  currency: "USD",
  total: 103869,
  balance: 0,
  clearing: 0,
  updated_at: "2026-12-07T16:00:00Z",
  schedule: null,
  autopay: "",
  held_by: "",
};

// listedSent is an invoice sent to Kestrel Law, without a title, and due.
export const listedSent: Listed = {
  id: 3,
  number: "INV-2026-0001",
  status: "due",
  title: "",
  customer: kestrelRef,
  issued_on: "2026-11-30",
  due_on: "2026-12-30",
  currency: "USD",
  total: 62000,
  balance: 62000,
  clearing: 0,
  updated_at: "2026-11-30T15:00:00Z",
  schedule: null,
  autopay: "",
  held_by: "",
};

// listedOverdue is an invoice sent to Harbor & Pine Dental that was due on November 19, nineteen days before the list's
// today.
export const listedOverdue: Listed = {
  id: 2,
  number: "INV-2026-0002",
  status: "overdue",
  title: "Website care, October",
  customer: harborRef,
  issued_on: "2026-10-20",
  due_on: "2026-11-19",
  currency: "USD",
  total: 50000,
  balance: 50000,
  clearing: 0,
  updated_at: "2026-10-20T15:00:00Z",
  schedule: null,
  autopay: "",
  held_by: "",
};

// listedVoid is an invoice sent to Kestrel Law and voided, which owes nothing.
export const listedVoid: Listed = {
  id: 1,
  number: "INV-2026-0003",
  status: "void",
  title: "Network survey",
  customer: kestrelRef,
  issued_on: "2026-12-01",
  due_on: "2026-12-31",
  currency: "USD",
  total: 45000,
  balance: 0,
  clearing: 0,
  updated_at: "2026-12-02T15:00:00Z",
  schedule: null,
  autopay: "",
  held_by: "",
};

// invoicePage is a page of invoices as the list sends it, counted as the server counts them with no filters, with what
// those of them open come to, in each currency, US dollars first.
export function invoicePage(items: Listed[], more: Partial<InvoicePage> = {}): InvoicePage {
  const owed = new Map<string, number>([["USD", 0]]);
  for (const i of items.filter((i) => i.status === "due" || i.status === "overdue")) {
    owed.set(i.currency, (owed.get(i.currency) ?? 0) + i.total);
  }
  return {
    items,
    total: items.length,
    limit: 50,
    offset: 0,
    counts: {
      all: items.length,
      draft: items.filter((i) => i.status === "draft").length,
      due: items.filter((i) => i.status === "due").length,
      overdue: items.filter((i) => i.status === "overdue").length,
      paid: items.filter((i) => i.status === "paid").length,
      void: items.filter((i) => i.status === "void").length,
      this_year: items.length,
    },
    customers: [...new Map(items.map((i) => [i.customer.slug, i.customer])).values()],
    today: "2026-12-08",
    outstanding: [...owed].filter(([, total]) => total > 0).map(([currency, total]) => ({ currency, total })),
    ...more,
  };
}

// choices are what the editor offers a business in Vermont that bills in US dollars, by where each customer is.
export const choices: Choices = {
  today: "2026-12-08",
  time_zone: "America/New_York",
  next_number: "INV-2026-0002",
  currency: "USD",
  terms: [0, 7, 15, 30, 45, 60],
  terms_days: 30,
  tax_by: "location",
  show_rates: false,
  tax_heading: false,
  note: "Thank you for your business.",
  business: {
    name: "Fjord Works",
    legal_name: "Fjord Works LLC",
    address: "12 Church Street\nBurlington, VT 05401",
    tax_number: "83-1234567",
    email: "billing@fjordworks.example",
    phone: "(802) 555-0140",
    website: "",
    date_format: "month_day_year",
    logo: "",
  },
  paying: null,
  least: 0,
  bank_currency: "USD",
  paypal_refuses: ["HUF", "TWD", "KRW", "BRL", "MYR", "CNY"],
  customers: [harborRef, kestrelRef],
  late_fee: null,
};

// draft is the draft listed above as the editor opens it: a service, a taxed workstation, and 10% off both, with
// Maine's sales tax on what is left of the workstation.
export const draft: Draft = {
  id: 4,
  status: "draft",
  customer: harborRef,
  send_to: ["billing@harborpine.example", "dana@harborpine.example"],
  title: "Website care, December",
  issued_on: "2026-12-07",
  terms_days: 15,
  due_on: "2026-12-22",
  currency: "USD",
  note: "",
  terms_text: "",
  lines: [
    {
      kind: "item",
      product: "web-care",
      description: "Website care",
      details: "Updates, backups and monitoring",
      quantity: 1000,
      unit_price: 50000,
      taxable: false,
      discount_percent: 0,
      discount_amount: 0,
      amount: 50000,
      time_ref: "",
      minutes: 0,
    },
    {
      kind: "item",
      product: "",
      description: "Desktop workstation",
      details: "",
      quantity: 1000,
      unit_price: 62000,
      taxable: true,
      discount_percent: 0,
      discount_amount: 0,
      amount: 62000,
      time_ref: "",
      minutes: 0,
    },
    {
      kind: "discount",
      product: "",
      description: "Discount",
      details: "",
      quantity: 0,
      unit_price: 0,
      taxable: false,
      discount_percent: 10000,
      discount_amount: 0,
      amount: -11200,
      time_ref: "",
      minutes: 0,
    },
  ],
  taxes: [
    { kind: "state", region: "ME", town: "", name: "", rate: "5.5", base: 55800, amount: 3069, registration: "" },
  ],
  subtotal: 100800,
  tax_total: 3069,
  total: 103869,
  project: null,
  created_by: "Sam Ortiz",
  created_at: "2026-12-07T16:00:00Z",
  updated_at: "2026-12-07T16:00:00Z",
  schedule: null,
  reminders: true,
  autopay: false,
  subscription: null,
  late_fees: true,
  held_by: "",
  ways_off: [],
  parts: true,
  deposit: null,
  fields: {},
};

// schedule is the draft's send, as Sam Ortiz scheduled it for eight tomorrow morning where the business is, in Vermont,
// to both of its addresses: waiting to be made, unless more says it could not be.
export function schedule(more: Partial<Schedule> = {}): Schedule {
  return {
    send_at: "2026-12-09T13:00:00Z",
    local: "2026-12-09T08:00",
    scheduled_by: "Sam Ortiz",
    to: ["billing@harborpine.example", "dana@harborpine.example"],
    failed_at: null,
    problem: "",
    ...more,
  };
}

// worked is what the server works out for lines and taxes given in amounts: each line's amount, and the totals.
export function worked(lines: number[], more: Partial<Worked> = {}): Worked {
  const subtotal = lines.reduce((sum, n) => sum + n, 0);
  return {
    lines,
    subtotal,
    taxes: [],
    tax_total: 0,
    total: subtotal,
    none: "",
    by: "location",
    including_tax: false,
    ...more,
  };
}

// product is a product on the price list, priced in US dollars, as the Add a line menu offers it.
export function product(more: Partial<Product> = {}): Product {
  return {
    slug: "desktop-workstation",
    name: "Desktop workstation",
    sku: "HW-7020",
    kind: "product",
    description: "Tower, 32 GB",
    unit: "",
    price: 62000,
    currency: "USD",
    taxable: true,
    archived_at: null,
    created_at: "2026-12-07T14:00:00Z",
    updated_at: "2026-12-07T14:00:00Z",
    ...more,
  };
}

// billed is Harbor & Pine Dental as an invoice sent to them printed them.
export const billed: Billed = {
  name: "Harbor & Pine Dental",
  contact: "Dana Whitfield",
  email: "dana@harborpine.example",
  tax_id: "47-2918360",
  address_line1: "88 Commercial Street",
  address_line2: "",
  city: "Portland",
  region: "ME",
  postcode: "04101",
  country: "US",
};

// sentInvoice is the draft above as it was sent on December 7 and numbered, as its page shows it on December 8, due
// in two weeks: with the link staff copy, and what has happened to it, the latest first.
export function sentInvoice(more: Partial<Sent> = {}): Sent {
  return {
    id: 4,
    number: "INV-2026-0004",
    status: "due",
    today: "2026-12-08",
    customer: harborRef,
    send_to: ["billing@harborpine.example", "dana@harborpine.example"],
    title: draft.title,
    issued_on: draft.issued_on,
    terms_days: draft.terms_days,
    due_on: draft.due_on,
    currency: "USD",
    note: "",
    terms_text: "",
    lines: draft.lines.map((l) => ({ ...l, product: "" })),
    taxes: draft.taxes,
    subtotal: draft.subtotal,
    tax_total: draft.tax_total,
    total: draft.total,
    sent_at: new Date(2026, 11, 7, 12, 0).toISOString(),
    sent_by: "Sam Ortiz",
    voided_at: null,
    voided_by: "",
    void_reason: "",
    sent_as: {
      business: choices.business,
      customer: billed,
      show_rates: false,
      tax_heading: false,
      foot_note: "Thank you for your business.",
      language: "en",
      paying: null,
      fields: [],
      customer_fields: [],
    },
    staff_link: "https://billing.fjordworks.example/i/4-Hq2Lk7",
    linked: true,
    amount_paid: 0,
    amount_credit: 0,
    balance: draft.total,
    clearing: 0,
    paid_on: "",
    payments: [],
    receipt_to: ["office@harborpine.example", "dana@harborpine.example", "frontdesk@harborpine.example"],
    reminder_to: ["billing@harborpine.example", "dana@harborpine.example"],
    hand_methods: ["check", "transfer", "other"],
    payment_fields: [],
    history: [
      {
        occurred_at: new Date(2026, 11, 8, 10, 24).toISOString(),
        actor_kind: "customer",
        actor_name: "Dana Whitfield",
        action: "invoices.viewed",
        details: { email: "dana@harborpine.example" },
      },
      {
        occurred_at: new Date(2026, 11, 7, 12, 0).toISOString(),
        actor_kind: "staff",
        actor_name: "Sam Ortiz",
        action: "invoices.sent",
        details: { to: ["billing@harborpine.example", "dana@harborpine.example"] },
      },
      {
        occurred_at: new Date(2026, 11, 7, 11, 30).toISOString(),
        actor_kind: "staff",
        actor_name: "Sam Ortiz",
        action: "invoices.draft_changed",
        details: {},
      },
      {
        occurred_at: new Date(2026, 11, 7, 11, 0).toISOString(),
        actor_kind: "staff",
        actor_name: "Sam Ortiz",
        action: "invoices.draft_made",
        details: {},
      },
    ],
    autopay: "",
    late_fees: [],
    ways_off: [],
    deposit: null,
    ...more,
  };
}

// paidBy is a payment towards the invoice above as its Payments card lists it: Check 3134, which came in today and Sam
// Ortiz recorded, for all of it unless more says how much went to it.
export function paidBy(more: Partial<PaidBy> = {}): PaidBy {
  return {
    number: "PAY-2026-0001",
    credit_note: false,
    status: "succeeded",
    method: "check",
    reference: "3134",
    received_on: "2026-12-08",
    recorded_by: "Sam Ortiz",
    provider: "",
    card: "",
    last4: "",
    amount: draft.total,
    fee: 0,
    from_credit: false,
    applied_on: "",
    applied_by: "",
    autopay: false,
    payer_email: "",
    ...more,
  };
}

// openedInvoice is the same invoice as its link opens it.
export function openedInvoice(more: Partial<Opened> = {}): Opened {
  const s = sentInvoice();
  return {
    number: s.number,
    status: s.status,
    today: s.today,
    title: s.title,
    issued_on: s.issued_on,
    terms_days: s.terms_days,
    due_on: s.due_on,
    currency: s.currency,
    note: s.note,
    terms_text: s.terms_text,
    lines: s.lines,
    taxes: s.taxes,
    subtotal: s.subtotal,
    tax_total: s.tax_total,
    total: s.total,
    amount_paid: s.amount_paid,
    amount_credit: s.amount_credit,
    balance: s.balance,
    clearing: 0,
    paid_on: s.paid_on,
    sent_as: s.sent_as,
    late_fees: s.late_fees,
    deposit: s.deposit,
    ...more,
  };
}
