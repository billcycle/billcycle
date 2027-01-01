// SPDX-License-Identifier: Apache-2.0
// What staff do about an invoice autopay could not charge, wherever its tries are shown: Try now, which makes the next
// try at once rather than on its day, and Ask for a new card, which emails the customer for another, or to update the
// bank account or PayPal account autopay could not charge, or, after a try the bank wanted them to approve, to pay the
// invoice from its link. The page that shows them owns the two, so that the button in its notice and the one on its
// card are one action, busy together.

import { useI18n } from "vue-i18n";

import { useAction } from "@/composables/useAction";
import { usePageToasts } from "@/composables/usePageToasts";
import { askForCard, tryNow } from "@/features/payments/api";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { useTriesWords, type Failed } from "@/features/payments/composables/useTriesWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useFailingAutopayStore } from "@/stores/failingAutopay";

// invoice is the number of the invoice tried; changed reads again what the page shows of it. A try counts whichever way
// it goes, so the page is read again after one the bank declined as well as after one that went through, and the
// rail's count of failing subscriptions, for a role that sees it, is asked again too: a try that went through can take
// a subscription off it.
export function useAutopayActions(invoice: () => string, changed: () => Promise<unknown>) {
  const { t } = useI18n();
  const toasts = usePageToasts(invoice);
  const session = useAdminSessionStore();
  const failing = useFailingAutopayStore();
  const payWords = usePaymentWords();
  const triesWords = useTriesWords();

  async function after(): Promise<void> {
    if (session.can("customers.read")) {
      void failing.load();
    }
    await changed();
  }

  // A try that went through says what it made, as Charge does: the payment and what it came to, or that a bank
  // payment started, or, without a payment yet, that the payment provider is still at it. One declined is refused in
  // the bank's words, which the action keeps to say.
  const trying = useAction(async () => {
    try {
      const c = await tryNow(invoice());
      const p = c.payment;
      if (!p) {
        toasts.success(t("autopayTries.workingToast"));
        return;
      }
      const said = { number: p.number, amount: payWords.amount(p.amount + p.fee, p.currency), method: payWords.how(p) };
      toasts.success(t(p.status === "pending" ? "payments.charge.started" : "payments.charge.charged", said));
    } finally {
      await after();
    }
  });

  // contact is who the email goes to, by name, and failed what autopay could not charge, for the toast to say so.
  const asking = useAction(async (contact: string, failed: Failed) => {
    await askForCard(invoice());
    toasts.success(triesWords.asked(contact, failed));
    await changed();
  });

  return { trying, asking };
}
