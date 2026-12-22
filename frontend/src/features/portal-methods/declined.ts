// SPDX-License-Identifier: Apache-2.0
// What Payment methods says of a card, bank account or PayPal account that was not saved.

import { i18n } from "@/i18n";
import type { PayMethod } from "@/features/portal-pay/api";
import { NOT_APPROVED } from "@/features/portal-pay/composables/usePayOnline";
import type { Declined } from "@/features/portal-pay/declined";
import { sentences } from "@/utils/lists";

// notSaved is what is said of a card or bank account (method) not saved for code (useSaveMethod's declined), null for
// none: the bank's words for the code, or a declined card's for one these words do not know, and what to try instead.
// A card the bank did not approve, its window closed unanswered or its approval failed, is said as not approved, the
// one closed unanswered to be saved again and approved; card details the provider could not use are typed again. A
// bank account's says details the provider could not use as such, and anything else as an account not saved.
export function notSaved(code: string, method: PayMethod): Declined | null {
  if (!code) {
    return null;
  }
  const { t, te } = i18n.global;
  const said = te(`portalMethods.declined.said.${code}`)
    ? t(`portalMethods.declined.said.${code}`)
    : t("portalMethods.declined.said.card_declined");
  if (method === "bank_account") {
    const title = code === "card_details" ? "bankDetailsTitle" : "bankTitle";
    return {
      title: t(`portalMethods.declined.${title}`),
      rest: sentences([said, t("portalMethods.declined.tryAccount")]),
    };
  }
  if (code === NOT_APPROVED || code.endsWith("_authentication_failure")) {
    const next = code === NOT_APPROVED ? "approveAgain" : "tryCard";
    return {
      title: t("portalMethods.declined.notApprovedTitle"),
      rest: sentences([said, t(`portalMethods.declined.${next}`)]),
    };
  }
  if (code === "card_details") {
    return {
      title: t("portalMethods.declined.cardDetailsTitle"),
      rest: sentences([said, t("portalMethods.declined.typeAgain")]),
    };
  }
  return { title: t("portalMethods.declined.title"), rest: sentences([said, t("portalMethods.declined.tryCard")]) };
}

// payPalNotSaved is what is said of a PayPal account PayPal would not save, with code (useSavePayPal's declined), null
// for none: PayPal's refusal, whatever its code, as PayPal says no more of why, and what to try instead, by the ways a
// card or bank account can be saved (ways).
export function payPalNotSaved(code: string, ways: PayMethod[]): Declined | null {
  if (!code) {
    return null;
  }
  const { t } = i18n.global;
  const card = ways.includes("card");
  const bank = ways.includes("bank_account");
  const other = card && bank ? "both" : card ? "card" : bank ? "bank_account" : "none";
  return { title: t("portalMethods.declined.payPalTitle"), rest: t(`portalMethods.declined.payPalAgain.${other}`) };
}
