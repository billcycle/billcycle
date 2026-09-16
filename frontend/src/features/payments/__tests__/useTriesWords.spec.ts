// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";
import { createApp, defineComponent, h } from "vue";

import { useTriesWords } from "@/features/payments/composables/useTriesWords";
import { i18n } from "@/i18n";

import { declinedTry, palKept, retryingAutopay } from "./payments";

// The words, as a page that uses them has them.
function words(): ReturnType<typeof useTriesWords> {
  let got: ReturnType<typeof useTriesWords> | null = null;
  const app = createApp(
    defineComponent({
      setup() {
        got = useTriesWords();
        return () => h("div");
      },
    }),
  );
  app.use(i18n);
  app.mount(document.createElement("div"));
  return got!;
}

describe("autopay's tries in words", () => {
  // Settings allow seven tries at most, but staff's Try now adds its own, so a place past the words is numbered.
  it.each([
    [1, "first"],
    [3, "third"],
    [4, "fourth"],
    [10, "tenth"],
    [11, "11th"],
    [22, "22nd"],
  ])("name try %i's place as %s", (n, place) => {
    expect(words().nth(n)).toBe(place);
  });
});

// A payment the bank, or PayPal, wanted the customer to approve is said in BillCycle's words, as Stripe words it for the
// developer, and what it leaves is the invoice kept due for them to pay, with no try after it.
describe("a try the bank wanted the customer to approve", () => {
  const offSession =
    "This payment requires authentication. If the customer is off session, ask them to return to your application and complete the payment.";

  it("says why in BillCycle's words, and any other in the bank's", () => {
    const w = words();
    expect([
      w.reason({ code: "authentication_required", reason: offSession, method: "card" }),
      w.reason({ code: "authentication_required", reason: "", method: "paypal" }),
      w.reason({ code: "insufficient_funds", reason: "Your card has insufficient funds.", method: "card" }),
    ]).toEqual([
      "The bank wants the customer to approve this payment themselves.",
      "PayPal wants the customer to approve this payment themselves.",
      "Your card has insufficient funds.",
    ]);
    expect(w.result(declinedTry(1, 2, { code: "authentication_required", reason: offSession }))).toBe(
      "declined. The bank wants the customer to approve this payment themselves.",
    );
  });

  it("says autopay tries no more, and whether the contact was emailed the invoice", () => {
    const w = words();
    expect([w.approveLeft("Dana Whitlock", true), w.approveLeft("Dana Whitlock", false)]).toEqual([
      "Autopay can't, so it doesn't try again: the invoice stays due, and Dana Whitlock was emailed its link to pay it.",
      "Autopay can't, so it doesn't try again: the invoice stays due for Dana Whitlock to pay.",
    ]);
  });

  it("asks the customer to pay the invoice, not for another card, by a card or by PayPal alike", () => {
    const w = words();
    const approving = (more = {}) =>
      retryingAutopay({
        state: "kept_due",
        next: "",
        tries: [declinedTry(1, 2, { code: "authentication_required", ...more })],
      });
    const asked = [approving(), approving(declinedPal)].map((a) => w.failed(a));
    expect(asked.map((m) => w.askFor(m))).toEqual(["Ask to pay this invoice", "Ask to pay this invoice"]);
    expect(asked.map((m) => w.asked("Dana", m))).toEqual([
      "Dana was emailed the invoice's link to pay it.",
      "Dana was emailed the invoice's link to pay it.",
    ]);
  });
});

// A PayPal account autopay could not charge, as its tries name it, and the same with the address PayPal did not say.
const declinedPal = { method: "paypal" as const, card: "", last4: "", payer_email: "stay@blueheroninn.example" };

