// SPDX-License-Identifier: Apache-2.0
// The calls Credit notes makes, with what they answer (api/v1/admin/creditnotes).

import { apiURL, call } from "@/api/http";
import type { NoTax, Tax } from "@/features/invoices/api";

// Status is where a credit note stands: open while any of its credit is left to use; applied once invoices have taken
// all of it, and refunded once the last of it went back to the customer; and void once voided, which took back what was
// left of it.
export type Status = "open" | "applied" | "refunded" | "void";

// Customer is the customer a credit note credits (customerResponse): by name, with their contact and the contact's
// address, and the addresses their invoices, and so their credit notes, are emailed to; and their country and region,
// which New credit note names in saying why they pay no sales tax.
export interface Customer {
  slug: string;
  name: string;
  contact: string;
  email: string;
  send_to: string[];
  country: string;
  region: string;
}

// How is how a share of a credit note came to be applied: as the invoice was sent, as the credit note was issued, by
// staff, or by the customer in the portal; "" when it is not known.
export type How = "" | "sent" | "issued" | "staff" | "customer";

// Applied is a share of a credit note an invoice took (appliedResponse): the invoice's number, the day and the moment,
// how much, who applied it, and how.
export interface Applied {
  invoice: string;
  on: string;
  at: string;
  amount: number;
  by: string;
  how: How;
}

// Paid is a payment a credit note's credit went back through, or would (paymentResponse): its number, how it came (its
// method, with the card's brand or the bank's name and the last four digits of one paid online, or what staff wrote
// with one recorded by hand), whether it was paid online, the day it came in, and for one paid with PayPal the account
// it came from, when PayPal said which, or "".
export interface Paid {
  number: string;
  method: string;
  reference: string;
  card: string;
  bank: string;
  last4: string;
  online: boolean;
  received_on: string;
  payer_email: string;
}

// Refunded is a share of a credit note's credit that went back to the customer (refundedResponse): how much, the day
// and the moment, who gave it, and the payment it went back through.
export interface Refunded {
  amount: number;
  on: string;
  at: string;
  by: string;
  payment: Paid;
}

// Back is the payment what is left of a credit note would go back through, refunded now, and how much of it can
// (backResponse).
export interface Back {
  payment: Paid;
  amount: number;
}

// Listed is a credit note as the lists show it (listedResponse): why it was given, the day it was issued, what it
// credits before tax (amount) and with it (total), what is left of it to use, its customer, the shares of it invoices
// took and those that went back to the customer, each the first first, and for a void one the day it was voided and
// what voiding took back ("" and 0 otherwise). Amounts are in minor units of its currency.
export interface Listed {
  number: string;
  status: Status;
  reason: string;
  issued_on: string;
  currency: string;
  amount: number;
  total: number;
  unused: number;
  customer: Customer;
  applied: Applied[];
  refunds: Refunded[];
  voided_on: string;
  taken_back: number;
}

// Sum is an amount in a currency, in its minor units.
export interface Sum {
  currency: string;
  amount: number;
}

// Figure is one of the list's figures: how many, and what they come to in each currency, the business's first.
export interface Figure {
  count: number;
  amounts: Sum[];
}

// Figures are the list's figures (figuresResponse): this year's credit notes, less what voiding took back, what of them
// invoices took, and what went back to the customers, each counting credit notes, and the account credit customers hold
// now, counting customers.
export interface Figures {
  issued: Figure;
  applied: Figure;
  refunded: Figure;
  held: Figure;
}

// CreditNoteList is a page of credit notes, the newest first, with the figures and the business's day
// (creditNotesResponse).
export interface CreditNoteList {
  items: Listed[];
  total: number;
  limit: number;
  offset: number;
  figures: Figures;
  today: string;
}

// Next is a customer's next invoice (nextResponse): the day their subscription makes it, and what it bills before tax.
export interface Next {
  on: string;
  amount: number;
}

// Holding is a row of Account credit (holdingResponse), one for each customer holding credit: the customer; the first
// credit note of what they hold, the oldest, null when their payments left over all of it; how much in all; their next
// invoice, null when none is coming; and the open invoice it can be applied to now, null when they have none.
export interface Holding {
  customer: Customer;
  note: { number: string; reason: string } | null;
  amount: number;
  currency: string;
  next: Next | null;
  use_on: string | null;
}

export interface Holdings {
  items: Holding[];
}

// HistoryEntry is one thing that happened to a credit note (historyResponse): who did what, and when, with what the
// action's words need.
export interface HistoryEntry {
  occurred_at: string;
  actor_kind: "staff" | "customer" | "system";
  actor_name: string;
  action: string;
  details: Record<string, unknown>;
}

