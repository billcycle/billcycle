// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import type { EventKind, PaymentEvent } from "@/features/payment-events/api";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";

// The icon beside each provider's name, and beside a provider these words do not know.
const ICONS: Record<string, string> = { stripe: "stripe", dev: "tools" };
const SOME_PROVIDER = "plug";

// An event's name that a key can be made of: the provider's own, such as payment_intent.succeeded. Any other is said
// as it is, with no plain words beside it.
const KEYABLE = /^[a-z0-9_.]+$/;

// useEventWords is how Payment events says an event: its name in plain words, the provider it came from, what it is
// about, and what waits on one that failed.
export function useEventWords() {
  const { t, te } = useI18n();
  const pay = usePaymentWords();

  // provider is the provider called name as its chip names it, "Stand-in"; named is as a sentence does, "the
  // stand-in". A provider these words do not know is named as it is.
  const provider = (name: string): string =>
    te(`paymentEvents.providers.${name}`) ? t(`paymentEvents.providers.${name}`) : name;
  const named = (name: string): string => (te(`paymentEvents.named.${name}`) ? t(`paymentEvents.named.${name}`) : name);
  const icon = (name: string): string => ICONS[name] ?? SOME_PROVIDER;

  // says is what an event means, in plain words: "A payment went through"; "" for a name these words do not know.
  const says = (e: Pick<PaymentEvent, "type" | "provider">): string => {
    const key = `paymentEvents.says.${e.type.replace(/\./g, "_")}`;
    return KEYABLE.test(e.type) && te(key) ? t(key, { provider: named(e.provider) }) : "";
  };

  // how is how the money an event is about was paid, as far as BillCycle knows: "Visa ••4242", or a bank account by
  // its bank, "STRIPE TEST BANK ••6789"; "" when it does not.
  const how = (e: PaymentEvent): string => {
    if (e.card_brand) {
      return pay.card(e.card_brand, e.last4);
    }
    return e.last4 ? t("payments.cardEnding", { name: e.bank_name || t("paymentEvents.bank"), last4: e.last4 }) : "";
  };

  // money is the money an event is about, "$220.00"; "" when BillCycle does not know it.
  const money = (e: PaymentEvent): string => (e.amount ? pay.amount(e.amount, e.currency) : "");

  // about is whose an event is and what it is about, as its row says, as the drawing has it: the customer, then for a
  // refund or a dispute the money, and for a payment how it was paid, or the money when that is not known: "Kestrel
  // Law · Visa ••4242", "Driftwood Marine Supply · $220.00". An event about nothing BillCycle keeps is about "".
  const about = (e: PaymentEvent): string => {
    const what = e.kind === "refunded" || e.kind === "disputed" ? money(e) : how(e) || money(e);
    return [e.customer?.name ?? "", what].filter(Boolean).join(" · ");
  };

  // waits is what waits on an event of kind that failed, until it is processed; "" for a kind nothing waits on.
  const waits = (kind: EventKind): string =>
    kind && te(`paymentEvents.waits.${kind}`) ? t(`paymentEvents.waits.${kind}`) : "";

  return { provider, named, icon, says, how, money, about, waits };
}
