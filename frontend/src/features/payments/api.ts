// SPDX-License-Identifier: Apache-2.0
// The calls Payments makes, with what they answer (api/v1/admin/payments).

import { apiURL, call } from "@/api/http";
import type { EventStatus } from "@/features/payment-events/api";
import type { Agreement, AutopayStatus, ChargeOn, LeftOut } from "@/features/portal-autopay/api";
import type { CardFee, PayWay, SavedMethod } from "@/features/portal-pay/api";
import type { FieldShape, FieldValues, SentField } from "@/utils/customFields";

// CustomerRef is who a payment came from, by the slug their page is at (customerResponse).
export interface CustomerRef {
  slug: string;
  name: string;
}

// The ways a payment recorded by hand comes, in the order recording offers them (models.MethodsByHand): a check, a bank
// transfer, cash, or some other way, which the reference then says.
export const methods = ["check", "transfer", "cash", "other"] as const;
export type Method = (typeof methods)[number];

// The ways a payment made online comes (models.MethodCard, models.MethodBankAccount, models.MethodPayPal).
export type OnlineMethod = "card" | "bank_account" | "paypal";

// The ways the list can be narrowed to, in the order its Method filter offers them, as drawn: those online, then those
// recorded by hand.
export const listedMethods = ["card", "bank_account", "paypal", ...methods] as const;
export type ListedMethod = (typeof listedMethods)[number];

// PaymentStatus is where a payment stands (models.Payment*): one recorded by hand has succeeded; the rest come with
// payments through a provider and refunds, and disputed with the card holder's bank asking for the money back.
export type PaymentStatus = "pending" | "succeeded" | "failed" | "refunded" | "part_refunded" | "disputed";

// Listed is a payment as the list shows it (listedResponse): its number, its receipt's, which shares it, and its status,
// who it came from, the day it came in (the business's, as 2026-12-31), how it came and what staff wrote with it, who
// recorded it, and what it paid towards invoices and the processing fee on top, in minor units of its currency. One
// paid online names the payment provider it came through, and its card by brand ("visa") or its bank by name ("TEST
// BANK"), with the last four digits ("4242"); all are "" for one recorded by hand.
//
// A bank payment came in the day it started. While it clears, clears_on is the day it should clear about; one the bank
// returned has failed, and failure is why, in the bank's words as the payment provider gave them. Both are "" for every
// other payment. autopay is whether autopay charged it, by itself or when staff tried it now.
export interface Listed {
  number: string;
  receipt: string;
  status: PaymentStatus;
  customer: CustomerRef;
  received_on: string;
  method: Method | OnlineMethod;
  reference: string;
  recorded_by: string;
  provider: string;
  card: string;
  bank: string;
  last4: string;
  currency: string;
  amount: number;
  fee: number;
  clears_on: string;
  failure: string;
  autopay: boolean;
}

// Sum is what payments come to in one currency, in its minor units.
export interface Sum {
  currency: string;
  amount: number;
}

// MethodSums is what payments made with one method came to, in each currency (methodSumsResponse); ProviderSums what
// one payment provider kept, by its name, in each currency (providerSumsResponse).
export interface MethodSums {
  method: "card" | "paypal";
  sums: Sum[];
}
export interface ProviderSums {
  provider: string;
  sums: Sum[];
}

// PaymentPage is a page of payments (paymentsResponse), with what the page says above them whatever its filters but
// whose payments they are: how many came in this year and what they brought in (paid), what came in over the last 30
// days and in how many payments, and what the bank payments still clearing are for and how many there are, each sum in
// every currency, the customer's or the business's first. A bank payment's money counts on the day it cleared.
//
// fees are the processing fees customers paid on top this year, and fees_by what they paid on cards and on PayPal, in
// that order; kept is what the payment providers kept of this year's payments, in the currency each kept it in, which
// is never converted, and kept_by what each provider kept, this server's first, there even at nothing. providers are
// this server's payment providers, the card provider's first, which the Provider filter offers.
export interface PaymentPage {
  items: Listed[];
  total: number;
  limit: number;
  offset: number;
  this_year: number;
  // How many of this year's payments autopay made, and how many staff recorded by hand.
  this_year_autopay: number;
  this_year_by_hand: number;
  paid: Sum[];
  fees: Sum[];
  fees_by: MethodSums[];
  kept: Sum[];
  kept_by: ProviderSums[];
  providers: string[];
  collected: Sum[];
  collected_count: number;
  clearing: Sum[];
  clearing_count: number;
  // How many refunds there have been of the payments, ever, which the Refunds tab counts.
  refunds: number;
  // How many of autopay's tries the bank declined, ever, which the Failed tab counts.
  failed: number;
}

