// SPDX-License-Identifier: Apache-2.0
// The calls Invoices makes, with what they answer (api/v1/admin/invoices).

import { call } from "@/api/http";
import type { TaxBy } from "@/features/taxes/api";

// CustomerRef is who an invoice is to, by the slug their page is at (customerResponse).
export interface CustomerRef {
  slug: string;
  name: string;
}

// Listed is an invoice as the list shows it (listedResponse). number is "" on a draft, which has none until it is
// sent. The days are the business's, as 2026-12-31; the total is in minor units of the currency.
export interface Listed {
  id: number;
  number: string;
  status: string;
  title: string;
  customer: CustomerRef;
  issued_on: string;
  due_on: string;
  currency: string;
  total: number;
  updated_at: string;
}

// Counts are how many invoices each tab holds with the list's period, customer and search, and how many are dated
// this year, whatever the filters.
export interface Counts {
  all: number;
  draft: number;
  this_year: number;
}

// InvoicePage is a page of invoices (invoicesResponse), with the tabs' counts and the customers the Customer filter
// offers: those with invoices.
export interface InvoicePage {
  items: Listed[];
  total: number;
  limit: number;
  offset: number;
  counts: Counts;
  customers: CustomerRef[];
}

// The periods a list covers, by the day each invoice is dated, in the order the When filter offers them; this-year is
// the server's when none is given.
export const periods = ["this-year", "last-30-days", "last-quarter", "last-year", "any-time"] as const;
export type When = (typeof periods)[number];

// Filter is which invoices to list: the drafts alone (status), one customer's, words found in the number, the title or
// the customer's name (or a total, typed as an amount), and the period. limit and offset are the page.
export interface Filter {
  status?: "draft";
  customer?: string;
  q?: string;
  when?: When;
  limit?: number;
  offset?: number;
}

// LineKind is what a line is: an item, which comes to its quantity times its rate, or a discount, which takes a
// percent of everything above it, or an amount.
export type LineKind = "item" | "discount";

// Line is one line of a draft as it is sent (lineRequest). Every amount is a whole number: the quantity in thousandths
// (1500 is one and a half), the rate and a discount's amount in minor units of the customer's currency, and a
// discount's percent in thousandths of a percent (12500 is 12.5%). product is the slug of the product the line was
// filled in from, or "".
export interface Line {
  kind: LineKind;
  product: string;
  description: string;
  details: string;
  quantity: number;
  unit_price: number;
  taxable: boolean;
  discount_percent: number;
  discount_amount: number;
}

// InvoiceForm is the editor as it is sent: every field, each time (invoiceRequest). due_on "" is terms_days after
// issued_on, and terms_text "" prints the terms in words. A draft being worked out may have no customer yet.
export interface InvoiceForm {
  customer: string;
  send_to: string[];
  title: string;
  issued_on: string;
  terms_days: number;
  due_on: string;
  note: string;
  terms_text: string;
  lines: Line[];
}

// Tax is one tax under the subtotal (taxResponse): a state's (region), a town's (region and town), or one of the
// business's named rates (name); its rate as a percent, as the Taxes page writes it ("6.5"); what it is on; and what
// it comes to.
export interface Tax {
  kind: "state" | "local" | "rate";
  region: string;
  town: string;
  name: string;
  rate: string;
  base: number;
  amount: number;
}

// NoTax is why a draft has no tax: no_customer before one is chosen, or why the customer pays none (services/taxes);
// "" when there are rates.
export type NoTax = "" | "no_customer" | "exempt" | "no_place" | "not_registered" | "no_tax" | "no_rate";

// Worked is a draft's totals as the server works them out from what is typed (workedResponse): what each line comes
// to, in the order of the lines kept (a line with nothing typed on it is left out, and a discount's is below zero); the
// subtotal, a line for each tax, and the total. including_tax says the tax was taken out of the prices rather than
// added to them.
export interface Worked {
  lines: number[];
  subtotal: number;
  taxes: Tax[];
  tax_total: number;
  total: number;
  none: NoTax;
  by: TaxBy | "";
  including_tax: boolean;
}

// Draft is a draft as the editor opens it (draftResponse): what it says, its lines with what each came to, and its
// taxes and totals as they were worked out when it was saved, in the customer's currency.
export interface Draft {
  id: number;
  status: string;
  customer: CustomerRef;
  send_to: string[];
  title: string;
  issued_on: string;
  terms_days: number;
  due_on: string;
  currency: string;
  note: string;
  terms_text: string;
  lines: (Line & { amount: number })[];
  taxes: Tax[];
  subtotal: number;
  tax_total: number;
  total: number;
  created_by: string;
  created_at: string;
  updated_at: string;
}

// Business is who an invoice is from, as Settings › General has it (businessResponse), and how it writes a date in
// English.
export interface Business {
  name: string;
  legal_name: string;
  address: string;
  tax_number: string;
  email: string;
  phone: string;
  website: string;
  date_format: string;
}

// Choices are what the editor offers and the sheet prints, as the settings stand (choicesResponse): today, the day a
// new invoice is dated; the number the next invoice sent takes; the currency a draft is in until it has a customer;
// the terms offered, and those a draft starts with before it has a customer; how tax is charged, and whether the
// sheet shows each line's rate; the note on every invoice; who invoices are from; and the customers a draft can be to,
// those on the lists.
export interface Choices {
  today: string;
  next_number: string;
  currency: string;
  terms: number[];
  terms_days: number;
  tax_by: TaxBy;
  show_rates: boolean;
  note: string;
  business: Business;
  customers: CustomerRef[];
}

const draftPath = (id: number): string => `/admin/invoices/drafts/${id}`;

export function getInvoices(filter: Filter = {}, signal?: AbortSignal): Promise<InvoicePage> {
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(filter)) {
    if (value !== undefined && value !== "") {
      query.set(key, String(value));
    }
  }
  const qs = query.toString();
  return call<InvoicePage>("GET", `/admin/invoices${qs ? `?${qs}` : ""}`, undefined, signal);
}

export function getChoices(signal?: AbortSignal): Promise<Choices> {
  return call<Choices>("GET", "/admin/invoices/choices", undefined, signal);
}

// workOut is a draft's totals as it stands in the editor, worked out by the server without keeping anything, so that
// what the editor shows is what will be kept, to the cent.
export function workOut(form: InvoiceForm, signal?: AbortSignal): Promise<Worked> {
  return call<Worked>("POST", "/admin/invoices/work-out", form, signal);
}

export function createDraft(form: InvoiceForm): Promise<Draft> {
  return call<Draft>("POST", "/admin/invoices", form);
}

export function getDraft(id: number, signal?: AbortSignal): Promise<Draft> {
  return call<Draft>("GET", draftPath(id), undefined, signal);
}

export function saveDraft(id: number, form: InvoiceForm): Promise<Draft> {
  return call<Draft>("PUT", draftPath(id), form);
}

export function deleteDraft(id: number): Promise<void> {
  return call<void>("DELETE", draftPath(id));
}
