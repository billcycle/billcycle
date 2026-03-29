// SPDX-License-Identifier: Apache-2.0
// What a page paying online says of a payment declined, on the portal's Pay page and on the page an invoice's link
// opens alike.

import { i18n } from "@/i18n";
import { NOT_APPROVED } from "@/features/portal-pay/composables/usePayOnline";

// Declined is the declined alert's words: its title, said in bold, then what the bank said and what to try instead.
export interface Declined {
  title: string;
  rest: string;
}

// declined is what is said of a payment declined with code (usePayOnline's declined), null for none: the bank's words
// for the code, or a declined card's for one these words do not know; then what to try instead, a bank account while one
// is offered (bank), saying it costs nothing while a card costs a fee (feeOn), or else another card. A payment the
// customer did not approve, or whose approval failed, is said as not approved; one closed unanswered is approved again,
// and card details the provider could not use are typed again.
export function declined(code: string, bank: boolean, feeOn: boolean): Declined | null {
  if (!code) {
    return null;
  }
  const { t, te } = i18n.global;
  const said = te(`portalPay.declined.said.${code}`)
    ? t(`portalPay.declined.said.${code}`)
    : t("portalPay.declined.said.card_declined");
  let title = t("portalPay.declined.title");
  let next = bank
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