// CreditNote is a credit note as its page shows it (creditNoteResponse): as the list has it, with whether it is
// taxable and what each rate took off, the invoice it was issued for ("" for none), who issued it and when, who voided
// a void one and when, the customer's next invoice, the open invoice their credit can be applied to now and the payment
// what is left would go back through, refunded now (each null when there is none or nothing is left of it), and what
// happened to it, the latest first.
export interface CreditNote extends Listed {
  taxable: boolean;
  tax_total: number;
  taxes: Tax[];
  invoice: string;
  issued_by: string;
  issued_at: string;
  voided_by: string;
  voided_at: string | null;
  next: Next | null;
  use_on: string | null;
  back: Back | null;
  history: HistoryEntry[];
}

// InvoiceChoice is an open invoice New credit note offers (invoiceChoiceResponse): what it is for, what it came to and
// whether any of that was tax, what it owes, what bank payments still clearing bring it, and what can be paid of it now.
export interface InvoiceChoice {
  number: string;
  title: string;
  total: number;
  taxed: boolean;
  balance: number;
  clearing: number;
  payable: number;
  currency: string;
}

// CreditNoteForm is New credit note as it is sent, every field each time (creditNoteRequest): the customer's slug, the
// open invoice it is for ("" for none), why it is given, the amount before tax in minor units, whether it is taxable,
// whether it is applied now to the invoice, refunded now, or kept as credit, and whether it is emailed.
export interface CreditNoteForm {
  customer: string;
  invoice: string;
  reason: string;
  amount: number;
  taxable: boolean;
  apply: boolean;
  refund: boolean;
  email: boolean;
}

// Worked is New credit note worked out as it stands, recording nothing (workedResponse): the number it takes when
// issued; the customer, null until one is chosen, with their open invoices and the one it is for; its currency; each of
// the customer's rates with what it takes off, nothing while it is not taxable, or why they pay none; what it credits
// before tax, the tax, and both; the most it may come to with its tax (0 with no invoice, unless it is refunded); what
// the invoice owes now, and after when it is applied now; and the payment a refund would go back through, with how
// much of it can, null when none can.
export interface Worked {
  number: string;
  customer: Customer | null;
  invoices: InvoiceChoice[];
  invoice: InvoiceChoice | null;
  currency: string;
  rates: Tax[];
  none: NoTax;
  amount: number;
  tax_total: number;
  total: number;
  limit: number;
  owes: number;
  after: number;
  back: Back | null;
}

// Filter is the list's filters: a customer's credit notes alone, and the page.
export interface Filter {
  customer?: string;
  limit?: number;
  offset?: number;
}

const notePath = (number: string): string => `/admin/credit-notes/${encodeURIComponent(number)}`;

export function getCreditNotes(filter: Filter = {}, signal?: AbortSignal): Promise<CreditNoteList> {
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(filter)) {
    if (value !== undefined && value !== "") {
      query.set(key, String(value));
    }
  }
  const qs = query.toString();
  return call<CreditNoteList>("GET", `/admin/credit-notes${qs ? `?${qs}` : ""}`, undefined, signal);
}

// getHoldings is Account credit: every customer holding credit, on a row of their own.
export function getHoldings(signal?: AbortSignal): Promise<Holdings> {
  return call<Holdings>("GET", "/admin/credit-notes/credit", undefined, signal);
}

export function getCreditNote(number: string, signal?: AbortSignal): Promise<CreditNote> {
  return call<CreditNote>("GET", notePath(number), undefined, signal);
}

// workOut works New credit note out as it stands, recording nothing.
export function workOut(form: CreditNoteForm, signal?: AbortSignal): Promise<Worked> {
  return call<Worked>("POST", "/admin/credit-notes/work-out", form, signal);
}

// issueCreditNote issues the credit note, refunded at once when the form says so, which is issuing one and refunding it
// together, at a path of its own.
export function issueCreditNote(form: CreditNoteForm): Promise<CreditNote> {
  return call<CreditNote>("POST", form.refund ? "/admin/credit-notes/refunded" : "/admin/credit-notes", form);
}

// refundCreditNote gives what is left of the credit note back to the customer, through the payment its page names.
export function refundCreditNote(number: string): Promise<CreditNote> {
  return call<CreditNote>("POST", `${notePath(number)}/refund`);
}

// voidCreditNote voids the credit note, once its number is typed (confirm), taking back what is left of it.
export function voidCreditNote(number: string, confirm: string): Promise<CreditNote> {
  return call<CreditNote>("PUT", `${notePath(number)}/void`, { confirm });
}

// sendCreditNote emails the credit note to the customer again, its PDF attached.
export function sendCreditNote(number: string): Promise<CreditNote> {
  return call<CreditNote>("POST", `${notePath(number)}/send`);
}

// creditNotePDF is the address of a credit note's PDF as it stands, which the browser opens in its own viewer, or saves
// when download says to.
export function creditNotePDF(number: string, download = false): string {
  return apiURL(`${notePath(number)}/pdf${download ? "?download=1" : ""}`);
}
