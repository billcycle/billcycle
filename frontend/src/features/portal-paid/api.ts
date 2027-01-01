// SPDX-License-Identifier: Apache-2.0
// The call the page after paying makes, with what it answers (api/v1/portal/payments, getPayment).

import { call } from "@/api/http";

// PaidInvoice is an invoice a payment paid (paidInvoiceResponse): its number, what it is for, how much of the payment
// went to it, and what is still owed of it now, 0 once it is paid in full.
export interface PaidInvoice {
  number: string;
  title: string;
  amount: number;
  balance: number;
}

// Paid is a payment the customer made online, as the page after paying shows it (paidResponse): its number and its
// receipt's; its status; when it was made, as an ISO time; how, with the card's brand in the provider's word ("visa")
// and its last four digits, or the bank of a bank account with its, or the address of the PayPal account it came from
// ("" for any other); while a bank payment clears ("pending"), the day it should clear about, as YYYY-MM-DD ("" for
// none); what went to invoices, the fee on top and the terms it was worked out by, a percent and a fixed amount, all in
// minor units of its currency, and whether the customer's processing fees are waived (fees_off), when a payment with
// no fee has no fee's line, as their receipt has none; each invoice it paid; and the addresses its receipt was emailed
// to, none when it went to no invoice, nor while a bank payment clears.
export interface Paid {
  number: string;
  receipt: string;
  status: string;
  paid_at: string;
  method: string;
  card: string;
  last4: string;
  bank: string;
  payer_email: string;
  clears_on: string;
  amount: number;
  fee: number;
  fee_percent: number;
  fee_fixed: number;
  fees_off: boolean;
  currency: string;
  invoices: PaidInvoice[];
  receipt_to: string[];
}

// getPaid reads the signed-in customer's payment numbered number, made online.
export function getPaid(number: string, signal?: AbortSignal): Promise<Paid> {
  return call<Paid>("GET", `/portal/payments/${encodeURIComponent(number)}`, undefined, signal);
}