// ListedRefund is a refund as Payments' Refunds tab lists it (listedRefundResponse): the number of the payment it was
// of, and of the credit note whose credit it was, for a credit note's ("" for any other), whose it was, how that payment
// came, which is where the money went back (for one paid online, through the provider it names, to its card or bank
// account by the card's brand or the bank's name and the last four digits, or to PayPal; "" for one recorded by hand),
// how much went back in the payment's currency, why, with what staff wrote (for a credit note's, why the credit note
// was given, and the reason credit_note), the day it went back (the business's, as 2026-12-31) and who gave it back.
export interface ListedRefund {
  payment: string;
  credit_note: string;
  customer: CustomerRef;
  method: string;
  reference: string;
  provider: string;
  card: string;
  bank: string;
  last4: string;
  currency: string;
  amount: number;
  reason: RefundReason | UnofferedReason;
  note: string;
  refunded_on: string;
  refunded_by: string;
}

// ToGiveBack is money marked to give back as Payments' Refunds tab lists it until a refund takes it (giveBackResponse):
// the number of the payment it is part of, whose it is, the day that payment came in and how, who recorded it, by
// name, and how much is to give back, in minor units of its currency.
export interface ToGiveBack {
  payment: string;
  customer: CustomerRef;
  received_on: string;
  method: Method;
  reference: string;
  recorded_by: string;
  currency: string;
  amount: number;
}

// RefundPage is a page of refunds, the latest given back first (refundsResponse), with what this year's came to in
// each currency, the business's first, which is there even at nothing; and every payment with money marked to give
// back, the one waiting longest first, with what that comes to in each currency, the business's first.
export interface RefundPage {
  items: ListedRefund[];
  total: number;
  limit: number;
  offset: number;
  this_year: Sum[];
  to_give_back: ToGiveBack[];
  give_back: Sum[];
}

// The periods the list covers, by the day each payment came in, in the order the When filter offers them; this-year is
// the server's when none is given.
export const periods = ["this-year", "last-30-days", "last-quarter", "any-time"] as const;
export type When = (typeof periods)[number];

// byHand is the provider the list is narrowed to for the payments staff recorded, which came through none
// (payments.ByHand).
export const byHand = "by-hand";

// Filter is which payments to list: the bank payments still clearing (show "pending"), however long ago each started,
// or every payment; words found in the number, the reference, Stripe's or PayPal's IDs for a payment online or the
// customer's name (or an amount, typed as one), one way they came, the payment provider they came through (byHand for
// those recorded by hand), the period, and the slug of the customer whose they are, as their page lists them. limit
// and offset are the page.
export interface Filter {
  show?: "pending";
  q?: string;
  method?: ListedMethod;
  provider?: string;
  when?: When;
  customer?: string;
  limit?: number;
  offset?: number;
}

// Paid is how much of a payment went to one invoice, and what the invoice was for (paidResponse): as the payment came
// in, or, from the account credit it left (from_credit), on the day applied_on, as applied_by, by name, applied it.
// run_sent is when the subscription's run that made the invoice sent it, which the payment's trail starts with; null
// for an invoice no run sent: one made otherwise, or a run's draft staff sent.
export interface Paid {
  number: string;
  title: string;
  amount: number;
  from_credit: boolean;
  applied_on: string;
  applied_by: string;
  run_sent: string | null;
}

// TrailEntry is one thing that happened to a payment (trailResponse): who did what, and when, with what the words for
// it need, by the names the action gave them.
export interface TrailEntry {
  occurred_at: string;
  actor_kind: "staff" | "customer" | "system";
  actor_name: string;
  action: string;
  details: Record<string, unknown>;
}

// ReceiptEmail is one email that carried a payment's receipt (receiptEmailResponse): the address, whether it has gone
// and when, and why it failed, for a failure nobody has dealt with ("" otherwise). id is the email's, which Emails
// opens it by.
export interface ReceiptEmail {
  id: number;
  to: string;
  status: "queued" | "sent" | "failed";
  sent_at: string | null;
  error: string;
}

