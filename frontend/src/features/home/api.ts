// SPDX-License-Identifier: Apache-2.0
// The call admin's home page makes, with what it answers (api/v1/admin/home).

import { call } from "@/api/http";

// Setup is how far setting BillCycle up has come, a step at a time (setupResponse). Only the steps that can be taken
// today are here: taking payments online and bringing in the customers join as BillCycle comes to do them.
export interface Setup {
  // business is done once the business has a name.
  business: boolean;
  // mail is done once the outbox is not held; from is the address it sends from, and tested whether the last test of
  // Sending mail went through.
  mail: boolean;
  from: string;
  tested: boolean;
  // team are the people who can sign in, those turned off left out: the step is done once there is more than one.
  team: number;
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
// over 90 days last; and the other currencies, apart.
export interface Figures {
  outstanding: Sum;
  overdue: Sum;
  oldest_days: number;
  collected: Sum;
  by_month: number[];
  collected_by_month: number[];
  aging: Sum[];
  others: Other[];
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

// NotSent is a draft whose scheduled send could not be made, when it was to go, and why (notSentResponse).
export interface NotSent {
  invoice_id: number;
  customer: Customer;
  problem: string;
  failed_at: string;
}

// Attention is what needs somebody among the invoices (attentionResponse): those far overdue, the longest overdue
// first, five at most, with how many more there are; and the scheduled sends that could not be made.
export interface Attention {
  overdue: FarOverdue[];
  more_overdue: number;
  not_sent: NotSent[];
}

// Home is what the home page shows (homeResponse): the business's name, the currency its figures are in, its time
// zone, how far setup has come, and today where the business is. Until an invoice has gone out (billed) it is the first
// day, with nothing added up and nothing needing anybody.
export interface Home {
  business_name: string;
  currency: string;
  time_zone: string;
  setup: Setup;
  today: string;
  billed: boolean;
  figures: Figures;
  attention: Attention;
}

export function getHome(): Promise<Home> {
  return call<Home>("GET", "/admin/home");
}
