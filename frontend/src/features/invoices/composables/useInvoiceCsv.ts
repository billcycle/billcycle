// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import type { Listed } from "@/features/invoices/api";
import { useInvoiceWords } from "@/features/invoices/composables/useInvoiceWords";
import { partPaid } from "@/features/invoices/paid";
import { localDay } from "@/utils/dates";
import { moneyNumber } from "@/utils/money";

// The columns of the export, in the list's order, with each invoice's currency before its amounts.
const COLUMNS = ["number", "title", "customer", "issued", "due", "currency", "total", "balance", "status"] as const;

// useInvoiceCsv is invoices as the rows of the list's export, under a row naming the columns: each one's number, empty
// for a draft, which has none yet; what it is for; whose it is; the days it was dated and is due, a draft's due day
// left empty as the list leaves it a dash; its total and its balance, numbers a spreadsheet adds up in its currency;
// and where it stands, as its badge says it.
export function useInvoiceCsv() {
  const { t } = useI18n();
  const words = useInvoiceWords();

  // owed is the balance as the list's column has it: what is left to pay, all of a draft's total, which it will owe
  // once sent, and nothing for one voided, which the list leaves a dash.
  const owed = (inv: Listed): string =>
    inv.status === "void" ? "" : moneyNumber(inv.status === "draft" ? inv.total : inv.balance, inv.currency);

  // standing is where it stands as its badge says it: a draft waiting to go at a time chosen as Scheduled, and one due
  // that payments have paid some of as Part paid.
  const standing = (inv: Listed): string =>
    inv.schedule && !inv.schedule.failed_at
      ? words.status("scheduled")
      : partPaid(inv)
        ? words.status("partial")
        : words.status(inv.status);

  const rows = (invoices: Listed[]): string[][] => [
    COLUMNS.map((column) => t(`invoices.csv.${column}`)),
    ...invoices.map((inv) => [
      inv.number,
      inv.title,
      inv.customer.name,
      inv.issued_on,
      inv.status === "draft" ? "" : inv.due_on,
      inv.currency,
      moneyNumber(inv.total, inv.currency),
      owed(inv),
      standing(inv),
    ]),
  ];

  // file is the export's name, by the day it was made: "invoices-2026-12-07.csv".
  const file = (): string => t("invoices.csv.file", { day: localDay(new Date().toISOString()) });

  return { rows, file };
}
