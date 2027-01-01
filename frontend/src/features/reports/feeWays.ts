// SPDX-License-Identifier: Apache-2.0
// The ways Fees collected lists by provider, as its table and its CSV list them.

import type { Fees, Way } from "@/features/reports/api";

// feeWays are the ways a provider takes payments: by card and from a bank account through the provider that takes
// cards, and from PayPal accounts through PayPal's while customers are offered PayPal, each though nothing came that
// way, as drawn; then any other way something came through, a provider used before, say.
export function feeWays(r: Fees): Way[] {
  const none = (method: string, provider: string): Way => ({
    method,
    provider,
    payments: 0,
    amount: 0,
    autopay: 0,
    fees: 0,
    kept: 0,
    kept_of: 0,
    not_known: 0,
    disputes: 0,
  });
  const offered: [string, string][] = [
    ["card", r.terms.card_provider],
    ["bank_account", r.terms.card_provider],
  ];
  if (r.terms.paypal) {
    offered.push(["paypal", r.terms.paypal_provider]);
  }
  const listed = (w: Way): boolean =>
    offered.some(([method, provider]) => w.method === method && w.provider === provider);
  return [
    ...offered.map(
      ([method, provider]) =>
        r.ways.find((w) => w.method === method && w.provider === provider) ?? none(method, provider),
    ),
    ...r.ways.filter((w) => !listed(w)),
  ];
}
