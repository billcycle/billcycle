// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import type { Fee, Fees, Way } from "@/features/reports/api";
import { useReportWords } from "@/features/reports/composables/useReportWords";
import { feeTerms } from "@/utils/fees";

// The ways online, in the order the drawing names what each provider kept: cards, then bank accounts, then PayPal.
const ONLINE = ["card", "bank_account", "paypal"];

// useWayWords says the ways money came as By method and Fees collected name them: a payment provider by its name, the
// way through it or that staff recorded it, a card's brand, what each provider kept of what was paid through it as a
// share ("Stripe kept 3.03% on cards and 0.45% on bank accounts, and PayPal kept 3.69%"), what each kept besides for
// disputes ("Stripe kept $15.00 more for disputes."), and what a fee costs customers now ("3%", "No fee").
export function useWayWords() {
  const { t, te, locale } = useI18n();
  const words = useReportWords();

  // provider is a payment provider by its name, the development stand-ins named apart: "Stripe", "Stripe stand-in".
  const provider = (name: string): string =>
    te(`payments.view.providers.${name}`) ? t(`payments.view.providers.${name}`) : name;

  // through is the line under a way: the provider it came through, or that staff recorded it.
  const through = (name: string): string =>
    name ? t("reports.through", { provider: provider(name) }) : t("reports.recordedByStaff");

  // brand is a card's brand in the payment provider's word, as the pages name cards, or that the provider did not say.
  const brand = (b: string): string =>
    !b ? t("reports.methods.otherBrand") : te(`payments.cards.${b}`) ? t(`payments.cards.${b}`) : b;

  // keptLine is what each provider kept of what was paid through it before the fee on top, of the payments whose fee
  // it has said, each provider once, its cards before its bank accounts, or "" when no provider has said any. A way
  // that is all a provider takes, as PayPal's accounts are PayPal's, is said by its share alone.
  function keptLine(ways: Way[]): string {
    const order = (w: Way): number => (ONLINE.includes(w.method) ? ONLINE.indexOf(w.method) : ONLINE.length);
    const by = new Map<string, Way[]>();
    for (const w of ways.filter((x) => x.provider && x.kept_of > 0).sort((a, b) => order(a) - order(b))) {
      by.set(w.provider, [...(by.get(w.provider) ?? []), w]);
    }
    const list = (parts: string[]): string => new Intl.ListFormat(locale.value, { type: "conjunction" }).format(parts);
    const part = (w: Way): string => {
      const rate = words.rate(w.kept, w.kept_of);
      return te(`reports.methods.keptOn.${w.method}`) ? t(`reports.methods.keptOn.${w.method}`, { rate }) : rate;
    };
    const each = [...by].map(([name, theirs]) =>
      t("reports.methods.kept", { provider: provider(name), parts: list(theirs.map(part)) }),
    );
    return each.length === 2 ? t("reports.methods.keptTwo", { first: each[0], second: each[1] }) : list(each);
  }

  // disputesLine is what each provider kept besides for the disputes of what was paid through it, in currency, each
  // provider once, as a sentence: "Stripe kept $15.00 more for disputes, and PayPal kept $20.00 more for disputes.";
  // or "" when none kept any.
  function disputesLine(ways: Way[], currency: string): string {
    const by = new Map<string, number>();
    for (const w of ways.filter((x) => x.provider && x.disputes)) {
      by.set(w.provider, (by.get(w.provider) ?? 0) + w.disputes);
    }
    const each = [...by].map(([name, minor]) =>
      t("reports.methods.keptForDisputes", { provider: provider(name), amount: words.amount(minor, currency) }),
    );
    if (each.length === 0) {
      return "";
    }
    const list = (parts: string[]): string => new Intl.ListFormat(locale.value, { type: "conjunction" }).format(parts);
    const kept = each.length === 2 ? t("reports.methods.keptTwo", { first: each[0], second: each[1] }) : list(each);
    return t("reports.methods.disputesLine", { kept });
  }

  // pays is what a fee costs customers now, as a table says it: "3%", "2.9% + $0.30", or "No fee".
  const pays = (fee: Fee | null, currency: string): string =>
    fee?.on ? feeTerms(fee.percent, fee.fixed, currency, locale.value) : t("reports.noFee");

  // paysOn is what customers pay now on a way, as By provider says it: the fee on cards or on PayPal through the
  // provider that takes them now, "No fee" on a way that costs nothing, as a bank account does, and a dash on a way
  // through a provider that no longer takes it.
  function paysOn(w: Way, terms: Fees["terms"], currency: string): string {
    if (w.method === "paypal") {
      return terms.paypal && w.provider === terms.paypal_provider
        ? pays(terms.paypal_fee, currency)
        : t("reports.none");
    }
    if (w.provider !== terms.card_provider) {
      return t("reports.none");
    }
    return pays(w.method === "card" ? terms.card : null, currency);
  }

  return { provider, through, brand, keptLine, disputesLine, pays, paysOn };
}
