// SPDX-License-Identifier: Apache-2.0
// The calls Invoices makes, with what they answer (api/v1/admin/invoices).

import { apiURL, call } from "@/api/http";
import type { AutopayState, Method } from "@/features/payments/api";
import type { TaxBy } from "@/features/taxes/api";
import type { FieldShape, FieldValues, SentField } from "@/utils/customFields";

// CustomerRef is who an invoice is to, by the slug their page is at (customerResponse).
export interface CustomerRef {
  slug: string;
  name: string;
}

// Standing is where an invoice stands on the business's day: a draft, which has no number yet; due; overdue, which is
// a due invoice past its due day, worked out from the day rather than kept; or void.
export type Standing = "draft" | "due" | "overdue" | "paid" | "void";

// Schedule is a draft's send set for later (scheduleResponse): when it goes, as a moment and as a day and time where
// the business is (2026-12-09T08:00), as it was chosen, which the pages write in the zone they show times in (wallTime);
// who scheduled it, and the addresses its email goes to. One that could not be made says when it was found so, and why,
// in the words the send was refused with; both are empty on one still waiting.
export interface Schedule {
  send_at: string;
  local: string;
  scheduled_by: string;
  to: string[];
  failed_at: string | null;
  problem: string;
}

// Listed is an invoice as the list shows it (listedResponse). number is "" on a draft, which has none until it is
// sent. The days are the business's, as 2026-12-31; the total and the balance, what is left to pay (nothing on a draft,
// a paid or a void invoice), are in minor units of the currency, and so is clearing, what bank payments still clearing
// bring it, which stays in the balance until the bank confirms it. A draft scheduled to be sent has its schedule; null
// on any other. autopay is where autopay is with it, as an invoice's page has it, "" for one it never charged. held_by
// is the number of the quote holding a draft, the deposit it asks for, whose row opens the quote; "" for any other.
export interface Listed {
  id: number;
  number: string;
  status: Standing;
  title: string;
  customer: CustomerRef;
  issued_on: string;
  due_on: string;
  currency: string;
  total: number;
  balance: number;
  clearing: number;
  updated_at: string;
  schedule: Schedule | null;
  autopay: string;
  held_by: string;
}

// Counts are how many invoices each tab holds with the list's period, customer and search, and how many are dated
// this year, whatever the filters.
export interface Counts {
  all: number;
  draft: number;
  due: number;
  overdue: number;
  paid: number;
  void: number;
  this_year: number;
}

// InvoicePage is a page of invoices (invoicesResponse), with the tabs' counts, the customers the Customer filter
// offers (those with invoices), today, the business's day, which each invoice's status was worked out on, and what
// every open invoice comes to, whatever the filters, in each currency, the business's first (empty when nothing is).
export interface InvoicePage {
  items: Listed[];
  total: number;
  limit: number;
  offset: number;
  counts: Counts;
  customers: CustomerRef[];
  today: string;
  outstanding: { currency: string; total: number }[];
}

// The periods a list covers, by the day each invoice is dated, in the order the When filter offers them; this-year is
// the server's when none is given.
export const periods = ["this-year", "last-30-days", "last-quarter", "last-year", "any-time"] as const;
export type When = (typeof periods)[number];

// Made is what made the invoices a list is of: "subscription" for only those subscriptions made. Left out, a list is
// of every invoice.
export type Made = "subscription";

// Filter is which invoices to list: those standing one way (status), one customer's, those something made (made),
// words found in the number, the title or the customer's name (or a total, typed as an amount), and the period. limit
// and offset are the page.
export interface Filter {
  status?: Standing;
  customer?: string;
  made?: Made;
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
  // A subscription's line has its ID, which the editor sends back with it, so that the line keeps what the editor does
  // not show of it (the quote that added it). No other line has one.
  id?: number;
  // A line billing a project's time or milestone has the reference its work shares, which the editor sends back with it
  // so that the work stays on the draft; a line sent without it frees the work. No other line has one.
  time_ref?: string;
}

