// SPDX-License-Identifier: Apache-2.0
// The calls the portal's Payments page makes, with what they answer (api/v1/portal/payments).

import { apiURL, call } from "@/api/http";

// PaidSum is what payments came to in one currency, in its minor units.
export interface PaidSum {
  currency: string;
  amount: number;
}

// TheirPayment is a payment as the customer it came from sees it (paymentResponse): its number, which opens its
// receipt, and the receipt's; the day it came in, as YYYY-MM-DD; how it came, with what staff wrote with it, or the
// card it was paid online with, by brand and last four digits; what went to invoices and the processing fee on top, in
// minor units of its currency; whether staff recorded it (a check, a transfer, cash) rather than the customer paying
// online; whether autopay made it; and the numbers of the invoices it paid.
export interface TheirPayment {
  number: string;
  receipt: string;
  received_on: string;
  method: string;
  reference: string;
  card: string;
  last4: string;
  amount: number;
  fee: number;
  currency: string;
  by_hand: boolean;
  autopay: boolean;
  invoices: string[];
}

// CreditFrom is a payment some of the customer's account credit was left over from (creditFromResponse): its receipt's
// number, as the list of payments names it, and the day it came in, as YYYY-MM-DD; or a credit note that gave some: its
// number (credit_note), the day it was issued, as YYYY-MM-DD, and why, with the rest empty.
export interface CreditFrom {
  receipt: string;
  received_on: string;
  credit_note: string;
  issued_on: string;
  reason: string;
}

// CreditUseOn is the invoice the customer's account credit can be used on, the one owed that is due first
// (useOnResponse): its number, the day it is due, as YYYY-MM-DD, and what can be paid of it now, in minor units, which
// leaves out what a bank payment still clearing brings it. Using the credit there takes all of that, or all of the
// credit when it is less.
export interface CreditUseOn {
  number: string;
  due_on: string;
  payable: number;
}

// TheirCredit is the customer's account credit (creditResponse): how much, in minor units of its currency; the payments
// it was left over from, the oldest first; and the invoice it can be used on, null when none can take any now.
export interface TheirCredit {
  amount: number;
  currency: string;
  from: CreditFrom[];
  use_on: CreditUseOn | null;
}

// Paying is the Payments page (paymentsResponse): what the customer paid this year, fees in, in each currency, their
// own first, and in how many payments, how many of them autopay made, and what their card fees came to, their own
// currency first, as the paid figure is, then each other one a fee was charged in; then every payment whose money came
// in, the latest first; and their account credit, null when they have none.
export interface Paying {
  paid_this_year: PaidSum[];
  this_year: number;
  autopay_this_year: number;
  fees_this_year: PaidSum[];
  payments: TheirPayment[];
  credit: TheirCredit | null;
}

export function getPayments(signal?: AbortSignal): Promise<Paying> {
  return call<Paying>("GET", "/portal/payments", undefined, signal);
}

// CreditUsed is what using account credit on an invoice came to (usedResponse): the invoice's number, how much of the
// credit went to it, and what is still owed of it, 0 once it is paid in full, in minor units of its currency.
export interface CreditUsed {
  number: string;
  used: number;
  balance: number;
  currency: string;
}

// spendCredit uses the customer's account credit on their invoice numbered invoice: as much of it as pays what can be
// paid of the invoice now. How much is the server's to work out.
export function spendCredit(invoice: string): Promise<CreditUsed> {
  return call<CreditUsed>("POST", "/portal/payments/credit", { invoice });
}

const receiptPath = (number: string): string => `/portal/payments/${encodeURIComponent(number)}/receipt`;

// creditNotePDF is the address of a credit note that gave the customer credit, as its PDF, which opens in a tab of its
// own.
export function creditNotePDF(number: string): string {
  return apiURL(`/portal/credit-notes/${encodeURIComponent(number)}/pdf`);
}

// receiptPDF is the address that saves a payment's receipt as its PDF, under the PDF's name.
export function receiptPDF(number: string): string {
  return apiURL(`${receiptPath(number)}?download=1`);
}

// receiptShown is the address of a payment's receipt that the browser opens in its own viewer.
export function receiptShown(number: string): string {
  return apiURL(receiptPath(number));
}
