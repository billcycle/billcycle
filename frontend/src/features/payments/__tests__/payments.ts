// SPDX-License-Identifier: Apache-2.0
// Payments for the tests of the payment pages, as the API sends them.

import type {
  Autopaid,
  AutopayTry,
  BankEmail,
  ByCode,
  Charged,
  Choices,
  CustomerRef,
  DeclinedTry,
  FailedTry,
  InvoiceAutopay,
  Kept,
  KeptMethod,
  Listed,
  Open,
  OpenInvoice,
  Payment,
  PaymentPage,
  StaffAutopay,
  TrailEntry,
} from "@/features/payments/api";

export const harborRef: CustomerRef = { slug: "harbor-pine-dental", name: "Harbor & Pine Dental" };
export const kestrelRef: CustomerRef = { slug: "kestrel-law", name: "Kestrel Law" };
export const ospreyRef: CustomerRef = { slug: "osprey-charter", name: "Osprey Charter Services" };

// at is a moment in December 2026 as the server sends one, made from the time it was where the browser is: a page says
// a moment in the browser's zone, so at(9, 12) is said as 9:12 AM on the tests' today, December 8, wherever they run.
export const at = (hour: number, minute: number, day = 8): string =>
  new Date(2026, 11, day, hour, minute).toISOString();

// listedCheck is check 3134 from Kestrel Law, received on December 6 and recorded by Sam Ortiz, as the list shows it.
export const listedCheck: Listed = {
  number: "PAY-2026-0414",
  receipt: "RCT-2026-0414",
  status: "succeeded",
  customer: kestrelRef,
  received_on: "2026-12-06",
  method: "check",
  reference: "3134",
  recorded_by: "Sam Ortiz",
  provider: "",
  card: "",
  bank: "",
  last4: "",
  currency: "USD",
  amount: 115625,
  fee: 0,
  clears_on: "",
  failure: "",
  autopay: false,
};

// listedTransfer is a bank transfer from Harbor & Pine Dental, in Canadian dollars and received last year, with the
// wire's reference, which the way it came does not name.
export const listedTransfer: Listed = {
  number: "PAY-2025-0098",
  receipt: "RCT-2025-0098",
  status: "succeeded",
  customer: harborRef,
  received_on: "2025-12-30",
  method: "transfer",
  reference: "Wire 88213",
  recorded_by: "Lee Chen",
  provider: "",
  card: "",
  bank: "",
  last4: "",
  currency: "CAD",
  amount: 30000,
  fee: 0,
  clears_on: "",
  failure: "",
  autopay: false,
};

// listedOnline is Harbor & Pine Dental's payment of December 1, as the list shows it: $950.00 and a $28.50 card fee,
// paid online through Stripe with a Visa ending 4242.
export const listedOnline: Listed = {
  number: "PAY-2026-0398",
  receipt: "RCT-2026-0398",
  status: "succeeded",
  customer: harborRef,
  received_on: "2026-12-01",
  method: "card",
  reference: "",
  recorded_by: "",
  provider: "stripe",
  card: "visa",
  bank: "",
  last4: "4242",
  currency: "USD",
  amount: 95000,
  fee: 2850,
  clears_on: "",
  failure: "",
  autopay: false,
};

// listedClearing is a bank payment from Osprey Charter Services, started on December 4 through Stripe from its account
// at Ledyard Bank, which should clear about December 10, as the drawing's Clearing tab has it.
export const listedClearing: Listed = {
  number: "PAY-2026-0412",
  receipt: "RCT-2026-0412",
  status: "pending",
  customer: ospreyRef,
  received_on: "2026-12-04",
  method: "bank_account",
  reference: "",
  recorded_by: "",
  provider: "stripe",
  card: "",
  bank: "Ledyard Bank",
  last4: "3307",
  currency: "USD",
  amount: 65000,
  fee: 0,
  clears_on: "2026-12-10",
  failure: "",
  autopay: false,
};

// listedReturned is a bank payment from Harbor & Pine Dental that its bank returned, with the bank's reason.
export const listedReturned: Listed = {
  ...listedClearing,
  number: "PAY-2026-0409",
  receipt: "RCT-2026-0409",
  status: "failed",
  customer: harborRef,
  received_on: "2026-12-02",
  amount: 120000,
  clears_on: "",
  failure: "The bank account has insufficient funds to cover this payment.",
};