// Work is the project whose work a draft bills (workResponse): how it is billed and at what rate, and the minutes of its
// time on the draft, with who logged them; 0 and none on a draft of a milestone.
export interface Work {
  id: number;
  name: string;
  billing: "hourly" | "fixed";
  rate: number;
  minutes: number;
  logged_by: string[];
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
  // Whether the invoice is reminded of, once sent; left out, a draft's stays as it is and a new one is.
  reminders?: boolean;
  // Whether autopay charges it once sent, as the customer agreed; left out, a draft's stays as it is and a new one is
  // paid by hand.
  autopay?: boolean;
  // Whether it is sent under the late fee's rule, or left out of late fees; left out, a draft's stays as it is and a
  // new one takes them.
  late_fees?: boolean;
  // The ways to pay it does not take ("card", "paypal", "bank_account", and "by_hand" for a check or a bank transfer),
  // of which one that is offered stays on; left out, a draft's stay as they are and a new one takes every way.
  ways_off?: string[];
  // Whether it may be paid online in parts while Settings › Payments lets customers; left out, a draft's stays as it is
  // and a new one's may.
  parts?: boolean;
  // What it holds in the business's own fields on invoices, by variable; a field left out keeps what it holds, and ""
  // or [] empties it.
  fields?: FieldValues;
}

// Tax is one tax under the subtotal (taxResponse): a state's (region), a town's (region and town), a tax of another
// country (region, the place's code, and name), or one of the business's named rates (name); its rate as a percent, as
// the Taxes page writes it ("6.5"); what it is on; what it comes to; and the number the business collects it under,
// which the sheet prints under the business's address, "" for none.
export interface Tax {
  kind: "state" | "local" | "place" | "rate" | "reverse";
  region: string;
  town: string;
  name: string;
  rate: string;
  base: number;
  amount: number;
  registration: string;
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
  // Each line with what it came to, and the minutes of a project's time it bills, 0 for none.
  lines: (Line & { amount: number; time_ref: string; minutes: number })[];
  taxes: Tax[];
  subtotal: number;
  tax_total: number;
  total: number;
  // The project whose time or milestone it bills; null for none.
  project: Work | null;
  created_by: string;
  created_at: string;
  updated_at: string;
  schedule: Schedule | null;
  // False for a draft left out of reminders, which it stays once sent.
  reminders: boolean;
  // Whether autopay charges it once sent, as ticked; and the subscription whose run made it, null for one made by hand,
  // whose charging itself puts it on autopay too.
  autopay: boolean;
  subscription: number | null;
  // False for a draft left out of late fees, which it is sent without.
  late_fees: boolean;
  // The ways to pay turned off for it (InvoiceForm.ways_off), none to start; and false for one paid online all at once.
  ways_off: string[];
  parts: boolean;
  // The number of the quote holding the draft, the deposit it asks for, which is changed with the quote and opened in
  // its place; "" for a draft no quote holds.
  held_by: string;
  // The deposit it takes off, as it bills the rest of a quote, which total is less; null when it takes none.
  deposit: Deposit | null;
  // What it holds in the business's own fields on invoices, by variable; a field holding nothing is left out.
  fields: FieldValues;
}

// Business is who an invoice is from, as Settings › General has it (businessResponse), how it writes a date in
// English, and where the logo the sheet heads with is served: the business's own, as a document was sent with it or a
// draft would be sent now, or "" for BillCycle's.
export interface Business {
  name: string;
  legal_name: string;
  address: string;
  tax_number: string;
  email: string;
  phone: string;
  website: string;
  date_format: string;
  logo: string;
}

// Choices are what the editor offers and the sheet prints, as the settings stand (choicesResponse): today, the day a
// new invoice is dated, and the time zone it is the day in, which a send scheduled for later is chosen in; the number
// the next invoice sent takes; the currency a draft is in until it has a customer;
// the terms offered, and those a draft starts with before it has a customer; how tax is charged, whether the sheet
// shows each line's rate, and whether one that charges tax is headed Tax invoice; the note on every invoice; who
// invoices are from; how an invoice sent now could be paid online, null while it could not be, in the currency every way
// pays in, the one currency a bank account pays in, which the editor leaves a bank account out for any other, and those
// PayPal is not offered for, which it leaves PayPal out for; and the customers a draft can be to, those on the lists.
export interface Choices {
  today: string;
  time_zone: string;
  next_number: string;
  currency: string;
  terms: number[];
  terms_days: number;
  tax_by: TaxBy;
  show_rates: boolean;
  tax_heading: boolean;
  note: string;
  business: Business;
  paying: SentPaying | null;
  bank_currency: string;
  paypal_refuses: string[];
  // The smallest part of an invoice a customer may pay online, in minor units; 0 while Settings › Payments has part
  // payments off.
  least: number;
  customers: CustomerRef[];
  // The late fee's rule a draft is sent under unless it or its customer is left out, which its terms state; null while
  // late fees are off.
  late_fee: LateFeeRule | null;
}

