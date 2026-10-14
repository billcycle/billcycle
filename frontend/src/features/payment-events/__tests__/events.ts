// SPDX-License-Identifier: Apache-2.0
// Payment events for the tests of Payment events, as the API sends them: the drawing's, on the tests' today.

import type { EventRecord, PaymentEvent } from "@/features/payment-events/api";

// The tests run at 5 PM on Dec 7 wherever they run, so that the times read the same in every time zone: today and
// yesterday, and the days before them.
export const NOW = new Date(2026, 11, 7, 17, 0);
export const at = (day: number, hour: number, minute: number): string =>
  new Date(2026, 11, day, hour, minute).toISOString();

export const event = (id: string, more: Partial<PaymentEvent> = {}): PaymentEvent => ({
  event: id,
  provider: "stripe",
  type: "payment_intent.succeeded",
  kind: "payment",
  status: "processed",
  occurred_at: at(7, 9, 11),
  received_at: at(7, 9, 11),
  caught_up: false,
  attempts: 1,
  customer: { slug: "kestrel-law", name: "Kestrel Law" },
  payment: { number: "PAY-2026-0412" },
  amount: 22000,
  currency: "USD",
  card_brand: "visa",
  last4: "4242",
  bank_name: "",
  payer_email: "",
  for_autopay: false,
  replayed_at: null,
  handled: false,
  replayable: false,
  ...more,
});
// detail is an event as its panel is sent it: tried once as it came, and processed, unless more says.
export const detail = (e: PaymentEvent, more: Partial<EventRecord> = {}): EventRecord => ({
  ...e,
  last_error: "",
  next_attempt_at: null,
  processed_at: e.received_at,
  replayed_by: "",
  handled_at: null,
  handled_by: "",
  tries: [{ tried_at: e.received_at, outcome: "processed", problem: "", tried_by: "" }],
  invoices: [],
  payload: JSON.stringify({ id: e.event, type: e.type }),
  dashboard_url: "",
  ...more,
});

// The drawing's events, the latest first: a card payment, a decline, a bank payment starting to clear, a dispute that
// came while its payment was clearing and ran out of tries, a change BillCycle does not use, and a refund.
export const succeeded = event("evt_3QdYa1Ke8bT4Lw2e");
export const declined = event("evt_3QdY91Ke8bT4Lw2e", {
  type: "payment_intent.payment_failed",
  received_at: at(7, 7, 1),
  customer: { slug: "atlas-fabrication", name: "Atlas Fabrication" },
  payment: null,
  amount: 48000,
  card_brand: "mastercard",
  last4: "5100",
});
export const clearing = event("evt_3QdY82Ke8bT4Lw2e", {
  type: "payment_intent.processing",
  received_at: at(6, 16, 39),
  customer: { slug: "bluebird-bakery", name: "Bluebird Bakery" },
  payment: { number: "PAY-2026-0414" },
  amount: 115625,
  card_brand: "",
  bank_name: "STRIPE TEST BANK",
  last4: "6789",
});
export const disputed = event("evt_1QdXr2Ke8bT4Lw2e", {
  type: "charge.dispute.created",
  kind: "disputed",
  status: "failed",
  received_at: at(3, 13, 2),
  attempts: 3,
  customer: { slug: "driftwood-marine-supply", name: "Driftwood Marine Supply" },
  payment: { number: "PAY-2026-0050" },
  card_brand: "",
  last4: "",
  replayable: true,
});
export const ignored = event("evt_1QdXa0Ke8bT4Lw2e", {
  type: "customer.updated",
  kind: "",
  status: "ignored",
  received_at: at(2, 22, 10),
  customer: { slug: "hilltop-animal-hospital", name: "Hilltop Animal Hospital" },
  payment: null,
  amount: 0,
  currency: "",
  card_brand: "",
  last4: "",
});
export const refunded = event("evt_1QdW9zKe8bT4Lw2e", {
  type: "charge.refunded",
  kind: "refunded",
  received_at: at(1, 12, 44),
  customer: { slug: "willow-creek-vineyard", name: "Willow Creek Vineyard" },
  payment: { number: "PAY-2026-0301" },
  amount: 21000,
  card_brand: "visa",
  last4: "3018",
});

export const STILL_CLEARING =
  "PAY-2026-0050 was still clearing when the dispute arrived, so it could not be attached. Once the payment has " +
  "cleared, a replay attaches it.";
export const disputedRecord = detail(disputed, {
  last_error: STILL_CLEARING,
  processed_at: null,
  tries: [
    { tried_at: at(3, 13, 2), outcome: "failed", problem: STILL_CLEARING, tried_by: "" },
    { tried_at: at(3, 13, 7), outcome: "failed", problem: STILL_CLEARING, tried_by: "" },
    { tried_at: at(3, 13, 32), outcome: "failed", problem: STILL_CLEARING, tried_by: "" },
  ],
  payload: JSON.stringify({ id: disputed.event, type: disputed.type, data: { object: { id: "dp_1", amount: 22000 } } }),
  dashboard_url: "https://dashboard.stripe.com/events/evt_1QdXr2Ke8bT4Lw2e",
});
