// SPDX-License-Identifier: Apache-2.0
// The call admin's home page makes, with what it answers (api/v1/admin/home).

import { call } from "@/api/http";
import type { Unit } from "@/features/subscriptions/api";

// Setup is how far setting BillCycle up has come, a step at a time (setupResponse).
export interface Setup {
  // business is done once the business has a name.
  business: boolean;
  // payments is done once payments can be taken online through either provider: Stripe once its keys and signing
  // secret are saved, PayPal once its keys and webhook are, or the development stand-ins on a development server.
  // cards is whether cards and bank accounts can be, provider who takes them, "stripe" or "dev", live whether Stripe's
  // keys move real money, and keys whether they are saved, which they may be before the signing secret is. paypal is
  // whether PayPal accounts can pay, and paypal_live whether PayPal's keys are for its live API.
  payments: boolean;
  cards: boolean;
  provider: string;
  live: boolean;
  keys: boolean;
  paypal: boolean;
  paypal_live: boolean;
  // mail is done once the outbox is not held; from is the address it sends from, and tested whether the last test of
  // Sending mail went through.
  mail: boolean;
  from: string;
  tested: boolean;
  // team are the people who can sign in, those turned off left out: the step is done once there is more than one.
  team: number;
  // customers is how many customers there are, the archived among them: bringing them in is done once there is one,
  // however it came, imported or added by hand.
  customers: number;
}

// Sum is what some invoices or payments come to, in the currency's minor units, and how many there are (sumResponse).
export interface Sum {
  total: number;
  count: number;
}

// Other is what is owed and overdue, was billed this year, and was collected over the last 30 days, in a currency other
// than the business's, which the figures leave out rather than convert (otherResponse).
export interface Other {
  currency: string;
  outstanding: number;
  overdue: number;
  billed: number;
  collected: number;
}

// Figures are what the page adds up in the business's currency (figuresResponse): what the open invoices come to, and
// those overdue, with how many days the oldest is late; what payments brought in over the last 30 days; what each month
// of this year billed and collected, January first; what is owed by how long past its due date, not yet due first and
// over 90 days last; the other currencies, apart; and monthly recurring.
export interface Figures {
  outstanding: Sum;
  overdue: Sum;
  oldest_days: number;
  collected: Sum;
  by_month: number[];
  collected_by_month: number[];
  aging: Sum[];
  others: Other[];
  recurring: Recurring;
}

// Amount is an amount in a currency, in its minor units (amountResponse).
export interface Amount {
  currency: string;
  amount: number;
}

// Recurring is monthly recurring (recurringResponse): the monthly share of every active subscription in the business's
// currency; how many are active, in any currency, and how many of those autopay charges; and the share in each other
// currency, never converted.
export interface Recurring {
  monthly: number;
  active: number;
  autopay: number;
  others: Amount[];
}

// Day is a day subscriptions run on (dayResponse): how many invoices their runs make, what those come to before tax in
// each currency, the business's first, and how many of them autopay charges, as things stand.
export interface Day {
  on: string;
  count: number;
  amounts: Amount[];
  charged: number;
}

// Customer is whose an invoice is, by the slug their page is at.
export interface Customer {
  slug: string;
  name: string;
}

// FarOverdue is an invoice more than 30 days overdue: how many days, and how many reminders it has had
// (farOverdueResponse).
export interface FarOverdue {
  number: string;
  customer: Customer;
  currency: string;
  total: number;
  due_on: string;
  days: number;
  reminders: number;
}

// LateFee is a late fee just added to an invoice still owed: what it added to the invoice, the day, and how many days
// past its due date the invoice is (lateFeeResponse).
export interface LateFee {
  number: string;
  customer: Customer;
  currency: string;
  amount: number;
  added_on: string;
  days: number;
}

// NotSent is a draft whose scheduled send could not be made, when it was to go, and why (notSentResponse).
export interface NotSent {
  invoice_id: number;
  customer: Customer;
  problem: string;
  failed_at: string;
}

// Disputed is a payment the card holder's bank, or its PayPal payer, disputed lately (disputedResponse): what was
// charged, the card or PayPal fee with it, the provider it came through, and when the provider told of the dispute.
export interface Disputed {
  number: string;
  customer: Customer;
  currency: string;
  amount: number;
  provider: string;
  disputed_at: string;
}

