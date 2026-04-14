// SPDX-License-Identifier: Apache-2.0
import { ref } from "vue";

import { errorMessage, isRefusal } from "@/api/http";
import { saveMethod, setupReturned } from "@/features/portal-methods/api";
import { answerForBank, type PayMethod, type SavedMethod } from "@/features/portal-pay/api";
import { bankWindow, MOST_APPROVALS, NOT_APPROVED, type Waiting } from "@/features/portal-pay/composables/usePayOnline";
import { t } from "@/i18n";

// What the page is told: that a card or bank account was saved, in the place of the saved method with ID replaces (0
// for none); that the server refused what was chosen because the ways offered have changed since the page read them,
// for the page to read them again; that the bank's window is opening, for the page to put away its own window, whose
// hold on the keyboard would keep the customer from answering their bank; and that a try ended with nothing saved, for
// the page to bring its window back with why.
export interface SaveHooks {
  saved: (m: SavedMethod, replaces: number) => void | Promise<void>;
  changed: () => void | Promise<void>;
  away: () => void;
  back: () => void;
}

// useSaveMethod is saving a card or bank account as Payment methods does it, as usePayOnline is paying: the field's
// token is sent, a card whose bank wants it approved opens the bank's window (Stripe's, under the key stripeKey()
// answers; the stand-in's, through waiting, when it answers ""), and the setup is asked after once the window is
// answered.
//
//	busy      the card is being checked or saved, and the save button says so and waits
//	declined  the provider's code for a card the bank declined, "card_details" for details it could not use, or
//	          NOT_APPROVED for a bank's window closed unanswered, for the page to say plainly; "" while none is
//	waiting   a card the bank wants approved, for the page to open the stand-in's bank window over itself; null
//	          otherwise, and always under Stripe, whose Stripe.js opens the bank's own window
//	problem   anything else that went wrong, in the server's words, or that Stripe.js could not be loaded
//	method    the way the last try saved, a card or a bank account, which what is said of it follows
//
// Each try starts by forgetting what came of the last.
export function useSaveMethod(hooks: SaveHooks, stripeKey: () => string) {
  const busy = ref(false);
  const declined = ref("");
  const waiting = ref<Waiting | null>(null);
  const problem = ref("");
  const method = ref<PayMethod>("card");
  // The saved method the card or account being saved takes the place of, 0 for none, which its setup is asked after
  // with once the bank has been answered.
  let replaces = 0;

  const text = (v: unknown): string => (typeof v === "string" ? v : "");

  function forget(): void {
    declined.value = "";
    problem.value = "";
  }

  // approval is what a card the bank wants approved waits with, its setup as the reference; null for any other answer.
  function approval(e: unknown): Waiting | null {
    return isRefusal(e, "payment_requires_action")
      ? { secret: text(e.details.client_secret), reference: text(e.details.setup) }
      : null;
  }

  async function refused(e: unknown): Promise<void> {
    const w = approval(e);
    if (w) {
      waiting.value = w;
      hooks.away();
      return;
    }
    if (isRefusal(e, "payment_failed")) {
      declined.value = text(e.details.code) || "card_declined";
    } else if (isRefusal(e, "card_details")) {
      declined.value = "card_details";
    } else {
      problem.value = errorMessage(e);
      if (isRefusal(e, "validation_failed")) {
        await hooks.changed();
      }
    }
    hooks.back();
  }

  // run asks, and while the answer is a card the bank wants approved under Stripe, opens the bank's window and asks
  // after the setup again, up to MOST_APPROVALS windows.
  async function run(ask: () => Promise<SavedMethod>): Promise<void> {
    busy.value = true;
    try {
      for (let windows = 0; ; windows++) {
        try {
          await hooks.saved(await ask(), replaces);
          return;
        } catch (e) {
          const w = approval(e);
          const key = stripeKey();
          if (!w || !key) {
            await refused(e);
            return;
          }
          if (windows >= MOST_APPROVALS) {
            declined.value = NOT_APPROVED;
            hooks.back();
            return;
          }
          hooks.away();
          if (!(await bankWindow(key, w.secret))) {
            problem.value = t("stripeField.unreachable.card");
            hooks.back();
            return;
          }
          ask = () => setupReturned(w.reference, replaces);
        }
      }
    } finally {
      busy.value = false;
    }
  }

  // save saves by way the token choose answers, made by the field of that way of what was typed or chosen, in the
  // place of the saved method with ID replacing, 0 for none; choose answers null when the field could not make one,
  // and has said why. The save button waits while the field checks what was typed, as it does while saving.
  async function save(way: PayMethod, replacing: number, choose: () => Promise<string | null>): Promise<void> {
    forget();
    method.value = way;
    replaces = replacing;
    busy.value = true;
    let token: string | null = null;
    try {
      token = await choose();
    } catch {
      problem.value = t(`stripeField.unchecked.${way}`);
    }
    if (!token) {
      busy.value = false;
      return;
    }
    const made = token;
    await run(() => saveMethod({ method: way, token: made, replaces: replacing }));
  }

  // returned asks after a card being saved by setup, in the place of the saved method with ID replacing, which the
  // customer is back from approving on their bank's own page.
  function returned(setup: string, replacing: number): Promise<void> {
    forget();
    method.value = "card";
    replaces = replacing;
    return run(() => setupReturned(setup, replacing));
  }

  // answer is the customer's answer in the development stand-in's bank window, null for a window closed unanswered:
  // the stand-in is told, and the setup asked after, as it is after a real bank's window. A window closed unanswered
  // approves nothing, and the page says so.
  async function answer(approve: boolean | null): Promise<void> {
    const w = waiting.value;
    waiting.value = null;
    if (!w) {
      return;
    }
    if (approve === null) {
      declined.value = NOT_APPROVED;
      hooks.back();
      return;
    }
    await run(async () => {
      await answerForBank(w.secret, approve);
      return setupReturned(w.reference, replaces);
    });
  }

  return { busy, declined, waiting, problem, method, forget, save, returned, answer };
}
