// SPDX-License-Identifier: Apache-2.0
// The calls the customer pages make, with what they answer (api/v1/admin/customers).

import { apiURL, call } from "@/api/http";
import type { Tax } from "@/features/taxes/api";

// Customer is a customer as admin shows them (customerResponse). A customer is addressed by its slug, which never
// changes once given.
export interface Customer {
  slug: string;
  name: string;
  contact: string;
  // The contact's address, where sign-in links and notices go.
  email: string;
  // Where invoices go: the email alone, unless others are given.
  send_to: string[];
  phone: string;
  tax_id: string;
  address_line1: string;
  address_line2: string;
  city: string;
  // The state or region; a US state by its postal code, such as ME.
  region: string;
  postcode: string;
  // A two-letter code, such as US, or "" when none was given.
  country: string;
  terms_days: number;
  currency: string;
  language: string;
  // The day they became a customer, such as 2026-12-07, in the business's time zone.
  since: string;
  added_by: string;
  // When they were taken off the lists; null while they are on them.
  archived_at: string | null;
  created_at: string;
  updated_at: string;
  // A customer who pays no tax, with their certificate's number and the last day it holds, such as 2027-06-30, as far
  // as they were given.
  tax_exempt: boolean;
  exemption_certificate: string;
  exemption_expires: string;
  // Whether their invoices are reminded of, on the days Settings › Late fees sets; false once they are left out.
  reminders: boolean;
  // How their contact gets into the portal.
  portal: PortalUse;
  // What they pay today, as their address and Settings › Taxes have it: on a customer read alone, not in a list.
  tax?: Tax;
}

// PortalStanding is how far a customer's contact has come into the portal: they have used it, they were sent a way in
// and have not used it yet, or neither.
export type PortalStanding = "visited" | "invited" | "never";

// PortalUse is how a customer's contact gets into the portal (portalResponse): how far they have come, since when (their
// last visit, or the latest way in staff sent them; null for never), and whether they have a password beside the
// emailed links, which always work.
export interface PortalUse {
  standing: PortalStanding;
  at: string | null;
  password: boolean;
}

// CustomerForm is the customer form as it is sent: every field, each time. Left out, the terms, the currency and the
// language are kept (a new customer takes the business's); anything else left out is emptied.
export interface CustomerForm {
  name: string;
  contact: string;
  email: string;
  send_to: string[];
  phone: string;
  tax_id: string;
  address_line1: string;
  address_line2: string;
  city: string;
  region: string;
  postcode: string;
  country: string;
  terms_days?: number;
  currency?: string;
  language?: string;
  tax_exempt: boolean;
  exemption_certificate: string;
  exemption_expires: string;
  // Left out, a customer's stays as it is, and a new one is reminded.
  reminders?: boolean;
  // Emails a new customer's contact a link to sign in to the portal; a change leaves it out.
  invite?: boolean;
}

// Counts are how many customers each tab of the list holds, whatever the search.
export interface Counts {
  all: number;
  archived: number;
}

// CustomerPage is a page of customers (customersResponse), with each tab's count.
export interface CustomerPage {
  items: Customer[];
  total: number;
  limit: number;
  offset: number;
  counts: Counts;
}

// Sort is the order of the list: by name, or the customers added last first.
export type Sort = "name" | "newest";

// Filter is which customers to list: the archived ones (status) or those on the lists, words found in the name, the
// contact or the email, how far their contacts have come into the portal, and the order. limit and offset are the page.
export interface Filter {
  status?: "archived";
  q?: string;
  portal?: PortalStanding;
  sort?: Sort;
  limit?: number;
  offset?: number;
}

// Choices are what the customer form offers (choicesResponse), as the settings stand: the currencies a customer may be
// billed in (the business's one, or those offered when customers choose), the languages, the terms in days, and the
// places an address may be. currency, language and terms_days are what a new customer starts with. ask_certificate is
// whether an exempt customer needs their certificate's number (Settings › Taxes). reminders are when reminders go, as
// Settings › Late fees sets them: before the due date or not, and the days after it, in order.
export interface Choices {
  currencies: string[];
  choose: boolean;
  currency: string;
  languages: string[];
  language: string;
  terms: number[];
  terms_days: number;
  countries: string[];
  us_regions: string[];
  ask_certificate: boolean;
  reminders: { before: boolean; after: number[] };
}

