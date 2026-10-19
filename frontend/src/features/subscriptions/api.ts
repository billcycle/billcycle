// SPDX-License-Identifier: Apache-2.0
// The calls Subscriptions makes, with what they answer (api/v1/admin/subscriptions).

import { call } from "@/api/http";
import type { CustomerRef, Line } from "@/features/invoices/api";
import type { AutopayState } from "@/features/payments/api";
import type { AutopayStatus, ChargeOn } from "@/features/portal-autopay/api";
import type { SavedMethod } from "@/features/portal-pay/api";

// Status is where a subscription stands: scheduled until its first run, active while it runs, paused, or ended, which
// it stays.
export type Status = "scheduled" | "active" | "paused" | "ended";

// The tabs' statuses, in the drawing's order.
export const statuses: Status[] = ["active", "scheduled", "paused", "ended"];

// Tab is a tab of the list: a status, or the subscriptions their customers cancelled that are yet to end, which are
// active until the day they run to and counted among the active ones too.
export type Tab = Status | "cancelled";

// The tabs, in the drawing's order.
export const tabs: Tab[] = ["active", "scheduled", "paused", "cancelled", "ended"];

// Cancelled is a subscription's cancellation by its customer in the portal (cancelledResponse): when, by whom, why in
// their words (empty when they gave no reason), and the day it runs to, after which it ends. It is kept once it ends,
// which says why it did.
export interface Cancelled {
  at: string;
  by: string;
  reason: string;
  ends_on: string;
}

// Unit is what a schedule counts in: every so many days, weeks, months or years.
export type Unit = "days" | "weeks" | "months" | "years";

export const units: Unit[] = ["days", "weeks", "months", "years"];

// Ends is how a subscription ends: never, on a day, or after so many invoices.
export type Ends = "never" | "on" | "after";

// Sort is the order the list is in: the next to run first, the largest first, or by customer.
export type Sort = "next" | "largest" | "customer";

export const sorts: Sort[] = ["next", "largest", "customer"];

// Autopaying is the list's Autopay filter: those autopay charges, or those emailed to pay.
export type Autopaying = "charged" | "emailed";

export const autopayings: Autopaying[] = ["charged", "emailed"];

// Run is a run to come (runResponse): the day it makes its invoice, and the day that invoice is due.
export interface Run {
  on: string;
  due_on: string;
}

// Billing is a run to come as a subscription's page has it (billingResponse): what its invoice bills before tax, from
// each line's start, and of that what lines billed once bring, a quote's setup billed with it.
export interface Billing extends Run {
  amount: number;
  once: number;
}

// Subscription is one as the editor opens it and its page shows it (subscriptionResponse). Amounts are in minor units
// of currency, the customer's: amount is what each invoice bills before tax, and monthly its share of monthly
// recurring. next_run_on is null once it runs no more, and next is its next three runs from it, each with what it
// bills; runs is how many
// invoices it has made, which an end after so many counts down from. A paused one has the day it runs again from in
// paused_until, and who paused it in paused_by, and its next are from that day. today is the business's day.
export interface Subscription {
  id: number;
  status: Status;
  customer: CustomerRef;
  name: string;
  currency: string;
  every_count: number;
  every_unit: Unit;
  on_day: number;
  starts_on: string;
  next_run_on: string | null;
  ends: Ends;
  ends_on: string | null;
  ends_after: number | null;
  terms_days: number;
  send_itself: boolean;
  // Whether autopay charges each invoice, and how while it does, null while each is emailed to pay; and the customer's
  // autopay, which says why it does not.
  charge_itself: boolean;
  charges: Charges | null;
  autopay: AutopayStatus;
  // Its note to the customer, printed under the lines of each invoice it makes; "" for none.
  note: string;
  runs: number;
  paused_until: string | null;
  paused_by: string;
  cancelled: Cancelled | null;
  // Its lines billed at each run, each with its ID, which the editor sends back with it, and the day of the first run
  // that bills it, null for one billed from the next; those billed once are not the editor's.
  lines: (Line & { id: number; amount: number; starts_on: string | null })[];
  amount: number;
  monthly: number;
  next: Billing[];
  today: string;
  created_by: string;
  created_at: string;
  updated_at: string;
}

// HistoryEntry is one thing that happened to a subscription (historyResponse): who did what, and when, with what the
// action's words need.
export interface HistoryEntry {
  occurred_at: string;
  actor_kind: "staff" | "customer" | "system";
  actor_name: string;
  action: string;
  details: Record<string, unknown>;
}

// Waits is why a subscription's next run waits rather than running on its day: its customer was archived, or pays in
// another currency now than its amounts are in; empty when nothing holds it.
export type Waits = "" | "archived" | "currency";