// BankEmail is one email that told the customer of a bank payment (bankEmailResponse), as its trail says it: that it
// started, or that the bank returned it, by its template; who it went to, by name and address; and whether it has gone,
// and when.
export interface BankEmail {
  template: "bank_started" | "bank_returned";
  name: string;
  to: string;
  status: "queued" | "sent" | "failed";
  sent_at: string | null;
}

// ProviderEvent is one event the payment provider sent about a payment (providerEventResponse), as its trail says it:
// the provider's ID for it, which Payment events opens it by, the provider, the event's name there, where it stands,
// whether staff marked it handled, and when BillCycle took it in.
export interface ProviderEvent {
  event: string;
  provider: string;
  type: string;
  status: EventStatus;
  handled: boolean;
  received_at: string;
}

// Why money goes back, in the order the refund window offers them (models.RefundReasons): the invoice was a mistake,
// the work was not done, the customer asked, or something else, which the note then says.
export const refundReasons = ["billed_by_mistake", "not_delivered", "customer_asked", "other"] as const;
export type RefundReason = (typeof refundReasons)[number];

// Why money went back that nobody gave back in BillCycle and the words still name: the payment's dispute was lost, and
// the provider took the money back for the card holder (models.RefundDisputeLost).
export const disputeLost = "dispute_lost";
// Why money went back that nobody gave back in the refund window, which the words still name: it was given back at the
// payment provider, in its own dashboard (models.RefundAtProvider), it was a credit note's credit
// (models.RefundCreditNote), or the payment's dispute was lost (disputeLost). None is ever offered.
export const unofferedReasons = ["at_provider", "credit_note", disputeLost] as const;
export type UnofferedReason = (typeof unofferedReasons)[number];
// The reasons a refund is said with, offered or not.
export const saidReasons: readonly string[] = [...refundReasons, ...unofferedReasons];

// Refund is money given back from a payment (refundResponse): how much, in minor units of the payment's currency, and
// how much of that was the card fee, why, with what staff wrote, the day it went back (the business's, as 2026-12-31)
// and who gave it, and how much came off each invoice, in the order it came off them. The money a lost dispute took
// that came back, once the card holder's bank decided for the business after all, says the day it came back
// (reversed_on, "" for every other refund): it is the payment's again, and came off no invoice.
export interface Refund {
  amount: number;
  fee: number;
  reason: RefundReason | UnofferedReason;
  note: string;
  refunded_on: string;
  refunded_by: string;
  invoices: Paid[];
  reversed_on: string;
}

// Payment is a payment as its page shows it (paymentResponse): as the list has it, with when it was recorded, what it
// paid, what went back of it, the first first, and how much more can (refundable, the card fee counted in, and
// refundable_fee how much of that is the fee; nothing for a payment none of whose money can go back), its trail, the
// latest first, and the emails that carried its receipt, the first first. One paid online has the provider's own ID for
// it, and its ID for what moved the money (provider_charge: PayPal's capture, which the page shows in its place, or
// Stripe's charge; "" before anything moved), the PayPal account it was paid from ("" for any other way), and the terms
// of the fee it was charged, as they were then: a percent, and a fixed part in minor units; what the provider said of
// it, the latest first, which its trail joins in; and its own page at the provider, where a dispute is answered, while
// the server takes payments through that provider ("" otherwise). A bank payment that cleared has
// the day it did (the business's, as 2026-12-31; "" for every other payment), and contact is who staff deal with at the
// customer, by name, whom the page names as the one told if the bank returns a payment still clearing. bank_emails are
// the emails that told the customer a bank payment started and that the bank returned it, the first first. One paid
// from the PayPal account autopay charges has the agreement autopay charges it under (autopay_since), which says since
// when it is saved for autopay and who agreed; null for any other payment. One paid with a card has the card as the
// customer has it saved now (saved), whose expiry the page says under it; null for any other way, and for a card they
// have not saved.
//
// provider_fee is what the payment provider kept of it as its own fee, in minor units of provider_fee_currency, which
// may not be the payment's: null for one recorded by hand, and until the provider says. dispute_fee is what it kept
// besides for the payment's disputes, as their movements of money say now, in minor units of dispute_fee_currency,
// which may not be the payment's either: null for a payment never disputed at a cost. fields are the business's own
// fields on payments, every one in its order, with what it holds in each ("" or [] for nothing), as staff see them all.
export interface Payment extends Listed {
  provider_payment: string;
  provider_charge: string;
  payer_email: string;
  provider_fee: number | null;
  provider_fee_currency: string;
  dispute_fee: number | null;
  dispute_fee_currency: string;
  fee_percent: number;
  fee_fixed: number;
  created_at: string;
  paid: Paid[];
  // What of it went to no invoice, kept as the customer's account credit once it is in hand; what of it is marked to give
  // back, which no refund has taken yet; and what staff said becomes of what went to no invoice as they recorded it,
  // "" for a payment made online, whose left over is always kept as credit.
  credit: number;
  give_back: number;
  left_over: LeftOver;
  refunds: Refund[];
  refundable: number;
  refundable_fee: number;
  trail: TrailEntry[];
  receipt_emails: ReceiptEmail[];
  events: ProviderEvent[];
  dashboard_url: string;
  cleared_on: string;
  bank_emails: BankEmail[];
  contact: string;
  autopay_since: AutopayAgreement | null;
  saved: KeptMethod | null;
  fields: SentField[];
}

