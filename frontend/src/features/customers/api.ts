// SPDX-License-Identifier: Apache-2.0
// The calls the customer pages make, with what they answer (api/v1/admin/customers).

import { apiURL, call, upload } from "@/api/http";
import type { LateFeeRule } from "@/features/invoices/api";
import type { OnlineMethod } from "@/features/payments/api";
import type { SavedMethod } from "@/features/portal-pay/api";
import type { Status, Unit } from "@/features/subscriptions/api";
import type { Tax } from "@/features/taxes/api";
import type { BalanceHistory } from "@/stores/portalAccount";
import type { FieldValues } from "@/utils/customFields";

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
  // Where a new quote to them goes, to start with: where their invoices go, with the contact's own address while their
  // Quotes switch in the portal is on, and without it while it is off.
  quotes_to: string[];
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
  // Whether their invoices take late fees, as Settings › Late fees sets them; false once they are left out.
  late_fees: boolean;
  // Whether they pay the processing fees Settings › Payments adds, by card and with PayPal; false once staff waive
  // them.
  fees: boolean;
  // How their contact gets into the portal.
  portal: PortalUse;
  // What they pay today, as their address and Settings › Taxes have it: on a customer read alone, not in a list.
  tax?: Tax;
  // What fixes the currency they are billed in, once anything does: invoices sent them, or failing those a payment
  // they made, whose credit is in it. On a customer read alone, as tax is; left out while nothing does.
  fixed?: "invoices" | "payments";
  // Whether their contact's email is changed only by a role that gives a customer's people a sign-in, as whoever has
  // the address is an account owner: once the contact has signed in, an invoice or a quote has been sent, or a way to
  // pay is saved. On a customer read alone, as tax is.
  contact_held?: boolean;
  // Whether Settings › Late fees adds late fees now, on a customer read alone, as tax is; late_fees is said only while
  // it does.
  adds_fees?: boolean;
  // Whether Settings › Payments adds a processing fee now, by card or with PayPal, on a customer read alone; a waiver
  // (fees) is said only while it does.
  processing_fees?: boolean;
  // What they hold in the business's own fields, by variable, on a customer read alone, as tax is: a field holding
  // nothing is left out.
  fields?: FieldValues;
  // The copy of their certificate kept, on a customer read alone, as tax is; left out while there is none.
  exemption_copy?: CertificateCopy;
}

// CertificateCopy is a file uploaded as a copy of an exempt customer's certificate (copyResponse), a PDF or a picture:
// by the ID the customer is saved naming it by, with the name it was uploaded under, its type and its size in bytes.
// Once kept, staff download it at its fileURL (features/files).
export interface CertificateCopy {
  id: number;
  name: string;
  content_type: string;
  bytes: number;
}

// PortalStanding is how far a customer's contact has come into the portal: they have used it, they were sent a way in
// and have not used it yet, or neither.
export type PortalStanding = "visited" | "invited" | "never";

// PortalUse is how far a customer's people have come into the portal (portalResponse): how far any of them has come,
// since when (the latest visit of any of them, or the latest way in staff sent any; null for never), as the lists show
// and find customers; and the same of the contact alone, which the form says under their name. People is how many
// people the customer has, and signers how many of them can sign in: View as customer is offered only while somebody
// can.
export interface PortalUse {
  standing: PortalStanding;
  at: string | null;
  contact: ContactPortal;
  people: number;
  signers: number;
}

// ContactPortal is how far a customer's contact has come into the portal (contactResponse), since when, and whether they
// have a password beside the emailed links, which always work.
export interface ContactPortal {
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
  // The copy of the certificate, by its ID (uploadExemptionCopy): the one they have, a new one, or 0 for none.
  exemption_copy: number;
  // Left out, a customer's stays as it is, and a new one is reminded.
  reminders?: boolean;
  // Left out, a customer's stays as it is, and a new one takes late fees.
  late_fees?: boolean;
  // Left out, a customer's stays as it is, and a new one pays the processing fees.
  fees?: boolean;
  // Emails a new customer's contact a link to sign in to the portal; a change leaves it out.
  invite?: boolean;
  // What they hold in the business's own fields, by variable: "" or [] empties one, and one left out keeps what it
  // holds.
  fields?: FieldValues;
}

// Owed is what invoices come to in one currency, in its minor units (owedResponse).
export interface Owed {
  currency: string;
  total: number;
}

// Listed is a customer as the list shows them (listedResponse): with what they owe in each currency they owe it in,
// their own first, and how much of that is overdue, each empty when there is none.
export interface Listed extends Customer {
  owed: Owed[];
  overdue: Owed[];
  // The account credit they have, in minor units of their own currency.
  credit: number;
  subscription: ListedSubscription | null;
  autopay: ListedAutopay;
}

