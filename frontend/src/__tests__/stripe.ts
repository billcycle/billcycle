// SPDX-License-Identifier: Apache-2.0
// Stripe.js as the tests of the paying pages see it: a Stripe whose fields, the confirmation tokens they make and the
// bank's window are the test's to answer, as no test reaches js.stripe.com. A spec mocks the loader with it:
//
//	vi.mock("@/features/portal-pay/stripe", () => ({ stripeFor: vi.fn() }));
//	vi.mocked(stripeFor).mockResolvedValue(fake.stripe);

import { vi } from "vitest";

import type {
  ElementsOptions,
  PaymentElement,
  Stripe,
  StripeElements,
  StripeError,
} from "@/features/portal-pay/stripe";

// FakeField is one of Stripe's fields: what it is made from, the field itself, and what says it has drawn itself, as
// Stripe's does once its frames have loaded (ready), or that it could not be loaded, as Stripe's does for a key it
// refuses (failToLoad).
export interface FakeField {
  elements: StripeElements;
  element: PaymentElement;
  ready: () => void;
  failToLoad: () => void;
}

// FakeStripe is the card's field, opened again as the same field, and the bank account's (bank).
export interface FakeStripe extends FakeField {
  stripe: Stripe;
  bank: FakeField;
}

function fakeField(): FakeField {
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
  return {
    elements,
    element,
    ready: () => heard.get("ready")?.(),
    failToLoad: () => heard.get("loaderror")?.({ error: { type: "invalid_request_error", message: "No such key." } }),
  };
}

// fakeStripe is a Stripe whose card field makes the confirmation token token of any card, whose bank account field
// makes bankToken of any account, and whose bank's window is answered at once, approved.
export function fakeStripe(token = "ctok_1Harbor", bankToken = "ctok_1HarborBank"): FakeStripe {
  const card = fakeField();
  const bank = fakeField();
  const stripe: Stripe = {
    elements: vi.fn((options: ElementsOptions) =>
      options.allowedPaymentMethodTypes.includes("us_bank_account") ? bank.elements : card.elements,
    ),
    createConfirmationToken: vi.fn(({ elements }: { elements: StripeElements }) =>
      Promise.resolve({ confirmationToken: { id: elements === bank.elements ? bankToken : token } }),
    ),
    handleNextAction: vi.fn(() => Promise.resolve({})),
  };
  return { stripe, ...card, bank };
}