// LostDispute is a payment whose dispute was lost lately (lostDisputeResponse): what the dispute took back, the
// provider it came through, and the day the loss was recorded on, where the business is ("2026-12-09").
export interface LostDispute {
  number: string;
  customer: Customer;
  currency: string;
  amount: number;
  provider: string;
  lost_on: string;
}

// DisputeNote is what the end of a payment's dispute told staff to look into lately (disputeNoteResponse): a lost
// dispute reversed, its money back on the payment ("reversed") or left to record by hand as its invoices changed since
// ("reversed_by_hand"), with what came back; one lost for more than was left of the payment ("over"), with what was
// recorded lost, all that was left; or one lost in another currency than the payment's ("currency"), which took
// nothing off it, with what it was lost for in its own. The provider it came through, and when the provider told of
// it.
export interface DisputeNote {
  kind: "reversed" | "reversed_by_hand" | "over" | "currency";
  number: string;
  customer: Customer;
  currency: string;
  amount: number;
  provider: string;
  at: string;
}

// Clearing is a bank payment still clearing (clearingResponse): what is on its way, the bank and the last four digits
// of the account it comes from, and the day it started.
export interface Clearing {
  number: string;
  customer: Customer;
  currency: string;
  amount: number;
  bank: string;
  last4: string;
  started_on: string;
}

// Cancelled is a subscription its customer cancelled that is yet to end (cancelledResponse): which it is, what each
// invoice bills before tax and how often, whose it is, the day it runs to, and the newest invoice it leaves to pay, by
// its number and the day of the run that made it, whose month names it; null when each is paid.
export interface Cancelled {
  subscription: {
    id: number;
    name: string;
    currency: string;
    amount: number;
    every_count: number;
    every_unit: Unit;
    on_day: number;
  };
  customer: Customer;
  ends_on: string;
  owed: { number: string; run_on: string } | null;
}

// Failing is an invoice autopay could not charge (failingResponse): what is still owed of it, how many tries the bank
// declined, and where autopay is with it: "retrying", with the day of its next try, "" when none is left, or "kept_due"
// or "uncollectible" after the last try, or "kept_due" after one whose bank wanted the customer to approve it; paused is
// whether autopay is paused for the customer now.
export interface Failing {
  number: string;
  customer: Customer;
  currency: string;
  amount: number;
  state: "retrying" | "kept_due" | "uncollectible";
  tries: number;
  next: string;
  paused: boolean;
}

// Attention is what needs somebody among the invoices, the payments and the subscriptions (attentionResponse): the
// invoices far overdue, the longest overdue first, five at most, with how many more there are; the late fees added over
// the last two weeks that stand on invoices still owed, the newest first, five at most, with how many more; the
// scheduled sends that could not be made; the payments disputed over the last three weeks, the latest dispute first, five at most, with how
// many more, those whose disputes were lost over the same weeks, the latest first, five at most, with how many more, and
// what the ends of disputes told staff to look into over the same weeks, the latest first, five at most, with how many
// more;
// the subscriptions their customers cancelled that are yet to end, the soonest to end first, five at most, with how
// many more; the bank payments clearing, the earliest started first, five at most, with how many more; and the
// invoices autopay could not charge, those it is retrying first, five at most, with how many more.
export interface Attention {
  overdue: FarOverdue[];
  more_overdue: number;
  late_fees: LateFee[];
  more_late_fees: number;
  not_sent: NotSent[];
  disputed: Disputed[];
  more_disputed: number;
  lost_disputes: LostDispute[];
  more_lost_disputes: number;
  dispute_notes: DisputeNote[];
  more_dispute_notes: number;
  cancelled: Cancelled[];
  more_cancelled: number;
  clearing: Clearing[];
  more_clearing: number;
  autopay: Failing[];
  more_autopay: number;
}

// Home is what the home page shows (homeResponse): the business's name, the currency its figures are in, its time
// zone, how far setup has come, and today where the business is; the figures; the next four days subscriptions run on,
// the soonest first; and what needs somebody. Until an invoice has gone out (billed) it is the first day, with nothing
// added up, no runs and nothing needing anybody.
export interface Home {
  business_name: string;
  currency: string;
  time_zone: string;
  setup: Setup;
  today: string;
  billed: boolean;
  figures: Figures;
  runs: Day[];
  attention: Attention;
}

export function getHome(): Promise<Home> {
  return call<Home>("GET", "/admin/home");
}
