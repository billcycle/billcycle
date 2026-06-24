// SPDX-License-Identifier: Apache-2.0
import { ref } from "vue";

import { errorMessage, isRefusal } from "@/api/http";
import { saveMethod, setupReturned } from "@/features/portal-methods/api";
import type { SavedMethod } from "@/features/portal-pay/api";
import { leaveFor } from "@/utils/leave";

// NOT_SAVED is the code a PayPal account is said not saved with when the server names none.
export const NOT_SAVED = "not_saved";

// What the page is told: that the PayPal account was saved; that the server refused it because the ways offered have
// changed since the page read them, for the page to read them again; and that a try ended with nothing saved, or that
// the customer came back from PayPal's page without saving, for the page to bring its window back with why.
export interface SavePayPalHooks {
  saved: (m: SavedMethod) => void | Promise<void>;
  changed: () => void | Promise<void>;
  back: () => void;
}

// useSavePayPal is saving a PayPal account as Payment methods does it, as useSaveMethod is saving a card: PayPal's own
// page takes the account, so the server is asked to save one, answers with PayPal's page, and the browser goes there,
// busy until it has left. PayPal sends the customer back to Payment methods with the saving's reference (?saving=),
// which the page then asks after (returned), and the server saves the account. One who gave up on PayPal's page comes
// back with cancelled=1 as well (cancelled), and nothing is asked after.
//
//	busy      the account is being saved, or the browser is leaving for PayPal, and PayPal's button waits
//	declined  the code of an account PayPal would not save, for the page to say plainly; "" while none is
//	problem   anything else that went wrong, in the server's words
//	left      the customer came back from PayPal's page without saving, which the page says
//
// Each try starts by forgetting what came of the last.
export function useSavePayPal(hooks: SavePayPalHooks) {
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

  // run asks, and leaves for PayPal's page when the answer is that PayPal is to take the account; any other refusal is
  // said in the page's window.
  async function run(ask: () => Promise<SavedMethod>): Promise<void> {
    busy.value = true;
    try {
      await hooks.saved(await ask());
    } catch (e) {
      const away = isRefusal(e, "payment_requires_action") ? text(e.details.approve_url) : "";
      if (away) {
        leaving = true;
        leaveFor(away);
        return;
      }
      if (isRefusal(e, "payment_failed")) {
        declined.value = text(e.details.code) || NOT_SAVED;
      } else {
        problem.value = errorMessage(e);
        if (isRefusal(e, "validation_failed")) {
          await hooks.changed();
        }
      }
      hooks.back();
    } finally {
      busy.value = leaving;
    }
  }

  // start asks the server to save the customer's PayPal account, which sends the browser to PayPal's page.
  function start(): Promise<void> {
    forget();
    return run(() => saveMethod({ method: "paypal", token: "", replaces: 0 }));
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
