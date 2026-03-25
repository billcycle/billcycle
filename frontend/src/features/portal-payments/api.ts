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
// online; and the numbers of the invoices it paid.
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
  invoices: string[];
}

// Paying is the Payments page (paymentsResponse): what the customer paid this year, fees in, in each currency, their
// own first, and in how many payments; then every payment whose money came in, the latest first.
export interface Paying {
  paid_this_year: PaidSum[];
  this_year: number;
  payments: TheirPayment[];
}

export function getPayments(signal?: AbortSignal): Promise<Paying> {
  return call<Paying>("GET", "/portal/payments", undefined, signal);
}

const receiptPath = (number: string): string => `/portal/payments/${encodeURIComponent(number)}/receipt`;

// receiptPDF is the address that saves a payment's receipt as its PDF, under the PDF's name.
export function receiptPDF(number: string): string {
  return apiURL(`${receiptPath(number)}?download=1`);
}

// receiptShown is the address of a payment's receipt that the browser opens in its own viewer.
export function receiptShown(number: string): string {
  return apiURL(receiptPath(number));
}
