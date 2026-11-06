// SPDX-License-Identifier: Apache-2.0
// The calls Quotes makes, with what they answer (api/v1/admin/quotes).

import { apiURL, call, upload } from "@/api/http";
import type {
  Business,
  CustomerRef,
  HistoryEntry,
  Standing as InvoiceStanding,
  Line,
  NoTax,
  SentAs,
  Tax,
} from "@/features/invoices/api";
import type { Charges, Status as SubscriptionStatus } from "@/features/subscriptions/api";
import type { TaxBy } from "@/features/taxes/api";
import type { FieldValues } from "@/utils/customFields";

// Standing is where a quote stands, as the tabs name it: a draft until it is sent; pending while it waits on its
// customer, up to the last day it is valid; approved or declined once they answer; and expired once it has run out
// unanswered, which the server works out as it reads it and never keeps.
export type Standing = "draft" | "pending" | "approved" | "declined" | "expired";

// Listed is a quote as the list shows it (listedResponse): what it comes to once, with tax, and what it bills every
// month, before tax, both in minor units of its currency; and the deposit approving it invoices, as a percent of the
// one-time total, 0 when it asks for none.
export interface Listed {
  number: string;
  status: Standing;
  title: string;
  customer: CustomerRef;
  issued_on: string;
  valid_until: string;
  currency: string;
  total: number;
  monthly_total: number;
  deposit_percent: number;
  // The day it was last sent, where the business is, "" for a draft; and when the customer first opened it since, null
  // until they do.
  sent_on: string;
  viewed_at: string | null;
}

// Counts are how many quotes each tab lists with the same search, customer and period, and how many are dated this
// year, whatever the filters (countsResponse).
export interface Counts {
  all: number;
  draft: number;
  pending: number;
  approved: number;
  declined: number;
  expired: number;
  this_year: number;
}

// Sum is what quotes come to in one currency, in its minor units (sumResponse).
export interface Sum {
  currency: string;
  amount: number;
}

// Figure is how many quotes there are of a kind, and what they come to once and every month, in each currency, the
// business's first (figureResponse).
export interface Figure {
  count: number;
  once: Sum[];
  monthly: Sum[];
}

// Figures are the tiles over the list (figuresResponse): what waits on customers; what was approved this year; how
// many of this year's were decided, approved, declined or run out, which the approval rate is of; and the drafts,
// with the newest of them, null while there is none.
export interface Figures {
  waiting: Figure;
  approved: Figure;
  decided: number;
  drafts: number;
  newest: Listed | null;
}

// QuotePage is a page of the list (quotesResponse), with the tabs' counts, the customers the Customer filter offers,
// the figures, and the business's today, which each quote's standing was worked out on.
export interface QuotePage {
  items: Listed[];
  total: number;
  limit: number;
  offset: number;
  counts: Counts;
  customers: CustomerRef[];
  figures: Figures;
  today: string;
}

// The periods the list covers, by the day each quote is dated, as the When filter offers them; this year until another
// is chosen.
export const periods = ["this-year", "last-90-days", "last-year", "any-time"] as const;
export type When = (typeof periods)[number];

// Filter is what the list is asked for: a tab, a customer's slug, words or an amount, a period, and the page.
export interface Filter {
  status?: Standing;
  customer?: string;
  q?: string;
  when?: When;
  limit?: number;
  offset?: number;
}

// QuoteLine is a line as a quote takes it (lineRequest): an invoice's line, billed once or every month.
export interface QuoteLine extends Line {
  monthly: boolean;
}

// What approving a quote does with what it bills once: sends a deposit invoice for a share of it, invoices all of it,
// leaves it to staff to invoice, or bills it with the first invoice of the subscription its monthly lines start, or the
// next of the one they join.
export type OneTimeAs = "deposit" | "invoice" | "later" | "subscription";
// What approving a quote does with what it bills every month: adds it to a subscription of the customer's, or starts
// one of its own.
export type MonthlyAs = "add" | "own";

