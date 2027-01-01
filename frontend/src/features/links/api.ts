// SPDX-License-Identifier: Apache-2.0
// The calls an invoice's link makes, with what they answer (api/v1/links). The link is the credential: nobody signs in.

import { apiURL, call } from "@/api/http";
import type { Deposit, LateFee, Line, SentAs, Standing, Tax } from "@/features/invoices/api";
import type {
  BilledFrom,
  Given,
  MonthlyAs,
  OneTimeAs,
  QuoteLine,
  Standing as QuoteStanding,
} from "@/features/quotes/api";
import type { CardFee, PayChoice, PayWay, Tried } from "@/features/portal-pay/api";

// Opened is an invoice as its link shows it (openedResponse): what the sheet prints, as it was sent, and where it
// stands on today, the business's day. Its lines name no product. amount_paid is what payments have paid of the total,
// amount_credit what of that the customer's account credit paid, and balance what is left to pay, nothing on a paid or
// void invoice; clearing is what of the balance bank payments
// still clearing bring, which is owed until the bank answers; paid_on is the day it was paid in full, where the
// business is, "" until it is.
export interface Opened {
  number: string;
  status: Exclude<Standing, "draft">;
  today: string;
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
  amount_paid: number;
  amount_credit: number;
  balance: number;
  clearing: number;
  paid_on: string;
  sent_as: SentAs;
  // The late fees standing on it, which total includes, the first added first.
  late_fees: LateFee[];
  // The deposit it takes off, as it bills the rest of a quote, which total is less; null when it takes none.
  deposit: Deposit | null;
}

// Stopped is what a link that has run out says of itself, in its refusal's details (link_expired): which invoice it
// opened, when it stopped, and the address a fresh link would go to, masked, which is "" for a link staff copied and
// sent to nobody, and for one sent to somebody since taken off the customer.
export interface Stopped {
  number: string;
  stopped_at: string;
  sent_to: string;
}

// LinkPaid is a payment towards the invoice a link opens (paidResponse): its number and its receipt's, the day its money
// came in, how, with the card's brand in the provider's word ("visa") and its last four digits, and how much of it went
// to this invoice, in minor units. One from a PayPal account does not name the account, as anybody the link was
// forwarded to reads it.
export interface LinkPaid {
  number: string;
  receipt: string;
  received_on: string;
  method: string;
  card: string;
  last4: string;
  amount: number;
}

// LinkPay is what the page a link opens offers to pay online (payResponse): who takes the money by card and bank
// account, and what their card field opens with ("" for the development stand-in's own); what is owed of the invoice,
// in its currency; the ways it may be paid now, PayPal among them while PayPal takes payments; the card fee and
// PayPal's; the least a part of it may be, 0 when all of it is paid at once; and whether the customer's processing fees
// are waived (fees_off), when the page says nothing of fees, not even that a way has none.
export interface LinkPay {
  provider: string;
  publishable_key: string;
  currency: string;
  owed: number;
  methods: PayWay[];
  card_fee: CardFee;
  paypal_fee: CardFee;
  least: number;
  fees_off: boolean;
}

// Linked is an invoice as its link opens it (linkResponse): as Opened, with the payments towards it whose money came in,
// the first first, and what can be paid of it online, null while nothing can be; and whether it could be paid signed in,
// while Settings › Customer portal keeps links from paying but the portal takes payments (sign_in_to_pay).
export interface Linked extends Opened {
  payments: LinkPaid[];
  pay: LinkPay | null;
  sign_in_to_pay: boolean;
}

// LinkTried is what came of paying by a link (triedResponse): as the portal's Pay page is told, with where the receipt
// of the payment it became was emailed, none until it has one, and the day a bank payment should clear by, as
// YYYY-MM-DD, "" for any other.
export interface LinkTried extends Tried {
  receipt_to: string[];
  clears_on: string;
}

const linkPath = (token: string): string => `/links/${encodeURIComponent(token)}`;

export function getLink(token: string, signal?: AbortSignal): Promise<Linked> {
  return call<Linked>("GET", linkPath(token), undefined, signal);
}

// payByLink pays the invoice a link opens, and nothing else, whatever invoices the choice names. It is refused as the
// portal's payOnline is.
export function payByLink(token: string, choice: PayChoice): Promise<LinkTried> {
  return call<LinkTried>("POST", `${linkPath(token)}/payments`, {
    amount: choice.amount,
    method: choice.method,
    token: choice.token,
  });
}

// askAfterByLink asks again what came of the payment with reference made by a link, as the portal's askAfter does.
export function askAfterByLink(token: string, reference: string): Promise<LinkTried> {
  return call<LinkTried>("POST", `${linkPath(token)}/payments/${encodeURIComponent(reference)}/returns`);
}

// linkReceipt is the address that saves the receipt of the payment numbered number, which paid the invoice a link
// opens, under the receipt's name.
export function linkReceipt(token: string, number: string): string {
  return apiURL(`${linkPath(token)}/receipts/${encodeURIComponent(number)}?download=1`);
}

// linkPDF is the address that saves the PDF of the invoice a link opens, under the PDF's name.
export function linkPDF(token: string): string {
  return apiURL(`${linkPath(token)}/pdf?download=1`);
}

// renewLink emails a fresh link in place of one that has run out, to the address that one was sent to, and answers
// that address, masked.
export function renewLink(token: string): Promise<{ sent_to: string }> {
  return call<{ sent_to: string }>("POST", `${linkPath(token)}/renewals`);
}

