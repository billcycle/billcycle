// SPDX-License-Identifier: Apache-2.0
import { ref } from "vue";

import { isRefusal } from "@/api/http";
import { usePageRouter } from "@/composables/usePageRouter";
import { useWhyNot } from "@/composables/useWhyNot";
import type { Agreeing } from "@/features/portal-autopay/api";
import { saveMethod, setupReturned } from "@/features/portal-methods/api";
import type { SavedMethod } from "@/features/portal-pay/api";

// NOT_SAVED is the code a PayPal account is said not saved with when the server names none.
export const NOT_SAVED = "not_saved";

// PayPalBack is a customer back from PayPal's page, where they went to save a PayPal account: the saving's reference
// (?saving=), and whether they gave up there (cancelled=1).
export interface PayPalBack {
  saving: string;
  left: boolean;
}

// What the page is told: that the PayPal account was saved; that the server refused it because the ways offered, or
// the words agreed to for autopay, have changed since the page read them, for the page to read them again; and that a
// try ended with nothing saved, or that the customer came back from PayPal's page without saving, for the page to
// bring its window back with why. The page says whether that window is open (seen): a customer who has closed it before
// PayPal's address came has put PayPal aside, and is not taken there.
export interface SavePayPalHooks {
  saved: (m: SavedMethod) => void | Promise<void>;
  changed: () => void | Promise<void>;
  back: () => void;
  seen: () => boolean;
}

// useSavePayPal is saving a PayPal account as Payment methods and Turning autopay on do it, as useSaveMethod is saving a
// card: PayPal's own page takes the account, so the server is asked to save one, with what the customer agreed to for
// autopay to charge it, when they did, and answers with PayPal's page, and the browser goes there, busy until it has
// left. PayPal sends the customer back to the page they left (Payment methods, or the subscription autopay was turned
// on from) with the saving's reference (?saving=), which the page then asks after (returned), and the server saves the
// account, turning autopay on with it as agreed. One who gave up on PayPal's page comes back with cancelled=1 as well
// (cancelled), and nothing is asked after.
//
//	busy      the account is being saved, or the browser is leaving for PayPal, and PayPal's button waits
//	declined  the code of an account PayPal would not save, for the page to say plainly; "" while none is
//	problem   anything else that went wrong, in the server's words
//	left      the customer came back from PayPal's page without saving, which the page says
//
// Each try starts by forgetting what came of the last.
export function useSavePayPal(hooks: SavePayPalHooks) {
  const router = usePageRouter();
  const whyNot = useWhyNot();
  const busy = ref(false);
  const declined = ref("");
  const problem = ref("");
  const left = ref(false);
  // Whether the browser is leaving for PayPal's page, which keeps the button waiting until it has gone.
  let leaving = false;

  const text = (v: unknown): string => (typeof v === "string" ? v : "");

  function forget(): void {
    declined.value = "";
    problem.value = "";
    left.value = false;
  }

  // run asks, and leaves for PayPal's page when the answer is that PayPal is to take the account and that is still
  // wanted; any other refusal is said in the page's window.
  async function run(ask: () => Promise<SavedMethod>, wanted: () => boolean = () => true): Promise<void> {
    busy.value = true;
    try {
      await hooks.saved(await ask());
    } catch (e) {
      const away = isRefusal(e, "payment_requires_action") ? text(e.details.approve_url) : "";
      if (away) {
        if (wanted()) {
          leaving = true;
          await router.leaveFor(away);
        }
        return;
      }
      const message = whyNot(e);
      if (isRefusal(e, "payment_failed")) {
        declined.value = text(e.details.code) || NOT_SAVED;
      } else {
        problem.value = message;
        if (isRefusal(e, "validation_failed") || isRefusal(e, "words_changed")) {
          await hooks.changed();
        }
      }
      hooks.back();
    } finally {
      busy.value = leaving;
    }
  }

  // start asks the server to save the customer's PayPal account, which sends the browser to PayPal's page: for autopay
  // to charge, as agreed to (autopay), when it is; and from the subscription with ID subscription, which PayPal's page
  // sends them back to, 0 for Payment methods.
  function start(autopay?: Agreeing, subscription = 0): Promise<void> {
    forget();
    return run(
      () =>
        saveMethod({
          method: "paypal",
          token: "",
          replaces: 0,
          ...(autopay ? { autopay } : {}),
          ...(subscription ? { subscription } : {}),
        }),
      hooks.seen,
    );
  }

  // returned asks after the saving whose reference is setup, which the customer is back from PayPal's page with: the
  // server saves the account PayPal now has, or says why it does not.
  function returned(setup: string): Promise<void> {
    forget();
    return run(() => setupReturned(setup, 0));
  }

  // cancelled is the customer back from PayPal's page having given up there: nothing was saved, which the page's
  // window says, with PayPal's button to try again.
  function cancelled(): void {
    forget();
    left.value = true;
    hooks.back();
  }

  return { busy, declined, problem, left, forget, start, returned, cancelled };
}
