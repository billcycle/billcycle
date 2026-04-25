// SPDX-License-Identifier: Apache-2.0
// The calls the portal's Payment methods page makes, with what they answer (api/v1/portal/methods).

import { call } from "@/api/http";
import type { Agreeing } from "@/features/portal-autopay/api";
import type { CardFee, PayMethod, SavedMethod } from "@/features/portal-pay/api";

// Methods is what Payment methods shows (methodsResponse): the cards and bank accounts saved, the newest first;
// whether the payment provider saves them now, which it is, and what its field opens with ("" for the development
// stand-in's own); the customer's currency, which the field is opened in; the ways another can be saved; what a card
// costs them more, a percent and a fixed amount, both 0 for nothing; and what they paid in card fees this year, in
// minor units of their currency.
export interface Methods {
  saved: SavedMethod[];
  ready: boolean;
  provider: string;
  publishable_key: string;
  currency: string;
  methods: PayMethod[];
  card_fee: Pick<CardFee, "percent" | "fixed">;
  card_fees: number;
}

// getMethods reads the signed-in customer's saved cards and bank accounts, and what saving another takes.
export function getMethods(signal?: AbortSignal): Promise<Methods> {
  return call<Methods>("GET", "/portal/payment-methods", undefined, signal);
}

// SaveChoice is a card or bank account to save (saveRequest): the way it pays, the confirmation token the provider's
// field made of it, the ID of the saved method it takes the place of, 0 for none, and what the customer agreed to for
// autopay to charge it once it is saved, when they did.
export interface SaveChoice {
  method: PayMethod;
  token: string;
  replaces: number;
  autopay?: Agreeing;
}

// saveMethod saves what is chosen, and answers it as listed. A card the bank declined is refused with payment_failed,
// whose details carry the provider's code; one whose bank wants it approved with payment_requires_action, whose details
// carry what the bank's window opens with (client_secret) and the setup to ask after once it is answered (setup).
export function saveMethod(choice: SaveChoice): Promise<SavedMethod> {
  return call<SavedMethod>("POST", "/portal/payment-methods", choice);
}

// setupReturned asks after the card being saved by setup, once the customer has answered their bank, in the place of
// the saved method with ID replaces, 0 for none, with what they agreed to for autopay before the bank's window, when
// they did. It answers as saveMethod does.
export function setupReturned(setup: string, replaces: number, autopay?: Agreeing): Promise<SavedMethod> {
  return call<SavedMethod>(
    "POST",
    `/portal/payment-methods/setups/${encodeURIComponent(setup)}`,
    autopay ? { replaces, autopay } : { replaces },
  );
}

// removeMethod removes the saved card or bank account with id: the payment provider forgets it, and nothing charges it
// again.
export function removeMethod(id: number): Promise<void> {
  return call<void>("DELETE", `/portal/payment-methods/${id}`);
}
