// SPDX-License-Identifier: Apache-2.0
import { nextTick, ref } from "vue";

import { errorMessage, isRefusal } from "@/api/http";
import { useWhyNot } from "@/composables/useWhyNot";
import type { Agreeing } from "@/features/portal-autopay/api";
import { saveMethod, setupReturned } from "@/features/portal-methods/api";
import { answerForBank, type PayMethod, type SavedMethod } from "@/features/portal-pay/api";
import { bankWindow, MOST_APPROVALS, NOT_APPROVED, type Waiting } from "@/features/portal-pay/composables/usePayOnline";
import { t } from "@/i18n";

// AGREED is where what the customer agreed to for autopay waits while their bank's own page is open.
const AGREED = "billcycle.autopay-agreed";

// kept is what the customer agreed to before their bank's own page, if anything was, and is whole.
function kept(): Agreeing | undefined {
  try {
    const a: unknown = JSON.parse(sessionStorage.getItem(AGREED) ?? "null");
    if (a && typeof a === "object" && "charge_on" in a && "words" in a) {
      const { charge_on: on, words } = a;
      if ((on === "issued" || on === "due") && typeof words === "string" && words) {
        return { charge_on: on, words };
      }
    }
  } catch {
    // Nothing whole was kept.
  }
  return undefined;
}

// What the page is told: that a card or bank account was saved, in the place of the saved method with ID replaces (0
// for none), and whether autopay was agreed to for it; that the server refused what was chosen because the ways offered have changed since the page read them,
// for the page to read them again; that the bank's window is opening, for the page to put away its own window, whose
// hold on the keyboard would keep the customer from answering their bank; and that a try ended with nothing saved, for
// the page to bring its window back with why; and, for one saved for autopay, that the words agreed to have changed
// since the page showed them, with the words as they are now, for the page to show and ask again. The page says whether
// that window is open (seen): what is refused once the customer has closed it is said in a notice.
export interface SaveHooks {
  saved: (m: SavedMethod, replaces: number, agreed: boolean) => void | Promise<void>;
  changed: () => void | Promise<void>;
  away: () => void;
  back: () => void;
  wordsChanged?: (words: string) => void;
  seen: () => boolean;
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
//
// A bank whose approval is a page of its own sends the customer back to Payment methods, the page reloaded, which
// asks after the setup with returned. What the customer agreed to for autopay is kept for it in the tab's session
// storage until then, as the words they read are the words the server is to keep, and no address should carry them.
export function useSaveMethod(hooks: SaveHooks, stripeKey: () => string) {
  const whyNot = useWhyNot(hooks.seen);
  const busy = ref(false);
  const declined = ref("");
  const waiting = ref<Waiting | null>(null);
  const problem = ref("");
  const method = ref<PayMethod>("card");
  // The saved method the card or account being saved takes the place of, 0 for none, and what the customer agreed to
  // for autopay to charge it, which its setup is asked after with once the bank has been answered.
  let replaces = 0;
  let agreed: Agreeing | undefined;
  const keep = (a: Agreeing | undefined): void => {
    try {
      if (a) {
        sessionStorage.setItem(AGREED, JSON.stringify(a));
      } else {
        sessionStorage.removeItem(AGREED);
      }
    } catch {
      // Storage refused (a private window's, say) loses only the agreement over a bank's own page.
    }
  };
  const returnedTo = (setup: string): Promise<SavedMethod> =>
    agreed ? setupReturned(setup, replaces, agreed) : setupReturned(setup, replaces);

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
    } else if (isRefusal(e, "words_changed")) {
      problem.value = errorMessage(e);
      hooks.wordsChanged?.(text(e.details.words));
    } else if (isRefusal(e, "card_details")) {
      declined.value = "card_details";
    } else {
      problem.value = errorMessage(e);
      if (isRefusal(e, "validation_failed")) {
        await hooks.changed();
      }
    }
    hooks.back();
    // The window brought back is open once the page has been drawn again.
    await nextTick();
    whyNot(e);
  }

  // run asks, and while the answer is a card the bank wants approved under Stripe, opens the bank's window and asks
  // after the setup again, up to MOST_APPROVALS windows.
  async function run(ask: () => Promise<SavedMethod>): Promise<void> {
    busy.value = true;
    try {
      for (let windows = 0; ; windows++) {
        try {
          const m = await ask();
          keep(undefined);
          await hooks.saved(m, replaces, !!agreed);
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
          ask = () => returnedTo(w.reference);
        }
      }
    } finally {
      busy.value = false;
    }
  }

  // save saves by way the token choose answers, made by the field of that way of what was typed or chosen, in the
  // place of the saved method with ID replacing, 0 for none, for autopay to charge once saved when autopay says what
  // the customer agreed to; choose answers null when the field could not make one, and has said why. The save button
  // waits while the field checks what was typed, as it does while saving. A field left while it checks makes none, and
  // what it says then nobody reads.
  async function save(
    way: PayMethod,
    replacing: number,
    choose: () => Promise<string | null>,
    autopay?: Agreeing,
  ): Promise<void> {
    forget();
    method.value = way;
    replaces = replacing;
    agreed = autopay;
    keep(autopay);
    busy.value = true;
    let token: string | null = null;
    try {
      token = await choose();
    } catch {
      problem.value = t(`stripeField.unchecked.${way}`);
    }
    if (!token) {
      busy.value = false;
      whyNot(null, t(`stripeField.unchecked.${way}`));
      return;
    }
    const made = token;
    await run(() =>
      saveMethod(
        autopay
          ? { method: way, token: made, replaces: replacing, autopay }
          : { method: way, token: made, replaces: replacing },
      ),
    );
  }

  // returned asks after a card being saved by setup, in the place of the saved method with ID replacing, which the
  // customer is back from approving on their bank's own page, with what they agreed to for autopay before they went.
  function returned(setup: string, replacing: number): Promise<void> {
    forget();
    method.value = "card";
    replaces = replacing;
    agreed = kept();
    keep(undefined);
    return run(() => returnedTo(setup));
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
      return returnedTo(w.reference);
    });
  }

  return { busy, declined, waiting, problem, method, forget, save, returned, answer };
}
