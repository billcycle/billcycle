// SPDX-License-Identifier: Apache-2.0
// Stripe.js, Stripe's own script, which draws the card field and a bank's approval in frames of Stripe's, so that a
// card's details go from the customer's browser to Stripe and never reach BillCycle. Stripe asks that it be loaded from
// js.stripe.com rather than bundled, and it is loaded only when a page opens the card field, or a bank's approval,
// under Stripe: the server allows Stripe's origins on the site's pages while Stripe takes the payments
// (middlewares/security.go), and a page that takes no card loads nothing of Stripe's.
//
// The release loaded is endive, Stripe.js's on the same train as the API version the server's Stripe library pins
// (2026-12-16.endive), as Stripe recommends: what the field makes is read by an API of the same release. A server moved
// to a newer API moves this with it.
//
// Only the parts of Stripe.js that BillCycle uses are typed here, by hand, as the server's answers are beside their
// calls: Stripe's own package of types would be one more module, and loads a release of its own choosing.

// STRIPE_JS is the script's address.
export const STRIPE_JS = "https://js.stripe.com/endive/stripe.js";

// StripeError is what a call of Stripe.js fails with: its type ("validation_error" for what the field marks beside the
// card itself), and words to show.
export interface StripeError {
  type: string;
  code?: string;
  message?: string;
}

// Appearance is how the card field is drawn (Stripe's Appearance API): Stripe's theme for the colour mode, the
// variables it is drawn with, and rules for its parts by their class (.Input, .Label, .Error, .Tab).
export interface Appearance {
  theme: "stripe" | "night";
  labels: "above";
  variables: Record<string, string>;
  rules: Record<string, Record<string, string>>;
}

// ElementsOptions open a field without a payment made first (Stripe's deferred intent): the server makes the payment
// with what the field makes of the card or the account, so the field is told only what is to be paid, in minor units
// of a lowercase currency, which ways to pay it offers, and, for a US bank account, how the account is checked, which
// must be as the server makes the payment: by signing in to the bank, at once. A field a card or an account is saved
// with is opened in setup mode, with nothing to pay, as the server saves it with a setup of its own; it is told the
// currency still, which the ways it offers depend on.
export interface ElementsOptions {
  mode: "payment" | "setup";
  amount?: number;
  currency: string;
  allowedPaymentMethodTypes: string[];
  paymentMethodOptions?: { us_bank_account: { verification_method: "instant" } };
  appearance: Appearance;
  fonts: FontSource[];
  locale: string;
}

// FontSource is a typeface the field may draw in, as a file for Stripe's frames to load: a CSS src naming its address
// in full, since the frames are Stripe's and read an address as theirs, the weight it is, and the characters it has.
export interface FontSource {
  family: string;
  src: string;
  weight: string;
  unicodeRange?: string;
}

// PaymentElementOptions are the field's own: how it lays out the ways to pay it offers, and the wallets it offers
// besides the card, each where the customer's device has it (auto) or not at all.
export interface PaymentElementOptions {
  layout: "tabs";
  wallets: { applePay: "auto" | "never"; googlePay: "auto" | "never"; link: "never" };
}

// PaymentElement is the field, drawn into the page where it is mounted.
export interface PaymentElement {
  mount(host: HTMLElement): void;
  destroy(): void;
  on(event: "ready", handler: () => void): PaymentElement;
  on(event: "loaderror", handler: (event: { error: StripeError }) => void): PaymentElement;
}

// StripeElements is what the field is made from, and what checks the card typed into it, or opens the sheet of the
// wallet chosen in it (submit).
export interface StripeElements {
  create(type: "payment", options: PaymentElementOptions): PaymentElement;
  submit(): Promise<{ error?: StripeError }>;
  update(options: Partial<Pick<ElementsOptions, "amount" | "currency" | "appearance">>): void;
}

// Stripe is Stripe.js for one publishable key: the field, the confirmation token it makes of a card, and the bank's
// approval of a payment the server made with one (handleNextAction).
export interface Stripe {
  elements(options: ElementsOptions): StripeElements;
  createConfirmationToken(options: {
    elements: StripeElements;
  }): Promise<{ confirmationToken?: { id: string }; error?: StripeError }>;
  handleNextAction(options: { clientSecret: string }): Promise<{ error?: StripeError }>;
}

// StripeOptions are how Stripe is made. With test keys, Stripe.js lays a testing assistant of its own over the corner of
// the page, its made-up cards to fill in, where it can cover Pay and everything else drawn there. It is turned off: a
// business trying its site sees the page its customers will, and the test cards are in Stripe's documentation.
export interface StripeOptions {
  developerTools: { assistant: { enabled: boolean } };
}

const OPTIONS: StripeOptions = { developerTools: { assistant: { enabled: false } } };

type StripeConstructor = (publishableKey: string, options: StripeOptions) => Stripe;

declare global {
  interface Window {
    // Stripe.js, once its script has run.
    Stripe?: StripeConstructor;
  }
}

// The script, loading or loaded. A load that fails (the network, or something in the browser that blocks
// js.stripe.com) is forgotten, its tag with it, so that the next field to open tries again.
let script: Promise<StripeConstructor> | null = null;

function loadScript(): Promise<StripeConstructor> {
  if (window.Stripe) {
    return Promise.resolve(window.Stripe);
  }
  if (!script) {
    const tag = document.createElement("script");
    tag.src = STRIPE_JS;
    tag.async = true;
    const loading = new Promise<StripeConstructor>((resolve, reject) => {
      tag.addEventListener("load", () =>
        window.Stripe ? resolve(window.Stripe) : reject(new Error("Stripe.js ran without making Stripe")),
      );
      tag.addEventListener("error", () => reject(new Error("Stripe.js could not be loaded")));
    });
    script = loading;
    loading.catch(() => {
      script = null;
      tag.remove();
    });
    document.head.appendChild(tag);
  }
  return script;
}

// One Stripe for each publishable key, kept, as Stripe asks; a key the settings change while the page is open makes
// another. One that could not be made (the script did not load, or Stripe refused the key) is forgotten, so the next
// field tries again.
const made = new Map<string, Promise<Stripe | null>>();

// stripeFor is Stripe.js for publishableKey, loading its script the first time; null when it could not be loaded.
export function stripeFor(publishableKey: string): Promise<Stripe | null> {
  let stripe = made.get(publishableKey);
  if (!stripe) {
    stripe = loadScript()
      .then((make) => make(publishableKey, OPTIONS))
      .catch(() => null);
    made.set(publishableKey, stripe);
    void stripe.then((s) => {
      if (!s) {
        made.delete(publishableKey);
      }
    });
  }
  return stripe;
}
