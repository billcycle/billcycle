// SPDX-License-Identifier: Apache-2.0
// The calls the portal's Payment methods page makes, with what they answer (api/v1/portal/methods).

import { call } from "@/api/http";
import type { Agreeing } from "@/features/portal-autopay/api";
import type { CardFee, PayWay, SavedMethod } from "@/features/portal-pay/api";

// Methods is what Payment methods shows (methodsResponse): the cards, bank accounts and PayPal account saved, the
// newest first; whether the card provider saves cards and bank accounts now, which it is, and what its field opens
// with ("" for the development stand-in's own); the customer's currency, which the field is opened in; the ways
// another can be saved, PayPal among them while a PayPal account can be, whatever ready says; what a card and PayPal
// cost them more, each a percent and a fixed amount, both 0 for nothing; what they paid in card fees and in PayPal fees
// this year, in minor units of their currency; and whether their processing fees are waived (fees_off), when the page
// says nothing of fees to come, not even that a way has none.
export interface Methods {
  saved: SavedMethod[];
  ready: boolean;
  provider: string;
  publishable_key: string;
  currency: string;
  methods: PayWay[];
  card_fee: Pick<CardFee, "percent" | "fixed">;
  card_fees: number;
  paypal_fee: Pick<CardFee, "percent" | "fixed">;
  paypal_fees: number;
  fees_off: boolean;
}

// getMethods reads the signed-in customer's saved cards, bank accounts and PayPal account, and what saving another
// takes.
export function getMethods(signal?: AbortSignal): Promise<Methods> {
  return call<Methods>("GET", "/portal/payment-methods", undefined, signal);
}

// SaveChoice is a card, bank account or PayPal account to save (saveRequest): the way it pays, the confirmation token
// the provider's field made of it ("" for a PayPal account, which PayPal's own page takes), the ID of the saved method
// it takes the place of, 0 for none, and what the customer agreed to for autopay to charge it once it is saved, when
// they did. A PayPal account saved as autopay is turned on from a subscription's page names the subscription, whose
// page PayPal's sends the customer back to.
export interface SaveChoice {
  method: PayWay;
  token: string;
  replaces: number;
  autopay?: Agreeing;
  subscription?: number;
}

// saveMethod saves what is chosen, and answers it as listed. A card the bank declined is refused with payment_failed,
// whose details carry the provider's code; one whose bank wants it approved with payment_requires_action, whose details
// carry what the bank's window opens with (client_secret) and the setup to ask after once it is answered (setup). A
// PayPal account is always refused with payment_requires_action, whose details carry PayPal's page, where the customer
// agrees to it (approve_url), and the saving's reference, which PayPal's page sends them back with (setup).
export function saveMethod(choice: SaveChoice): Promise<SavedMethod> {
  return call<SavedMethod>("POST", "/portal/payment-methods", choice);
}

// setupReturned asks after the card being saved by setup, once the customer has answered their bank, in the place of
// the saved method with ID replaces, 0 for none, with what they agreed to for autopay before the bank's window, when
// they did; or after the PayPal account being saved by setup, the saving's reference, once the customer is back from
// PayPal's page, which saves it. It answers as saveMethod does.
export function setupReturned(setup: string, replaces: number, autopay?: Agreeing): Promise<SavedMethod> {
  return call<SavedMethod>(
    "POST",
    `/portal/payment-methods/setups/${encodeURIComponent(setup)}`,
    autopay ? { replaces, autopay } : { replaces },
  );
}

// removeMethod removes the saved card, bank account or PayPal account with id: the payment provider forgets it, and
// nothing charges it again.
export function removeMethod(id: number): Promise<void> {
  return call<void>("DELETE", `/portal/payment-methods/${id}`);
}
