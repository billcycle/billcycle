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

// expiry is a card's expiry as the card prints it, "04/28"; "" for a bank account, or for a card the payment provider
// gave none for.
export function expiry(m: SavedMethod): string {
  if (m.method !== "card" || m.exp_month < 1 || m.exp_month > 12 || m.exp_year < 1) {
    return "";
  }
  return `${String(m.exp_month).padStart(2, "0")}/${String(m.exp_year % 100).padStart(2, "0")}`;
}

// expired is whether a card ran out before the month now is in, as a card is good until its month ends, so that no
// page offers to pay with it. A bank account never runs out, nor does a card whose expiry is not known.
export function expired(m: SavedMethod, now = new Date()): boolean {
  return expiry(m) !== "" && m.exp_year * 12 + m.exp_month < now.getFullYear() * 12 + now.getMonth() + 1;
}