// paymentPage is a page of payments as the list sends it, counted as the server counts them, with what the page says
// above them: 14 payments this year, 5 of them made by autopay and 4 recorded by hand, bringing in $48,210.75,
// $21,145.90 in the last 30 days in 9 of them, and nothing clearing; the drawing's fees, $3,877.34 this year, $3,584.25
// of it on cards and $293.09 on PayPal, and what Stripe and PayPal kept, $4,151.11 and $309.33; through a server with
// Stripe and PayPal, unless more says otherwise.
export function paymentPage(items: Listed[], more: Partial<PaymentPage> = {}): PaymentPage {
  return {
    items,
    total: items.length,
    limit: 50,
    offset: 0,
    this_year: 14,
    this_year_autopay: 5,
    this_year_by_hand: 4,
    paid: [{ currency: "USD", amount: 4821075 }],
    fees: [{ currency: "USD", amount: 387734 }],
    fees_by: [
      { method: "card", sums: [{ currency: "USD", amount: 358425 }] },
      { method: "paypal", sums: [{ currency: "USD", amount: 29309 }] },
    ],
    kept: [{ currency: "USD", amount: 446044 }],
    kept_by: [
      { provider: "stripe", sums: [{ currency: "USD", amount: 415111 }] },
      { provider: "paypal", sums: [{ currency: "USD", amount: 30933 }] },
    ],
    providers: ["stripe", "paypal"],
    collected: [{ currency: "USD", amount: 2114590 }],
    collected_count: 9,
    clearing: [{ currency: "USD", amount: 0 }],
    clearing_count: 0,
    refunds: 0,
    failed: 0,
    ...more,
  };
}

// recordedEntry is the trail's entry for the check above: Sam Ortiz recorded it this morning, and the server wrote down
// with it what it was and the invoices it went to, as services/payments does. more and invoices change what it says.
export function recordedEntry(more: Partial<TrailEntry> = {}, invoices: unknown = paidInvoices()): TrailEntry {
  return {
    occurred_at: at(9, 12),
    actor_kind: "staff",
    actor_name: "Sam Ortiz",
    action: "payments.recorded",
    details: {
      number: "PAY-2026-0414",
      customer: "Kestrel Law",
      amount: 115625,
      currency: "USD",
      method: "check",
      reference: "3134",
      received_on: "2026-12-06",
      invoices,
    },
    ...more,
  };
}

// paidInvoices are the invoices the check went to, as its trail's entry writes them down: the first paid in full.
function paidInvoices(): unknown[] {
  return [
    { number: "INV-2026-0401", amount: 62000, paid: true },
    { number: "INV-2026-0402", amount: 53625, paid: false },
  ];
}

// payment is the check above as its page shows it: shared between two of Kestrel Law's invoices, with its trail.
export function payment(more: Partial<Payment> = {}): Payment {
  return {
    ...listedCheck,
    provider_payment: "",
    provider_charge: "",
    payer_email: "",
    provider_fee: null,
    provider_fee_currency: "",
    dispute_fee: null,
    dispute_fee_currency: "",
    fee_percent: 0,
    fee_fixed: 0,
    created_at: at(9, 12),
    paid: [
      {
        number: "INV-2026-0401",
        title: "Contract review, October",
        amount: 62000,
        from_credit: false,
        applied_on: "",
        applied_by: "",
        run_sent: null,
      },
      {
        number: "INV-2026-0402",
        title: "Contract review, November",
        amount: 53625,
        from_credit: false,
        applied_on: "",
        applied_by: "",
        run_sent: null,
      },
    ],
    credit: 0,
    give_back: 0,
    left_over: "",
    refunds: [],
    refundable: 115625,
    refundable_fee: 0,
    trail: [recordedEntry()],
    receipt_emails: [],
    events: [],
    dashboard_url: "",
    cleared_on: "",
    contact: "Maya Brooks",
    bank_emails: [],
    autopay_since: null,
    saved: null,
    fields: [],
    ...more,
  };
}

