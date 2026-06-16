// SPDX-License-Identifier: Apache-2.0
// The processing fee a payment by card or from a PayPal account costs the customer, worked out as the server works it
// out (payments.CardFee, payments.PayPalFee), so that what a page says is what is charged, and its terms as the pages
// name them.

import { i18n } from "@/i18n";
import { money } from "@/utils/money";

// cardFee is what a payment of amount, in minor units, costs more by card: percent of it in whole hundredths of a
// percent, to the nearest minor unit, a half going up, then fixed; nothing for nothing paid.
export function cardFee(percent: number, fixed: number, amount: number): number {
  if (amount <= 0 || (percent === 0 && fixed === 0)) {
    return 0;
  }
  const hundredths = Math.round(percent * 100);
  return Math.floor((amount * hundredths + 5_000) / 10_000) + fixed;
}

// payPalFee is what a payment of amount costs more from a PayPal account, worked out as a card's fee is, on PayPal's
// terms (payments.PayPalFee).
export const payPalFee = cardFee;

// feeTerms is the fee's terms as a page names them beside it, in the reader's language and the payment's currency:
// "3%", "2.9% + $0.30", or "$0.50" for a fixed amount alone.
export function feeTerms(percent: number, fixed: number, currency: string, locale: string): string {
  const share = new Intl.NumberFormat(locale, { style: "percent", maximumFractionDigits: 2 }).format(percent / 100);
  if (fixed <= 0) {
    return share;
  }
  const amount = money(fixed, currency, locale);
  return percent > 0 ? i18n.global.t("portalPay.feeBoth", { percent: share, fixed: amount }) : amount;
}
