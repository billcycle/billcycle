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

// SavedMethod is a card or bank account the customer saved, as the portal shows it (methodResponse, savedResponse):
// its ID, which pays with it and removes it; the way it pays; the card's brand in the payment provider's word and its
// expiry, or the account's bank, "" when the provider did not say; its last four digits; and when it was saved.
export interface SavedMethod {
  id: number;
  method: PayMethod;
  brand: string;
  bank: string;
  last4: string;
  exp_month: number;
  exp_year: number;
  saved_at: string;
}

// ToPay is what the Pay page starts from (payResponse): whether the payment provider takes payments now, which it is,
// and what its card field opens with ("" for the development stand-in's own); what the customer owes, in their
// currency, and the open invoices it comes from, soonest due first, the order a part payment fills them in; the ways
// they may pay; the card fee; the least they may pay, 0 when they pay all of it; and the cards and bank accounts they
// saved that can pay it, the newest first.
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
  saved: SavedMethod[];
}

// getPay reads what the signed-in customer can pay online.
export function getPay(signal?: AbortSignal): Promise<ToPay> {
  return call<ToPay>("GET", "/portal/pay", undefined, signal);
}

// PayChoice is what the Pay page sends to pay (payRequest): the numbers of the invoices ticked, what is paid towards
// them in minor units, as the page showed it, the way, and the confirmation token the card field made of the card; or,
// paying with a card or bank account the customer saved, its ID (saved), and no token. What it costs in all, the fee
// included, is the server's to work out, as the page did.
export interface PayChoice {
  invoices: string[];
  amount: number;
  method: PayMethod;
  token: string;
  saved?: number;
}

// Tried is what came of paying (triedResponse): the payment's reference, which the page asks after it with again;
// "succeeded" once paid, or "processing" while the provider is still working on it; and the number of the payment it
// became, which opens the page after paying, "" until it has one.
export interface Tried {
  reference: string;
  status: string;
  number: string;
}

// payOnline pays what is chosen. A card the bank declined is refused with payment_failed, whose details carry the
// provider's code; one whose bank wants the payment approved with payment_requires_action, whose details carry what the
// bank's window opens with (client_secret); and both carry the reference.
export function payOnline(choice: PayChoice): Promise<Tried> {
  return call<Tried>("POST", "/portal/payments", choice);
}

// askAfter asks again what came of the payment with reference: once the customer has approved it with their bank, or
// while the provider was working on it. It answers as payOnline does.
export function askAfter(reference: string): Promise<Tried> {
  return call<Tried>("POST", `/portal/payments/${encodeURIComponent(reference)}/returns`);
}

// answerForBank answers for the customer's bank on a development server, whose payments the stand-in takes: the
// payment waiting with clientSecret approved, or refused. The page then asks after the payment, as it does after a real
// bank's window. Only a server run with BILLING_PROVIDER=dev has the address.
export function answerForBank(clientSecret: string, approve: boolean): Promise<void> {
  return call<void>("POST", "/dev/authentications", { client_secret: clientSecret, approve });
}
