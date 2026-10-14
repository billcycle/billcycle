// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import type { EventKind, PaymentEvent } from "@/features/payment-events/api";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";

// The icon beside each provider's name, and beside a provider these words do not know.
const ICONS: Record<string, string> = { stripe: "stripe", dev: "tools", paypal: "paypal", dev_paypal: "tools" };
const SOME_PROVIDER = "plug";
// PayPal and its stand-in, whose payments are all from a PayPal account.
const PAYPAL = new Set(["paypal", "dev_paypal"]);

// An event's name that a key can be made of: the provider's own, such as Stripe's payment_intent.succeeded or PayPal's
// PAYMENT.CAPTURE.COMPLETED and VAULT.PAYMENT-TOKEN.CREATED, each dot and dash an underscore in the key. Any other is
// said as it is, with no plain words beside it.
const KEYABLE = /^[A-Za-z0-9_.-]+$/;

// useEventWords is how Payment events says an event: its name in plain words, the provider it came from, what it is
// about, and what waits on one that failed.
export function useEventWords() {
  const { t, te } = useI18n();
  const pay = usePaymentWords();

  // provider is the provider called name as its chip names it, "PayPal stand-in"; named is as a sentence does, "the
  // PayPal stand-in". A provider these words do not know is named as it is.
  const provider = (name: string): string =>
    te(`paymentEvents.providers.${name}`) ? t(`paymentEvents.providers.${name}`) : name;
  const named = (name: string): string => (te(`paymentEvents.named.${name}`) ? t(`paymentEvents.named.${name}`) : name);
  const icon = (name: string): string => ICONS[name] ?? SOME_PROVIDER;

  // says is what an event means, in plain words: "A payment went through"; "" for a name these words do not know. A
  // method the customer saved for autopay to charge says so, as drawn: "A PayPal account was saved for autopay".
  const says = (e: Pick<PaymentEvent, "type" | "provider"> & Partial<Pick<PaymentEvent, "for_autopay">>): string => {
    const key = `paymentEvents.says.${e.type.replace(/[.-]/g, "_")}`;
    if (!KEYABLE.test(e.type) || !te(key)) {
      return "";
    }
    return e.for_autopay && te(`${key}ForAutopay`)
      ? t(`${key}ForAutopay`, { provider: named(e.provider) })
      : t(key, { provider: named(e.provider) });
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
  // refund or a dispute the money; for a payment from PayPal, PayPal and the money, and for a PayPal account saved or
  // removed, PayPal and its address; and for another how it was paid, or the money when that is not known: "Kestrel
  // Law · Visa ••4242", "Driftwood Marine Supply · $220.00", "Blue Heron Inn · PayPal · $269.10", "Blue Heron Inn ·
  // PayPal · stay@blueheroninn.example". An event about nothing BillCycle keeps is about "".
  const about = (e: PaymentEvent): string => {
    let what = [how(e) || money(e)];
    if (e.kind === "refunded" || e.kind === "disputed" || e.kind === "dispute_closed") {
      what = [money(e)];
    } else if (PAYPAL.has(e.provider)) {
      const account = e.kind === "method_saved" || e.kind === "method_removed";
      what = [pay.methodName("paypal"), account ? e.payer_email : money(e)];
    }
    return [e.customer?.name ?? "", ...what].filter(Boolean).join(" · ");
  };

  // waits is what waits on an event of kind that failed, until it is processed; "" for a kind nothing waits on.
  const waits = (kind: EventKind): string =>
    kind && te(`paymentEvents.waits.${kind}`) ? t(`paymentEvents.waits.${kind}`) : "";

  return { provider, named, icon, says, how, money, about, waits };
}