// paidOnlineEntry is the trail's entry for the payment below: Dana Whitlock paid it in the portal, and the server wrote
// down with it what it was, the card and the invoices it went to, as services/payments does. invoices changes those.
export function paidOnlineEntry(
  invoices: unknown = [{ number: "INV-2026-0407", amount: 95000, paid: true }],
): TrailEntry {
  return {
    occurred_at: at(6, 1, 1),
    actor_kind: "customer",
    actor_name: "Dana Whitlock",
    action: "payments.paid_online",
    details: {
      number: "PAY-2026-0398",
      customer: "Harbor & Pine Dental",
      amount: 95000,
      fee: 2850,
      currency: "USD",
      method: "card",
      card: "visa",
      last4: "4242",
      invoices,
    },
  };
}

// paidOnline is Harbor & Pine Dental's payment of December 1, as the drawing has it: $950.00 towards INV-2026-0407 and a
// 3% card fee on top, charged through Stripe to Dana Whitlock's Visa ••4242 in the portal, with its trail.
export function paidOnline(more: Partial<Payment> = {}): Payment {
  return {
    ...listedOnline,
    provider_payment: "pi_3Qd1h7o4cp7304",
    provider_charge: "",
    payer_email: "",
    provider_fee: null,
    provider_fee_currency: "",
    dispute_fee: null,
    dispute_fee_currency: "",
    fee_percent: 3,
    fee_fixed: 0,
    created_at: at(6, 1, 1),
    paid: [
      {
        number: "INV-2026-0407",
        title: "Managed IT & website care",
        amount: 95000,
        from_credit: false,
        applied_on: "",
        applied_by: "",
        run_sent: null,
      },
    ],
    credit: 0,
    give_back: 0,
    left_over: "",
    refunds: [],
    refundable: 95000 + 2850,
    refundable_fee: 2850,
    trail: [paidOnlineEntry()],
    receipt_emails: [],
    events: [],
    dashboard_url: "",
    cleared_on: "",
    contact: "Dana Whitlock",
    bank_emails: [],
    autopay_since: null,
    saved: null,
    fields: [],
    ...more,
  };
}

// paidWithPayPal is the same payment paid with PayPal instead, as the drawing's PayPal has it: from Dana Whitlock's
// PayPal account, with PayPal's 3.5% fee on top, named by PayPal's order and its capture, which PayPal confirmed.
export function paidWithPayPal(more: Partial<Payment> = {}): Payment {
  const entry = paidOnlineEntry();
  return paidOnline({
    method: "paypal",
    provider: "paypal",
    card: "",
    last4: "",
    fee: 3325,
    fee_percent: 3.5,
    provider_payment: "5O190127TN364715T",
    provider_charge: "7KX40912TB3385519",
    payer_email: "dana@harborpine.example",
    refundable: 95000 + 3325,
    refundable_fee: 3325,
    trail: [{ ...entry, details: { ...entry.details, fee: 3325, method: "paypal", card: "", last4: "" } }],
    events: [
      {
        event: "WH-2AB45678CD901234E",
        provider: "paypal",
        type: "PAYMENT.CAPTURE.COMPLETED",
        status: "processed",
        handled: false,
        received_at: at(6, 2, 1),
      },
    ],
    ...more,
  });
}

// bankStartedEntry is the trail's entry for the bank payment below: Rosa Delgado started it in the portal, and the
// server wrote down with it what it was, the bank, the day it should clear and the invoices it is for, as
// services/payments does. invoices changes those.
export function bankStartedEntry(
  invoices: unknown = [{ number: "INV-2026-0431", amount: 65000, paid: false }],
): TrailEntry {
  return {
    occurred_at: at(16, 38, 4),
    actor_kind: "customer",
    actor_name: "Rosa Delgado",
    action: "payments.bank_started",
    details: {
      number: "PAY-2026-0412",
      customer: "Osprey Charter Services",
      amount: 65000,
      fee: 0,
      currency: "USD",
      method: "bank_account",
      bank: "Ledyard Bank",
      last4: "3307",
      clears_on: "2026-12-10",
      invoices,
    },
  };
}

