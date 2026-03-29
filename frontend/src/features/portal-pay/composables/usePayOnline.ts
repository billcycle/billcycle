// SPDX-License-Identifier: Apache-2.0
import { ref } from "vue";

import { errorMessage, isRefusal } from "@/api/http";
import { answerForBank, type PayChoice, type Tried } from "@/features/portal-pay/api";

// Waiting is a payment the customer's bank wants them to approve: what the bank's window opens with, and the reference
// the page asks after the payment with once the window has been answered.
export interface Waiting {
  secret: string;
  reference: string;
}

// What the page is told when a payment has been made, with what came of it, and when the server refused what was chosen
// because what is owed has changed since the page read it, for the page to read it again.
export interface PayOnlineHooks<T extends Tried> {
  paid: (tried: T) => void | Promise<void>;
  changed: () => void | Promise<void>;
}

// PayCalls are the calls paying makes: paying what is chosen, and asking after a payment by its reference. The portal's
// Pay page makes the portal's (payOnline, askAfter); the page an invoice's link opens makes the link's.
export interface PayCalls<T extends Tried> {
  pay: (choice: PayChoice) => Promise<T>;
  askAfter: (reference: string) => Promise<T>;
}

// NOT_APPROVED is the code a payment is declined with on the page when the bank's window was closed unanswered: the
// payment waits at the bank, approved by nobody, and nothing is charged. It is the page's own, never the provider's.
export const NOT_APPROVED = "not_approved";

// usePayOnline is paying online as a page does it, through calls, and what came of it:
//
//	busy        a payment is being made or asked after, and Pay says so and waits
//	declined    the provider's code for a card the bank declined ("insufficient_funds"), "card_details" for card details
//	            the provider could not use, or NOT_APPROVED, for the page to say plainly; "" while nothing is declined
//	waiting     a payment the bank wants approved, for the page to open the bank's window over itself; null otherwise
//	processing  the provider is still working on the payment, which the page says, as nothing more is needed
//	problem     anything else that went wrong, in the server's words
//
// Each try starts by forgetting what came of the last.
export function usePayOnline<T extends Tried>(hooks: PayOnlineHooks<T>, calls: PayCalls<T>) {
  const busy = ref(false);
  const declined = ref("");
  const waiting = ref<Waiting | null>(null);
  const processing = ref(false);
  const problem = ref("");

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
    if (isRefusal(e, "payment_failed")) {
      declined.value = text(e.details.code) || "card_declined";
    } else if (isRefusal(e, "card_details")) {
      declined.value = "card_details";
    } else if (isRefusal(e, "payment_requires_action")) {
      waiting.value = { secret: text(e.details.client_secret), reference: text(e.details.reference) };
    } else {
      problem.value = errorMessage(e);
      if (isRefusal(e, "validation_failed")) {
        await hooks.changed();
      }
    }
  }

  async function run(ask: () => Promise<T>): Promise<void> {
    busy.value = true;
    try {
      await settled(await ask());
    } catch (e) {
      await refused(e);
    } finally {
      busy.value = false;
    }
  }

  // pay pays what is chosen, by the card the field gave.
  function pay(choice: PayChoice): Promise<void> {
    forget();
    return run(() => calls.pay(choice));
  }

  // returned asks after a payment the customer is back from approving on their bank's own page.
  function returned(reference: string): Promise<void> {
    forget();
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

  return { busy, declined, waiting, processing, problem, pay, returned, answer };
}
