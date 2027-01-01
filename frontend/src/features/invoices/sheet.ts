// SPDX-License-Identifier: Apache-2.0
// An invoice as the sheet draws it (components/InvoiceSheet.vue): whatever it is drawn from, a draft being written or
// one kept, it gives the sheet these. The business's own fields are here too, as both sheets, the invoice's and the
// quote's, print them.

import type { CustomField } from "@/features/custom-fields/api";
import type { Deposit, LateFee, LineKind, Standing, Tax } from "@/features/invoices/api";
import { type FieldOn, type FieldValues, type SentField, shownValue } from "@/utils/customFields";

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

// printed are the fields a sheet prints of those a document kept: the ones a customer is shown, on the PDF or in the
// portal, in their order. A field kept for staff alone is not printed; its page lists it beside the sheet.
export const printed = (fields: SentField[]): SentField[] => fields.filter((f) => f.on_pdf || f.in_portal);

// staffOnly are the fields a document kept for staff alone, which its page lists beside the sheet.
export const staffOnly = (fields: SentField[]): SentField[] => fields.filter((f) => !f.on_pdf && !f.in_portal);

// fieldWords is what a field holds as a sheet prints it in the document's language: a date as the sheet writes its own
// days (day), and the rest as a page shows them in that language (shownValue).
export function fieldWords(f: SentField, day: (d: string) => string, locale: string): string {
  return f.kind === "date" && typeof f.value === "string" && f.value !== ""
    ? day(f.value)
    : shownValue(f, f.value, locale);
}

// draftFields is what a draft of kind on, holding values in the business's own fields, would keep of them were it sent
// now to a customer holding theirs, as the server keeps them (customfields.Frozen), for its preview to print as the
// document sent would: its own fields that hold something, and the customer's that a customer is shown and hold
// something, each in the list's order. A yes-or-no field always holds an answer, no until it is yes.
export function draftFields(
  all: CustomField[],
  on: FieldOn,
  values: FieldValues,
  theirs: FieldValues,
): { own: SentField[]; customer: SentField[] } {
  const kept = (f: CustomField, held: FieldValues): SentField[] => {
    const v = held[f.var];
    const value = f.kind === "yes_no" ? (v === "yes" ? "yes" : "no") : v;
    if (value === undefined || value.length === 0) {
      return [];
    }
    return [{ name: f.name, kind: f.kind, value, on_pdf: f.on_pdf, in_portal: f.in_portal }];
  };
  return {
    own: all.filter((f) => f.on === on).flatMap((f) => kept(f, values)),
    customer: all.filter((f) => f.on === "customer" && (f.on_pdf || f.in_portal)).flatMap((f) => kept(f, theirs)),
  };
}
