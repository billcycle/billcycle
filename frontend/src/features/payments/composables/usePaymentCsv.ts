// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import type { FailedTry, Listed, ListedRefund } from "@/features/payments/api";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { useTriesWords } from "@/features/payments/composables/useTriesWords";
import { receipted } from "@/features/payments/receipt";
import { localDay } from "@/utils/dates";
import { moneyNumber } from "@/utils/money";
import { upperFirst } from "@/utils/words";

// The tabs of Payments an export is of: every payment, those clearing, autopay's failed tries, and the refunds.
export type Exported = "all" | "pending" | "failed" | "refunds";

// usePaymentCsv is what a tab of Payments lists as the rows of its export, under a row naming the columns, in the
// tab's own columns and words: payments, autopay's tries the bank declined, or refunds. Amounts are numbers a
// spreadsheet adds up, in each one's currency, which a column beside them names; days are as the server writes them
// (2026-12-07), a try's in the business's time zone as the list says it.
export function usePaymentCsv() {
  const { t } = useI18n();
  const words = usePaymentWords();
  const tries = useTriesWords();

  const head = (columns: string[]): string[] => columns.map((column) => t(`payments.csv.${column}`));

  // payments are the payments listed: each one's number and, once its money came in, its receipt's, as the list links
  // it; whose it is, the day it came in, how it came and by what, what it paid towards invoices and the fee on top, and
  // where it stands, with the day a bank payment should clear about or why its bank returned it.
  const payments = (listed: Listed[]): string[][] => [
    head([
      "payment",
      "receipt",
      "customer",
      "date",
      "came",
      "method",
      "currency",
      "amount",
      "fee",
      "status",
      "clears",
      "failure",
    ]),
    ...listed.map((p) => [
      p.number,
      receipted(p.status) ? p.receipt : "",
      p.customer.name,
      p.received_on,
      words.came(p),
      words.how(p),
      p.currency,
      moneyNumber(p.amount, p.currency),
      moneyNumber(p.fee, p.currency),
      words.status(p.status),
      p.clears_on,
      p.failure,
    ]),
  ];

  // failed are autopay's tries the bank declined: each one's number at its invoice, the invoice, whose it is, the day
  // it was made, what it tried, what it tried to charge towards the invoice and the fee on top, and what the bank said.
  const failed = (listed: FailedTry[]): string[][] => [
    head(["try", "invoice", "customer", "date", "method", "currency", "amount", "fee", "status", "why"]),
    ...listed.map((tr) => [
      `ATT-${tr.attempt}`,
      tr.invoice,
      tr.customer.name,
      localDay(tr.at),
      words.how({ method: tr.method, reference: "", card: tr.card, bank: tr.bank, last4: tr.last4 }),
      tr.currency,
      moneyNumber(tr.amount - tr.fee, tr.currency),
      moneyNumber(tr.fee, tr.currency),
      words.status("failed"),
      upperFirst(tries.result(tr)),
    ]),
  ];

  // refunds are the refunds: the payment each was of, or the credit note whose credit it was, whose it was, the day it
  // went back and where to, how much, why, and who gave it back.
  const refunds = (listed: ListedRefund[]): string[][] => [
    head(["refundOf", "customer", "date", "to", "currency", "amount", "why", "by"]),
    ...listed.map((r) => [
      r.credit_note || r.payment,
      r.customer.name,
      r.refunded_on,
      r.card || r.last4 ? words.how(r) : t("payments.refundList.byHand"),
      r.currency,
      moneyNumber(r.amount, r.currency),
      words.why(r),
      r.refunded_by,
    ]),
  ];

  // file is the export's name, by the tab and the day it was made: "payments-2026-12-07.csv", "refunds-2026-12-07.csv".
  const file = (tab: Exported): string => t(`payments.csv.files.${tab}`, { day: localDay(new Date().toISOString()) });

  return { payments, failed, refunds, file };
}