// Clash is a customer who already has a name or an email typed (clashResponse): the form says so before saving, and a
// save that clashes is refused with the same in its details.
export interface Clash {
  field: "name" | "email";
  slug: string;
  name: string;
  added_by: string;
  added_at: string;
}

// Note is a note staff wrote about a customer (noteResponse), which the customer never sees.
export interface Note {
  id: number;
  author_name: string;
  body: string;
  pinned: boolean;
  created_at: string;
}

// Entry is one thing that happened with a customer (entryResponse): who did it (a member of staff, the customer, or
// BillCycle itself), what, and what the words for it need.
export interface Entry {
  id: number;
  occurred_at: string;
  actor_kind: "staff" | "customer" | "system";
  actor_name: string;
  action: string;
  details: Record<string, unknown>;
}

const path = (slug: string): string => `/admin/customers/${encodeURIComponent(slug)}`;

export function getCustomers(filter: Filter = {}, signal?: AbortSignal): Promise<CustomerPage> {
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(filter)) {
    if (value !== undefined && value !== "") {
      query.set(key, String(value));
    }
  }
  const qs = query.toString();
  return call<CustomerPage>("GET", `/admin/customers${qs ? `?${qs}` : ""}`, undefined, signal);
}

// customerStatement is the address of the customer's statement, from the start of last month, as its PDF, which the
// browser opens in its own viewer.
export function customerStatement(slug: string): string {
  return apiURL(`${path(slug)}/statement`);
}

export function getCustomer(slug: string, signal?: AbortSignal): Promise<Customer> {
  return call<Customer>("GET", path(slug), undefined, signal);
}

export function getChoices(signal?: AbortSignal): Promise<Choices> {
  return call<Choices>("GET", "/admin/customers/choices", undefined, signal);
}

export function addCustomer(form: CustomerForm): Promise<Customer> {
  return call<Customer>("POST", "/admin/customers", form);
}

export function saveCustomer(slug: string, form: CustomerForm): Promise<Customer> {
  return call<Customer>("PUT", path(slug), form);
}

// checkCustomer asks who already has the name or the email; except is the slug of the customer being changed.
export function checkCustomer(
  ask: { name: string; email: string; except?: string },
  signal?: AbortSignal,
): Promise<{ clashes: Clash[] }> {
  return call<{ clashes: Clash[] }>("POST", "/admin/customers/checks", ask, signal);
}

// sendSignInLink emails the customer's contact a link to sign in to the portal, and answers with the customer as it
// then stands.
export function sendSignInLink(slug: string): Promise<Customer> {
  return call<Customer>("POST", `${path(slug)}/sign-in-links`);
}

// viewAsCustomer starts staff's view of the customer's portal, as their contact sees it, for an hour (api/v1/admin/
// customers, viewResponse). The server sets the view's cookie, which the portal reads, as admin and the portal are one
// site: all the page has to do then is go there.
export function viewAsCustomer(slug: string): Promise<{ ends_at: string }> {
  return call<{ ends_at: string }>("POST", `${path(slug)}/views`);
}

export function archiveCustomer(slug: string): Promise<Customer> {
  return call<Customer>("PUT", `${path(slug)}/archive`);
}

export function restoreCustomer(slug: string): Promise<Customer> {
  return call<Customer>("DELETE", `${path(slug)}/archive`);
}

export function getNotes(slug: string, signal?: AbortSignal): Promise<{ items: Note[] }> {
  return call<{ items: Note[] }>("GET", `${path(slug)}/notes`, undefined, signal);
}

export function addNote(slug: string, body: string): Promise<Note> {
  return call<Note>("POST", `${path(slug)}/notes`, { body });
}

export function pinNote(slug: string, id: number, pinned: boolean): Promise<Note> {
  return call<Note>("PATCH", `${path(slug)}/notes/${encodeURIComponent(String(id))}`, { pinned });
}

// getActivity is what happened with the customer, newest first: limit entries, 1 to 100.
export function getActivity(slug: string, limit: number, signal?: AbortSignal): Promise<{ items: Entry[] }> {
  return call<{ items: Entry[] }>("GET", `${path(slug)}/activity?limit=${limit}`, undefined, signal);
}
