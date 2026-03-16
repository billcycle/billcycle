// SPDX-License-Identifier: Apache-2.0
// The calls an invoice's link makes, with what they answer (api/v1/links). The link is the credential: nobody signs in.

import { apiURL, call } from "@/api/http";
import type { Line, SentAs, Standing, Tax } from "@/features/invoices/api";

// Opened is an invoice as its link shows it (openedResponse): what the sheet prints, as it was sent, and where it
// stands on today, the business's day. Its lines name no product. amount_paid is what payments have paid of the total
// and balance what is left to pay, nothing on a paid or void invoice; paid_on is the day it was paid in full, where the
// business is, "" until it is.
export interface Opened {
  number: string;
  status: Exclude<Standing, "draft">;
  today: string;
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
  amount_paid: number;
  balance: number;
  paid_on: string;
  sent_as: SentAs;
}

// Stopped is what a link that has run out says of itself, in its refusal's details (link_expired): which invoice it
// opened, when it stopped, and the address a fresh link would go to, masked, which is "" for a link staff copied and
// sent to nobody.
export interface Stopped {
  number: string;
  stopped_at: string;
  sent_to: string;
}

const linkPath = (token: string): string => `/links/${encodeURIComponent(token)}`;

export function getLink(token: string, signal?: AbortSignal): Promise<Opened> {
  return call<Opened>("GET", linkPath(token), undefined, signal);
}

// linkPDF is the address that saves the PDF of the invoice a link opens, under the PDF's name.
export function linkPDF(token: string): string {
  return apiURL(`${linkPath(token)}/pdf?download=1`);
}

// renewLink emails a fresh link in place of one that has run out, to the address that one was sent to, and answers
// that address, masked.
export function renewLink(token: string): Promise<{ sent_to: string }> {
  return call<{ sent_to: string }>("POST", `${linkPath(token)}/renewals`);
}

// ReceiptLinked is the receipt a receipt's link opens, by its number (receiptLinkResponse). A link to a receipt that
// has run out is refused as an invoice's is, its Stopped naming the receipt.
export interface ReceiptLinked {
  number: string;
}

const receiptPath = (token: string): string => `/receipt-links/${encodeURIComponent(token)}`;

export function getReceiptLink(token: string, signal?: AbortSignal): Promise<ReceiptLinked> {
  return call<ReceiptLinked>("GET", receiptPath(token), undefined, signal);
}

// receiptLinkPDF is the address that shows the PDF of the receipt a link opens, in the browser.
export function receiptLinkPDF(token: string): string {
  return apiURL(`${receiptPath(token)}/pdf`);
}
