// SPDX-License-Identifier: Apache-2.0
// A card or bank account the customer saved, as the portal's pages say it: Payment methods, which lists them, and the
// Pay page, which pays with them.

import type { Way } from "@/features/payments/composables/usePaymentWords";
import type { SavedMethod } from "@/features/portal-pay/api";

// wayOf is a saved card or bank account as the payment words name a way a payment came, and mark it: "Visa ••4242",
// "STRIPE TEST BANK ••6789".
export function wayOf(m: SavedMethod): Way {
  return { method: m.method, reference: "", card: m.brand, bank: m.bank, last4: m.last4 };
}

// Kinds is which kinds of saved method a list holds, as the words naming several say them: one kind, a card and a bank
// account (both), or a PayPal account beside a card, a bank account or both (all).
export type Kinds = "card" | "bank_account" | "paypal" | "both" | "cardPayPal" | "bankPayPal" | "all";

// kindsOf is which kinds of saved method methods holds (Kinds); a bank account for none.
export function kindsOf(methods: SavedMethod[]): Kinds {
  const card = methods.some((m) => m.method === "card");
  const bank = methods.some((m) => m.method === "bank_account");
  if (methods.some((m) => m.method === "paypal")) {
    return card && bank ? "all" : card ? "cardPayPal" : bank ? "bankPayPal" : "paypal";
  }
  return card && bank ? "both" : card ? "card" : "bank_account";
}

// expiry is a card's expiry as the card prints it, "04/28"; "" for a bank account, or for a card the payment provider
// gave none for.
export function expiry(m: SavedMethod): string {
  if (m.method !== "card" || m.exp_month < 1 || m.exp_month > 12 || m.exp_year < 1) {
    return "";
  }
  return `${String(m.exp_month).padStart(2, "0")}/${String(m.exp_year % 100).padStart(2, "0")}`;
}

// endsSoon is whether a card runs out at the end of this month or the next, and has not yet: Payment methods chips it
// Expires soon, as staff's customers list says a card expires this month or next.
export function endsSoon(m: SavedMethod, now = new Date()): boolean {
  const months = m.exp_year * 12 + m.exp_month - (now.getFullYear() * 12 + now.getMonth() + 1);
  return expiry(m) !== "" && months >= 0 && months <= 1;
}

// lastDay is the last day a card works, as the server writes a day ("2026-12-31"): the end of the month printed on it.
// "" for a bank account, or a card whose expiry is not known.
export function lastDay(m: SavedMethod): string {
  if (expiry(m) === "") {
    return "";
  }
  return new Date(Date.UTC(m.exp_year, m.exp_month, 0)).toISOString().slice(0, 10);
}

// expired is whether a card ran out before the month now is in, as a card is good until its month ends, so that no
// page offers to pay with it. A bank account never runs out, nor does a card whose expiry is not known.
export function expired(m: SavedMethod, now = new Date()): boolean {
  return expiry(m) !== "" && m.exp_year * 12 + m.exp_month < now.getFullYear() * 12 + now.getMonth() + 1;
}