// clearingBank is Osprey Charter Services' bank payment of December 4, as the drawing's Bank, clearing has it: $650.00
// towards INV-2026-0431 from Ledyard Bank ••3307, which Rosa Delgado started in the portal, and which should clear
// about December 10, with what Stripe said of it.
export function clearingBank(more: Partial<Payment> = {}): Payment {
  return {
    ...listedClearing,
    provider_payment: "pi_3Qe7bk0412",
    provider_charge: "",
    payer_email: "",
    provider_fee: null,
    provider_fee_currency: "",
    dispute_fee: null,
    dispute_fee_currency: "",
    fee_percent: 0,
    fee_fixed: 0,
    created_at: at(16, 38, 4),
    paid: [
      {
        number: "INV-2026-0431",
        title: "Charter fuel, November",
        amount: 65000,
        from_credit: false,
        applied_on: "",
        applied_by: "",
        run_sent: null,
      },
    ],
    credit: 0,
    give_back: 0,
    left_over: "",
    refunds: [],
    refundable: 0,
    refundable_fee: 0,
    trail: [bankStartedEntry()],
    receipt_emails: [],
    events: [
      {
        event: "evt_processing",
        provider: "stripe",
        type: "payment_intent.processing",
        status: "processed",
        handled: false,
        received_at: at(16, 39, 4),
      },
    ],
    dashboard_url: "",
    cleared_on: "",
    contact: "Rosa Delgado",
    bank_emails: [bankEmail("bank_started", at(16, 40, 4))],
    autopay_since: null,
    saved: null,
    fields: [],
    ...more,
  };
}

// bankEmail is an email that told Rosa Delgado of the bank payment above, by template: that it started, or that the bank
// returned it, sent at sentAt, or waiting to go without one.
export function bankEmail(template: BankEmail["template"], sentAt: string | null): BankEmail {
  return {
    template,
    name: "Rosa Delgado",
    to: "rosa@ospreycharter.example",
    status: sentAt ? "sent" : "queued",
    sent_at: sentAt,
  };
}

// choices are what recording a payment offers on the tests' today: three customers, by name, and the four ways.
export const choices: Choices = {
  customers: [harborRef, kestrelRef, ospreyRef],
  methods: ["check", "transfer", "cash", "other"],
  today: "2026-12-08",
};

// lateInvoice and soonInvoice are the open invoices of Osprey Charter Services, the soonest due first: one due on
// September 6, 93 days before the tests' today, and one due in ten days that has been paid in part. $2,499.00 is owed
// on the two.
export const lateInvoice: OpenInvoice = {
  number: "INV-2026-0281",
  title: "Charter software, September",
  due_on: "2026-09-06",
  currency: "USD",
  total: 100000,
  balance: 100000,
  late_fees: 0,
  fees_total: 0,
};
export const soonInvoice: OpenInvoice = {
  number: "INV-2026-0402",
  title: "Charter software, November",
  due_on: "2026-12-18",
  currency: "USD",
  total: 200000,
  balance: 149900,
  late_fees: 0,
  fees_total: 0,
};

// openFor is the open invoices of Osprey Charter Services as recording a payment lists them, with the number the
// payment would take, and none of the business's fields asked of a payment from them, no subscription to make their
// next invoice and no portal, unless more says otherwise.
export function openFor(more: Partial<Open> = {}): Open {
  return {
    customer: ospreyRef,
    currency: "USD",
    invoices: [lateInvoice, soonInvoice],
    next: "PAY-2026-0415",
    today: "2026-12-08",
    send_to: ["will@ospreycharter.example"],
    payment_fields: [],
    next_invoice: "",
    portal: false,
    ...more,
  };
}

// visaKept is the Visa ••4242 Dana Whitlock saved in Harbor & Pine Dental's portal, good until the end of August 2028,
// as staff see it; bankKept is their Ledyard Bank ••3307.
export const visaKept: KeptMethod = {
  id: 7,
  method: "card",
  brand: "visa",
  bank: "",
  last4: "4242",
  exp_month: 8,
  exp_year: 2028,
  email: "",
  saved_at: at(10, 4, 2),
  saved_by: "Dana Whitlock",
  provider: "stripe",
};
export const bankKept: KeptMethod = {
  id: 9,
  method: "bank_account",
  brand: "",
  bank: "Ledyard Bank",
  last4: "3307",
  exp_month: 0,
  exp_year: 0,
  email: "",
  saved_at: at(10, 6, 2),
  saved_by: "Dana Whitlock",
  provider: "stripe",
};

// palKept is Harbor & Pine Dental's PayPal account, kept by PayPal, as staff see it.
export const palKept: KeptMethod = {
  id: 11,
  method: "paypal",
  brand: "",
  bank: "",
  last4: "",
  exp_month: 0,
  exp_year: 0,
  email: "office@harborpine.example",
  saved_at: at(10, 8, 2),
  saved_by: "Dana Whitlock",
  provider: "paypal",
};