// LateFeeRule is the late fee's rule (sheet.LateFeeRule): percent of what an invoice owes, to three places, never less
// than smallest, in minor units; the first fee after days after the due date, then one every every days, most at most.
export interface LateFeeRule {
  percent: number;
  smallest: number;
  after: number;
  every: number;
  most: number;
}

// LateFee is a late fee standing on a sent invoice, as its sheet prints it between the taxes and the total (sheet.
// LateFee): fee_no is its place among the invoice's fees, from 1, which staff remove it by; added_on the day it was
// added, as YYYY-MM-DD; amount the fee and tax the tax on it, 0 for none; total what it added to the invoice's total,
// which with prices that include the tax is the fee alone. Amounts are in minor units of the invoice's currency.
export interface LateFee {
  fee_no: number;
  added_on: string;
  amount: number;
  tax: number;
  total: number;
}

// Deposit is the deposit an invoice for the rest of a quote takes off, as its sheet prints it after the taxes (sheet.
// Deposit): what the quote's deposit invoice billed, in minor units of the invoice's currency, which its total is less;
// and that invoice's number, "" until it has one.
export interface Deposit {
  amount: number;
  number: string;
}

// Email is an invoice's email as the send window offers it, and Preview shows it (emailResponse): the addresses it goes
// to, its subject, and its message, paragraphs apart by a blank line; the number the invoice has, or for a draft the one
// sending would give it if nothing else is sent first; and whether it carries the invoice's PDF, as Settings › Invoices
// & quotes says, or as a draft's scheduled send was set.
export interface Email {
  to: string[];
  subject: string;
  message: string;
  number: string;
  attach_pdf: boolean;
  // The ways its button lets the invoice be paid online ("card", "bank_account"), none while it only shows it.
  paying: string[];
  // For a draft, what of the customer's account credit comes off it as it is sent, as things stand, which the email
  // says: in minor units, and 0 for a sent invoice.
  credit: number;
}

// Outgoing is the send window as it is sent (emailRequest), with whether the email carries the invoice's PDF. A draft's
// carries the number its email was written for (draftEmailRequest): once another invoice has taken that, the server
// refuses it as number_changed, naming the number sending gives now.
export interface Outgoing {
  to: string[];
  subject: string;
  message: string;
  attach_pdf: boolean;
  number?: string;
}

// Later is the send window as it schedules a draft to be sent later (scheduleRequest): its email, the number it was
// written for, and when it goes, as a day and time where the business is (2026-12-09T08:00). The number is not
// checked: the draft takes whichever is next when it goes, and the email names that one where it named this.
export interface Later extends Outgoing {
  at: string;
}

// Billed is who a sent invoice was to, as it printed them, by the names the customer form gives them.
export interface Billed {
  name: string;
  contact: string;
  email: string;
  tax_id: string;
  address_line1: string;
  address_line2: string;
  city: string;
  region: string;
  postcode: string;
  country: string;
}

// SentAs is what a sent invoice said beside its lines, kept as it was when it was sent: who it was from, who it was
// to, whether each line showed its rate, whether one that charges tax is headed Tax invoice, the note at its foot, the
// language it was written in, and how it said it could be paid online, null when it could not be when it was sent.
// fields are what it held in the business's own fields on its kind of document, and customer_fields what its customer
// held in theirs that a customer is shown, each in the list's order: staff are sent every one, and the customer's pages
// only those shown in the portal.
export interface SentAs {
  business: Business;
  customer: Billed;
  show_rates: boolean;
  tax_heading: boolean;
  foot_note: string;
  language: string;
  paying: SentPaying | null;
  fields: SentField[];
  customer_fields: SentField[];
}

// SentPaying is how an invoice says it can be paid online, in its note on paying (sheet.Paying): at site, the portal's
// address as a customer types it, by methods ("card", "paypal", then "bank_account"), a card with the fee set when it
// was sent, a percent and a fixed amount in minor units, both 0 for none, and PayPal with its own, likewise; and whether
// it says those ways alone, as checks were turned off for it (online_only).
export interface SentPaying {
  site: string;
  methods: string[];
  fee_percent: number;
  fee_fixed: number;
  paypal_fee_percent: number;
  paypal_fee_fixed: number;
  online_only: boolean;
}

