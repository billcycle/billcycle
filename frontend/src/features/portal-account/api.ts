// SPDX-License-Identifier: Apache-2.0
// Company details in the portal (api/v1/portal/account): the signed-in customer's company, its card saved, the addresses
// their invoices go to, and the currency they are billed in. Each call answers with the company as it then stands.

import { call } from "@/api/http";

// Account is the customer's company (accountResponse): the Company card, with the country staff set, which the card
// does not change; the contact invoices name under the company; the addresses invoices go to; and what they are written
// to and billed in. currencies are those offered, the business's one or those customers choose from (choose), and
// billed is whether they have been sent an invoice, after which the currency stays.
export interface Account {
  name: string;
  address_line1: string;
  address_line2: string;
  city: string;
  region: string;
  postcode: string;
  country: string;
  tax_id: string;
  phone: string;
  contact: string;
  email: string;
  send_to: string[];
  language: string;
  currency: string;
  currencies: string[];
  choose: boolean;
  billed: boolean;
  updated_at: string;
}

// CompanyCard is the Company card as it is saved: every field, each time (companyRequest).
export interface CompanyCard {
  name: string;
  address_line1: string;
  address_line2: string;
  city: string;
  region: string;
  postcode: string;
  tax_id: string;
  phone: string;
}

export function getAccount(signal?: AbortSignal): Promise<Account> {
  return call<Account>("GET", "/portal/account", undefined, signal);
}

export function saveCompany(card: CompanyCard): Promise<Account> {
  return call<Account>("PUT", "/portal/account/company", card);
}

export function addAddress(email: string): Promise<Account> {
  return call<Account>("POST", "/portal/account/addresses", { email });
}

export function removeAddress(email: string): Promise<Account> {
  return call<Account>("DELETE", `/portal/account/addresses/${encodeURIComponent(email)}`);
}

export function chooseCurrency(currency: string): Promise<Account> {
  return call<Account>("PUT", "/portal/account/currency", { currency });
}
