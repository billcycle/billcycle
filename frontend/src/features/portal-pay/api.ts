// SPDX-License-Identifier: Apache-2.0
// The calls the portal's Pay page makes, with what they answer (api/v1/portal/pay).

import { call } from "@/api/http";

// PayMethod is a way to pay online: a card, or a US bank account.
export type PayMethod = "card" | "bank_account";

// Owing is an open invoice as the Pay page lists it (invoiceResponse): its number, what it is for, the day it is due,
// as YYYY-MM-DD, and what is still owed of it, in minor units of the customer's currency.
export interface Owing {
  number: string;
  title: string;
  due_on: string;
  owed: number;
}

// CardFee is what a payment by card costs the customer more (feeResponse): a percent, to two places, and a fixed
// amount in minor units, both 0 for nothing, and the words the business put beside it, "" for BillCycle's own.
export interface CardFee {
  percent: number;
  fixed: number;
  wording: string;
}

// ToPay is what the Pay page starts from (payResponse): whether the payment provider takes payments now, which it is,
// and what its card field opens with ("" for the development stand-in's own); what the customer owes, in their
// currency, and the open invoices it comes from, soonest due first, the order a part payment fills them in; the ways
// they may pay; the card fee; and the least they may pay, 0 when they pay all of it.
export interface ToPay {
  ready: boolean;
  provider: string;
  publishable_key: string;
  currency: string;
  owed: number;
  invoices: Owing[];
  methods: PayMethod[];
  card_fee: CardFee;
  least: number;
}

// getPay reads what the signed-in customer can pay online.
export function getPay(signal?: AbortSignal): Promise<ToPay> {
  return call<ToPay>("GET", "/portal/pay", undefined, signal);
}