// ReceiptLinked is the receipt a receipt's link opens, by its number (receiptLinkResponse). A link to a receipt that
// has run out is refused as an invoice's is, its Stopped naming the receipt.
export interface ReceiptLinked {
  number: string;
}

const receiptPath = (token: string): string => `/receipt-links/${encodeURIComponent(token)}`;

export function getReceiptLink(token: string, signal?: AbortSignal): Promise<ReceiptLinked> {
  return call<ReceiptLinked>("GET", receiptPath(token), undefined, signal);
}

// receiptLinkPDF is the address that shows the PDF of the receipt a link opens, in the browser.
export function receiptLinkPDF(token: string): string {
  return apiURL(`${receiptPath(token)}/pdf`);
}

// QuoteSubscription is the subscription a quote's monthly lines are added to, as its customer reads it
// (sheet.TheirSubscription): by its name, where it stands, what it bills every month, before tax, and the day it
// started or starts; whether the quote's approval made it; and the card, bank account or PayPal account autopay pays it
// with, null unless autopay is on.
export interface QuoteSubscription {
  name: string;
  status: string;
  monthly: number;
  starts_on: string;
  made: boolean;
  method: { method: "card" | "bank_account" | "paypal"; brand: string; bank: string; last4: string } | null;
}

// QuoteAnswer is the customer's answer to a quote (sheet.TheirDecision): approved or declined; who gave it, by the
// name or the address it was given as, with the name typed to sign an approval; where it came from, "link", "portal"
// or "staff" for a yes given to staff, recorded for them, with how it was given; the day it was given, and the moment
// it was kept; and why a decline was, "" when they did not say.
export interface QuoteAnswer {
  answer: "approved" | "declined";
  by: string;
  typed_name: string;
  through: "link" | "portal" | "staff";
  given_as: Given | "";
  given_on: string;
  decided_at: string;
  reason: string;
}

// QuoteInvoice is an invoice a quote's approval made (sheet.TheirInvoice): the part of the quote it bills, its number
// once sent, what it comes to, and the first address it went to, with how many more.
export interface QuoteInvoice {
  part: "deposit" | "one_time";
  number: string;
  total: number;
  to: string;
  others: number;
}

// OpenedQuote is a quote as its link and the portal show it (sheet.TheirQuote), as it was last sent: where it stands
// on today, the business's day; what the sheet prints, the deposit approving it invoices with it (its percent of the
// one-time total and what that comes to, both 0 when it asks for none); and sent_on, the day it was last sent, where
// the business is. Its lines name no product.
//
// What the page needs to answer it beside: the version it was last sent as, which an answer names; what approving it
// does with what it bills once and every month, and the subscription that joins, or once approved the one it joined
// or made; while it waits, the terms approving it agrees to, the name the box to sign it starts with, and the currency
// the customer is billed in now, which must be the quote's. Once answered, the answer, and for an approval the invoices
// it started and the days its parts are billed from.
//
// Opened by a link, it says whether that link may answer it (answers), rather than only open it to read; the portal,
// whose routes are for those who may, leaves it out.
export interface OpenedQuote {
  number: string;
  status: Exclude<QuoteStanding, "draft">;
  today: string;
  title: string;
  issued_on: string;
  valid_until: string;
  currency: string;
  note: string;
  lines: (QuoteLine & { amount: number })[];
  taxes: Tax[];
  subtotal: number;
  tax_total: number;
  total: number;
  monthly_total: number;
  deposit_percent: number;
  deposit: number;
  sent_on: string;
  sent_as: SentAs;
  version: number;
  one_time_as: OneTimeAs;
  monthly_as: MonthlyAs;
  subscription: QuoteSubscription | null;
  terms: string;
  signer: string;
  billed_in: string;
  decision: QuoteAnswer | null;
  started: QuoteInvoice[];
  billed_from: BilledFrom;
  answers?: boolean;
}

// Answer is the customer's answer to a quote, as the page sends it (answerRequest): the version it showed; for an
// approval, the name typed, the box ticked and the terms it showed, word for word; for a decline, why, if they said.
export interface Answer {
  version: number;
  name?: string;
  agreed?: boolean;
  terms?: string;
  reason?: string;
}

const quotePath = (token: string): string => `/quote-links/${encodeURIComponent(token)}`;

export function getQuoteLink(token: string, signal?: AbortSignal): Promise<OpenedQuote> {
  return call<OpenedQuote>("GET", quotePath(token), undefined, signal);
}

// quoteLinkPDF is the address that saves the quote a link opens as its PDF.
export function quoteLinkPDF(token: string): string {
  return apiURL(`${quotePath(token)}/pdf?download=1`);
}

// approveQuoteLink approves the quote a link opens, signed as a says, and answers it as the page then shows it.
export function approveQuoteLink(token: string, a: Answer): Promise<OpenedQuote> {
  return call<OpenedQuote>("POST", `${quotePath(token)}/approve`, a);
}

// declineQuoteLink declines the quote a link opens, with why, if a says, and answers it as the page then shows it.
export function declineQuoteLink(token: string, a: Answer): Promise<OpenedQuote> {
  return call<OpenedQuote>("POST", `${quotePath(token)}/decline`, a);
}

// renewQuoteLink emails a fresh link to the quote to the address a link that has run out was sent to.
export function renewQuoteLink(token: string): Promise<{ sent_to: string }> {
  return call<{ sent_to: string }>("POST", `${quotePath(token)}/renewals`);
}