// HistoryEntry is one thing that happened to an invoice (historyResponse): who did it, what, and what the words for
// it need, by the names the action gave them.
export interface HistoryEntry {
  occurred_at: string;
  actor_kind: "staff" | "customer" | "system";
  actor_name: string;
  action: string;
  details: Record<string, unknown>;
}

// Sent is a sent invoice as its page shows it (sentResponse). status is where it stands on today, the business's day.
// customer is who it is to as they are now, for the page to lead to; sent_as is what it said of the business and the
// customer when it was sent, which the sheet prints. Its lines name no product. staff_link is the address staff copy
// to open it without signing in, "" when none still opens it, and linked whether any link to it was ever made, which
// none was for one imported; history is what has happened to it, the latest first.
export interface Sent {
  id: number;
  number: string;
  status: Exclude<Standing, "draft">;
  today: string;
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
  sent_at: string | null;
  sent_by: string;
  voided_at: string | null;
  voided_by: string;
  void_reason: string;
  sent_as: SentAs;
  staff_link: string;
  linked: boolean;
  amount_paid: number;
  // What of amount_paid the customer's account credit paid, which the sheet prints apart as Credit applied.
  amount_credit: number;
  balance: number;
  // What bank payments still clearing bring it, which stays in the balance until the bank confirms it, and is not asked
  // for again meanwhile.
  clearing: number;
  paid_on: string;
  payments: PaidBy[];
  // Every address the customer's invoices go to now, where a payment's receipt is emailed; and every address it goes to
  // but those of the customer's people who turned their reminders off, where a reminder of it is emailed.
  receipt_to: string[];
  reminder_to: string[];
  // The ways Settings › Payments offers a payment towards it to be recorded by hand, and the business's own fields such a
  // payment from its customer must hold, which recording one asks for: each required of it, whatever it depends on.
  hand_methods: Method[];
  payment_fields: FieldShape[];
  history: HistoryEntry[];
  // Where autopay is with it, "" when autopay never charged it, which its Autopay card says more of.
  autopay: AutopayState;
  // The late fees standing on it, which total includes, the first added first.
  late_fees: LateFee[];
  // The ways to pay turned off for it on its draft (InvoiceForm.ways_off), by which staff cannot charge it either.
  ways_off: string[];
  // The deposit it takes off, as it bills the rest of a quote, which total is less; null when it takes none.
  deposit: Deposit | null;
}

// PaidBy is a payment towards an invoice as its Payments card lists it (paidByResponse), the first first: its number
// and status, how it came, the day it came in where the business is and who recorded it, and amount, how much of it
// went to this invoice, in minor units of the invoice's currency. One paid online names the provider it came through
// and its card, by brand and last four digits; fee is the card fee on top of one that paid this invoice alone, and 0
// for one that paid others with it, whose fee was for them all. from_credit marks what of the account credit the
// payment left paid the invoice later, on the day applied_on, as applied_by, by name, applied it; such a share carries
// no fee. autopay marks one autopay charged, on its own, which nobody recorded. credit_note marks a credit note's
// credit, applied as from_credit says, whose number is number; it came in as no payment did, so the rest is empty.
// payer_email is the PayPal account one paid with PayPal came from, which a refund of it goes back to.
export interface PaidBy {
  number: string;
  credit_note: boolean;
  status: string;
  method: string;
  reference: string;
  received_on: string;
  recorded_by: string;
  provider: string;
  card: string;
  last4: string;
  amount: number;
  fee: number;
  from_credit: boolean;
  applied_on: string;
  applied_by: string;
  autopay: boolean;
  payer_email: string;
}

// Voiding is the void window as it is sent (voidRequest): why, kept with the invoice, and its number typed to be sure.
export interface Voiding {
  reason: string;
  confirm: string;
}

const draftPath = (id: number): string => `/admin/invoices/drafts/${id}`;
// A sent invoice's address is its number, which never holds a slash, written so that whatever else it holds is sent as
// it is.
const sentPath = (number: string): string => `/admin/invoices/${encodeURIComponent(number)}`;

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