// Choices are what recording a payment offers (choicesResponse): the customers it can come from, by name; the ways it
// can have come; and today, the business's day, which it is received on unless another is chosen, and the latest it
// can be received on.
export interface Choices {
  customers: CustomerRef[];
  methods: Method[];
  today: string;
}

// OpenInvoice is an open invoice as recording a payment lists it to be paid (openInvoice): its number and what it was
// for, the day it is due, its total and what is left to pay of it, in minor units of its currency; and how many late
// fees stand on it, and what they add to its total.
export interface OpenInvoice {
  number: string;
  title: string;
  due_on: string;
  currency: string;
  total: number;
  balance: number;
  late_fees: number;
  fees_total: number;
}

// Open is a customer's open invoices, the soonest due first, the order a payment fills them in (openResponse); the
// customer's currency, which a payment from them is in; next, the number the payment would take; today, the
// business's day, which says what is late; send_to, every address their invoices go to, where the receipt is
// emailed; and payment_fields, the business's own fields a payment from them must hold, each required, which the
// window recording a payment from each of several customers asks for. Record a payment asks for every field itself,
// and says the day credit left over comes off, next_invoice, the day their next invoice is made ("" when none of their
// subscriptions will make one), and that the payment shows in their portal at once only where they have it, portal.
export interface Open {
  customer: CustomerRef;
  currency: string;
  invoices: OpenInvoice[];
  next: string;
  today: string;
  send_to: string[];
  payment_fields: FieldShape[];
  next_invoice: string;
  portal: boolean;
}

// Apply is how much of a payment goes to one invoice, by its number (applyRequest).
export interface Apply {
  number: string;
  amount: number;
}

// LeftOver is what becomes of what of a payment goes to no invoice: "credit" keeps it as the customer's account credit,
// and "give_back" marks it to give back; "" says nothing, for a payment the invoices take all of.
export type LeftOver = "" | "credit" | "give_back";

// Recording is a payment as it is recorded (paymentRequest): the slug of the customer it came from, how much in minor
// units of their currency, the day it came in ("" is today), how it came, what staff write with it, and what it pays;
// what is done with what of it goes to no invoice, which must be said when anything does; whether its receipt is
// emailed to every address the customer's invoices go to; and what it holds in the business's own fields on payments,
// by variable, a refusal of one naming it as fields.<variable>.
export interface Recording {
  customer: string;
  amount: number;
  received_on: string;
  method: Method;
  reference: string;
  invoices: Apply[];
  left_over: LeftOver;
  email_receipt: boolean;
  fields?: FieldValues;
}

// A payment's address is its number, which never holds a slash, written so that whatever else it holds is sent as it
// is.
const paymentPath = (number: string): string => `/admin/payments/${encodeURIComponent(number)}`;

export function getPayments(filter: Filter = {}, signal?: AbortSignal): Promise<PaymentPage> {
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(filter)) {
    if (value !== undefined && value !== "") {
      query.set(key, String(value));
    }
  }
  const qs = query.toString();
  return call<PaymentPage>("GET", `/admin/payments${qs ? `?${qs}` : ""}`, undefined, signal);
}

// getRefunds is a page of every refund, the latest given back first, for Payments' Refunds tab.
export function getRefunds(page: { limit: number; offset: number }, signal?: AbortSignal): Promise<RefundPage> {
  return call<RefundPage>(
    "GET",
    `/admin/payments/refunds?limit=${page.limit}&offset=${page.offset}`,
    undefined,
    signal,
  );
}

