// SPDX-License-Identifier: Apache-2.0
// The calls the portal's subscription pages make, with what they answer (api/v1/portal/subscriptions).

import { call } from "@/api/http";
import type { Line, Standing, Tax } from "@/features/invoices/api";
import type { Way } from "@/features/payments/composables/usePaymentWords";
import type { Status, Unit } from "@/features/subscriptions/api";

// NextLine is a line of the invoice a subscription's next run will make (nextLineResponse): as an invoice's line is
// kept, with what it comes to, in minor units, a discount's below zero; and whether it is billed once, a quote's
// one-time part billed with the run.
export interface NextLine extends Line {
  amount: number;
  once: boolean;
}

// MadeBy is the quote whose approval made a subscription (madeByResponse): its number, what it is for, who approved
// it, and the day they did, as YYYY-MM-DD.
export interface MadeBy {
  number: string;
  title: string;
  approved_by: string;
  approved_on: string;
}

// NextInvoice is the invoice a subscription's next run will make, as it would be made today (nextResponse): the day of
// the run and the day the invoice will be due, as YYYY-MM-DD; its lines; what they come to before tax, a line for each
// tax, and its total, in minor units of the subscription's currency.
export interface NextInvoice {
  on: string;
  due_on: string;
  lines: NextLine[];
  subtotal: number;
  taxes: Tax[];
  total: number;
}

// Cancelled is a subscription's cancellation by the customer (cancelledResponse): when, and the day it runs to, after
// which it ends.
export interface Cancelled {
  at: string;
  ends_on: string;
}

// Pending is a charge autopay is still to make for an invoice a subscription sent (pendingResponse): the invoice's
// number, what it will charge before any card fee, in minor units of the subscription's currency, and the day of its
// next try, as YYYY-MM-DD.
export interface Pending {
  invoice: string;
  amount: number;
  on: string;
}

// PortalSubscription is one of the customer's subscriptions as the portal shows it (subscriptionResponse): what it is
// called and where it stands; how often it runs (every every_count every_unit, on the day of the month on_day for
// months and years, 0 for none); the day it started, or starts; the last day it may run on, if one is set; the day a
// paused one runs again from; what each invoice bills before tax, in minor units of currency; its next invoice, null
// once it runs no more or while its runs wait; and how many of the invoices it issued this year are paid, with what
// they came to and how many of them autopay paid. charge_itself is whether autopay pays its invoices while it is on:
// false for one staff took off autopay, whose invoices are emailed to pay, as they are for every subscription while
// autopay is off. cancel_ends is the day it would run to if it were cancelled now, null when it cannot be cancelled;
// cancelled is its cancellation, null unless the customer cancelled it; forgone is the invoice a cancelled one's next
// run would have made, which keeping it makes after all; pending is the charge autopay is still to make for an
// invoice it sent, null for none, which a cancelled or ended one still has made; waiting are the quotes waiting on the
// customer that approving would add to it, the earliest first; and quote is the quote whose approval made it, null for
// one made otherwise.
export interface PortalSubscription {
  id: number;
  name: string;
  status: Status;
  currency: string;
  every_count: number;
  every_unit: Unit;
  on_day: number;
  starts_on: string;
  ends_on: string | null;
  paused_until: string | null;
  amount: number;
  charge_itself: boolean;
  next: NextInvoice | null;
  paid: { count: number; total: number; autopay: number };
  cancel_ends: string | null;
  cancelled: Cancelled | null;
  forgone: NextInvoice | null;
  pending: Pending | null;
  waiting: Waiting[];
  quote: MadeBy | null;
}

// Waiting is a quote waiting on the customer that approving would add to a subscription (waitingResponse): its number,
// and what it adds a month before tax, in minor units of the subscription's currency.
export interface Waiting {
  number: string;
  monthly: number;
}

// TheirSubscriptions is the customer's subscriptions (subscriptionsResponse), those that bill first, then any paused,
// then those that ended, each in the order of their names; and today, the business's day, which the pages count the
// days to an invoice from.
export interface TheirSubscriptions {
  subscriptions: PortalSubscription[];
  today: string;
}

// PaidWith is how an invoice a subscription sent was paid (paidWithResponse): the payment's way, or the customer's
// account credit; autopay is whether autopay made the payment.
export interface PaidWith extends Way {
  credit: boolean;
  autopay: boolean;
}

// SubscriptionInvoice is an invoice a subscription sent, as its page lists it (invoiceResponse): its number, which
// opens it; the day of the run that made it, which names its month, the day it was issued and the day it is due; where
// it stands today; what it came to and what is left of it; and, once paid, the day the last of it came in and how.
export interface SubscriptionInvoice {
  number: string;
  run_on: string;
  issued_on: string;
  due_on: string;
  standing: Standing;
  total: number;
  balance: number;
  paid_on: string;
  paid_with: PaidWith | null;
}

// SubscriptionPage is a subscription as its page shows it (pageResponse): as listed, with the latest invoices it sent,
// the newest run first, and how many it sent this year.
export interface SubscriptionPage extends PortalSubscription {
  invoices: SubscriptionInvoice[];
  this_year: number;
  today: string;
}

export function getSubscriptions(signal?: AbortSignal): Promise<TheirSubscriptions> {
  return call<TheirSubscriptions>("GET", "/portal/subscriptions", undefined, signal);
}

export function getSubscription(id: number, signal?: AbortSignal): Promise<SubscriptionPage> {
  return call<SubscriptionPage>("GET", `/portal/subscriptions/${id}`, undefined, signal);
}

// ChangeKind is what a customer asks staff to change of a subscription: more seats or services, fewer, a pause, or
// something else.
export type ChangeKind = "add" | "remove" | "pause" | "other";

// The kinds, in the drawing's order.
export const changeKinds: ChangeKind[] = ["add", "remove", "pause", "other"];

// ChangeAsked is a change asked for (changeRequest): its kind, what more the customer says of it, and the day it would
// start from as YYYY-MM-DD, or "" for as soon as can be.
export interface ChangeAsked {
  what: ChangeKind;
  more: string;
  from: string;
}

// cancelSubscription cancels one, why in the customer's words, which they may leave empty; keepSubscription undoes
// that until the day it runs to; each answers with its page as it left it. askForChange sends staff a change asked
// for, and answers nothing.
export function cancelSubscription(id: number, reason: string): Promise<SubscriptionPage> {
  return call<SubscriptionPage>("POST", `/portal/subscriptions/${id}/cancel`, { reason });
}

export function keepSubscription(id: number): Promise<SubscriptionPage> {
  return call<SubscriptionPage>("POST", `/portal/subscriptions/${id}/keep`);
}

export function askForChange(id: number, change: ChangeAsked): Promise<void> {
  return call<void>("POST", `/portal/subscriptions/${id}/change`, change);
}
