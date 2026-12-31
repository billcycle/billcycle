// SPDX-License-Identifier: Apache-2.0
import { ref } from "vue";

import { isRefusal } from "@/api/http";
import { usePageRouter } from "@/composables/usePageRouter";
import { useWhyNot } from "@/composables/useWhyNot";
import { answerForBank, type PayChoice, type PayWay, type Tried } from "@/features/portal-pay/api";
import { stripeFor } from "@/features/portal-pay/stripe";
import { t } from "@/i18n";

// Waiting is a payment the customer's bank wants them to approve: what the bank's window opens with, and the reference
// the page asks after the payment with once the window has been answered.
export interface Waiting {
  secret: string;
  reference: string;
}

// What the page is told when a payment has been made, with what came of it, and when the server refused what was chosen
// because what is owed has changed since the page read it, or may have, as by another payment of the same invoice, for
// the page to read it again.
export interface PayOnlineHooks<T extends Tried> {
  paid: (tried: T) => void | Promise<void>;
  changed: () => void | Promise<void>;
}

// PayCalls are the calls paying makes: paying what is chosen, and asking after a payment by its reference. The portal's
// Pay page makes the portal's (payOnline, askAfter); the page an invoice's link opens makes the link's. stripeKey is
// Stripe's publishable key while Stripe takes the payments, whose Stripe.js opens the bank's window, and "" under the
// development stand-in, whose window is the page's own.
export interface PayCalls<T extends Tried> {
  pay: (choice: PayChoice) => Promise<T>;
  askAfter: (reference: string) => Promise<T>;
  stripeKey: () => string;
}

// NOT_APPROVED is the code a payment is declined with on the page when the bank's window was closed unanswered: the
// payment waits at the bank, approved by nobody, and nothing is charged. It is the page's own, never the provider's.
export const NOT_APPROVED = "not_approved";

// MOST_APPROVALS is how many times one payment's bank window is opened under Stripe: a bank asks once, and a second
// time for a step more. A payment still waiting after that is said not approved, rather than the window opening again
// and again.
export const MOST_APPROVALS = 3;

// CALLED_OFF are the codes of a payment that was called off rather than declined, which the server's words say: another
// payment of its invoice was made instead, or it was left too long on PayPal's page.
const CALLED_OFF = ["replaced", "left"];

// bankWindow opens the bank's window under Stripe (handleNextAction) for the payment, or the card being saved, that
// waits with secret, over the page, and settles once it has been answered, approved or not: the server is asked after
// it, and says what came of it in its own words, so Stripe's answer here is not read. A window Stripe cannot open (the
// payment no longer waits) is asked after the same way. It is false when Stripe.js could not be loaded, for the page
// to say.
export async function bankWindow(key: string, secret: string): Promise<boolean> {
  const stripe = await stripeFor(key);
  if (!stripe) {
    return false;
  }
  try {
    await stripe.handleNextAction({ clientSecret: secret });
  } catch {
    // Asked after all the same.
  }
  return true;
}

