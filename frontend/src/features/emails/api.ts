// SPDX-License-Identifier: Apache-2.0
// The calls Emails makes, with what they answer (api/v1/admin/emails).

import { call } from "@/api/http";

// Where an email stands: waiting in the outbox, taken by the mail server, or given up on.
export type EmailStatus = "queued" | "sent" | "failed";

// Customer is who an email is about, by the slug their page is at, as they are now.
export interface Customer {
  slug: string;
  name: string;
}

// Email is one email as Emails lists it (emailResponse).
export interface Email {
  id: number;
  // The kind of email, such as password_reset, and the language it was written in.
  template: string;
  language: string;
  to_name: string;
  to_address: string;
  // The member of staff it was about; null for any other.
  staff_id: number | null;
  subject: string;
  status: EmailStatus;
  attempts: number;
  // When a queued email is tried next; null once it is done with.
  next_attempt_at: string | null;
  // When the link in it runs out, after which it is not sent; null for an email with no such link.
  expires_at: string | null;
  // Why the last try did not send it, or why it failed.
  last_error: string;
  sent_at: string | null;
  // When the notice came that a server further on could not deliver it, for one that failed after it was sent; null for
  // any other.
  bounced_at: string | null;
  created_at: string;
  // Who it is about; null when it is about nobody, as an email to staff is.
  customer: Customer | null;
  // Whether a failed email was dealt with, by sending it again or marking it handled, so that it no longer waits on
  // Failed.
  handled: boolean;
  // Whether it can be sent again: an invoice's email that failed, which nobody has dealt with, whose invoice is not void.
  resendable: boolean;
}

// Counts are how many emails each of Emails' tabs holds, whatever the filters but Sent's period: all counts the emails
// queued since sent_since, or every one without it.
export interface Counts {
  all: number;
  queued: number;
  failed: number;
}

// EmailPage is a page of emails (emailsResponse), with each tab's count and whether the outbox is held for want of a
// mail server, or of an address to send from.
export interface EmailPage {
  items: Email[];
  total: number;
  limit: number;
  offset: number;
  counts: Counts;
  held: boolean;
}

// Try is one try at sending an email, and what the server answered: sent, retry (tried again later) or failed. It is
// also the blind copy of it to staff, which went to the address in reply (copied), or did not, and why (not_copied);
// and what a server further on wrote back of it: that it is late (delayed), or that it came back (bounced), and why.
export interface Try {
  at: string;
  result: "sent" | "retry" | "failed" | "copied" | "not_copied" | "delayed" | "bounced";
  reply: string;
}

// EmailRecord is one email with its delivery record (emailDetailResponse): what it carried, who it was from, and how a
// failure was dealt with.
export interface EmailRecord extends Email {
  // The Message-ID it was sent with, by which the mail server's own log finds it; "" until it is sent.
  message_id: string;
  tries: Try[];
  // The invoice it carried, by its number and its status now; null when it carried none.
  invoice: { number: string; status: string } | null;
  // The credit note it carried, by its number; null when it carried none.
  credit_note: { number: string } | null;
  // The quote it carried, by its number; null when it carried none.
  quote: { number: string } | null;
  // Who it was from when it was last tried; "" until it was.
  from_name: string;
  from_address: string;
  // When a failed email was dealt with, and by whom; resent_as is the email that sent it again, when that is how.
  handled_at: string | null;
  handled_by: string;
  resent_as: number | null;
  // Whether what it said was kept, which See the message shows; false for an email from before it was.
  kept: boolean;
  // Whether the address it went to is one the customer's invoices go to, which Resend offers to put another in place of.
  billing: boolean;
}

// Filter is which emails to list: a status (left out for every one), the kinds (templates; none for every kind), words
// found in the subject, the address or the name, and the earliest an email was queued (an ISO time). limit and offset
// are the page. sent_since is the earliest an email Sent's count counts was queued (an ISO time), whichever tab is read.
export interface Filter {
  status?: EmailStatus;
  templates?: string[];
  q?: string;
  since?: string;
  sent_since?: string;
  limit?: number;
  offset?: number;
}

