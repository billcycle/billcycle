// SPDX-License-Identifier: Apache-2.0
// The portal's Emails (api/v1/portal/emails): what the signed-in customer's contact gets by email, which they turn on
// and off themselves, and the emails sent to their company that are theirs to read, each of which opens as it landed:
// those about what their role opens in the portal, and those sent to their own address. Each switch answers with the
// page as it then stands.

import { call } from "@/api/http";

// SendingStatus is where a sending stands: waiting to go, taken by the mail server, or not delivered to an address.
export type SendingStatus = "queued" | "sent" | "failed";

// Sending is one email sent to the company (sendingResponse): sent to every address in to at once, as an invoice goes
// to each address its customer's invoices go to, and opening as the first of them got it (id).
export interface Sending {
  id: number;
  template: string;
  subject: string;
  at: string;
  to: string[];
  status: SendingStatus;
}

// PortalEmails is the page (emailsResponse): the contact's address; whether invoices go to it, and whether it is the
// only address they go to, which keeps them coming; whether new quotes, receipts and reminders go to it, each the
// person's own choice; how many days before each autopay charge the account owner is emailed, 0 while they are not, and
// whether they are emailed when a charge fails, as Settings has it; how many minutes a support code works; and the
// last emails sent that they read, the newest first. others are the customer's other people, for an account owner, who
// changes what they get on People, and null for anybody else.
export interface PortalEmails {
  email: string;
  invoices: boolean;
  only: boolean;
  quotes: boolean;
  receipts: boolean;
  reminders: boolean;
  autopay_before: number;
  autopay_failed: boolean;
  code_minutes: number;
  sent: Sending[];
  others: OtherPerson[] | null;
}

// OtherPerson is another of the customer's people as Everyone else lists them (otherResponse): their name, empty for
// one known only by their address, their address, and what they get by email, as People says it.
export interface OtherPerson {
  name: string;
  email: string;
  invoices: boolean;
  receipts: boolean;
  quotes: boolean;
  reminders: boolean;
}

// PortalMessage is an email as it landed (messageResponse): who it was from and to, its subject and when, what it said
// written again, whether a link in it was left out of what was kept (hidden), the invoice it carried while the portal
// shows that invoice, the quote it carried, and the statement, by the ID its PDF is kept under.
export interface PortalMessage {
  id: number;
  template: string;
  subject: string;
  from_name: string;
  from_address: string;
  to_name: string;
  to_address: string;
  sent_at: string | null;
  created_at: string;
  hidden: boolean;
  html: string;
  invoice: { number: string } | null;
  quote: { number: string } | null;
  statement: { id: number } | null;
}

export function getEmails(signal?: AbortSignal): Promise<PortalEmails> {
  return call<PortalEmails>("GET", "/portal/emails", undefined, signal);
}

export function chooseInvoices(on: boolean): Promise<PortalEmails> {
  return call<PortalEmails>("PUT", "/portal/emails/invoices", { on });
}

export function chooseQuotes(on: boolean): Promise<PortalEmails> {
  return call<PortalEmails>("PUT", "/portal/emails/quotes", { on });
}

export function chooseReceipts(on: boolean): Promise<PortalEmails> {
  return call<PortalEmails>("PUT", "/portal/emails/receipts", { on });
}

export function chooseReminders(on: boolean): Promise<PortalEmails> {
  return call<PortalEmails>("PUT", "/portal/emails/reminders", { on });
}

export function getEmail(id: number, signal?: AbortSignal): Promise<PortalMessage> {
  return call<PortalMessage>("GET", `/portal/emails/${id}`, undefined, signal);
}