// usePayOnline is paying online as a page does it, through calls, and what came of it:
//
//	busy        the card is being checked, or a payment made or asked after, and Pay says so and waits
//	declined    the provider's code for a card the bank declined ("insufficient_funds"), "card_details" for card details
//	            the provider could not use, or NOT_APPROVED, for the page to say plainly; "" while nothing is declined
//	waiting     a payment the bank wants approved, for the page to open the stand-in's bank window over itself; null
//	            otherwise, and always under Stripe, whose Stripe.js opens the bank's own window here
//	processing  the provider is still working on the payment, which the page says, as nothing more is needed
//	problem     anything else that went wrong, in the server's words, as that the payment was called off, or that
//	            Stripe.js could not be loaded
//	method      the way the last payment tried was made, a card, a bank account or PayPal, which what is said of it
//	            follows
//
// Each try starts by forgetting what came of the last. A payment with PayPal is approved on PayPal's own page, which
// the server's answer gives the address of: the browser goes there, busy until it has left, and PayPal sends it back
// to the page with ?paying=, which asks after the payment (returned), and so captures it.
export function usePayOnline<T extends Tried>(hooks: PayOnlineHooks<T>, calls: PayCalls<T>) {
  const router = usePageRouter();
  const whyNot = useWhyNot();
  const busy = ref(false);
  const declined = ref("");
  const waiting = ref<Waiting | null>(null);
  const processing = ref(false);
  const problem = ref("");
  const method = ref<PayWay>("card");
  // leaving is whether the browser is on its way to PayPal's page, which keeps the page busy until it has gone.
  let leaving = false;

  const text = (v: unknown): string => (typeof v === "string" ? v : "");

  function forget(): void {
    declined.value = "";
    problem.value = "";
    processing.value = false;
  }

  async function settled(tried: T): Promise<void> {
    if (tried.number) {
      await hooks.paid(tried);
      return;
    }
    processing.value = true;
  }

  async function refused(e: unknown): Promise<void> {
    if (isRefusal(e, "payment_requires_action")) {
      waiting.value = { secret: text(e.details.client_secret), reference: text(e.details.reference) };
      return;
    }
    const message = whyNot(e);
    const code = isRefusal(e, "payment_failed") ? text(e.details.code) || "card_declined" : "";
    const calledOff = CALLED_OFF.includes(code);
    if (code && !calledOff) {
      declined.value = code;
    } else if (isRefusal(e, "card_details")) {
      declined.value = "card_details";
    } else {
      problem.value = message;
      // An invoice another payment is being made of says so (conflict), and is paid the next moment.
      if (calledOff || isRefusal(e, "validation_failed") || isRefusal(e, "conflict")) {
        await hooks.changed();
      }
    }
  }

  // payPalPage is the address of PayPal's page a payment waits to be approved on, "" for any other answer.
  function payPalPage(e: unknown): string {
    return isRefusal(e, "payment_requires_action") ? text(e.details.approve_url) : "";
  }

  // approval is what a payment the bank wants approved waits with, null for any other answer.
  function approval(e: unknown): Waiting | null {
    return isRefusal(e, "payment_requires_action")
      ? { secret: text(e.details.client_secret), reference: text(e.details.reference) }
      : null;
  }

  // run asks, and while the answer is a payment the bank wants approved under Stripe, opens the bank's window and asks
  // after the payment again, up to MOST_APPROVALS windows. A payment PayPal's page is to approve leaves for it.
  async function run(ask: () => Promise<T>): Promise<void> {
    busy.value = true;
    try {
      for (let windows = 0; ; windows++) {
        try {
          await settled(await ask());
          return;
        } catch (e) {
          const away = payPalPage(e);
          if (away) {
            leaving = true;
            await router.leaveFor(away);
            return;
          }
          const w = approval(e);
          const key = calls.stripeKey();
          if (!w || !key) {
            await refused(e);
            return;
          }
          if (windows >= MOST_APPROVALS) {
            declined.value = NOT_APPROVED;
            return;
          }
          if (!(await bankWindow(key, w.secret))) {
            problem.value = t("stripeField.unreachable.card");
            return;
          }
          ask = () => calls.askAfter(w.reference);
        }
      }
    } finally {
      busy.value = leaving;
    }
  }

  // pay pays by way what choose says is chosen, with the token the field of that way made of the card or the account;
  // choose answers null when the field could not make one, and has said why. Pay waits while the field checks what was
  // typed, as it does while paying. PayPal's choice has no token, as PayPal's page takes the account. A field left while
  // it checks makes none, and what it says then nobody reads.
  async function pay(way: PayWay, choose: () => Promise<PayChoice | null>): Promise<void> {
    forget();
    method.value = way;
    busy.value = true;
    let choice: PayChoice | null = null;
    try {
      choice = await choose();
    } catch {
      problem.value = t(`stripeField.unchecked.${way}`);
    }
    if (!choice) {
      busy.value = false;
      whyNot(null, t(`stripeField.unchecked.${way}`));
      return;
    }
    const chosen = choice;
    await run(() => calls.pay(chosen));
  }

  // returned asks after a payment the customer is back from approving on their bank's own page, or on PayPal's, made by
  // way, which what is said of it follows.
  function returned(reference: string, way: PayWay = "card"): Promise<void> {
    forget();
    method.value = way;
    return run(() => calls.askAfter(reference));
  }

  // answer is the customer's answer in the development stand-in's bank window, null for a window closed unanswered:
  // the stand-in is told, and the payment asked after, as it is after a real bank's window. A window closed unanswered
  // approves nothing, and the page says so.
  async function answer(approve: boolean | null): Promise<void> {
    const w = waiting.value;
    waiting.value = null;
    if (!w) {
      return;
    }
    if (approve === null) {
      declined.value = NOT_APPROVED;
      return;
    }
    await run(async () => {
      await answerForBank(w.secret, approve);
      return calls.askAfter(w.reference);
    });
  }

  return { busy, declined, waiting, processing, problem, method, pay, returned, answer };
}