// addDraftTime puts the time chosen on a project of the draft's customer under its lines, as Time from a project does,
// and answers with the draft as the editor opens it.
export function addDraftTime(
  id: number,
  time: { project: number; entries: number[]; lines: "all" | "task" | "entry" },
): Promise<Draft> {
  return call<Draft>("POST", `/admin/invoices/drafts/${id}/time`, time);
}

export function deleteDraft(id: number): Promise<void> {
  return call<void>("DELETE", draftPath(id));
}

// getDraftEmail is the email sending the draft would send, as its customer's template writes it.
export function getDraftEmail(id: number, signal?: AbortSignal): Promise<Email> {
  return call<Email>("GET", `${draftPath(id)}/email`, undefined, signal);
}

// sendDraft numbers the draft and emails it to each address, and answers the invoice as its page shows it.
export function sendDraft(id: number, email: Outgoing): Promise<Sent> {
  return call<Sent>("POST", `${draftPath(id)}/send`, email);
}

// scheduleDraft sets the draft to be sent later, or sets it again, and answers it with its scheduled send.
export function scheduleDraft(id: number, later: Later): Promise<Draft> {
  return call<Draft>("POST", `${draftPath(id)}/schedule`, later);
}

// unscheduleDraft lets the draft's scheduled send go, called off or let go once it could not be made, and answers the
// draft.
export function unscheduleDraft(id: number): Promise<Draft> {
  return call<Draft>("DELETE", `${draftPath(id)}/schedule`);
}

export function getInvoice(number: string, signal?: AbortSignal): Promise<Sent> {
  return call<Sent>("GET", sentPath(number), undefined, signal);
}

// getInvoiceEmail is the email sending the invoice again would send.
export function getInvoiceEmail(number: string, signal?: AbortSignal): Promise<Email> {
  return call<Email>("GET", `${sentPath(number)}/email`, undefined, signal);
}

// sendAgain emails a sent invoice again, with a fresh link for each address.
export function sendAgain(number: string, email: Outgoing): Promise<Sent> {
  return call<Sent>("POST", `${sentPath(number)}/send`, email);
}

// remind sends an open invoice the reminder that fits the day now, to each address it goes to.
export function remind(number: string): Promise<Sent> {
  return call<Sent>("POST", `${sentPath(number)}/reminders`);
}

// Reminded is what reminding several at once came to (remindedResponse): how many were sent a reminder, and how many
// were passed over, by why: left out of reminders (or their customer archived), reminded already today, or no longer
// open.
export interface Reminded {
  sent: number;
  left_out: number;
  today: number;
  not_open: number;
}

// remindChosen sends each open invoice of those with ids a reminder now, passing over those left out of reminders and
// those reminded today.
export function remindChosen(ids: number[]): Promise<Reminded> {
  return call<Reminded>("POST", "/admin/invoices/reminders", { ids });
}

// remindOverdue sends every overdue invoice a reminder now, as remindChosen does: the Overdue tab's Remind all now.
export function remindOverdue(): Promise<Reminded> {
  return call<Reminded>("POST", "/admin/invoices/overdue/reminders");
}

// makeLink makes staff a fresh link to copy, in place of one that has run out.
export function makeLink(number: string): Promise<Sent> {
  return call<Sent>("POST", `${sentPath(number)}/link`);
}

// invoicePDFs is the address of the PDFs of the sent invoices with numbers, in one zip, which the browser saves.
export function invoicePDFs(numbers: string[]): string {
  return apiURL(`/admin/invoices/pdfs?${numbers.map((n) => `number=${encodeURIComponent(n)}`).join("&")}`);
}

// invoicePDF is the address of a sent invoice's PDF, which the browser opens in its own viewer.
export function invoicePDF(number: string): string {
  return apiURL(`${sentPath(number)}/pdf`);
}

export function voidInvoice(number: string, voiding: Voiding): Promise<Sent> {
  return call<Sent>("PUT", `${sentPath(number)}/void`, voiding);
}

// removeLateFee removes the late fee numbered fee from a sent invoice, and answers with the invoice as its page shows
// it then. Nobody is emailed.
export function removeLateFee(number: string, fee: number): Promise<Sent> {
  return call<Sent>("DELETE", `${sentPath(number)}/late-fees/${fee}`);
}
