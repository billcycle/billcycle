// SPDX-License-Identifier: Apache-2.0
import { call } from "@/api/http";
import type { Standing } from "@/features/invoices/api";
import type { PaymentStatus } from "@/features/payments/api";
import type { Standing as QuoteStanding } from "@/features/quotes/api";
import type { Status, Unit } from "@/features/subscriptions/api";
import type { Owed } from "@/stores/overdue";

// CustomerHit is a customer as the search box shows one (customerHit): their name, their contact and email to tell two
// alike apart, whether they are archived (only one opened lately can be), and what they owe in each currency, empty
// when nothing.
export interface CustomerHit {
  slug: string;
  name: string;
  contact: string;
  email: string;
  archived: boolean;
  owed: Owed[];
}

// CustomerRef names the customer an invoice is to, or whose invoices a search found every one of (customerRef).
export interface CustomerRef {
  slug: string;
  name: string;
}

// InvoiceHit is an invoice as the box shows one (invoiceHit): its number, empty on a draft, which has none yet; where it
// stands on the business's day; whether a draft is waiting to be sent at a time chosen; what it is for and who it is
// to; its total and what is left to pay of it (nothing on a draft, a paid or a void invoice) in its currency's minor
// units; the day it is due; the day the last of it was paid, empty until it is; and where autopay is with it, empty
// when autopay never charged it, with the day it tries it next while it retries it.
export interface InvoiceHit {
  id: number;
  number: string;
  status: Standing;
  scheduled: boolean;
  title: string;
  customer: CustomerRef;
  currency: string;
  total: number;
  balance: number;
  due_on: string;
  paid_on: string;
  autopay: string;
  next_try: string;
}

// QuoteHit is a quote as the box shows one (quoteHit): its number, where it stands on the business's day, what it is for
// and who it is for, and what it comes to once, with tax, and every month, before tax, in its currency's minor units.
export interface QuoteHit {
  number: string;
  status: QuoteStanding;
  title: string;
  customer: CustomerRef;
  currency: string;
  total: number;
  monthly_total: number;
}

// PaymentHit is a payment as the box shows one (paymentHit): its number and where it stands, who it came from, what it
// came to in its currency's minor units, how it came (the method, and a check's number or a bank's reference, or what
// it was paid online with: a card by its brand, or a bank account by its bank, and the last four digits of either), the
// day it came in, or started, for a bank payment, and the numbers of the invoices it paid, in the order it paid them.
// provider_payment and provider_charge are the provider's IDs for one paid online (Stripe's payment and charge,
// PayPal's order and capture), "" for one recorded by hand.
export interface PaymentHit {
  number: string;
  status: PaymentStatus;
  customer: CustomerRef;
  currency: string;
  amount: number;
  method: string;
  reference: string;
  card: string;
  bank: string;
  last4: string;
  received_on: string;
  invoices: string[];
  provider_payment: string;
  provider_charge: string;
}

// SubscriptionHit is a subscription as the box shows one (subscriptionHit): what it bills for, where it stands, and,
// when its customer cancelled it, the day it ends; who it bills; what each invoice bills before tax, in its currency's
// minor units, and how often; and the day of its next run (for one paused, the run it resumes with), null once it runs
// no more.
export interface SubscriptionHit {
  id: number;
  name: string;
  status: Status;
  cancelled: { ends_on: string } | null;
  customer: CustomerRef;
  currency: string;
  amount: number;
  every_count: number;
  every_unit: Unit;
  on_day: number;
  next_run_on: string | null;
}

// TryHit is a try of autopay's the bank declined, as the box shows one (tryHit): the invoice it was at and its number
// there, whose the invoice is, when it was made, what it asked for, from which card or bank account (a card by its
// brand, a bank account by its bank, and the last four digits of either), and what the bank said.
export interface TryHit {
  invoice: string;
  attempt: number;
  customer: CustomerRef;
  at: string;
  currency: string;
  amount: number;
  method: string;
  card: string;
  bank: string;
  last4: string;
  code: string;
  reason: string;
}

// Found is what a search found (searchResponse): the best few customers and invoices, the latest few quotes and
// payments and the first few subscriptions as their list orders them, the next to run first, and autopay's tries at the invoices whose
// numbers were typed, how many there are of each in all, the customer whose invoices the invoices found are every one
// of, and, when nothing was found, the customer whose name is nearest what was typed.
export interface Found {
  customers: { total: number; items: CustomerHit[] };
  invoices: { total: number; items: InvoiceHit[]; of: CustomerRef | null };
  quotes: { total: number; items: QuoteHit[] };
  payments: { total: number; items: PaymentHit[] };
  subscriptions: { total: number; items: SubscriptionHit[] };
  tries: { total: number; items: TryHit[] };
  suggestion: CustomerHit | null;
}

// Opened is a record opened lately as it is now (openedItem): kind says which of the four is set.
export interface Opened {
  kind: "customer" | "invoice" | "quote" | "payment";
  customer: CustomerHit | null;
  invoice: InvoiceHit | null;
  quote: QuoteHit | null;
  payment: PaymentHit | null;
}

// search finds what q names. signal lets a search typed past be called off.
export function search(q: string, signal?: AbortSignal): Promise<Found> {
  return call<Found>("GET", `/admin/search?${new URLSearchParams({ q })}`, undefined, signal);
}

// opened says what each record opened lately is now, in the order asked, leaving out any that has gone.
export async function opened(refs: string[]): Promise<Opened[]> {
  const query = new URLSearchParams(refs.map((r) => ["r", r]));
  return (await call<{ items: Opened[] }>("GET", `/admin/search/opened?${query}`)).items;
}
