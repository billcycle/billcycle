// SPDX-License-Identifier: Apache-2.0
// The calls Payment events makes, with what they answer (api/v1/admin/paymentevents).

import { call } from "@/api/http";

// Where an event stands: waiting for its first try, or between tries; applied; of a kind BillCycle does not use, or
// about nothing it keeps; or out of tries.
export type EventStatus = "pending" | "processed" | "ignored" | "failed";

// What an event is about, in BillCycle's words; "" for a kind BillCycle does not use.
export type EventKind =
  | "payment"
  | "charge_changed"
  | "card_changed"
  | "refunded"
  | "disputed"
  | "dispute_closed"
  | "method_removed"
  | "method_saved"
  | "";

// PaymentEvent is one event as Payment events lists it (eventResponse).
export interface PaymentEvent {
  // The provider's ID for it, which its panel's address names.
  event: string;
  provider: string;
  // The event's name as the provider writes it: payment_intent.succeeded.
  type: string;
  kind: EventKind;
  status: EventStatus;
  // When it happened at the provider, and when BillCycle took it in.
  occurred_at: string;
  received_at: string;
  // Whether the hourly catch-up found it at the provider, as it never arrived by itself.
  caught_up: boolean;
  attempts: number;
  // Whose it is, by the slug their page is at, and the payment it is about, by its number, as they are now; null when
  // it is about none BillCycle knows.
  customer: { slug: string; name: string } | null;
  payment: { number: string } | null;
  // The money it is about, and how that was paid, or the PayPal account it was paid from or that was saved, as far as
  // BillCycle knows; 0 and "" when it does not.
  amount: number;
  currency: string;
  card_brand: string;
  last4: string;
  bank_name: string;
  payer_email: string;
  // Whether it is a method saved that the customer chose, as they saved it, for autopay to charge; false for any other
  // event, and for a method removed since.
  for_autopay: boolean;
  // When staff last replayed it; null when nobody has.
  replayed_at: string | null;
  // Whether a failed event was marked handled, so that it no longer waits on Failed.
  handled: boolean;
  // Whether it waits for staff, who may replay it or mark it handled: it ran out of tries, and nobody has dealt with it.
  replayable: boolean;
}

// Counts are how many events each of the page's tabs holds, whatever the filters.
export interface Counts {
  all: number;
  failed: number;
  ignored: number;
}

// Source is how the events of a provider this server takes payments through come: where it sends them, "" for the
// development stand-in, which hands them over inside the server; how many have come; and when the first and the last
// did, null before the first.
export interface Source {
  provider: string;
  webhook_url: string;
  events: number;
  first_event_at: string | null;
  last_event_at: string | null;
}

// EventPage is a page of events (eventsResponse), with each tab's count, and how each provider's events come, the card
// provider's first: [] on a server that takes no payments online.
export interface EventPage {
  items: PaymentEvent[];
  total: number;
  limit: number;
  offset: number;
  counts: Counts;
  sources: Source[];
}

// Try is one try at applying an event: when, what came of it, why it failed, and who replayed it, "" for a try of the
// worker's own.
export interface Try {
  tried_at: string;
  outcome: "processed" | "ignored" | "failed";
  problem: string;
  tried_by: string;
}

// EventRecord is one event as its panel shows it (eventDetailResponse).
export interface EventRecord extends PaymentEvent {
  // Why its last try failed; "" when it did not.
  last_error: string;
  // When it is tried next, while it waits between tries; null otherwise.
  next_attempt_at: string | null;
  processed_at: string | null;
  replayed_by: string;
  // When a failed event was marked handled, and by whom.
  handled_at: string | null;
  handled_by: string;
  // Each try, the first first.
  tries: Try[];
  // The numbers of the invoices it is about, when it is about no payment, as a decline is.
  invoices: string[];
  // The event as the provider sent it.
  payload: string;
  // Its page in the provider's dashboard; "" when there is none.
  dashboard_url: string;
}

// Failed is how many events ran out of tries that nobody has dealt with yet, and the latest of them (failedResponse).
export interface Failed {
  count: number;
  latest: PaymentEvent | null;
}

// Tab is one of the tabs past All, by the status it lists; When is a period the page offers, by when each event came,
// where the business is.
export type Tab = "failed" | "ignored";
export type When = "last-30-days" | "last-7-days" | "this-year";

// Filter is which events to list: a tab (left out for All), the provider they came from, a period (left out for the
// last 30 days; Failed holds every event waiting for staff, whatever the period), words found in the event or what it
// is about, and the page.
export interface Filter {
  status?: Tab;
  provider?: string;
  when?: When;
  q?: string;
  limit?: number;
  offset?: number;
}

export function getEvents(filter: Filter = {}, signal?: AbortSignal): Promise<EventPage> {
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(filter)) {
    if (value !== undefined && value !== "") {
      query.set(key, String(value));
    }
  }
  const qs = query.toString();
  return call<EventPage>("GET", `/admin/payment-events${qs ? `?${qs}` : ""}`, undefined, signal);
}

export function getFailed(signal?: AbortSignal): Promise<Failed> {
  return call<Failed>("GET", "/admin/payment-events/failed", undefined, signal);
}

export function getEvent(event: string, signal?: AbortSignal): Promise<EventRecord> {
  return call<EventRecord>("GET", `/admin/payment-events/${encodeURIComponent(event)}`, undefined, signal);
}

// replay tries an event that ran out of tries again, at once, and answers with it as it then stands: processed, or
// failed again, saying why.
export function replay(event: string): Promise<EventRecord> {
  return call<EventRecord>("POST", `/admin/payment-events/${encodeURIComponent(event)}/replays`);
}

// markHandled marks an event that ran out of tries dealt with some other way than replaying it.
export function markHandled(event: string): Promise<EventRecord> {
  return call<EventRecord>("PUT", `/admin/payment-events/${encodeURIComponent(event)}/handled`);
}
