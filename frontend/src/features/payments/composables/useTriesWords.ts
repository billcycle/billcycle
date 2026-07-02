// SPDX-License-Identifier: Apache-2.0
// The words staff's pages say of autopay's tries at an invoice: how many times the bank declined ("twice"), what each
// try came to, and what comes after the last, as the subscriptions list, a subscription's page and the invoice's say
// them.
//
// What they ask the customer to update is what autopay could not charge, as the emails that say autopay failed name it:
// the card, as drawn, the bank account, or a PayPal account by its address. A PayPal account is not updated in the
// portal, so for one they say, as PayPal's emails do, that autopay waits until another method is chosen for it.

import { useI18n } from "vue-i18n";

import type { AutopayTry, InvoiceAutopay } from "@/features/payments/api";
import { useSubscriptionWords } from "@/features/subscriptions/composables/useSubscriptionWords";
import { calendarDay, longDay } from "@/utils/dates";

// Failed is what autopay could not charge, as far as the words name it: the way it pays, and a PayPal account's
// address, "" for a card or a bank account.
export type Failed = Pick<AutopayTry, "method" | "payer_email">;

// card is what the words name before anything is known of what autopay charges: a card, as drawn.
const card: Failed = { method: "card", payer_email: "" };

export function useTriesWords() {
  const { t, te } = useI18n();
  const { ordinal } = useSubscriptionWords();

  // How many times the bank declined: once, twice, or a number of times.
  const times = (n: number): string =>
    n === 1 ? t("autopayTries.once") : n === 2 ? t("autopayTries.twice") : t("autopayTries.times", { n });

  // What a try came to, in the bank's words for one declined, and who tried it now, which follows the bank's sentence,
  // or the words that end none of their own.
  function result(tr: AutopayTry): string {
    const sentence = tr.status === "failed" && tr.reason !== "";
    const said =
      tr.status === "failed"
        ? sentence
          ? t("autopayTries.declined", { reason: tr.reason })
          : t("autopayTries.declinedBare")
        : tr.status === "succeeded"
          ? t("autopayTries.paid")
          : t("autopayTries.working");
    if (!tr.by) {
      return said;
    }
    return t(sentence ? "autopayTries.triedBy" : "autopayTries.triedByBare", { result: said, who: tr.by });
  }

  // The latest try the bank declined, whose words the notices give.
  const lastDeclined = (a: InvoiceAutopay): AutopayTry | undefined =>
    a.tries.filter((tr) => tr.status === "failed").at(-1);

  // A try's place among them, in words while there are few ("third"), and numbered past them ("11th").
  const nth = (n: number): string => (te(`autopayTries.nth.n${n}`) ? t(`autopayTries.nth.n${n}`) : ordinal(n));

  // failed is what autopay could not charge at an invoice: what its latest declined try charged, or, before any was
  // declined, what it charges now, and a card while it charges nothing.
  function failed(a: InvoiceAutopay | null | undefined): Failed {
    const tr = a ? lastDeclined(a) : undefined;
    if (tr) {
      return tr;
    }
    return a?.method ? { method: a.method.method, payer_email: a.method.email } : card;
  }

  // what names m inside a sentence asking the customer to update it: "the card", "the bank account", or "PayPal
  // (stay@blueheroninn.example)".
  function what(m: Failed): string {
    if (m.method === "paypal") {
      return m.payer_email ? t("autopayTries.payPalAt", { email: m.payer_email }) : t("autopayTries.payPal");
    }
    return m.method === "bank_account" ? t("autopayTries.theBank") : t("autopayTries.theCard");
  }

  // What becomes of the invoice after the last try, named by its place ("the fourth"), as Settings › Autopay & retries
  // says now, and what starts autopay again.
  function after(a: InvoiceAutopay): string {
    const m = failed(a);
    const said = { nth: nth(a.of), customer: a.customer.name, what: what(m) };
    const uncollectible = a.after_last === "uncollectible";
    if (m.method === "paypal") {
      return uncollectible ? t("autopayTries.afterUncollectiblePayPal", said) : t("autopayTries.afterKeptPayPal", said);
    }
    return uncollectible ? t("autopayTries.afterUncollectible", said) : t("autopayTries.afterKept", said);
  }

  // The same, after the tries still to come, as a subscription's page says it.
  function afterThat(a: InvoiceAutopay): string {
    const m = failed(a);
    const uncollectible = a.after_last === "uncollectible";
    if (m.method === "paypal") {
      return uncollectible ? t("autopayTries.afterThatUncollectiblePayPal") : t("autopayTries.afterThatKeptPayPal");
    }
    const said = { what: what(m) };
    return uncollectible ? t("autopayTries.afterThatUncollectible", said) : t("autopayTries.afterThatKept", said);
  }

  // What the last try left: the invoice kept due or marked uncollectible, and autopay paused for the customer, while
  // it still is, until m is updated or another method chosen.
  function gaveUp(state: "kept_due" | "uncollectible", paused: boolean, customer: string, m: Failed): string {
    const uncollectible = state === "uncollectible";
    if (!paused) {
      return uncollectible ? t("autopayTries.gaveUpUncollectible") : t("autopayTries.gaveUpKept");
    }
    if (m.method === "paypal") {
      return uncollectible
        ? t("autopayTries.gaveUpUncollectiblePausedPayPal", { customer })
        : t("autopayTries.gaveUpKeptPausedPayPal", { customer });
    }
    const said = { customer, what: what(m) };
    return uncollectible ? t("autopayTries.gaveUpUncollectiblePaused", said) : t("autopayTries.gaveUpKeptPaused", said);
  }

  // What the list's notice says comes next: the next try, the one after, and whether the contact was asked to update
  // m.
  function comesNext(next: string, then: string, contact: string, asked: boolean, m: Failed): string {
    if (!next) {
      return t("autopayTries.noneLeft");
    }
    const said = { next: longDay(next), then: then ? calendarDay(then) : "", contact, what: what(m) };
    if (then) {
      return asked ? t("autopayTries.againThenAsked", said) : t("autopayTries.againThen", said);
    }
    return asked ? t("autopayTries.againAsked", said) : t("autopayTries.again", said);
  }

  // The button that asks the customer for another, and what its toast says once contact was emailed.
  function askFor(m: Failed): string {
    if (m.method === "paypal") {
      return t("autopayTries.askForPayPal");
    }
    return m.method === "bank_account" ? t("autopayTries.askForBank") : t("autopayTries.askForCard");
  }
  function asked(contact: string, m: Failed): string {
    if (m.method === "paypal") {
      return t("autopayTries.askedToastPayPal", { contact, what: what(m) });
    }
    return m.method === "bank_account"
      ? t("autopayTries.askedToastBank", { contact })
      : t("autopayTries.askedToast", { contact });
  }

  return { times, result, lastDeclined, nth, failed, what, after, afterThat, gaveUp, comesNext, askFor, asked };
}
