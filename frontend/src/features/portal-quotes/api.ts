// SPDX-License-Identifier: Apache-2.0
// The calls the portal's quote pages make, with what they answer (api/v1/portal/quotes). How many quotes wait for the
// customer, which the side nav counts, is asked by the frame (stores/portalQuotes.ts).

import { apiURL, call } from "@/api/http";
import type { Answer, OpenedQuote } from "@/features/links/api";
import type { Standing } from "@/features/quotes/api";

// PortalQuote is a quote as Quotes lists it (listedResponse): where it stands today; what it is for; the day it was
// last sent and the last day it can be approved, as YYYY-MM-DD; what it comes to once, with tax, and every month,
// before tax, in minor units of its currency; and the deposit approving it invoices, its percent and what that comes
// to, both 0 when it asks for none.
export interface PortalQuote {
  number: string;
  status: Exclude<Standing, "draft">;
  title: string;
  sent_on: string;
  valid_until: string;
  currency: string;
  total: number;
  monthly_total: number;
  deposit_percent: number;
  deposit: number;
}

// PortalQuotes is Quotes (quotesResponse): the quotes waiting for the customer, the soonest to run out first, and the
// earlier ones, the last sent first, on today, the business's day; and who at the customer can approve a quote, by
// name, or by address for one with none of their own, the contact first.
export interface PortalQuotes {
  waiting: PortalQuote[];
  earlier: PortalQuote[];
  today: string;
  approvers: string[];
}

const quotePath = (number: string): string => `/portal/quotes/${encodeURIComponent(number)}`;

export function getQuotes(signal?: AbortSignal): Promise<PortalQuotes> {
  return call<PortalQuotes>("GET", "/portal/quotes", undefined, signal);
}

// getQuote is one of the customer's quotes as it was last sent, as its link opens it.
export function getQuote(number: string, signal?: AbortSignal): Promise<OpenedQuote> {
  return call<OpenedQuote>("GET", quotePath(number), undefined, signal);
}

// approveQuote approves one of the customer's quotes, signed as a says, as the person signed in, and answers it as the
// page then shows it.
export function approveQuote(number: string, a: Answer): Promise<OpenedQuote> {
  return call<OpenedQuote>("POST", `${quotePath(number)}/approve`, a);
}

// declineQuote declines one of the customer's quotes, with why, if a says, and answers it as the page then shows it.
export function declineQuote(number: string, a: Answer): Promise<OpenedQuote> {
  return call<OpenedQuote>("POST", `${quotePath(number)}/decline`, a);
}

// quotePDF is the address that saves a quote's PDF, under the PDF's name.
export function quotePDF(number: string): string {
  return apiURL(`${quotePath(number)}/pdf?download=1`);
}

// quotePDFShown is the address of a quote's PDF that the browser opens in its own viewer, as the file an email carried.
export function quotePDFShown(number: string): string {
  return apiURL(`${quotePath(number)}/pdf`);
}