// ListedSubscription is the subscription the list shows for a customer (listedSubscriptionResponse): the one billing
// them now, else one paused, else one still to start, else one that ended. Its amount is what each invoice bills before
// tax, in minor units of its currency; the days say when a scheduled one starts, a paused one runs again, a cancelled
// one runs to and an ended one ended, each null when it says nothing; more is how many others of theirs have not ended.
export interface ListedSubscription {
  id: number;
  name: string;
  status: Status;
  currency: string;
  amount: number;
  every_count: number;
  every_unit: Unit;
  on_day: number;
  starts_on: string;
  paused_until: string | null;
  cancelled: { ends_on: string } | null;
  ended_on: string | null;
  more: number;
}

// ListedAutopay is a customer's autopay as the list shows it (listedAutopayResponse): whether it charges (on, paused
// waiting for another method, or off), and the saved card or bank account it charges, null unless it is on, with how
// many months after this one a card runs out in, 0 or 1, while that is soon enough to warn of; and the invoice of
// theirs it is retrying (listedFailingResponse), with how many of its tries the bank declined and the day of the next,
// "" when none is left, null while it retries none.
export interface ListedAutopay {
  status: "on" | "paused" | "off";
  method: (Pick<SavedMethod, "method" | "brand" | "bank" | "last4"> & { expires_in: number | null }) | null;
  failing: { tries: number; next: string } | null;
}

// Counts are how many customers each tab of the list holds, whatever the search: those on the lists, those of them who
// owe, who are late and whose autopay charges, and those archived.
export interface Counts {
  all: number;
  owing: number;
  overdue: number;
  autopay: number;
  archived: number;
}

// CustomerPage is a page of customers (customersResponse), with each tab's count, and what customers owe in each
// currency, the business's first: all, those on the lists, which the title's line says; listed, those the list holds,
// every page of it, which its foot says.
export interface CustomerPage {
  items: Listed[];
  total: number;
  limit: number;
  offset: number;
  counts: Counts;
  owed: { all: Owed[]; listed: Owed[] };
}

// Tab is a tab of the list besides All: those who owe, those overdue, those on autopay, and those archived.
export type Tab = "owing" | "overdue" | "autopay" | "archived";

// AutopayFilter is the Autopay filter's choice: those whose autopay charges, or those whose autopay is off.
export type AutopayFilter = "on" | "off";

// Sort is the order of the list: by name, by what they owe (the most first), or the customers added last first.
export type Sort = "name" | "balance" | "newest";

// Filter is which customers to list: a tab's (status) or those on the lists, words found in the name, the contact or
// the email, how far their contacts have come into the portal, and the order, which is the tab's own when left out (by
// balance on Owing and Overdue, by name on the others). limit and offset are the page.
export interface Filter {
  status?: Tab;
  q?: string;
  portal?: PortalStanding;
  autopay?: AutopayFilter;
  sort?: Sort;
  limit?: number;
  offset?: number;
}

// Choices are what the customer form offers (choicesResponse), as the settings stand: the currencies a customer may be
// billed in (the business's one, or those offered when customers choose), the languages, the terms in days, and the
// places an address may be: the countries, and for the United States and Canada the codes a state or province is kept
// by. currency, language and terms_days are what a new customer starts with. ask_certificate is
// whether an exempt customer needs their certificate's number (Settings › Taxes). reminders are when reminders go, as
// Settings › Late fees sets them: before the due date or not, and the days after it, in order; late_fee is the late
// fee's rule it sets, null while late fees are off. card_fee and paypal_fee are the processing fees Settings › Payments
// adds to a payment by card and with PayPal, each null while it adds none to a way it offers. invite is where "Invite the
// contact to the portal when saved" starts for a new customer (Settings › Customer portal), and saving what the contact
// could save there in each of the currencies, which its help says.
export interface Choices {
  currencies: string[];
  choose: boolean;
  currency: string;
  languages: string[];
  language: string;
  terms: number[];
  terms_days: number;
  countries: string[];
  regions: Record<string, string[]>;
  ask_certificate: boolean;
  reminders: { before: boolean; after: number[] };
  late_fee: LateFeeRule | null;
  card_fee: ProcessingFee | null;
  paypal_fee: ProcessingFee | null;
  invite: boolean;
  saving: Record<string, Saving>;
}

// Saving is what the contact of a customer billed in one currency could save in the portal now (savingResponse): the
// ways, in the order the pages list them, and those of them autopay charges. Whether Settings › Customer portal lets
// them save one, and turn autopay on, is the business's facts' to say.
export interface Saving {
  ways: OnlineMethod[];
  autopay: OnlineMethod[];
}

