// SPDX-License-Identifier: Apache-2.0
// An invoice as the sheet draws it (components/InvoiceSheet.vue): whatever it is drawn from, a draft being written or
// one kept, it gives the sheet these.

import type { Deposit, LateFee, LineKind, Standing, Tax } from "@/features/invoices/api";

// SheetLine is a line as the sheet prints it, with what it comes to in minor units: a discount's below zero.
export interface SheetLine {
  kind: LineKind;
  description: string;
  details: string;
  quantity: number;
  unit_price: number;
  taxable: boolean;
  discount_percent: number;
  amount: number;
}

// SheetInvoice is what the sheet prints of an invoice. number is the one it has, or for a draft the one it will take
// when it is sent; status is where it stands, which a sent invoice is stamped with; the days are the business's, as
// 2026-12-31; the amounts are in minor units of currency. terms_text is what the invoice says of its terms, written out.
// amount_paid is what payments have paid of the total, amount_credit what of that the customer's account credit paid,
// and balance what is left to pay, nothing on a paid or void invoice; paid_on is the day it was paid in full, "" until
// it is. A draft has paid nothing and owes its total. late_fees are the late fees standing on a sent invoice, which the
// total includes; a draft has none. deposit is the deposit it takes off, as it bills the rest of a quote, which the
// total is less; null when it takes none.
export interface SheetInvoice {
  number: string;
  status: Standing;
  issued_on: string;
  due_on: string;
  terms_days: number;
  title: string;
  note: string;
  terms_text: string;
  currency: string;
  lines: SheetLine[];
  taxes: Tax[];
  subtotal: number;
  total: number;
  amount_paid: number;
  amount_credit: number;
  balance: number;
  paid_on: string;
  late_fees: LateFee[];
  deposit: Deposit | null;
}
