// SPDX-License-Identifier: Apache-2.0
// What approving a quote starts, as its customer reads it on its link and in the portal, and once it is approved, what
// it started.

import { useI18n } from "vue-i18n";

import type { OpenedQuote, QuoteInvoice } from "@/features/links/api";
import { useQuoteWords } from "@/features/quotes/composables/useQuoteWords";
import { longDay } from "@/utils/dates";
import { bankName, cardName } from "@/utils/methodNames";

// Start is a line of What approving starts, or of What it started, with the drawing's icon for it.
export interface Start {
  icon: string;
  text: string;
}

// nextFirst is the first 1st of a month after day, as YYYY-MM-DD: the day a subscription a quote starts of its own
// begins.
export function nextFirst(day: string): string {
  const [y, m] = day.split("-").map(Number) as [number, number];
  return m === 12 ? `${y + 1}-01-01` : `${y}-${String(m + 1).padStart(2, "0")}-01`;
}

// useQuoteStarts says what approving a quote starts, a line for each part, as the drawing's lists have them: what is
// invoiced at once, the deposit or all of it, and due on receipt, as a deposit is; what the monthly lines do, added to
// a subscription, which then comes to more, and paid by autopay when it is on, or a subscription of its own from the
// next 1st, with what is billed once when the subscription bills it; and what is left to invoice when the work is
// done. Once approved, the invoices it made are said to be on their way, to whom; the subscription, as it now stands.
export function useQuoteStarts() {
  const { t } = useI18n();
  const words = useQuoteWords();

  // whom is where an invoice went: "office@harborpine.example and 2 others".
  function whom(inv: QuoteInvoice): string {
    return inv.others > 0 ? t("quoteAnswer.toOthers", { to: inv.to, n: inv.others }, inv.others) : inv.to;
  }

  function starts(q: OpenedQuote): Start[] {
    const amount = (minor: number): string => words.amount(minor, q.currency);
    const approved = q.status === "approved";
    const made = (part: QuoteInvoice["part"]) => (approved ? q.started.find((i) => i.part === part) : undefined);
    const out: Start[] = [];
    const deposit = q.one_time_as === "deposit" && q.deposit > 0;
    if (deposit) {
      const said = { amount: amount(q.deposit), percent: q.deposit_percent };
      const inv = made("deposit");
      out.push({
        icon: "receipt",
        text: inv ? t("quoteAnswer.startedDeposit", { ...said, to: whom(inv) }) : t("quoteAnswer.startsDeposit", said),
      });
    } else if (q.one_time_as === "invoice" && q.total > 0) {
      const inv = made("one_time");
      out.push({
        icon: "receipt",
        text: inv
          ? t("quoteAnswer.startedAll", { amount: amount(q.total), to: whom(inv) })
          : t("quoteAnswer.startsAll", { amount: amount(q.total) }),
      });
    }
    if (q.monthly_total > 0) {
      const sub = q.subscription;
      const monthly = amount(q.monthly_total);
      let text: string;
      if (sub && !sub.made) {
        // Once approved, what the subscription bills already counts the quote's lines.
        const total = approved ? sub.monthly : sub.monthly + q.monthly_total;
        text = t("quoteAnswer.adds", { monthly, name: sub.name, amount: amount(total) });
        const m = sub.method;
        if (m) {
          const method = m.method === "card" ? cardName(m.brand, m.last4) : bankName(m.bank, m.last4);
          text += " " + t("quoteAnswer.autopay", { method });
        }
      } else if (sub) {
        text = t("quoteAnswer.startedOwn", { monthly, name: sub.name, date: longDay(sub.starts_on) });
      } else {
        text = t("quoteAnswer.startsOwn", { monthly, date: longDay(nextFirst(q.today)) });
      }
      out.push({ icon: "arrow-repeat", text });
      if (q.one_time_as === "subscription" && q.total > 0) {
        const key = sub && !sub.made ? "quoteAnswer.withNext" : "quoteAnswer.withFirst";
        out.push({ icon: "receipt", text: t(key, { amount: amount(q.total) }) });
      }
    }
    if (deposit) {
      out.push({ icon: "check2-square", text: t("quoteAnswer.rest", { amount: amount(q.total - q.deposit) }) });
    } else if (q.one_time_as === "later" && q.total > 0) {
      out.push({ icon: "check2-square", text: t("quoteAnswer.later", { amount: amount(q.total) }) });
    }
    return out;
  }

  return { starts };
}
