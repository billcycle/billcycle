// SPDX-License-Identifier: Apache-2.0
// The calls the portal's invoice pages make, with what they answer (api/v1/portal/invoices and api/v1/portal/statement).
// The invoices to pay come with the overview, which the frame asks for (stores/portalAccount.ts); the paid ones are asked
// for here.

import { apiURL, call } from "@/api/http";
import type { Opened } from "@/features/links/api";

// PaidToward is a payment towards an invoice as the customer it came from sees it (paidResponse): its number, which
// opens its receipt, and the receipt's; the day it came in, as YYYY-MM-DD; how it came, with what staff wrote with it,
// or the card it was paid online with, by brand and last four digits; and how much of it went to the invoice, in minor
// units of the invoice's currency. credit is whether it was the customer's account credit, held on the payment, that
// paid this much, on applied_on (YYYY-MM-DD, "" for any other), rather than the payment as it came in. fee is the card
// fee charged on top of a payment that paid this invoice alone, with its terms, a percent and a fixed amount; all 0 for
// one that paid others too, whose fee was for them all, and for credit. autopay is whether autopay made the payment,
// with receipt_to where its receipt was emailed, each address once; empty for any other payment.
export interface PaidToward {
  number: string;
  receipt: string;
  received_on: string;
  method: string;
  reference: string;
  card: string;
  last4: string;
  amount: number;
  credit: boolean;
  applied_on: string;
  fee: number;
  fee_percent: number;
  fee_fixed: number;
  autopay: boolean;
  receipt_to: string[];
}

// PortalInvoice is one of the customer's invoices as the portal shows it (invoiceResponse): what its link shows, what
// the sheet prints as it was sent and where it stands on today, the business's day, the day it was sent, and the
// payments whose money came in towards it, the first first; the subscription that issued it, null for one made by
// hand, whose page is where autopay is managed, and the day of the run that made it, as YYYY-MM-DD, whose month names
// it, "" for one made by hand; whether it is one autopay is for, a run's or one staff put on autopay; and the late fee it
// takes next if it stays unpaid, null when none is to come.
export interface PortalInvoice extends Opened {
  sent_on: string;
  payments: PaidToward[];
  subscription: number | null;
  run_on: string;
  for_autopay: boolean;
  next_fee: NextFee | null;
}

// NextFee is the late fee an invoice takes next if it stays unpaid (nextFeeResponse): the day it is added, as
// YYYY-MM-DD, and what it adds to the invoice, in minor units of its currency.
export interface NextFee {
  on: string;
  amount: number;
}

// PaidInvoice is a paid invoice as the Invoices page lists it under Paid (paidInvoiceResponse): its number, which opens
// it, and title, with the day of the run that made it, whose month the list names under the title, "" for one made by
// hand; the day the last of it came in, as YYYY-MM-DD; its total, in minor units of its currency; and how it
// was paid: in how many payments, and how the first came, with what staff wrote with it, or the card it was paid online
// with, by brand and last four digits, or that it was account credit (credit), which the list says when it was the
// only one, or that autopay made it (autopay).
export interface PaidInvoice {
  number: string;
  title: string;
  run_on: string;
  paid_on: string;
  total: number;
  currency: string;
  payments: number;
  method: string;
  reference: string;
  card: string;
  last4: string;
  credit: boolean;
  autopay: boolean;
}

// TheirInvoices is the customer's invoices as the Invoices page lists them beside the ones to pay (invoicesResponse):
// the paid ones, every one, the latest paid first.
export interface TheirInvoices {
  paid: PaidInvoice[];
}

export function getInvoices(signal?: AbortSignal): Promise<TheirInvoices> {
  return call<TheirInvoices>("GET", "/portal/invoices", undefined, signal);
}

const invoicePath = (number: string): string => `/portal/invoices/${encodeURIComponent(number)}`;

export function getInvoice(number: string, signal?: AbortSignal): Promise<PortalInvoice> {
  return call<PortalInvoice>("GET", invoicePath(number), undefined, signal);
}

// invoicePDF is the address that saves an invoice's PDF, under the PDF's name.
export function invoicePDF(number: string): string {
  return apiURL(`${invoicePath(number)}/pdf?download=1`);
}

// invoicePDFShown is the address of an invoice's PDF that the browser opens in its own viewer, as the file an email
// carried opens from the email.
export function invoicePDFShown(number: string): string {
  return apiURL(`${invoicePath(number)}/pdf`);
}

// statementPDF is the address of the customer's statement, from the start of last month, as its PDF, which opens in a
// tab of its own.
export function statementPDF(): string {
  return apiURL("/portal/statement");
}

// sentStatementShown is the address of the statement with id as it was emailed to the customer, as its PDF, that the
// browser opens in its own viewer.
export function sentStatementShown(id: number): string {
  return apiURL(`/portal/statements/${id}`);
}