// PaidWith is how a paid invoice was paid (paidWithResponse): the payment's method and what staff wrote with it, the
// card or bank account it was paid online with, or the customer's account credit; whether autopay charged it, and what
// it charged, the processing fee with it, 0 for a payment autopay did not make; and the moment it paid the invoice, at
// which the history tells of it.
export interface PaidWith {
  method: string;
  reference: string;
  card: string;
  bank: string;
  last4: string;
  credit: boolean;
  autopay: boolean;
  charged: number;
  paid_at: string;
}

// Issued is an invoice a run made, as the page lists it (issuedResponse): its number, null for a draft kept for staff
// to send; where it stands today; the run's day, whose month it bills; when it was issued, made and sent; and what it
// came to and what of it is paid, with the day it was paid in full, empty until it is, and what paid it. autopay is
// where autopay is with it, and next_try the day of its next try while autopay is retrying it, "" when there is none.
export interface Issued {
  id: number;
  number: string | null;
  standing: string;
  run_on: string;
  issued_on: string;
  total: number;
  amount_paid: number;
  paid_on: string;
  paid_with: PaidWith | null;
  created_at: string;
  sent_at: string | null;
  autopay: AutopayState;
  next_try: string;
}

// SubscriptionPage is a subscription as its page shows it (pageResponse): why its next run waits; the day a skip would
// move its next run to, null when that run cannot be skipped (it is not active, or the run is its last); the invoices its
// runs made, the latest first, with how many it issued this year where the business is and what they came to, and its
// history, the latest first. One its customer cancelled has the invoice it leaves owed, null when each is paid, and the
// emails that told the customer and staff of it, the customer's first.
export interface SubscriptionPage extends Subscription {
  waits: Waits;
  skip_to: string | null;
  invoices: Issued[];
  this_year: { count: number; total: number };
  history: HistoryEntry[];
  owed: Owed | null;
  told: Told[];
  retrying: Retrying | null;
  // The approval of the quote that made it, null for one made otherwise.
  made: Made | null;
}

// Made is the approval of a quote that made a subscription (madeResponse): the quote's number, who said yes, and the
// day they said it.
export interface Made {
  number: string;
  by: string;
  on: string;
}

// Owed is the invoice a cancelled subscription leaves owed (owedResponse): its number, what is left to pay of it, and
// the day it is due.
export interface Owed {
  number: string;
  payable: number;
  due_on: string;
}

// Told is an email that told of a cancellation (toldResponse): to staff or to the customer, the address it went to,
// its subject, where it stands, and when it was sent, or queued while it waits.
export interface Told {
  id: number;
  staff: boolean;
  to: string;
  subject: string;
  status: "queued" | "sent" | "failed";
  at: string;
}

// SubscriptionForm is the editor as it is sent: every field, each time (subscriptionRequest). ends_on is read when ends
// is "on", and ends_after when it is "after". A subscription being worked out may have no customer yet, and one that
// has run is worked out from its next run, having made made invoices; a save reads made from what it has made.
export interface SubscriptionForm {
  customer: string;
  name: string;
  lines: Line[];
  every_count: number;
  every_unit: Unit;
  on_day: number;
  starts_on: string;
  terms_days: number;
  ends: Ends;
  ends_on: string;
  ends_after: number;
  send_itself: boolean;
  charge_itself: boolean;
  note: string;
  made: number;
}

// Worked is the editor worked out without saving it (workedResponse): what each line comes to, what each invoice bills
// before tax, and the next three runs of a subscription starting on the day typed.
export interface Worked {
  lines: number[];
  amount: number;
  next: Run[];
}

// Charges is how autopay pays a subscription's invoices while it charges itself (chargesResponse): the customer's
// autopay, on or paused waiting for another method; the card or bank account it charges, null while it is paused; and
// the day it charges each invoice, with whether Settings › Autopay fixes that day for everyone.
export interface Charges {
  status: "on" | "paused";
  method: Pick<SavedMethod, "method" | "brand" | "bank" | "last4"> | null;
  charge_on: ChargeOn;
  fixed: boolean;
}

// Retrying is an invoice a subscription made that autopay is retrying (retryingResponse): its number and the day it was
// issued, how many tries the bank declined, the day of the next try, and the day of the one after ("" when the next is
// the last).
export interface Retrying {
  invoice: string;
  issued_on: string;
  tries: number;
  next: string;
  then: string;
}

// Listed is a subscription as the list shows it (listedResponse), with whether each invoice is emailed on the day and
// how many invoices it issued this year, as a customer's page says them, and the invoice autopay is retrying for it.
export interface Listed {
  id: number;
  status: Status;
  customer: CustomerRef;
  name: string;
  currency: string;
  every_count: number;
  every_unit: Unit;
  on_day: number;
  next_run_on: string | null;
  ends_on: string | null;
  amount: number;
  monthly: number;
  send_itself: boolean;
  charges: Charges | null;
  cancelled: Cancelled | null;
  this_year: number;
  retrying: Retrying | null;
}