export function getPayment(number: string, signal?: AbortSignal): Promise<Payment> {
  return call<Payment>("GET", paymentPath(number), undefined, signal);
}

// receiptPDF is the address of a payment's receipt as its PDF, which the browser opens in its own viewer, or saves when
// download says to.
export function receiptPDF(number: string, download = false): string {
  return apiURL(`${paymentPath(number)}/receipt${download ? "?download=1" : ""}`);
}

export function getChoices(signal?: AbortSignal): Promise<Choices> {
  return call<Choices>("GET", "/admin/payments/choices", undefined, signal);
}

// getOpen is the open invoices of the customer whose slug is given, for a payment from them to be shared between.
export function getOpen(customer: string, signal?: AbortSignal): Promise<Open> {
  return call<Open>("GET", `/admin/payments/open/${encodeURIComponent(customer)}`, undefined, signal);
}

// recordPayment records a payment that came some other way than through a payment provider, and answers it as its page
// shows it.
export function recordPayment(recording: Recording): Promise<Payment> {
  return call<Payment>("POST", "/admin/payments", recording);
}

// Refunding is money to give back from a payment (refundRequest): how much, in minor units of its currency, and whether
// the card fee goes back too, which the amount then counts in; why, what staff write with it, and the number of the
// invoice it is given back from, which it comes off first ("" leaves it to come off the invoices the payment paid, the
// last first).
export interface Refunding {
  amount: number;
  fee: boolean;
  reason: RefundReason;
  note: string;
  invoice: string;
}

// refundPayment records money given back from the payment numbered number, and answers the payment as its page then
// shows it.
export function refundPayment(number: string, refunding: Refunding): Promise<Payment> {
  return call<Payment>("POST", `${paymentPath(number)}/refunds`, refunding);
}

// keepAsCredit keeps what of the payment numbered number is marked to give back as its customer's account credit after
// all, and answers the payment as its page then shows it.
export function keepAsCredit(number: string): Promise<Payment> {
  return call<Payment>("POST", `${paymentPath(number)}/credit`);
}

// KeptMethod is a card, bank account or PayPal account a customer saved, as staff see it (savedResponse): what the
// portal shows of it, who at the customer saved it, in the portal, and the payment provider that keeps it.
export interface KeptMethod extends SavedMethod {
  saved_by: string;
  provider: string;
}

// Kept is a customer's saved cards, bank accounts and PayPal account as staff see them (keptResponse), the newest
// first; the payment provider that keeps cards and bank accounts, and whether it takes payments now; the customer's
// currency, the ways a saved one may be charged by as Settings › Payments offers them in it, PayPal among them only
// while PayPal takes payments; the card fee a charge to a card adds and the PayPal fee one to a PayPal account adds,
// each a percent and a fixed amount in minor units, both 0 for none; whether the customer may save a PayPal account in
// the portal now; and who at the customer agrees to a charge: their contact, or the customer's name when they name
// none.
export interface Kept {
  saved: KeptMethod[];
  provider: string;
  ready: boolean;
  currency: string;
  methods: PayWay[];
  card_fee: Pick<CardFee, "percent" | "fixed">;
  paypal_fee: Pick<CardFee, "percent" | "fixed">;
  paypal: boolean;
  contact: string;
}

// getKept reads the saved cards, bank accounts and PayPal account of the customer whose slug is given.
export function getKept(customer: string, signal?: AbortSignal): Promise<Kept> {
  return call<Kept>("GET", `/admin/payments/methods/${encodeURIComponent(customer)}`, undefined, signal);
}

// MethodAsked is where an ask for a payment method went: the account owner's address (askedResponse).
export interface MethodAsked {
  sent_to: string;
}

// askForMethod emails the account owner of the customer whose slug is given, asking them to add a payment method in
// the portal: Ask for a method.
export function askForMethod(customer: string): Promise<MethodAsked> {
  return call<MethodAsked>("POST", `/admin/payments/methods/${encodeURIComponent(customer)}/requests`);
}

// Charging is a charge to a customer's saved card, bank account or PayPal account (chargeRequest): the invoice, all of
// whose balance it pays, the saved method's ID, and whether staff ticked that the customer agreed to it.
export interface Charging {
  invoice: string;
  method: number;
  agreed: boolean;
}

// Charged is what a charge made (chargedResponse): the payment, as its page shows it, paid or a bank payment clearing;
// or, for a card or PayPal account the payment provider is still working on, none yet (status processing), until its
// event says the money went through.
export interface Charged {
  reference: string;
  status: string;
  payment: Payment | null;
}

