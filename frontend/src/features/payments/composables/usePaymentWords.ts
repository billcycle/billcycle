// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import type { PaymentStatus } from "@/features/payments/api";
import { money } from "@/utils/money";

// Badge is how a payment's status is badged (components/StatusBadge.vue): by the kit's own status where it has one, or
// by a tone.
export interface Badge {
  status?: "pending";
  tone?: "ok" | "danger";
}

// Way is how a payment came, as the server says it: the method and what staff wrote with it, and for one paid online,
// the card it was paid with, by its brand in the payment provider's word and its last four digits.
export interface Way {
  method: string;
  reference: string;
  card?: string;
  // bank is the name of the bank a bank account paid online is at, as the payment provider gives it.
  bank?: string;
  last4?: string;
}

// The marks the drawing prints in a card's small frame, by its brand in the payment provider's word; a card of any
// other brand is marked "CARD", as the drawing marks one.
const MARKS: Record<string, string> = { visa: "VISA", mastercard: "MC", amex: "AMEX", discover: "DISC" };

// The icon beside each way a payment comes, as the drawing's method marks have them.
const ICONS: Record<string, string> = {
  check: "envelope-paper",
  transfer: "arrow-left-right",
  cash: "cash",
  other: "three-dots",
  card: "credit-card",
  bank_account: "bank",
};

// usePaymentWords says a payment's facts as the pages write them: where it stands, in a word and as its badge; how it
// came, as a list names it, and the icon beside that; and amounts in its currency.
export function usePaymentWords() {
  const { t, te, locale } = useI18n();

  // status is where a payment stands, in a word; a status these words do not know yet is said by its name.
  const status = (s: string): string => (te(`payments.statuses.${s}`) ? t(`payments.statuses.${s}`) : s);

  // badge is the badge of a status: succeeded in the kit's green, pending in its own stamp, failed and disputed in red,
  // and a refund muted.
  const badge = (s: PaymentStatus | string): Badge => {
    switch (s) {
      case "succeeded":
        return { tone: "ok" };
      case "pending":
        return { status: "pending" };
      case "failed":
      case "disputed":
        return { tone: "danger" };
      default:
        return {};
    }
  };

  // methodName is a way a payment came, by its name: "Bank transfer".
  const methodName = (method: string): string =>
    te(`payments.methods.${method}`) ? t(`payments.methods.${method}`) : method;

  // method is how a payment came as a list names it, as its documents do (services/documents): a check by its number,
  // "Check 3134" (its reference alone when that says check already); a bank transfer or cash by the way's name; and
  // some other way by what staff wrote with it, or "Other" when they wrote nothing.
  const method = (m: string, reference: string): string => {
    const name = methodName(m);
    if (m === "check" && reference) {
      return reference.toLowerCase().startsWith(name.toLowerCase())
        ? reference
        : t("payments.checkNumbered", { reference });
    }
    if (m === "other" && reference) {
      return reference;
    }
    return name;
  };

  // card is a card as the pages name it, by its brand in the payment provider's word and its last four digits: "Visa
  // ••4242". A brand these words do not know is said as the provider gives it, and a card with no brand is a "Card".
  const card = (brand: string, last4: string): string => {
    const name = te(`payments.cards.${brand}`) ? t(`payments.cards.${brand}`) : brand || methodName("card");
    return last4 ? t("payments.cardEnding", { name, last4 }) : name;
  };

  // bank is a bank account as the pages name it, by its bank and its last four digits, as the drawing does: "Ledyard
  // Bank ••3307". One whose bank is not known is a "Bank account".
  const bank = (name: string, last4: string): string => {
    const named = name || methodName("bank_account");
    return last4 ? t("payments.bankEnding", { name: named, last4 }) : named;
  };

  // how is how a payment came, as a list names it: a card it was paid online with by the card ("Visa ••4242"), a bank
  // account by its bank ("Ledyard Bank ••3307"), and any other way as method says it.
  const how = (w: Way): string => {
    if (w.method === "card" && (w.card || w.last4)) {
      return card(w.card ?? "", w.last4 ?? "");
    }
    if (w.method === "bank_account" && (w.bank || w.last4)) {
      return bank(w.bank ?? "", w.last4 ?? "");
    }
    return method(w.method, w.reference);
  };

  // icon is the icon beside a way a payment came.
  const icon = (m: string): string => ICONS[m] ?? "cash-coin";

  // mark is what a way's small frame holds: a card's brand in the drawing's short word, or the way's icon.
  const mark = (w: Way): { text: string } | { icon: string } =>
    w.method === "card" && (w.card || w.last4) ? { text: MARKS[w.card ?? ""] ?? "CARD" } : { icon: icon(w.method) };

  // amount is an amount in minor units of the payment's currency: "$1,156.25".
  const amount = (minor: number, currency: string): string => money(minor, currency, locale.value);

  // toWhom is where a receipt goes, by the first address and how many more: "office@harborpine.example and 2 others".
  const toWhom = (addresses: string[]): string =>
    t("payments.toWhom", { first: addresses[0] ?? "", n: addresses.length - 1 }, Math.max(addresses.length - 1, 0));

  return { status, badge, methodName, method, card, bank, how, icon, mark, amount, toWhom };
}