// Sum is an amount in a currency, in its minor units.
export interface Sum {
  currency: string;
  amount: number;
}

// Figures are what the list's figures say, whatever its filters (figuresResponse): monthly recurring in the business's
// currency, from how many active subscriptions in any currency, and in each other currency apart, never converted; and
// the next day any subscription runs, with how many run that day and what they bill in each currency, null while none
// is to. Of the active ones, how many autopay charges, and their share of monthly recurring, as monthly recurring is
// said; and how many their customers cancelled, with the soonest day one of them runs to, null while none is.
export interface Figures {
  currency: string;
  monthly: number;
  active: number;
  others: Sum[];
  autopay_count: number;
  autopay_monthly: number;
  autopay_others: Sum[];
  cancelled: number;
  cancelled_ends: string | null;
  next: { on: string; count: number; amounts: Sum[] } | null;
  // How many subscriptions autopay is failing for, and the one it tries next, with whose it is.
  failing: number;
  soonest: (Retrying & { customer: string }) | null;
}

// SubscriptionList is a page of subscriptions, with the tabs' counts, which follow the customer and the search, the
// figures, and the business's day (subscriptionsResponse).
export interface SubscriptionList {
  items: Listed[];
  total: number;
  limit: number;
  offset: number;
  counts: {
    all: number;
    active: number;
    scheduled: number;
    paused: number;
    ended: number;
    cancelled: number;
    failing: number;
  };
  figures: Figures;
  today: string;
}

// Filter is the list's filters, each left out for every subscription.
export interface Filter {
  status?: Tab;
  customer?: string;
  q?: string;
  sort?: Sort;
  autopay?: Autopaying;
  // "1" keeps to the subscriptions autopay is failing for, the Failing tab.
  failing?: "1";
  limit?: number;
  offset?: number;
}

export function getSubscriptions(filter: Filter = {}, signal?: AbortSignal): Promise<SubscriptionList> {
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(filter)) {
    if (value !== undefined && value !== "") {
      query.set(key, String(value));
    }
  }
  const qs = query.toString();
  return call<SubscriptionList>("GET", `/admin/subscriptions${qs ? `?${qs}` : ""}`, undefined, signal);
}

export function getSubscription(id: number, signal?: AbortSignal): Promise<SubscriptionPage> {
  return call<SubscriptionPage>("GET", `/admin/subscriptions/${id}`, undefined, signal);
}

// workOut works the editor out as it stands, saving nothing.
export function workOut(form: SubscriptionForm, signal?: AbortSignal): Promise<Worked> {
  return call<Worked>("POST", "/admin/subscriptions/work-out", form, signal);
}

export function createSubscription(form: SubscriptionForm): Promise<Subscription> {
  return call<Subscription>("POST", "/admin/subscriptions", form);
}

export function saveSubscription(id: number, form: SubscriptionForm): Promise<Subscription> {
  return call<Subscription>("PUT", `/admin/subscriptions/${id}`, form);
}

// EndWhen is when End ends a subscription (endRequest): after its next run, now, or on a day, the last it may run on.
export type EndWhen = "after_next" | "now" | "on";

// The actions on one subscription, each answering with its page as the action left it. runNow makes an active one's
// next run today, or a scheduled one's first, which starts it; pauseSubscription pauses an active one until a day after
// today (2006-01-02), and resumeSubscription ends a pause now; skipRun skips the next run, emailing the customer when
// email is set, why kept on its history; endSubscription ends it now or sets its end for later, emailing them when
// email is set; and keepGoing keeps one its customer cancelled going, as they asked staff to, how they asked kept on
// its history.
export function runNow(id: number): Promise<SubscriptionPage> {
  return call<SubscriptionPage>("POST", `/admin/subscriptions/${id}/run-now`);
}

export function pauseSubscription(id: number, until: string): Promise<SubscriptionPage> {
  return call<SubscriptionPage>("POST", `/admin/subscriptions/${id}/pause`, { until });
}

export function resumeSubscription(id: number): Promise<SubscriptionPage> {
  return call<SubscriptionPage>("POST", `/admin/subscriptions/${id}/resume`);
}

export function skipRun(id: number, skip: { email: boolean; why: string }): Promise<SubscriptionPage> {
  return call<SubscriptionPage>("POST", `/admin/subscriptions/${id}/skip`, skip);
}

export function endSubscription(
  id: number,
  end: { when: EndWhen; on: string; email: boolean },
): Promise<SubscriptionPage> {
  return call<SubscriptionPage>("POST", `/admin/subscriptions/${id}/end`, end);
}

export function keepGoing(id: number, how: string): Promise<SubscriptionPage> {
  return call<SubscriptionPage>("POST", `/admin/subscriptions/${id}/keep`, { how });
}