// autopaid is a subscription of Harbor & Pine Dental's as their autopay names it: active, $950.00 a month on the 1st,
// and charging itself.
export function autopaid(id: number, more: Partial<Autopaid> = {}): Autopaid {
  return {
    id,
    name: "Managed IT & website care",
    status: "active",
    currency: "USD",
    amount: 95000,
    every_count: 1,
    every_unit: "months",
    on_day: 1,
    charges: true,
    ...more,
  };
}

// staffAutopay is Harbor & Pine Dental's autopay as staff are sent it: on, charging their Visa on the issue date, their
// choice, which Dana Whitlock agreed to in the portal, for their Managed IT & website care, whose next invoice it
// charges on January 1 with the card's 3% fee, and a declined charge tried again 3, 7 and 14 days after the first try.
// They can save a card or bank account for it, and Settings do not let staff turn it on with a support code. This year
// it made 11 charges, and none failed.
export function staffAutopay(more: Partial<StaffAutopay> = {}): StaffAutopay {
  return {
    status: "on",
    method: visaKept,
    charge_on: "issued",
    fixed: false,
    agreement: { how: "portal", agreed_by: "Dana Whitlock", agreed_at: at(10, 5, 1) },
    subscriptions: [autopaid(1)],
    next: { subscription: 1, on: "2027-01-01", total: 95000, fee: 2850, amount: 97850, currency: "USD" },
    contact: "Dana Whitfield",
    retries: [3, 7, 14],
    kinds: ["card", "bank_account"],
    codes: false,
    code: null,
    by_code: null,
    gave_up: "",
    left_out: "",
    this_year: { charges: 11, failed: 0 },
    ...more,
  };
}

// byCode is what a support code turns Harbor & Pine Dental's autopay on with: their Visa, on the issue date, their
// choice, its first charge on January 1 with the card's 3% fee, the code going to office@harborpine.example.
export function byCode(more: Partial<ByCode> = {}): ByCode {
  return {
    send_to: "office@harborpine.example",
    method: visaKept,
    charge_on: "issued",
    fixed: false,
    next: { subscription: 1, on: "2027-01-01", total: 95000, fee: 2850, amount: 97850, currency: "USD" },
    ...more,
  };
}

// autopayByCode is Harbor & Pine Dental's autopay while it is off, with Settings letting staff turn it on with a
// support code, and none sent yet.
export function autopayByCode(more: Partial<StaffAutopay> = {}): StaffAutopay {
  return autopayOff({ subscriptions: [autopaid(1, { charges: false })], codes: true, by_code: byCode(), ...more });
}

// autopayOff is a customer's autopay while it is off, which charges nothing, for a customer with no subscription.
export function autopayOff(more: Partial<StaffAutopay> = {}): StaffAutopay {
  return staffAutopay({ status: "off", method: null, agreement: null, subscriptions: [], next: null, ...more });
}

// kept is what staff are sent of Harbor & Pine Dental's saved cards and bank accounts: their Visa, kept by Stripe, which
// takes payments; in US dollars, in which Settings › Payments offers cards and bank accounts, a card with a 3% fee, and
// PayPal's 3.5% for when PayPal takes payments too; and Dana Whitlock to agree to a charge.
export function kept(more: Partial<Kept> = {}): Kept {
  return {
    saved: [visaKept],
    provider: "stripe",
    ready: true,
    currency: "USD",
    methods: ["card", "bank_account"],
    card_fee: { percent: 3, fixed: 0 },
    paypal_fee: { percent: 3.5, fixed: 0 },
    paypal: false,
    contact: "Dana Whitlock",
    ...more,
  };
}

// chargedEntry is the trail's entry for the charge below: Sam Ortiz charged Harbor & Pine Dental's Visa for
// INV-2026-0406 with their agreement, which the server wrote down as a payment made online, charged.
export function chargedEntry(): TrailEntry {
  return {
    occurred_at: at(11, 20, 8),
    actor_kind: "staff",
    actor_name: "Sam Ortiz",
    action: "payments.paid_online",
    details: {
      number: "PAY-2026-0415",
      customer: "Harbor & Pine Dental",
      amount: 233730,
      fee: 7012,
      currency: "USD",
      method: "card",
      card: "visa",
      last4: "4242",
      charged: true,
      invoices: [{ number: "INV-2026-0406", amount: 233730, paid: true }],
    },
  };
}