// QuoteForm is a quote as the editor sends it (quoteRequest). prepared_by is the member of staff who prepared it, or
// 0 for whoever saves a new one, or whoever prepared one kept. What approving it does: deposit_percent is kept with a
// deposit alone, and subscription, the ID of the one its monthly lines are added to, with "add" alone (0 otherwise).
export interface QuoteForm {
  customer: string;
  send_to: string[];
  title: string;
  issued_on: string;
  valid_until: string;
  note: string;
  prepared_by: number;
  lines: QuoteLine[];
  one_time_as: OneTimeAs;
  deposit_percent: number;
  monthly_as: MonthlyAs;
  subscription: number;
  signed_copy: boolean;
  // What it holds in the business's own fields on quotes, by variable; a field left out keeps what it holds, and ""
  // or [] empties it.
  fields?: FieldValues;
}

// Worked is what a quote's lines come to (workedResponse): each line's amount, in order, a monthly one's for one month;
// the one-time subtotal, its taxes and its total; what is billed every month, before tax; and, with no tax, why not.
export interface Worked {
  lines: number[];
  subtotal: number;
  taxes: Tax[];
  tax_total: number;
  total: number;
  monthly: number;
  none: NoTax;
  by: TaxBy | "";
  including_tax: boolean;
}

// Joins is the subscription a quote's monthly lines are added to (joinsResponse): its ID, and on the quote's page what it
// is called, where it stands, what each invoice it makes bills before tax and its share a month, how autopay pays
// its invoices, null while each is emailed to pay, and the day it started, or starts. The editor has its ID alone.
// Once the quote is approved, it is the subscription the approval added the lines to, or made for them.
export interface Joins {
  id: number;
  name: string;
  status: SubscriptionStatus | "";
  amount: number;
  monthly: number;
  charges: Charges | null;
  starts_on: string;
}

// Given is how a customer gave staff their yes to a quote: by phone, by email, in person or on paper.
export type Given = "phone" | "email" | "in_person" | "paper";

// Decision is a customer's answer to a quote (decisionResponse): "approved" or "declined"; the version they answered;
// who answered, and how it came, "link" or "portal" for an answer given online, "staff" for a yes given to staff, with
// how it was given and the day; when it was recorded, and by whom, for a yes given to staff. staff_link is whether one
// that came by a link came by the one staff copied from the quote's page, rather than by one emailed. One given online
// has the name an approval was signed with (typed_name), the reason a decline gave, and where it came from: the
// address, and the browser, system and kind of device its browser said, each "" when it is not known. proof is the file
// kept as the proof of a yes given to staff, null for none.
export interface Decision {
  answer: "approved" | "declined";
  version: number;
  by: string;
  through: "link" | "portal" | "staff";
  staff_link: boolean;
  given_as: Given | "";
  given_on: string;
  decided_at: string;
  recorded_by: string;
  typed_name: string;
  reason: string;
  ip_address: string;
  browser: string;
  system: string;
  device: "computer" | "phone" | "tablet" | "";
  proof: Proof | null;
}

// Proof is a file uploaded as the proof of a yes given to staff (proofResponse): the email it came in or the page they
// signed, by the ID approving the quote names it by, with the name it was uploaded under, its type and its size in
// bytes. Once kept, staff download it at its fileURL (features/files).
export interface Proof {
  id: number;
  name: string;
  content_type: string;
  bytes: number;
}

// StartedInvoice is an invoice a quote's approval made, as it stands now (startedInvoiceResponse): its ID, and its
// number once sent, "" before; the part of the quote it bills; where it stands, its total and what is left to pay; and
// the days it was issued and is due.
export interface StartedInvoice {
  id: number;
  number: string;
  part: "deposit" | "one_time";
  status: InvoiceStanding;
  total: number;
  balance: number;
  issued_on: string;
  due_on: string;
  // For a draft, whether a send waits for it: one staff drafted, as the rest is, waits for them until they schedule it.
  scheduled: boolean;
}

// Invite is a portal invite sent to a quote's customer since it was approved (inviteResponse): "invited" as the
// customer was added, or a sign-in link, "link_sent"; whom it went to, by name and address, who sent it, and when; and
// whether whoever has that address has signed in to the portal since (active).
export interface Invite {
  kind: "invited" | "link_sent";
  to: string;
  email: string;
  by: string;
  sent_at: string;
  active: boolean;
}

