// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import { notSaved } from "@/features/portal-methods/declined";
import type { PayMethod } from "@/features/portal-pay/api";
import { NOT_APPROVED } from "@/features/portal-pay/composables/usePayOnline";

describe("what is said of a card or bank account not saved", () => {
  it.each<[string, PayMethod, string | null]>([
    ["", "card", null],
    ["card_declined", "card", "Your card was declined. Nothing was saved. Try another card."],
    ["do_not_honor", "card", "Your card was declined. Nothing was saved. Try another card."],
    [
      "incorrect_cvc",
      "card",
      "Your card was declined. Your bank said the security code is wrong, and nothing was saved. Try another card.",
    ],
    [
      "setup_intent_authentication_failure",
      "card",
      "The card wasn't approved. Your bank didn't approve it, and nothing was saved. Try another card.",
    ],
    [
      NOT_APPROVED,
      "card",
      "The card wasn't approved. Nothing was saved. Save it again to approve it, or try another card.",
    ],
    [
      "card_details",
      "card",
      "Those card details can't be used. Nothing was saved. Type them in again, or try another card.",
    ],
    [
      "bank_not_verified",
      "bank_account",
      "Your bank account wasn't saved. Your bank couldn't confirm the account at once, and nothing was saved. Try again, or another bank account.",
    ],
    [
      "card_details",
      "bank_account",
      "Those bank details can't be used. Nothing was saved. Try again, or another bank account.",
    ],
  ])("says %s for a %s", (code, method, words) => {
    const d = notSaved(code, method);
    expect(d ? `${d.title} ${d.rest}` : null).toBe(words);
  });
});
