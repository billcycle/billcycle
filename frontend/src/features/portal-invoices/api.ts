// SPDX-License-Identifier: Apache-2.0
// The calls the portal's invoice pages make, with what they answer (api/v1/portal/invoices and api/v1/portal/statement).
// The invoices to pay come with the overview, which the frame asks for (stores/portalAccount.ts).

import { apiURL, call } from "@/api/http";
import type { Opened } from "@/features/links/api";

// PortalInvoice is one of the customer's invoices as the portal shows it (invoiceResponse): what its link shows, what
// the sheet prints as it was sent and where it stands on today, the business's day, and the day it was sent.
export interface PortalInvoice extends Opened {
  sent_on: string;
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
