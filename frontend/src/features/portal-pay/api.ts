// SPDX-License-Identifier: Apache-2.0
// The calls the portal's Pay page makes, with what they answer (api/v1/portal/pay).

import { call } from "@/api/http";

// PayMethod is a way to pay online that is typed into the payment provider's field, or saved: a card, or a US bank
// account.
export type PayMethod = "card" | "bank_account";

// PayWay is any way to pay online: a card or a bank account, or a PayPal account, which PayPal's own page takes.
export type PayWay = PayMethod | "paypal";

// Owing is an open invoice as the Pay page lists it (invoiceResponse): its number, what it is for, the day it is due,
// as YYYY-MM-DD, what is still owed of it, in minor units of the customer's currency, those of the ways offered it
// takes, and whether a part of it may be paid. Invoices paid together are paid by a way each of them takes, and in part
// only when each may be.
export interface Owing {
  number: string;
  title: string;
  due_on: string;
  owed: number;
  methods: PayWay[];
  parts: boolean;
}

// CardFee is what a payment by card costs the customer more (feeResponse): a percent, to two places, and a fixed
// amount in minor units, both 0 for nothing, and the words the business put beside it, "" for BillCycle's own. What a
// payment from a PayPal account costs more is said the same way.
export interface CardFee {
  percent: number;
  fixed: number;
  wording: string;
}

// SavedMethod is a card, bank account or PayPal account the customer saved, as the portal shows it (methodResponse,
// savedResponse): its ID, which pays with it and removes it; the way it pays; the card's brand in the payment
// provider's word and its expiry, or the account's bank, "" when the provider did not say; its last four digits; a
// PayPal account's address, which it is shown by, "" for a card or bank account; and when it was saved. The Pay page
// is told besides whether autopay charges it (autopay), which it says beside it.
export interface SavedMethod {
  id: number;
  method: PayWay;
  brand: string;
  bank: string;
  last4: string;
  exp_month: number;
  exp_year: number;
  email: string;
  saved_at: string;
  autopay?: boolean;
}

// ToPay is what the Pay page starts from (payResponse): whether the payment provider of cards and bank accounts takes
// payments now, which it is, and what its card field opens with ("" for the development stand-in's own); what the
// customer owes, in their currency, and the open invoices it comes from, soonest due first, the order a part payment
// fills them in, with the numbers of those that take no way online, as staff turned them off (not_online); the ways
// they may pay, PayPal among them only while PayPal takes payments, whatever ready says; the
// card fee and PayPal's; the least they may pay, 0 when they pay all of it; the cards, bank accounts and PayPal
// account they saved that can pay it, the newest first; whether they can save a PayPal account in Payment methods, for
// autopay to charge (paypal_saving); and whether their processing fees are waived (fees_off), when the page says
// nothing of fees to them, not even that a way has none.
export interface ToPay {
  ready: boolean;
  provider: string;
  publishable_key: string;
  currency: string;
  owed: number;
  invoices: Owing[];
  not_online: string[];
  methods: PayWay[];
  card_fee: CardFee;
  paypal_fee: CardFee;
  least: number;
  saved: SavedMethod[];
  paypal_saving: boolean;
  fees_off: boolean;
}

// getPay reads what the signed-in customer can pay online.
export function getPay(signal?: AbortSignal): Promise<ToPay> {
  return call<ToPay>("GET", "/portal/pay", undefined, signal);
}

// PayChoice is what the Pay page sends to pay (payRequest): the numbers of the invoices ticked, what is paid towards
// them in minor units, as the page showed it, the way, and the confirmation token the card field made of the card; or,
// paying with a card or bank account the customer saved, its ID (saved), and no token; or, with PayPal, no token, as
// PayPal's own page takes the account. What it costs in all, the fee included, is the server's to work out, as the
// page did.
export interface PayChoice {
  invoices: string[];
  amount: number;
  method: PayWay;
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
// bank's window opens with (client_secret), or for PayPal the address of PayPal's page, where the payer approves it
// (approve_url); and both carry the reference.
export function payOnline(choice: PayChoice): Promise<Tried> {
  return call<Tried>("POST", "/portal/payments", choice);
}

// askAfter asks again what came of the payment with reference: once the customer has approved it with their bank, or
// on PayPal's page, which it then captures, or while the provider was working on it. It answers as payOnline does.
export function askAfter(reference: string): Promise<Tried> {
  return call<Tried>("POST", `/portal/payments/${encodeURIComponent(reference)}/returns`);
}

// answerForBank answers for the customer's bank on a development server, whose payments the stand-in takes: the
// payment waiting with clientSecret approved, or refused. The page then asks after the payment, as it does after a real
// bank's window. Only a server run with BILLING_PROVIDER=dev has the address.
export function answerForBank(clientSecret: string, approve: boolean): Promise<void> {
  return call<void>("POST", "/dev/authentications", { client_secret: clientSecret, approve });
}

// PayPalOrder is an order as the development stand-in's PayPal page shows it (paypalOrderResponse): its token, what is
// paid, in minor units of its currency, and for what, to whom, and whether it waits for the payer's answer still; or,
// saving, a PayPal account being saved for the business to charge, with nothing paid.
export interface PayPalOrder {
  token: string;
  amount: number;
  currency: string;
  description: string;
  business: string;
  open: boolean;
  saving: boolean;
}

// PayPalAnswer is an answer on the stand-in's PayPal page: approved, declined by PayPal as it is captured, left pending
// at PayPal, or given up. An account being saved is approved, refused by PayPal, or given up.
export type PayPalAnswer = "approve" | "decline" | "pending" | "cancel";

// getPayPalOrder reads the order token on a development server, whose PayPal payments the stand-in takes, for its page.
// Only a server run with BILLING_PROVIDER=dev has the address.
export function getPayPalOrder(token: string, signal?: AbortSignal): Promise<PayPalOrder> {
  return call<PayPalOrder>("GET", `/dev/paypal/${encodeURIComponent(token)}`, undefined, signal);
}

// answerForPayPal answers for the payer on the stand-in's PayPal page, as the PayPal account payer, and answers where
// the browser goes next, as PayPal's page sends it: back to the page that paid, or that saves the account, which the
// server named.
export function answerForPayPal(token: string, answer: PayPalAnswer, payer: string): Promise<{ to: string }> {
  return call<{ to: string }>("POST", `/dev/paypal/${encodeURIComponent(token)}/answers`, { answer, payer });
}