// AutopayTry is a try autopay made at an invoice (autopayTryResponse): its number there, from 1, when it was made and
// what came of it; what it charged, the card fee with it, in minor units of currency; the card, bank account or PayPal
// account it charged; the bank's code and words for one it declined; who tried it now, "" for autopay itself; the
// payment one that went through made; and a PayPal account's address, "" for a card or a bank account.
export interface AutopayTry {
  attempt: number;
  at: string;
  status: "started" | "processing" | "succeeded" | "failed" | "canceled";
  amount: number;
  fee: number;
  currency: string;
  method: OnlineMethod;
  card: string;
  bank: string;
  last4: string;
  code: string;
  reason: string;
  by: string;
  payment: string;
  payer_email: string;
}

// AutopayState is where autopay is with an invoice: "" for one it never charged.
export type AutopayState = "" | "waiting" | "retrying" | "charged" | "kept_due" | "uncollectible" | "stopped";

// InvoiceAutopay is where autopay is with an invoice, for its Autopay card (invoiceAutopayResponse): its state and the
// day it charges it, each try made, the first first, the next try's day ("" when there is none), how many tries there
// are in all, who the customer's emails go to, whether autopay asks them to update the card after a declined try, and
// what it does with the invoice after the last; the card or bank account autopay charges for the customer now, which
// the next try charges, null while there is none, and whether their autopay is paused, as the last try leaves it; and
// what the next try charges, as a try's amount says it, with the card fee a card adds, which is fee.
export interface InvoiceAutopay {
  invoice: string;
  customer: { slug: string; name: string };
  state: AutopayState;
  on: string;
  next: string;
  of: number;
  tries: AutopayTry[];
  contact: string;
  asked: boolean;
  after_last: "keep_due" | "uncollectible";
  method: KeptMethod | null;
  paused: boolean;
  amount: number;
  fee: number;
}

export function getInvoiceTries(number: string, signal?: AbortSignal): Promise<InvoiceAutopay> {
  return call<InvoiceAutopay>("GET", `/admin/payments/tries/${encodeURIComponent(number)}`, undefined, signal);
}

// tryNow makes autopay's next try at an invoice it is retrying, now. A decline is refused in the bank's words.
export function tryNow(number: string): Promise<Charged> {
  return call<Charged>("POST", `/admin/payments/tries/${encodeURIComponent(number)}`);
}

// askForCard emails the customer whose invoice autopay could not charge, asking for a new card.
export function askForCard(number: string): Promise<void> {
  return call<void>("POST", `/admin/payments/tries/${encodeURIComponent(number)}/card-requests`);
}

// FailedTry is a try of autopay's the bank declined, as Payments' Failed tab lists it (failedTryResponse): with the
// invoice it was at, whose it is, and the invoice's next try, beside its latest while autopay is retrying it, and how
// many tries there are at the invoice in all.
export interface FailedTry extends AutopayTry {
  invoice: string;
  customer: { slug: string; name: string };
  next: string;
  of: number;
}

export interface FailedPage {
  items: FailedTry[];
  total: number;
  limit: number;
  offset: number;
}

export function getFailedTries(page: { limit: number; offset: number }, signal?: AbortSignal): Promise<FailedPage> {
  return call<FailedPage>("GET", `/admin/payments/tries?limit=${page.limit}&offset=${page.offset}`, undefined, signal);
}

// DeclinedTry is one of autopay's tries the bank declined, as its page shows it (declinedTryResponse): the try; the
// invoice it was at, what it was for and where it stands, whose it is and who their emails go to, by name; where autopay
// is with the invoice now, how many tries there are in all, and the day of the next while this is the latest and
// autopay is retrying it; the day the next try was to be when this one was declined, as the customer was told, "" when
// it was the last; and whether the customer's autopay is paused now. The card fee's terms are as they were when it was
// tried; charged is the saved card or bank account it charged, as it is saved now, for its expiry, null once it is saved
// no longer; emails are those that told the customer it failed, the first first, and events what the payment provider
// said of it, the latest first.
export interface DeclinedTry extends AutopayTry {
  invoice: string;
  title: string;
  invoice_status: "due" | "paid" | "void";
  customer: CustomerRef;
  contact: string;
  state: AutopayState;
  of: number;
  next: string;
  latest: boolean;
  said: string;
  paused: boolean;
  fee_percent: number;
  fee_fixed: number;
  provider: string;
  charged: KeptMethod | null;
  emails: { name: string; to: string; status: "queued" | "sent" | "failed"; sent_at: string | null }[];
  events: ProviderEvent[];
}

