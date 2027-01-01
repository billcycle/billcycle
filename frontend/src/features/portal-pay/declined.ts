// SPDX-License-Identifier: Apache-2.0
// What a page paying online says of a payment declined, on the portal's Pay page and on the page an invoice's link
// opens alike.

import { i18n } from "@/i18n";
import type { PayWay } from "@/features/portal-pay/api";
import { NOT_APPROVED } from "@/features/portal-pay/composables/usePayOnline";
import { sentences } from "@/utils/lists";

// Declined is the declined alert's words: its title, said in bold, then what the bank said and what to try instead.
export interface Declined {
  title: string;
  rest: string;
}

// declined is what is said of a payment by method declined with code (usePayOnline's declined), null for none, with
// the ways offered (offered) and whether a card costs a fee (feeOn).
//
// A card's says the bank's words for the code, or a declined card's for one these words do not know; then what to try
// instead, a bank account while one is offered, saying it costs nothing while a card costs a fee, or else another card.
// A payment the customer did not approve, or whose approval failed, is said as not approved; one closed unanswered is
// approved again, and card details the provider could not use are typed again.
//
// A bank account's says details the provider could not use as such, and anything else as a payment not made, as no
// bank answers at once; then the account again, or another, or a card while one is offered.
//
// PayPal's says PayPal declined it, whatever PayPal's code, as PayPal says no more of why; then PayPal again, where the
// payer can choose another way to pay within PayPal, or a card or a bank account while either is offered.
export function declined(code: string, method: PayWay, offered: PayWay[], feeOn: boolean): Declined | null {
  if (!code) {
    return null;
  }
  const { t, te } = i18n.global;
  if (method === "paypal") {
    const [card, bank] = [offered.includes("card"), offered.includes("bank_account")];
    const others = card && bank ? "both" : card ? "card" : bank ? "bank_account" : "none";
    return {
      title: t("portalPay.declined.payPalTitle"),
      rest: sentences([t("portalPay.declined.said.card_declined"), t(`portalPay.declined.payPalAgain.${others}`)]),
    };
  }
  if (method === "bank_account") {
    const card = offered.includes("card");
    if (code === "card_details") {
      return {
        title: t("portalPay.declined.bankDetailsTitle"),
        rest: sentences([
          t("portalPay.declined.said.card_details"),
          t(card ? "portalPay.declined.bankAgainOrCard" : "portalPay.declined.bankAgain"),
        ]),
      };
    }
    return {
      title: t("portalPay.declined.bankTitle"),
      rest: sentences([
        t("portalPay.declined.said.card_declined"),
        t(card ? "portalPay.declined.tryAccountOrCard" : "portalPay.declined.tryAccount"),
      ]),
    };
  }
  const said = te(`portalPay.declined.said.${code}`)
    ? t(`portalPay.declined.said.${code}`)
    : t("portalPay.declined.said.card_declined");
  let title = t("portalPay.declined.title");
  let next = offered.includes("bank_account")
    ? feeOn
      ? t("portalPay.declined.tryBankNoFee")
      : t("portalPay.declined.tryBank")
    : t("portalPay.declined.tryCard");
  if (code === NOT_APPROVED || code === "payment_intent_authentication_failure") {
    title = t("portalPay.declined.notApprovedTitle");
    next = code === NOT_APPROVED ? t("portalPay.declined.approveAgain") : next;
  } else if (code === "card_details") {
    title = t("portalPay.declined.cardDetailsTitle");
    next = t("portalPay.declined.typeAgain");
  }
  return { title, rest: `${said} ${next}` };
}