// Started is what a quote's approval started beside the subscription (startedResponse): whether it made the
// subscription rather than adding to one, the invoices it made, and the invites sent since, each the first first; for
// a quote billing its one-time part with the subscription, that part until the run that bills it, null otherwise;
// the days its parts are billed from, which notes beside its lines say; and the later runs its start can move to, the
// next first, while no run has billed what it started (none after that).
export interface Started {
  made: boolean;
  invoices: StartedInvoice[];
  invites: Invite[];
  waiting: Part | null;
  billed_from: BilledFrom;
  moves: string[];
}

// BilledFrom are the days an approved quote's parts are billed from by the subscription it made or grew
// (sheet.BilledFrom): the first run billing its monthly lines, and the run billing its one-time part with them, for a
// quote billing it so; each "" when it has no such part, or the day is not known.
export interface BilledFrom {
  monthly: string;
  once: string;
}

// Part is a quote's one-time part that its subscription bills with a run, while it waits for it (partResponse): the
// day of that run, what the part comes to, and what the run bills besides of the lines billed every month, in minor
// units.
export interface Part {
  on: string;
  amount: number;
  with: number;
}

// Approval is staff's record of a yes a quote's customer gave them (approveRequest): who said it, how, the day, the
// version of the quote the page showed, and the proof uploaded for it (uploadProof) by its ID, 0 for none.
export interface Approval {
  by: string;
  how: Given;
  on: string;
  version: number;
  proof: number;
}

// Person is a member of staff, by their ID and name (personResponse).
export interface Person {
  id: number;
  name: string;
}

// Quote is a quote as kept (quoteResponse), with its lines and what they came to when it was last saved. status is where
// it stands on today, the business's day.
//
// Once sent: version is how many times it was, 0 for a draft; sent_at, sent_by and sent_on are when it was last sent,
// by whom and on what day where the business is; sent_as is what it said then of who it is from and to, which the sheet
// prints, null for a draft; viewed_at and viewed_by are when the customer first opened it since, and who, and
// reminded_at when they were last reminded of it since, each null until then. Its page alone has link, the address
// staff copy to open it as the customer does, and answer it, "" while none does and for a role that may not send
// invoices; and stands, Where it stands, the latest first.
export interface Quote {
  number: string;
  status: Standing;
  today: string;
  customer: CustomerRef;
  send_to: string[];
  title: string;
  issued_on: string;
  valid_until: string;
  currency: string;
  note: string;
  prepared_by: Person;
  lines: (QuoteLine & { amount: number })[];
  taxes: Tax[];
  subtotal: number;
  tax_total: number;
  total: number;
  monthly_total: number;
  // What approving it does, as the editor chose: the deposit it asks for, its percent and what that comes to, both 0
  // without one; and the subscription its monthly lines are added to, null while it starts one of its own.
  one_time_as: OneTimeAs;
  deposit_percent: number;
  deposit: number;
  monthly_as: MonthlyAs;
  subscription: Joins | null;
  // Whether its customer is emailed the signed copy once they approve it online.
  signed_copy: boolean;
  // Once it is approved, its customer's answer, and what the approval started beside the subscription; each null
  // until then, and on any response but its page's.
  decision: Decision | null;
  started: Started | null;
  created_by: string;
  created_at: string;
  updated_at: string;
  version: number;
  sent_at: string | null;
  sent_by: string;
  sent_on: string;
  sent_as: SentAs | null;
  viewed_at: string | null;
  viewed_by: string;
  reminded_at: string | null;
  link: string;
  stands: HistoryEntry[];
  // What it holds now in the business's own fields on quotes, by variable, as the editor changes them; a field holding
  // nothing is left out. What it held when it was last sent is in sent_as.
  fields: FieldValues;
}

// QuoteEmail is the email a quote would be sent with now, as the send window opens it (outgoingResponse): whom it goes
// to, its subject and message as the customer's template writes them, whether it carries the PDF, as Settings ›
// Invoices & quotes says, and the last day Extend and resend offers: today and as many days after as a quote is good
// for.
export interface QuoteEmail {
  to: string[];
  subject: string;
  message: string;
  attach_pdf: boolean;
  valid_until: string;
}

// Sending is the send window as it is sent (emailRequest): the email; for Extend and resend, the new last day; and
// from the editor, the quote as it has it, kept as it is sent.
export interface Sending {
  to: string[];
  subject: string;
  message: string;
  attach_pdf: boolean;
  valid_until?: string;
  quote?: QuoteForm;
}

