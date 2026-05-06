// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import type { Autopay, ChargeOn } from "@/features/portal-autopay/api";
import type { SavedMethod } from "@/features/portal-pay/api";
import { wayOf } from "@/features/portal-pay/saved";
import type { NextInvoice, PortalSubscription } from "@/features/portal-subscriptions/api";
import { calendarDay, daysApart } from "@/utils/dates";
import { cardFee, feeTerms } from "@/utils/fees";
import { money } from "@/utils/money";

// The days autopay can charge on, in the order the choice offers them.
export const CHARGE_ONS: ChargeOn[] = ["issued", "due"];

// paragraphs are the words agreed to, a paragraph each, as the server keeps them, a blank line between.
export const paragraphs = (words: string): string[] =>
  words
    .split(/\n\s*\n/)
    .map((p) => p.trim())
    .filter(Boolean);

// Owed is a charge autopay is still to make for an invoice a subscription sent, as the words that tell of it take it:
// what it charges, the card fee a card adds included; the method it charges; the day; the invoice; and the fee's
// terms, "" when there is no fee.
export interface Owed {
  amount: string;
  method: string;
  day: string;
  number: string;
  fee: string;
}

// useAutopayWords says autopay as the portal's subscription page and Turning autopay on say it: a saved method by its
// name ("Visa ••4242"); each day it can charge on, with the day it next charges, or first, for the invoice coming
// ("The day each invoice is issued · next Jan 1", "Its due date, 30 days later · next Jan 31", with the year when it is
// not the year the page's today is in); and the charge it is still to make for an invoice a subscription sent.
export function useAutopayWords() {
  const { t, locale } = useI18n();
  const payment = usePaymentWords();

  const method = (m: SavedMethod): string => payment.how(wayOf(m));

  // choice is what a day is called, and when (the day it charges the coming invoice, first for a subscription's first),
  // or nothing when no invoice is coming. today is the business's day, as the page was given it, whose year a day in
  // another year is written with.
  function choice(
    day: ChargeOn,
    next: NextInvoice | null,
    first: boolean,
    today: string,
  ): { label: string; when: string } {
    if (!next) {
      return { label: day === "due" ? t("portalAutopay.dueAlone") : t("portalAutopay.issued"), when: "" };
    }
    let label = t("portalAutopay.issued");
    if (day === "due") {
      const days = daysApart(next.on, next.due_on);
      label =
        days > 0
          ? t("portalAutopay.due", { days: t("portalAutopay.days", { n: days }, days) })
          : t("portalAutopay.dueSame");
    }
    const on = calendarDay(day === "due" ? next.due_on : next.on, new Date(Number(today.slice(0, 4)), 0, 1));
    return { label, when: first ? t("portalAutopay.first", { day: on }) : t("portalAutopay.next", { day: on }) };
  }

  // owed is the charge autopay a is still to make for an invoice sub sent, which a subscription cancelled or ended
  // still has made, as what it sent stays owed; or null when autopay will not make it: autopay off, or waiting for
  // another method, or sub taken off it by staff, each of which leaves the invoice to be paid by hand. today is the
  // business's day, whose year a day in another year is written with.
  function owed(a: Autopay | null, sub: PortalSubscription, today: string): Owed | null {
    const p = sub.pending;
    if (!a || a.status !== "on" || !a.method || !sub.charge_itself || !p) {
      return null;
    }
    const fee = a.method.method === "card" ? cardFee(a.card_fee.percent, a.card_fee.fixed, p.amount) : 0;
    return {
      amount: money(p.amount + fee, sub.currency, locale.value),
      method: method(a.method),
      day: calendarDay(p.on, new Date(Number(today.slice(0, 4)), 0, 1)),
      number: p.invoice,
      fee: fee > 0 ? feeTerms(a.card_fee.percent, a.card_fee.fixed, sub.currency, locale.value) : "",
    };
  }

  return { method, choice, owed };
}
