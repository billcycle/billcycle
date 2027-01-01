// SPDX-License-Identifier: Apache-2.0
// A quote as the sheet draws it (components/QuoteSheet.vue): whatever it is drawn from, a quote being written or one
// kept, it gives the sheet these.

import type { Tax } from "@/features/invoices/api";
import type { SheetLine } from "@/features/invoices/sheet";
import type { BilledFrom, Decision, OneTimeAs, Standing } from "@/features/quotes/api";

// SheetQuoteLine is a line as the sheet prints it, with what it comes to in minor units, for a month when it is billed
// every month: a discount's below zero.
export interface SheetQuoteLine extends SheetLine {
  monthly: boolean;
}

// SheetBilled is when an approved quote's parts are billed from, which notes beside its lines say: the days, and
// whether its one-time part is billed with the first invoice of the subscription it made (first), or the next of the
// one it grew.
export interface SheetBilled extends BilledFrom {
  first: boolean;
}

// SheetQuote is what the sheet prints of a quote. number is the one it has, or for a new quote the one it will take
// when it is saved; status is where it stands; the days are the business's, as 2026-12-31; the amounts are in minor
// units of currency: subtotal, taxes and total of what is billed once, and monthly_total what is billed every month,
// before tax; deposit is what approving it invoices first, deposit_percent of the one-time total, both 0 when it asks
// for none, and one_time_as what approving it does with what it bills once. One approved or declined has who answered
// it, and the day, in decision; one being written has none.
export interface SheetQuote {
  number: string;
  status: Standing;
  issued_on: string;
  valid_until: string;
  title: string;
  note: string;
  currency: string;
  lines: SheetQuoteLine[];
  taxes: Tax[];
  subtotal: number;
  total: number;
  monthly_total: number;
  deposit_percent: number;
  deposit: number;
  one_time_as: OneTimeAs;
  decision?: Pick<Decision, "by" | "given_on"> | null;
}