// Choices are what the editor offers (choicesResponse): the business's today; how many days a new quote is good for;
// the number the next quote saved takes; the business's currency; how tax is worked out, and whether documents show
// each line's rate; who the quote is from; the customers it can be for; and who can prepare one.
export interface Choices {
  today: string;
  days: number;
  next_number: string;
  currency: string;
  tax_by: TaxBy;
  show_rates: boolean;
  business: Business;
  customers: CustomerRef[];
  preparers: Person[];
  // The deposit a new quote asks for, as Settings › Invoicing says, 0 for none.
  deposit: number;
}

// quotePath is a quote's address in the API, by its number.
const quotePath = (number: string): string => `/admin/quotes/${encodeURIComponent(number)}`;

export function getQuotes(filter: Filter = {}, signal?: AbortSignal): Promise<QuotePage> {
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(filter)) {
    if (value !== undefined && value !== "") {
      query.set(key, String(value));
    }
  }
  const qs = query.toString();
  return call<QuotePage>("GET", `/admin/quotes${qs ? `?${qs}` : ""}`, undefined, signal);
}

export function getChoices(signal?: AbortSignal): Promise<Choices> {
  return call<Choices>("GET", "/admin/quotes/choices", undefined, signal);
}

export function workOut(form: QuoteForm, signal?: AbortSignal): Promise<Worked> {
  return call<Worked>("POST", "/admin/quotes/work-out", form, signal);
}

export function createQuote(form: QuoteForm): Promise<Quote> {
  return call<Quote>("POST", "/admin/quotes", form);
}

export function getQuote(number: string, signal?: AbortSignal): Promise<Quote> {
  return call<Quote>("GET", quotePath(number), undefined, signal);
}

export function saveQuote(number: string, form: QuoteForm): Promise<Quote> {
  return call<Quote>("PUT", quotePath(number), form);
}

export function deleteQuote(number: string): Promise<void> {
  return call<void>("DELETE", quotePath(number));
}

// quotePDF is the address of a quote's PDF, which the browser opens in its own viewer.
export function quotePDF(number: string): string {
  return apiURL(`${quotePath(number)}/pdf`);
}

// getOutgoing is the email the quote numbered number would be sent with now, naming title, what the editor says it is
// for, when it is given.
export function getOutgoing(number: string, title?: string): Promise<QuoteEmail> {
  const qs = title === undefined ? "" : `?${new URLSearchParams({ title }).toString()}`;
  return call<QuoteEmail>("GET", `${quotePath(number)}/outgoing${qs}`);
}

// sendQuote sends it, and answers with its page.
export function sendQuote(number: string, email: Sending): Promise<Quote> {
  return call<Quote>("POST", `${quotePath(number)}/send`, email);
}

// remindQuote reminds its customer of it now, and answers with its page.
export function remindQuote(number: string): Promise<Quote> {
  return call<Quote>("POST", `${quotePath(number)}/reminders`);
}

// approveQuote records a yes its customer gave staff, which starts what approving it does, and answers with its page.
export function approveQuote(number: string, approval: Approval): Promise<Quote> {
  return call<Quote>("POST", `${quotePath(number)}/approve`, approval);
}

// uploadProof uploads the proof of a yes a quote's customer gave staff, the email it came in (.eml) or the page they
// signed (a PDF or a picture), before the approval is recorded with it, which keeps it. A file the server refuses (too
// large, not one a proof can be) is refused under the field file; a quote no longer waiting on its customer is a 409.
export function uploadProof(number: string, file: Blob, name: string): Promise<Proof> {
  return upload<Proof>(`${quotePath(number)}/proofs`, file, name);
}

// invoiceRest drafts the invoice for the rest of what an approved quote bills once, less its deposit, or all of it when
// it asked none, and answers with its page as it stands then, the draft among what it started.
export function invoiceRest(number: string): Promise<Quote> {
  return call<Quote>("POST", `${quotePath(number)}/rest`);
}

// moveStart moves the start of what an approved quote started to the later run of its subscription on the day on, one
// of its moves, and answers with its page as it stands then.
export function moveStart(number: string, on: string): Promise<Quote> {
  return call<Quote>("POST", `${quotePath(number)}/start`, { on });
}
