// SPDX-License-Identifier: Apache-2.0
// Stripe.js as the tests of the paying pages see it: a Stripe whose card field, the confirmation tokens it makes and
// the bank's window are the test's to answer, as no test reaches js.stripe.com. A spec mocks the loader with it:
//
//	vi.mock("@/features/portal-pay/stripe", () => ({ stripeFor: vi.fn() }));
//	vi.mocked(stripeFor).mockResolvedValue(fake.stripe);

import { vi } from "vitest";

import type { PaymentElement, Stripe, StripeElements, StripeError } from "@/features/portal-pay/stripe";

export interface FakeStripe {
  stripe: Stripe;
  elements: StripeElements;
  element: PaymentElement;
  // ready says the field has drawn itself, as Stripe's does once its frames have loaded.
  ready: () => void;
  // failToLoad says the field could not be loaded, as Stripe's does for a key it refuses.
  failToLoad: () => void;
}

// fakeStripe is a Stripe whose field makes the confirmation token token of any card, and whose bank's window is
// answered at once, approved.
export function fakeStripe(token = "ctok_1Harbor"): FakeStripe {
  const heard = new Map<string, (event?: { error: StripeError }) => void>();
  const element: PaymentElement = {
    mount: vi.fn(),
    destroy: vi.fn(),
    on: vi.fn((event: string, handler: (event?: { error: StripeError }) => void) => {
      heard.set(event, handler);
      return element;
    }) as PaymentElement["on"],
  };
  const elements: StripeElements = {
    create: vi.fn(() => element),
    submit: vi.fn(() => Promise.resolve({})),
    update: vi.fn(),
  };
  const stripe: Stripe = {
    elements: vi.fn(() => elements),
    createConfirmationToken: vi.fn(() => Promise.resolve({ confirmationToken: { id: token } })),
    handleNextAction: vi.fn(() => Promise.resolve({})),
  };
  return {
    stripe,
    elements,
    element,
    ready: () => heard.get("ready")?.(),
    failToLoad: () => heard.get("loaderror")?.({ error: { type: "invalid_request_error", message: "No such key." } }),
  };
}