describe("what autopay could not charge, in words", () => {
  const card = retryingAutopay();
  const bank = retryingAutopay({
    tries: [declinedTry(1, 2, { method: "bank_account", card: "", bank: "Ledyard Bank", last4: "3307" })],
  });
  const pal = retryingAutopay({ tries: [declinedTry(1, 2, declinedPal)], method: palKept });
  const palNoAddress = retryingAutopay({ tries: [declinedTry(1, 2, { ...declinedPal, payer_email: "" })] });

  it("is what the latest declined try charged, or before any, what autopay charges, or a card", () => {
    const w = words();
    expect(w.failed(pal)).toMatchObject({ method: "paypal", payer_email: "stay@blueheroninn.example" });
    expect(w.failed(retryingAutopay({ tries: [], method: palKept }))).toEqual({
      method: "paypal",
      payer_email: palKept.email,
    });
    expect(w.failed(retryingAutopay({ tries: [], method: null }))).toEqual({ method: "card", payer_email: "" });
    expect(w.failed(null)).toEqual({ method: "card", payer_email: "" });
  });

  it("names it as the emails do: the card, the bank account, or PayPal by its address", () => {
    const w = words();
    expect([card, bank, pal, palNoAddress].map((a) => w.what(w.failed(a)))).toEqual([
      "the card",
      "the bank account",
      "PayPal (stay@blueheroninn.example)",
      "PayPal",
    ]);
  });

  it("asks for another by it, and says the contact was emailed", () => {
    const w = words();
    expect([card, bank, pal].map((a) => w.askFor(w.failed(a)))).toEqual([
      "Ask for a new card",
      "Ask for another bank account",
      "Ask to update PayPal",
    ]);
    expect([card, bank, pal].map((a) => w.asked("Dana", w.failed(a)))).toEqual([
      "Dana was emailed for a new card.",
      "Dana was emailed for another bank account.",
      "Dana was emailed to update PayPal (stay@blueheroninn.example).",
    ]);
  });

  it("says what comes next, with the contact asked to update it", () => {
    const w = words();
    expect(w.comesNext("2026-12-09", "2026-12-15", "Dana", true, w.failed(pal))).toBe(
      "BillCycle tries again on December 9, 2026, then on Dec 15; Dana has been asked to update PayPal (stay@blueheroninn.example).",
    );
    expect(w.comesNext("2026-12-09", "", "Dana", true, w.failed(bank))).toBe(
      "BillCycle tries again on December 9, 2026; Dana has been asked to update the bank account.",
    );
    expect(w.comesNext("2026-12-09", "", "Dana", true, w.failed(card))).toBe(
      "BillCycle tries again on December 9, 2026; Dana has been asked to update the card.",
    );
    expect(w.comesNext("2026-12-09", "2026-12-15", "Dana", false, w.failed(pal))).toBe(
      "BillCycle tries again on December 9, 2026, then on Dec 15.",
    );
    expect(w.comesNext("2026-12-09", "", "Dana", false, w.failed(pal))).toBe(
      "BillCycle tries again on December 9, 2026.",
    );
    expect(w.comesNext("", "", "Dana", true, w.failed(pal))).toBe("There is no try left to make.");
  });

  it("says what the last try leaves, and what starts autopay again: an update, or for PayPal another method", () => {
    const w = words();
    const both = (a: typeof card) => [
      w.after(a),
      w.after({ ...a, after_last: "uncollectible" }),
      w.afterThat(a),
      w.afterThat({ ...a, after_last: "uncollectible" }),
      w.gaveUp("kept_due", true, "Harbor & Pine Dental", w.failed(a)),
      w.gaveUp("uncollectible", true, "Harbor & Pine Dental", w.failed(a)),
    ];
    expect(both(bank)).toEqual([
      "After the fourth try fails, the invoice stays due and autopay is paused for Harbor & Pine Dental until they update the bank account.",
      "After the fourth try fails, the invoice is marked uncollectible and autopay is paused for Harbor & Pine Dental until they update the bank account.",
      "After that the invoice stays due and autopay is paused until the bank account is updated.",
      "After that the invoice is marked uncollectible and autopay is paused until the bank account is updated.",
      "That was the last try, so the invoice stays due, and autopay is paused for Harbor & Pine Dental until they update the bank account.",
      "That was the last try, so the invoice is marked uncollectible, and autopay is paused for Harbor & Pine Dental until they update the bank account.",
    ]);
    expect(both(pal)).toEqual([
      "After the fourth try fails, the invoice stays due and autopay is paused for Harbor & Pine Dental until they choose another method for it.",
      "After the fourth try fails, the invoice is marked uncollectible and autopay is paused for Harbor & Pine Dental until they choose another method for it.",
      "After that the invoice stays due and autopay is paused until another method is chosen for it.",
      "After that the invoice is marked uncollectible and autopay is paused until another method is chosen for it.",
      "That was the last try, so the invoice stays due, and autopay is paused for Harbor & Pine Dental until they choose another method for it.",
      "That was the last try, so the invoice is marked uncollectible, and autopay is paused for Harbor & Pine Dental until they choose another method for it.",
    ]);
    expect(both(card)[4]).toBe(
      "That was the last try, so the invoice stays due, and autopay is paused for Harbor & Pine Dental until they update the card.",
    );
    // With autopay no longer paused, the invoice alone.
    expect([
      w.gaveUp("kept_due", false, "Harbor & Pine Dental", w.failed(pal)),
      w.gaveUp("uncollectible", false, "Harbor & Pine Dental", w.failed(pal)),
    ]).toEqual([
      "That was the last try, so the invoice stays due.",
      "That was the last try, so the invoice is marked uncollectible.",
    ]);
  });
});
