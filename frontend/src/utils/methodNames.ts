// SPDX-License-Identifier: Apache-2.0
// A card, bank account or PayPal account by its name, as every page says it: "Visa ••4242", "Ledyard Bank ••3307",
// "PayPal". It is here, below the features, so that the portal's account card, which sits under them, names the one
// autopay charges as the payment words do (features/payments/composables/usePaymentWords.ts, which names them through
// these).

import { i18n, t } from "@/i18n";

const te = (key: string): boolean => i18n.global.te(key);
const methodWord = (m: string): string => (te(`payments.methods.${m}`) ? t(`payments.methods.${m}`) : m);

// cardName is a card by its brand in the payment provider's word and its last four digits: "Visa ••4242". A brand these
// words do not know is said as the provider gives it, and a card with no brand is a "Card".
export function cardName(brand: string, last4: string): string {
  const name = te(`payments.cards.${brand}`) ? t(`payments.cards.${brand}`) : brand || methodWord("card");
  return last4 ? t("payments.cardEnding", { name, last4 }) : name;
}

// bankName is a bank account by its bank and its last four digits, as the drawing names one: "Ledyard Bank ••3307". One
// whose bank is not known is a "Bank account".
export function bankName(name: string, last4: string): string {
  const named = name || methodWord("bank_account");
  return last4 ? t("payments.bankEnding", { name: named, last4 }) : named;
}

// Saved is a saved way to pay as far as its name goes: a card, a bank account or a PayPal account (method), the card's
// brand or the account's bank, and the last four digits of either.
export interface Saved {
  method: string;
  brand: string;
  bank: string;
  last4: string;
}

// savedName is a saved way to pay by its name, whichever it is. A PayPal account is "PayPal", as a page names one where
// its address is said apart, or not at all.
export function savedName(m: Saved): string {
  if (m.method === "paypal") {
    return methodWord("paypal");
  }
  return m.method === "bank_account" ? bankName(m.bank, m.last4) : cardName(m.brand, m.last4);
}
