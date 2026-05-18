// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import type { CreditNote, HistoryEntry, Listed, Status, Sum } from "@/features/credit-notes/api";
import { calendarDay } from "@/utils/dates";
import { money } from "@/utils/money";

// Said is one of a credit note's History entries as the card says it: the key of its words, the colour of its dot, and
// what fills the words in, each of which the words may leave out.
export interface Said {
  keypath: string;
  tone: "" | "ok" | "accent";
  who: string;
  amount: string;
  invoice: string;
  to: string;
}

// useCreditNoteWords says credit notes as the pages write them: an amount in their currency, where one stands and in
// which colour, where its credit went, and what happened to it.
export function useCreditNoteWords() {
  const { t, locale } = useI18n();

  const amount = (minor: number, currency: string): string => money(minor, currency, locale.value);

  // amounts are a figure's sums, each in its own currency, the business's first, never converted: "$150.00 + €70.00".
  const amounts = (sums: Sum[]): string => sums.map((s) => amount(s.amount, s.currency)).join(" + ");

  const status = (s: Status): string => t(`creditNotes.statuses.${s}`);

  // Open is in the accent colour, as drawn, credit still being there to use; applied is in the kit's muted one.
  const tone = (s: Status): "accent" | undefined => (s === "open" ? "accent" : undefined);

  // invoicesOf are the invoices a credit note's credit went to, each once, the first first.
  const invoicesOf = (n: Listed): string[] => [...new Set(n.applied.map((a) => a.invoice))];

  // where is the list's Where it went: kept as account credit, to come off the next invoice; or applied to the invoice,
  // or to so many, with the day of the last share under it, or what is still kept of one only partly applied.
  function where(n: Listed): { line: string; sub: string } {
    const invoices = invoicesOf(n);
    const last = n.applied.at(-1);
    if (!last) {
      return { line: t("creditNotes.kept"), sub: t("creditNotes.keptSub") };
    }
    return {
      line:
        invoices.length === 1
          ? t("creditNotes.appliedTo", { invoice: last.invoice })
          : t("creditNotes.appliedToMany", { n: invoices.length }),
      sub: n.unused > 0 ? t("creditNotes.left", { amount: amount(n.unused, n.currency) }) : calendarDay(last.on),
    };
  }

  // said is what one of a credit note's History entries says: who issued it, and whether it was applied as it was
  // issued, or kept as credit while some of it still is, as drawn, which says only who issued one used up since; who
  // emailed it again; each email that carried it, to whom; and each share of it an invoice took later, on its own as
  // the invoice was sent, by staff, or by the customer in the portal. A share as the invoice was sent names how much
  // only when it was not all of it, as the drawing says the one that took all.
  function said(e: HistoryEntry, n: CreditNote): Said {
    const text = (key: string): string => (typeof e.details[key] === "string" ? (e.details[key] as string) : "");
    const minor = typeof e.details.amount === "number" ? e.details.amount : 0;
    const out: Said = {
      keypath: "",
      tone: "",
      who: e.actor_name,
      amount: amount(minor, n.currency),
      invoice: text("invoice"),
      to: text("to"),
    };
    switch (e.action) {
      case "credit_notes.issued":
        return {
          ...out,
          keypath:
            e.details.applied === true
              ? "creditNotes.view.issuedApplied"
              : n.unused > 0
                ? "creditNotes.view.issuedKept"
                : "creditNotes.view.issuedIt",
        };
      case "credit_notes.sent":
        return { ...out, keypath: "creditNotes.view.sentAgain" };
      case "credit_notes.emailed":
        return { ...out, keypath: "creditNotes.view.emailedTo", tone: "accent" };
    }
    switch (text("how")) {
      case "sent":
        return {
          ...out,
          keypath: minor === n.total ? "creditNotes.view.appliedItself" : "creditNotes.view.appliedItselfPart",
          tone: "ok",
        };
      case "staff":
        return { ...out, keypath: "creditNotes.view.appliedBy", tone: "ok" };
      case "customer":
        return { ...out, keypath: "creditNotes.view.appliedByCustomer", tone: "ok" };
      default:
        return { ...out, keypath: "creditNotes.view.appliedSome", tone: "ok" };
    }
  }

  return { amount, amounts, status, tone, invoicesOf, where, said };
}
