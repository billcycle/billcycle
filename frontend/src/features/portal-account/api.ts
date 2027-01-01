// SPDX-License-Identifier: Apache-2.0
// Company details in the portal (api/v1/portal/account): the signed-in customer's company, its card saved, the addresses
// their invoices go to, and the language and currency they are written to and billed in. Each call answers with the
// company as it then stands.

import { call } from "@/api/http";
import type { FieldShape, FieldValue, FieldValues } from "@/utils/customFields";

// Account is the customer's company (accountResponse): the Company card, with the country staff set, which the card
// does not change; the contact invoices name under the company; the addresses invoices go to; and what they are written
// to and billed in. languages are those the business offers, theirs among them even when it offers it no longer.
// currencies are those offered, the business's one or those customers choose from (choose), and billed is whether they
// have been sent an invoice, after which the currency stays. fields are the business's own fields on customers that the
// portal shows them, and whose the people at the addresses invoices go to.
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
  languages: string[];
  currency: string;
  currencies: string[];
  choose: boolean;
  billed: boolean;
  updated_at: string;
  fields: AccountField[];
  whose: AccountWhose[];
}

// AccountWhose is the person whose address is one of those invoices go to, by the address (whoseResponse): their name,
// and their title at the customer, "" for none. An address that is nobody's, or that of somebody known only by it, has
// none.
export interface AccountWhose {
  email: string;
  name: string;
  title: string;
}

// AccountField is one of the business's own fields on customers as Company details shows it (fieldResponse): what a
// form needs to ask for it, what the customer holds in it ("" or [] for nothing), and whether they may change it here
// (edits). One they may not is shown as their invoices print it.
export interface AccountField extends FieldShape {
  value: FieldValue;
  edits: boolean;
}

// CompanyCard is the Company card as it is saved: every field, each time (companyRequest), with what it holds in the
// business's own fields the customer may change, by variable, which saveCompany sends beside it.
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

export function saveCompany(card: CompanyCard, fields: FieldValues = {}): Promise<Account> {
  return call<Account>("PUT", "/portal/account/company", { ...card, fields });
}

export function addAddress(email: string): Promise<Account> {
  return call<Account>("POST", "/portal/account/addresses", { email });
}

export function removeAddress(email: string): Promise<Account> {
  return call<Account>("DELETE", `/portal/account/addresses/${encodeURIComponent(email)}`);
}

export function chooseLanguage(language: string): Promise<Account> {
  return call<Account>("PUT", "/portal/account/language", { language });
}

export function chooseCurrency(currency: string): Promise<Account> {
  return call<Account>("PUT", "/portal/account/currency", { currency });
}