// getDeclinedTry reads the try numbered attempt, from 1, that autopay made at the invoice numbered invoice and the bank
// declined. One that is not there is refused as not found.
export function getDeclinedTry(invoice: string, attempt: number, signal?: AbortSignal): Promise<DeclinedTry> {
  return call<DeclinedTry>(
    "GET",
    `/admin/payments/tries/${encodeURIComponent(invoice)}/${encodeURIComponent(String(attempt))}`,
    undefined,
    signal,
  );
}

// charge charges a saved card, bank account or PayPal account for an invoice, and answers what it made. A card the bank
// declined, or a PayPal account PayPal declined, is refused with payment_failed, whose details carry the provider's
// code.
export function charge(charging: Charging): Promise<Charged> {
  return call<Charged>("POST", "/admin/payments/charges", charging);
}

// Credit is a customer's account credit (creditResponse): how much, in minor units of the currency they are billed in,
// and what it is held on, the oldest first, which is the order it is spent in: a payment, by its number, with the day
// it came, or a credit note (credit_note), by its number, with the day it was issued and why; each with how much of the
// credit it holds.
export interface Credit {
  amount: number;
  currency: string;
  from: CreditFrom[];
}

// CreditFrom is one of the payments or credit notes that hold a customer's account credit (creditFromResponse).
export interface CreditFrom {
  number: string;
  received_on: string;
  credit_note: boolean;
  issued_on: string;
  reason: string;
  amount: number;
}

// getCredit reads the account credit of the customer whose slug is given.
export function getCredit(customer: string, signal?: AbortSignal): Promise<Credit> {
  return call<Credit>("GET", `/admin/payments/credit/${encodeURIComponent(customer)}`, undefined, signal);
}

// Applying is account credit applied to an invoice (creditRequest): its number, and how much, in minor units of its
// currency.
export interface Applying {
  invoice: string;
  amount: number;
}

// Applied is an invoice as account credit applied to it left it (appliedResponse): where it stands, what it was paid
// and of that what credit paid, what is left, and the day it was paid in full, "" while it is not.
export interface Applied {
  number: string;
  status: "due" | "overdue" | "paid";
  amount_paid: number;
  amount_credit: number;
  balance: number;
  paid_on: string;
}

// applyCredit applies some of a customer's account credit to an invoice of theirs, and answers the invoice as it left
// it.
export function applyCredit(applying: Applying): Promise<Applied> {
  return call<Applied>("POST", "/admin/payments/credit", applying);
}

// AutopayAgreement is the agreement a customer's autopay charges under, as staff see it (agreementResponse): how it was
// given, in the portal or with a support code the customer read back to staff, by whom, and when.
export interface AutopayAgreement {
  how: Agreement["how"];
  agreed_by: string;
  agreed_at: string;
}

// Autopaid is a subscription of a customer's that has not ended, as their autopay names it (autopaidResponse): where it
// stands, what each invoice bills before tax in minor units of its currency, and how often; and whether autopay pays
// it (charges), which it does not for one staff took off autopay, nor for any while autopay is off. Its status and
// schedule are the subscriptions' own, written out here as the subscriptions' calls reach this file through the
// invoices'.
export interface Autopaid {
  id: number;
  name: string;
  status: "scheduled" | "active" | "paused";
  currency: string;
  amount: number;
  every_count: number;
  every_unit: "days" | "weeks" | "months" | "years";
  on_day: number;
  charges: boolean;
}

// NextCharge is the next charge autopay makes (nextChargeResponse): for the subscription whose next invoice it pays, on
// the day it charges it, the invoice's total with its tax, the fee a card adds, and what is charged, the two together,
// in minor units of currency.
export interface NextCharge {
  subscription: number;
  on: string;
  total: number;
  fee: number;
  amount: number;
  currency: string;
}

// SupportCode is a support code sent to the account owner to read back (codeResponse): the address it went to, when,
// until when it works, and how many wrong codes were tried. The code itself is never sent to the page.
export interface SupportCode {
  sent_to: string;
  sent_at: string;
  until: string;
  tries: number;
}