export function getEmails(filter: Filter = {}, signal?: AbortSignal): Promise<EmailPage> {
  const query = new URLSearchParams();
  const { templates, ...rest } = filter;
  for (const [key, value] of Object.entries(rest)) {
    if (value !== undefined && value !== "") {
      query.set(key, String(value));
    }
  }
  // Each kind is given once, as the API takes several: the reminders are two.
  for (const template of templates ?? []) {
    query.append("template", template);
  }
  const qs = query.toString();
  return call<EmailPage>("GET", `/admin/emails${qs ? `?${qs}` : ""}`, undefined, signal);
}

export function getEmail(id: number, signal?: AbortSignal): Promise<EmailRecord> {
  return call<EmailRecord>("GET", `/admin/emails/${encodeURIComponent(String(id))}`, undefined, signal);
}

// Message is an email as See the message shows it (messageResponse): who it was from and to, its subject and when, over
// what it said, written again with each link leading nowhere. An email not tried yet is from whoever email leaves from
// now. sent_at is null for an email that was not sent, which is dated by when it was queued.
export interface Message {
  id: number;
  template: string;
  status: EmailStatus;
  subject: string;
  from_name: string;
  from_address: string;
  to_name: string;
  to_address: string;
  sent_at: string | null;
  created_at: string;
  invoice: { number: string; status: string } | null;
  credit_note: { number: string } | null;
  quote: { number: string } | null;
  // The statement it carried, by its ID and its customer's slug, which its PDF is at; null when it carried none.
  statement: { id: number; customer: string } | null;
  // Whether a link in it was not kept, so that its button leads nowhere here.
  hidden: boolean;
  html: string;
}

export function getMessage(id: number, signal?: AbortSignal): Promise<Message> {
  return call<Message>("GET", `/admin/emails/${encodeURIComponent(String(id))}/message`, undefined, signal);
}

// markHandled marks a failed email dealt with some other way than sending it again, and answers with its record.
export function markHandled(id: number): Promise<EmailRecord> {
  return call<EmailRecord>("PUT", `/admin/emails/${encodeURIComponent(String(id))}/handled`);
}

// resend sends the invoice a failed email carried again, to the address given, which also goes in place of the failed
// one among those the customer's invoices go to when billing is set. It answers with the failed email's record, which
// names the email that sent it again.
export function resend(id: number, to: string, billing: boolean): Promise<EmailRecord> {
  return call<EmailRecord>("POST", `/admin/emails/${encodeURIComponent(String(id))}/resend`, { to, billing });
}

// ComingUp is something BillCycle will send in the next 14 days, as things stand (comingUpResponse): what it is, when
// it goes, as a moment and as a day and time where the business is (2026-12-09T08:00), how many emails it sends, and
// the rest as its kind has it: a scheduled invoice (ComingInvoice), a day's reminders of one step (ComingReminders), a
// day's runs of the subscriptions that email their invoices (ComingRuns), the reminder of a quote in its last week
// (ComingQuote), a try autopay will make (ComingTry), or a day's emails before autopay's charges (ComingBefore).
export type ComingUp = ComingInvoice | ComingReminders | ComingRuns | ComingQuote | ComingTry | ComingBefore;

interface Coming {
  send_at: string;
  local: string;
  emails: number;
}

// ComingInvoice is a draft scheduled to be sent: the draft, who it is to, what it is for and what it comes to, in minor
// units of its currency.
export interface ComingInvoice extends Coming {
  kind: "invoice";
  customer: { slug: string; name: string };
  draft_id: number;
  title: string;
  total: number;
  currency: string;
}

// ComingReminders are a day's reminders of one step, before the due date (reminder) or after it (overdue): the day the
// invoices are due, which they share, how many there are, and, when there is one, its number and its customer (for
// several, an empty number and no customer).
export interface ComingReminders extends Coming {
  kind: "reminder" | "overdue";
  customer: { slug: string; name: string } | null;
  due_on: string;
  invoices: number;
  number: string;
}

// ComingRuns are a day's runs of subscriptions, each making an invoice emailed as it is made: how many invoices, of how
// many subscriptions, how many of those invoices autopay charges that day, each sending its receipt, and the first,
// which the row opens, with the day it is for and what its invoice will come to, in minor units of its currency; and,
// when there is one run, its customer (for several, no customer).
export interface ComingRuns extends Coming {
  kind: "runs";
  customer: { slug: string; name: string } | null;
  runs: number;
  subscriptions: number;
  autopay: number;
  run: { subscription: { id: number; name: string }; on: string; total: number; currency: string };
}

