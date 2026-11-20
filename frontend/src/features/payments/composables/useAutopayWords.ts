// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import type { ChargeOn, LeftOut } from "@/features/portal-autopay/api";
import type { SavedMethod } from "@/features/portal-pay/api";
import { callName } from "@/utils/names";

// Charged is the card, bank account or PayPal account autopay charges, as far as a page names it: the saved method staff
// see, or the one a subscription is sent with.
export type Charged = Pick<SavedMethod, "method" | "brand" | "bank" | "last4">;

// chargedIcon is the Bootstrap icon a chip marks what autopay charges with, as drawn: a bank for a bank account, PayPal's
// mark for a PayPal account, and a card for a card.
export function chargedIcon(m: Pick<Charged, "method">): string {
  return m.method === "bank_account" ? "bank" : m.method === "paypal" ? "paypal" : "credit-card";
}

// useAutopayWords says a customer's autopay as staff's pages write it: the card, bank account or PayPal account it
// charges ("Visa ••4242", "PayPal"); how a sentence calls the customer once it has named them, by their contact's name ("Dana", "Dr. Park"), or
// by the customer's own when they name no contact, and whose choice the day is ("Dana's"); and the day it charges each
// invoice, inside a sentence ("on the issue date, Dana's choice") or starting one ("On the issue date, Dana's choice"),
// or the day an Admin fixed for everyone in Settings › Autopay, whoever's choice it would be. And why autopay is paused
// while it is kept from a method saved still, for a sentence to begin with (leftOut), "" while nothing keeps it from one.
export function useAutopayWords() {
  const { t } = useI18n();
  const payments = usePaymentWords();

  const method = (m: Charged): string =>
    payments.how({ method: m.method, reference: "", card: m.brand, bank: m.bank, last4: m.last4 });

  const who = (contact: string, customer: string): string => (contact.trim() ? callName(contact) : customer);
  const whose = (contact: string, customer: string): string =>
    t("payments.autopay.whose", { name: who(contact, customer) });
  const theCustomers = (): string => t("payments.autopay.theCustomers");
  const leftOut = (by: LeftOut): string => (by ? t(`customers.autopay.leftOut.${by}`) : "");

  // day is the day inside a sentence, with owner the choice's ("Dana's", "the customer's").
  function day(on: ChargeOn, fixed: boolean, owner: string): string {
    if (fixed) {
      return on === "due" ? t("payments.autopay.fixedDue") : t("payments.autopay.fixedIssued");
    }
    return on === "due" ? t("payments.autopay.due", { whose: owner }) : t("payments.autopay.issued", { whose: owner });
  }

  // dayStart is the day starting a sentence, or a fact on its own.
  function dayStart(on: ChargeOn, fixed: boolean, owner: string): string {
    if (fixed) {
      return on === "due" ? t("payments.autopay.fixedDueStart") : t("payments.autopay.fixedIssuedStart");
    }
    return on === "due"
      ? t("payments.autopay.dueStart", { whose: owner })
      : t("payments.autopay.issuedStart", { whose: owner });
  }

  return { method, who, whose, theCustomers, leftOut, day, dayStart };
}