// ByCode is what a support code turns autopay on with (byCodeResponse): the account owner's address it goes to, the
// newest saved card or bank account autopay can charge, the day it charges, whether Settings fixes that day, and the
// first charge it would make, with the card fee, null while nothing is due.
export interface ByCode {
  send_to: string;
  method: KeptMethod;
  charge_on: ChargeOn;
  fixed: boolean;
  next: NextCharge | null;
}

// StaffAutopay is a customer's autopay as staff see it (autopayResponse): on, paused waiting for another method, or
// off; the card or bank account it charges, and the agreement it charges under, both null unless it is on; the day it
// charges each invoice, and whether Settings › Autopay fixes that day for everyone rather than the customer choosing
// it; their subscriptions that have not ended, in the portal's order; the next charge, null while there is none to
// make; who at the customer turns it on: their contact, or the customer's name when they name none; the days after a
// declined first try that it is tried again, as Settings › Autopay & retries has them, none for one try; and the ways
// the customer can save a method for it now (kinds), a PayPal account among them only while they can save one. Then
// what turning it on with a support code takes: whether Settings lets staff (codes), the code sent that still works,
// and what a code turns it on with, both null while there is none and while autopay is on. Then why it is paused
// (gave_up, left_out): the number of the invoice whose last try was declined, when that paused it, or what keeps autopay
// from the method it charged, when that does; both "" when the method is gone, as they are while autopay is on or off.
// Last, what its charges came to this year (AutopayYear).
export interface StaffAutopay {
  status: AutopayStatus;
  method: KeptMethod | null;
  charge_on: ChargeOn;
  fixed: boolean;
  agreement: AutopayAgreement | null;
  subscriptions: Autopaid[];
  next: NextCharge | null;
  contact: string;
  retries: number[];
  kinds: PayWay[];
  codes: boolean;
  code: SupportCode | null;
  by_code: ByCode | null;
  gave_up: string;
  left_out: LeftOut;
  this_year: AutopayYear;
}

// AutopayYear is how many charges autopay made at a customer's invoices this year, where the business is, declined ones
// too, and how many of them failed (autopayYearResponse): a try given up unanswered is none, nor one still waiting for
// the payment provider's answer.
export interface AutopayYear {
  charges: number;
  failed: number;
}

// getAutopay reads the autopay of the customer whose slug is given.
export function getAutopay(customer: string, signal?: AbortSignal): Promise<StaffAutopay> {
  return call<StaffAutopay>("GET", `/admin/payments/autopay/${encodeURIComponent(customer)}`, undefined, signal);
}

// sendCode emails the account owner of the customer whose slug is given a new support code to read back, as the member
// of staff signed in asked for it, and answers their autopay with the code waiting.
export function sendCode(customer: string): Promise<StaffAutopay> {
  return call<StaffAutopay>("POST", `/admin/payments/autopay/${encodeURIComponent(customer)}/code`);
}

// AutopayLinkSent is where a link to turn autopay on went: the customer's address (linkResponse).
export interface AutopayLinkSent {
  sent_to: string;
}

// sendAutopayLink emails the contact of the customer whose slug is given a link that signs them in to the portal and
// opens their subscription whose ID is subscription, for them to turn autopay on themselves.
export function sendAutopayLink(customer: string, subscription: number): Promise<AutopayLinkSent> {
  return call<AutopayLinkSent>("POST", `/admin/payments/autopay/${encodeURIComponent(customer)}/links`, {
    subscription,
  });
}

// enterCode turns on the autopay of the customer whose slug is given with the support code they read back, and answers
// it as it is then. A wrong code is refused with the tries left (support_code_wrong), and one that no longer works too
// (support_code_expired).
export function enterCode(customer: string, code: string): Promise<StaffAutopay> {
  return call<StaffAutopay>("PUT", `/admin/payments/autopay/${encodeURIComponent(customer)}`, { code });
}

// turnOffAutopay turns off the autopay of the customer whose slug is given, as the member of staff signed in, and
// answers it as it is then. Nobody is emailed, and the methods they saved stay.
export function turnOffAutopay(customer: string): Promise<StaffAutopay> {
  return call<StaffAutopay>("DELETE", `/admin/payments/autopay/${encodeURIComponent(customer)}`);
}

// removeKept takes the saved card or bank account with id off the customer whose slug is given, and off their customer
// at the payment provider.
export function removeKept(customer: string, id: number): Promise<void> {
  return call<void>("DELETE", `/admin/payments/methods/${encodeURIComponent(customer)}/${id}`);
}