// chargedVisa is the payment charging that Visa for INV-2026-0406 made: its $2,337.30 and a 3% card fee of $70.12 on
// top, charged by Sam Ortiz, as its page shows it.
export function chargedVisa(more: Partial<Payment> = {}): Payment {
  return paidOnline({
    number: "PAY-2026-0415",
    received_on: "2026-12-08",
    recorded_by: "Sam Ortiz",
    amount: 233730,
    fee: 7012,
    provider_payment: "pi_3Qf2c8charge0415",
    provider_charge: "",
    payer_email: "",
    created_at: at(11, 20, 8),
    paid: [
      {
        number: "INV-2026-0406",
        title: "Workstation replacements",
        amount: 233730,
        from_credit: false,
        applied_on: "",
        applied_by: "",
        run_sent: null,
      },
    ],
    refundable: 233730 + 7012,
    refundable_fee: 7012,
    trail: [chargedEntry()],
    ...more,
  });
}

// charged is the charge's answer, with that payment.
export const charged: Charged = { reference: "try-0415", status: "succeeded", payment: chargedVisa() };

// declinedTry is autopay's try numbered attempt at INV-2026-0004, the bank declining Visa ••4242 for want of funds, at
// 7:01 AM on the day given (December's).
export function declinedTry(attempt: number, day: number, more: Partial<AutopayTry> = {}): AutopayTry {
  return {
    attempt,
    at: at(7, 1, day),
    status: "failed",
    amount: 106985,
    fee: 3116,
    currency: "USD",
    method: "card",
    card: "visa",
    bank: "",
    last4: "4242",
    code: "insufficient_funds",
    reason: "Your card has insufficient funds.",
    by: "",
    payment: "",
    payer_email: "",
    ...more,
  };
}

// retryingAutopay is where autopay is with INV-2026-0004 once the bank declined it twice, on December 2 and yesterday:
// it tries again on December 9, of four tries, charging Visa ••4242 what it tried before, and Dana Whitlock was asked to
// update the card.
export function retryingAutopay(more: Partial<InvoiceAutopay> = {}): InvoiceAutopay {
  return {
    invoice: "INV-2026-0004",
    customer: harborRef,
    state: "retrying",
    on: "2026-12-02",
    next: "2026-12-09",
    of: 4,
    tries: [declinedTry(1, 2), declinedTry(2, 7)],
    contact: "Dana Whitlock",
    asked: true,
    after_last: "keep_due",
    method: visaKept,
    paused: false,
    amount: 106985,
    fee: 3116,
    ...more,
  };
}

// failedTry is a try of autopay's at INV-2026-0004 that the bank declined, as Payments' Failed tab lists it, of four
// tries in all; more changes it, as the latest's next try, which only it has.
export function failedTry(attempt: number, day: number, more: Partial<FailedTry> = {}): FailedTry {
  return { ...declinedTry(attempt, day), invoice: "INV-2026-0004", customer: harborRef, next: "", of: 4, ...more };
}

// declinedTryPage is the second of them, yesterday's, on its own page: the latest, which autopay tries again on
// December 9, the third of 4, as it said when the bank declined it; with the card it charged, still saved, the email
// that told Dana Whitlock, and Stripe's event. more changes it.
export function declinedTryPage(more: Partial<DeclinedTry> = {}): DeclinedTry {
  return {
    ...declinedTry(2, 7),
    invoice: "INV-2026-0004",
    title: "Website care, December",
    invoice_status: "due",
    customer: harborRef,
    contact: "Dana Whitlock",
    state: "retrying",
    of: 4,
    next: "2026-12-09",
    latest: true,
    said: "2026-12-09",
    paused: false,
    fee_percent: 3,
    fee_fixed: 0,
    provider: "stripe",
    charged: visaKept,
    emails: [{ name: "Dana Whitlock", to: "dana@harborpine.example", status: "sent", sent_at: at(7, 2, 7) }],
    events: [
      {
        event: "evt_3Qd9",
        provider: "stripe",
        type: "payment_intent.payment_failed",
        status: "processed",
        handled: false,
        received_at: at(7, 1, 7),
      },
    ],
    ...more,
  };
}