// ProcessingFee is a processing fee as Settings › Payments sets it (feeResponse): a percent of what is paid, and a fixed
// amount in the minor units of the currency paid in, either of which may be 0.
export interface ProcessingFee {
  percent: number;
  fixed: number;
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

// Listing is what makes a list of customers, whatever its order and page: its tab, its search and its filters.
export type Listing = Pick<Filter, "status" | "q" | "portal" | "autopay">;

// Invitations is what inviting the customers on a list answers (invitationsResponse): how many were invited.
export interface Invitations {
  invited: number;
}

// inviteAll invites to the portal every customer on the list listing makes, as Invite them to the portal does with the
// Portal filter at Never signed in: each one's contact is emailed a link to sign in. count is how many the list showed;
// when it holds another number now, the server refuses (conflict), inviting nobody, and says how many it holds.
export function inviteAll(listing: Listing, count: number): Promise<Invitations> {
  return call<Invitations>("POST", "/admin/customers/invitations", {
    status: listing.status ?? "",
    q: listing.q ?? "",
    portal: listing.portal ?? "",
    autopay: listing.autopay ?? "",
    count,
  });
}

// OpenInvoice is an invoice open, as a customer's page lists it (openResponse): due, or overdue once its due day has
// gone by; what it came to; what is still owed of it once payments have paid some; and what of that bank payments
// still clearing bring.
export interface OpenInvoice {
  number: string;
  title: string;
  status: "due" | "overdue";
  issued_on: string;
  due_on: string;
  currency: string;
  total: number;
  balance: number;
  clearing: number;
}

// Account is where a customer stands (accountResponse). today is the business's day, which says what is late. currency
// is theirs, which the balance is written in when nothing is owed. owed, late and billed (this year) are each in their
// own currency first, and empty when there is none. open is the soonest due first; next_due is "" when none is to come.
// history is the balance over the last year, which the chart draws. subscription is the one the customers list shows for
// them, chosen as the list chooses it, null when they have none, which their form's side card says as the list does.
export interface Account {
  today: string;
  currency: string;
  owed: Owed[];
  late: Owed[];
  billed: Owed[];
  open: OpenInvoice[];
  next_due: string;
  overdue: number;
  history: BalanceHistory;
  subscription: ListedSubscription | null;
}

export function getAccount(slug: string, signal?: AbortSignal): Promise<Account> {
  return call<Account>("GET", `/admin/customers/${encodeURIComponent(slug)}/account`, undefined, signal);
}

// customerStatement is the address of the customer's statement, from the day from ("2026-11-01"), or the start of last
// month, to today, as its PDF, which the browser opens in its own viewer.
export function customerStatement(slug: string, from = ""): string {
  return apiURL(`${path(slug)}/statement${from ? `?from=${encodeURIComponent(from)}` : ""}`);
}

// StatementEmail is the email the customer's statement would be sent with now, as the window it is sent from opens:
// the addresses their invoices go to, its subject and its message as the template writes them, and the days the
// statement covers, from from, until another is chosen, to today.
export interface StatementEmail {
  to: string[];
  subject: string;
  message: string;
  from: string;
  today: string;
}

export function getStatementEmail(slug: string): Promise<StatementEmail> {
  return call<StatementEmail>("GET", `${path(slug)}/statement/outgoing`);
}

// OutgoingStatement is that window as it is sent. A refusal names these fields.
export type OutgoingStatement = Omit<StatementEmail, "today">;

// SentStatement is a statement as it was sent: the ID its PDF is kept under, the addresses it went to, and the first
// and the last day it covers.
export interface SentStatement {
  id: number;
  to: string[];
  from: string;
  until: string;
}

export function sendStatement(slug: string, email: OutgoingStatement): Promise<SentStatement> {
  return call<SentStatement>("POST", `${path(slug)}/statements`, email);
}

// STATEMENTS_AT_ONCE is how many customers the server sends their statements in one request.
export const STATEMENTS_AT_ONCE = 50;

// StatementOffered is a customer who owes, as the window that sends several their statements lists them: what they owe
// and what of it is overdue, in minor units; the addresses their invoices go to, which the statement goes to; and
// whether they are archived, or were sent a statement today, who are passed over.
export interface StatementOffered {
  slug: string;
  name: string;
  total: number;
  overdue: number;
  to: string[];
  archived: boolean;
  sent_today: boolean;
}

// StatementsOffered is what that window opens with: those who owe in currency, the most overdue first, and the days
// their statements would cover, from from, until another is chosen, to today.
export interface StatementsOffered {
  currency: string;
  from: string;
  today: string;
  customers: StatementOffered[];
}

export function getStatementsOffered(currency: string): Promise<StatementsOffered> {
  return call<StatementsOffered>(
    "GET",
    `/admin/customers/statements/outgoing?currency=${encodeURIComponent(currency.toLowerCase())}`,
  );
}

// StatementsSent is what sending several customers their statements came to: how many were sent theirs, and how many
// were passed over, having been sent one today already.
export interface StatementsSent {
  sent: number;
  today: number;
}

// sendStatements emails the customers called slugs their statements, from the day from or the start of last month, in
// as many requests as they take. Trouble stops the rest: asked again, the server passes over those who have theirs.
export async function sendStatements(slugs: string[], from: string): Promise<StatementsSent> {
  const all: StatementsSent = { sent: 0, today: 0 };
  for (let i = 0; i < slugs.length; i += STATEMENTS_AT_ONCE) {
    const customers = slugs.slice(i, i + STATEMENTS_AT_ONCE);
    const r = await call<StatementsSent>("POST", "/admin/customers/statements", { customers, from });
    all.sent += r.sent;
    all.today += r.today;
  }
  return all;
}

// sentStatement is the address of a statement as it was sent to the customer, as its PDF.
export function sentStatement(slug: string, id: number): string {
  return apiURL(`${path(slug)}/statements/${id}`);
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

// uploadExemptionCopy uploads a copy of an exempt customer's certificate, a PDF or a picture, as their form attaches it,
// new or saved: it is kept once the customer is saved naming it. A file the server refuses (too large, neither a PDF
// nor a picture) is refused under the field file.
export function uploadExemptionCopy(file: Blob, name: string): Promise<CertificateCopy> {
  return upload<CertificateCopy>("/admin/customers/exemption-copies", file, name);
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

// View is staff's view of a customer's portal, started (api/v1/admin/customers, viewResponse): when it ends, and the
// ticket the portal opens it with, once, within a minute, where admin has an address of its own. Beside the portal
// there is none (""): the server has set the view's cookie, which the portal reads.
export interface View {
  ends_at: string;
  ticket: string;
}

// viewAsCustomer starts staff's view of the customer's portal, for an hour, as the person with the ID given sees it, or
// as their contact. All the page has to do then is go there (useViewAsCustomer).
export function viewAsCustomer(slug: string, person?: number): Promise<View> {
  return call<View>("POST", `${path(slug)}/views`, person === undefined ? undefined : { person });
}

// MemberRole is what one of a customer's people can do there (services/portal/roles.go): everything, pay its invoices,
// answer its quotes, or only get copies by email, which cannot sign in.
export type MemberRole = "owner" | "pays" | "quotes" | "email";

// Person is one of a customer's people as its People tab lists them (personResponse), by the ID of the person, which
// the tab's actions name: their name, empty for one known only by their address; their address, firm and title there;
// what they can do, whether they are the contact, and whether they can sign in at all; what they get by email; their
// last visit, null for none; and every other customer they sign in for with the same sign-in, by name, with what they
// can do there.
export interface Person {
  id: number;
  name: string;
  email: string;
  firm: string;
  title: string;
  role: MemberRole;
  contact: boolean;
  signs_in: boolean;
  invoices: boolean;
  receipts: boolean;
  quotes: boolean;
  reminders: boolean;
  visited_at: string | null;
  also: { slug: string; name: string; role: MemberRole }[];
}

// PersonForm is a person as Add a person and Edit send them (personRequest): the address is read only when they are
// added.
export interface PersonForm {
  name: string;
  email: string;
  title: string;
  firm: string;
  role: MemberRole;
  invoices: boolean;
  receipts: boolean;
  quotes: boolean;
  reminders: boolean;
}

// getPeople is the customer's people, the contact first, then by name.
export function getPeople(slug: string, signal?: AbortSignal): Promise<{ items: Person[] }> {
  return call<{ items: Person[] }>("GET", `${path(slug)}/people`, undefined, signal);
}

// addPerson adds a person to the customer's people, or the customer to the sign-in of somebody who has one already,
// and invites them when they can sign in.
export function addPerson(slug: string, form: PersonForm): Promise<Person> {
  return call<Person>("POST", `${path(slug)}/people`, form);
}

// changePerson changes what the person with the ID given is at the customer.
export function changePerson(slug: string, id: number, form: PersonForm): Promise<Person> {
  return call<Person>("PUT", personPath(slug, id), form);
}

// removePerson takes the person with the ID given off the customer's people, which signs them out of it.
export function removePerson(slug: string, id: number): Promise<void> {
  return call<void>("DELETE", personPath(slug, id));
}

// sendPersonLink emails the person with the ID given, one who can sign in, a link to sign in to the customer's portal.
export function sendPersonLink(slug: string, id: number): Promise<void> {
  return call<void>("POST", `${personPath(slug, id)}/sign-in-links`);
}

const personPath = (slug: string, id: number): string => `${path(slug)}/people/${encodeURIComponent(String(id))}`;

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