// ComingTry is a try autopay will make: whose it is, and the invoice it charges, by its number, or for the invoice a run
// to come will issue, which has no number yet ("" and null), the subscription and the day of the run, as YYYY-MM-DD;
// whether it charges a bank account, whose email says that the payment started rather than being its receipt; whether
// it emails when it goes through; and whether the customer is emailed when it is declined.
export interface ComingTry extends Coming {
  kind: "autopay_try";
  customer: { slug: string; name: string };
  try: {
    number: string;
    subscription: { id: number; name: string } | null;
    run_on: string;
    bank: boolean;
    receipt: boolean;
    notice: boolean;
  };
}

// ComingBefore are a day's emails before autopay's charges, one for each charge: the day of the charges, as YYYY-MM-DD,
// and the customers they go to, by name, each once; and, when there is one, the customer (for several, no customer).
export interface ComingBefore extends Coming {
  kind: "autopay_before";
  customer: { slug: string; name: string } | null;
  before: { on: string; customers: string[] };
}

// ComingQuote is the reminder of a quote in its last week, emailed to every address the quote was sent to: its customer,
// and the quote, by its number, what it is for and the last day it can be approved, as YYYY-MM-DD.
export interface ComingQuote extends Coming {
  kind: "quote_reminder";
  customer: { slug: string; name: string };
  quote: { number: string; title: string; valid_until: string };
}

export function getComingUp(signal?: AbortSignal): Promise<{ items: ComingUp[] }> {
  return call<{ items: ComingUp[] }>("GET", "/admin/emails/coming-up", undefined, signal);
}

// ComingMessage is an email not sent yet, as it will be sent (comingMessageResponse), for See the message to show as it
// shows one that was: who it will be from and to, the first of the addresses it goes to and how many there are in all,
// each sent the same but for its link; its subject; when it goes, as a moment and as a day and time where the business
// is; what it is about; and what it says, with each link that is made only when it goes leading nowhere. A reminder is
// about an invoice, a scheduled invoice about the draft it sends, and a subscription's run about its subscription, each
// of the last two with the number its invoice would be given if it went now, which the email names; a quote's reminder
// is about its quote; each leaves the others null.
export interface ComingMessage {
  template: string;
  subject: string;
  from_name: string;
  from_address: string;
  to_name: string;
  to_address: string;
  addresses: number;
  send_at: string;
  local: string;
  invoice: { number: string; status: string } | null;
  draft: { id: number; number: string } | null;
  run: { id: number; name: string; number: string } | null;
  quote: { number: string } | null;
  html: string;
}

// getComingReminder is the reminder Coming up lists for the invoice numbered number on day, a date where the business
// is ("2026-12-11"), written as it will be sent with today's figures.
export function getComingReminder(number: string, day: string, signal?: AbortSignal): Promise<ComingMessage> {
  return call<ComingMessage>(
    "GET",
    `/admin/emails/coming-up/reminders/${encodeURIComponent(number)}/${encodeURIComponent(day)}`,
    undefined,
    signal,
  );
}

// getComingInvoice is the email the scheduled send of the draft with id will make, written as the send would write it
// now: numbered as the draft would be, with today's totals.
export function getComingInvoice(id: number, signal?: AbortSignal): Promise<ComingMessage> {
  return call<ComingMessage>(
    "GET",
    `/admin/emails/coming-up/invoices/${encodeURIComponent(String(id))}`,
    undefined,
    signal,
  );
}

// getComingRun is the email the run on day, a date where the business is ("2026-12-15"), of the subscription with id
// will send, written as the run would write it now: its invoice as it would be made that day, numbered as it would be.
export function getComingRun(id: number, day: string, signal?: AbortSignal): Promise<ComingMessage> {
  return call<ComingMessage>(
    "GET",
    `/admin/emails/coming-up/runs/${encodeURIComponent(String(id))}/${encodeURIComponent(day)}`,
    undefined,
    signal,
  );
}

// getComingQuote is the reminder Coming up lists for the quote numbered number, written as it will be sent.
export function getComingQuote(number: string, signal?: AbortSignal): Promise<ComingMessage> {
  return call<ComingMessage>("GET", `/admin/emails/coming-up/quotes/${encodeURIComponent(number)}`, undefined, signal);
}
