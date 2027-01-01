// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { notices } from "@/__tests__/notices";
import { onPage } from "@/__tests__/onPage";
import { ApiError } from "@/api/http";
import { askAfter, payOnline, type PayChoice, type Tried } from "@/features/portal-pay/api";
import { MOST_APPROVALS, NOT_APPROVED, usePayOnline } from "@/features/portal-pay/composables/usePayOnline";
import { stripeFor, type Stripe } from "@/features/portal-pay/stripe";
import { en } from "@/content/locales/en";
import { leaveFor } from "@/utils/leave";

vi.mock("@/features/portal-pay/stripe", () => ({ stripeFor: vi.fn() }));
vi.mock("@/utils/leave", () => ({ leaveFor: vi.fn() }));

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.mocked(stripeFor).mockReset();
  vi.mocked(leaveFor).mockClear();
  vi.unstubAllGlobals();
});

const choice: PayChoice = { invoices: ["INV-0042"], amount: 95000, method: "card", token: "ctok_1" };
const done: Tried = { reference: "PAY-REF-1", status: "succeeded", number: "PAY-0007" };
const asked = new ApiError(402, "Your bank wants you to approve this payment.", "payment_requires_action", {
  client_secret: "pi_1_secret_2",
  reference: "PAY-REF-1",
});

// paying is the composable with calls that answer as given, Stripe's key as given ("" for the stand-in).
function paying(pay: () => Promise<Tried>, again: () => Promise<Tried>, key = "pk_test_1") {
  const hooks = { paid: vi.fn(), changed: vi.fn() };
  const calls = { pay: vi.fn(pay), askAfter: vi.fn(again), stripeKey: () => key };
  const { made: p, leave } = onPage(() => usePayOnline(hooks, calls));
  return { hooks, calls, p, leave };
}

// stripe is Stripe.js as far as the bank's window goes.
function stripe(handleNextAction: Stripe["handleNextAction"]): Stripe {
  return { handleNextAction: vi.fn(handleNextAction) } as unknown as Stripe;
}

describe("paying online", () => {
  it("takes an answer for the bank with nothing waiting as nothing, and asks nobody", async () => {
    const paid = vi.fn();
    const { made: p } = onPage(() =>
      usePayOnline({ paid, changed: vi.fn() }, { pay: payOnline, askAfter, stripeKey: () => "" }),
    );
    await p.answer(true);
    await p.answer(null);
    expect(fetchMock).not.toHaveBeenCalled();
    expect(paid).not.toHaveBeenCalled();
    expect([p.busy.value, p.declined.value, p.problem.value, p.processing.value]).toEqual([false, "", "", false]);
  });

  it("waits while the card field makes its token, then pays with it", async () => {
    const { hooks, calls, p } = paying(
      () => Promise.resolve(done),
      () => Promise.reject(new Error("not asked")),
    );
    let made!: (c: PayChoice) => void;
    const going = p.pay("card", () => new Promise<PayChoice>((resolve) => (made = resolve)));
    expect(p.busy.value).toBe(true);
    expect(calls.pay).not.toHaveBeenCalled();
    made(choice);
    await going;
    expect(calls.pay).toHaveBeenCalledWith(choice);
    expect(hooks.paid).toHaveBeenCalledWith(done);
    expect(p.busy.value).toBe(false);
  });

  it("pays nothing when the field could not make a token, which the field has said", async () => {
    const { hooks, calls, p } = paying(
      () => Promise.resolve(done),
      () => Promise.resolve(done),
    );
    await p.pay("card", () => Promise.resolve(null));
    expect(calls.pay).not.toHaveBeenCalled();
    expect(hooks.paid).not.toHaveBeenCalled();
    expect([p.busy.value, p.problem.value]).toEqual([false, ""]);
  });

  it("says the card couldn't be checked when the field fails outright", async () => {
    const { calls, p } = paying(
      () => Promise.resolve(done),
      () => Promise.resolve(done),
    );
    await p.pay("card", () => Promise.reject(new Error("Stripe.js broke")));
    expect(calls.pay).not.toHaveBeenCalled();
    expect([p.busy.value, p.problem.value]).toEqual([false, en.stripeField.unchecked.card]);
  });

  it("says a bank account couldn't be checked when its field fails outright, and keeps the way tried", async () => {
    const { calls, p } = paying(
      () => Promise.resolve(done),
      () => Promise.resolve(done),
    );
    expect(p.method.value).toBe("card");
    await p.pay("bank_account", () => Promise.reject(new Error("Stripe.js broke")));
    expect(calls.pay).not.toHaveBeenCalled();
    expect([p.busy.value, p.problem.value, p.method.value]).toEqual([
      false,
      en.stripeField.unchecked.bank_account,
      "bank_account",
    ]);
  });

  it("says in a notice why nothing was paid once the page has been left, and on the page alone while it is there", async () => {
    const declinedNow = new ApiError(402, "Your card was declined. Nothing was charged.", "payment_failed", {
      code: "card_declined",
    });
    const refuse: (() => void)[] = [];
    const { p, leave } = paying(
      () => new Promise<Tried>((_, no) => refuse.push(() => no(declinedNow))),
      () => Promise.resolve(done),
    );
    const first = p.pay("card", () => Promise.resolve(choice));
    await Promise.resolve();
    refuse[0]!();
    await first;
    expect([p.declined.value, notices()]).toEqual(["card_declined", []]);
    const second = p.pay("card", () => Promise.resolve(choice));
    await Promise.resolve();
    leave();
    refuse[1]!();
    await second;
    expect(notices()).toEqual(["Your card was declined. Nothing was charged."]);
  });

  it("says in a notice that a card was not checked, when the page was left while the field checked it", async () => {
    const { calls, p, leave } = paying(
      () => Promise.resolve(done),
      () => Promise.resolve(done),
    );
    let broke!: (e: Error) => void;
    const going = p.pay("card", () => new Promise<PayChoice>((_, no) => (broke = no)));
    leave();
    broke(new Error("the field has gone"));
    await going;
    expect(calls.pay).not.toHaveBeenCalled();
    expect(notices()).toEqual([en.stripeField.unchecked.card]);
  });

  it("opens the bank's window with Stripe.js under Stripe, then asks after the payment", async () => {
    const s = stripe(() => Promise.resolve({}));
    vi.mocked(stripeFor).mockResolvedValue(s);
    const { hooks, calls, p } = paying(
      () => Promise.reject(asked),
      () => Promise.resolve(done),
    );
    await p.pay("card", () => Promise.resolve(choice));
    expect(stripeFor).toHaveBeenCalledWith("pk_test_1");
    expect(s.handleNextAction).toHaveBeenCalledWith({ clientSecret: "pi_1_secret_2" });
    expect(calls.askAfter).toHaveBeenCalledWith("PAY-REF-1");
    expect(hooks.paid).toHaveBeenCalledWith(done);
    // The window was Stripe's, and the page opens none of its own.
    expect(p.waiting.value).toBeNull();
  });

  it("asks after the payment when Stripe cannot open the window, and says what the server answers", async () => {
    vi.mocked(stripeFor).mockResolvedValue(stripe(() => Promise.reject(new Error("no longer waits"))));
    const declinedNow = new ApiError(402, "Declined.", "payment_failed", {
      code: "payment_intent_authentication_failure",
    });
    const { calls, p } = paying(
      () => Promise.reject(asked),
      () => Promise.reject(declinedNow),
    );
    await p.pay("card", () => Promise.resolve(choice));
    expect(calls.askAfter).toHaveBeenCalledTimes(1);
    expect(p.declined.value).toBe("payment_intent_authentication_failure");
  });

  it("says Stripe.js could not be loaded for the bank's window, and asks after nothing", async () => {
    vi.mocked(stripeFor).mockResolvedValue(null);
    const { calls, p } = paying(
      () => Promise.reject(asked),
      () => Promise.resolve(done),
    );
    await p.pay("card", () => Promise.resolve(choice));
    expect(calls.askAfter).not.toHaveBeenCalled();
    expect([p.busy.value, p.problem.value, p.declined.value]).toEqual([false, en.stripeField.unreachable.card, ""]);
  });

  it("stops opening the bank's window after the most it is opened for, and says the payment was not approved", async () => {
    const s = stripe(() => Promise.resolve({}));
    vi.mocked(stripeFor).mockResolvedValue(s);
    const { hooks, calls, p } = paying(
      () => Promise.reject(asked),
      () => Promise.reject(asked),
    );
    await p.pay("card", () => Promise.resolve(choice));
    expect(s.handleNextAction).toHaveBeenCalledTimes(MOST_APPROVALS);
    expect(calls.askAfter).toHaveBeenCalledTimes(MOST_APPROVALS);
    expect(hooks.paid).not.toHaveBeenCalled();
    expect([p.busy.value, p.declined.value]).toEqual([false, NOT_APPROVED]);
  });

  it.each([
    ["another payment of the invoice is on its way", 409, "conflict", "INV-0042 is being paid just now.", {}],
    ["another was made in its place", 402, "payment_failed", "The payment was called off.", { code: "replaced" }],
    ["it was left too long at PayPal", 402, "payment_failed", "The payment was called off.", { code: "left" }],
  ])(
    "says a payment refused as %s as the server does, and has the page read again",
    async (_, at, code, says, details) => {
      const { hooks, p } = paying(
        () => Promise.reject(new ApiError(at, says, code, details)),
        () => Promise.reject(new Error("not asked")),
      );
      await p.pay("card", () => Promise.resolve(choice));
      expect([p.problem.value, p.declined.value, p.busy.value]).toEqual([says, "", false]);
      expect(hooks.changed).toHaveBeenCalledOnce();
      expect(hooks.paid).not.toHaveBeenCalled();
    },
  );

  it("leaves the bank's window to the page under the stand-in", async () => {
    const { calls, p } = paying(
      () => Promise.reject(asked),
      () => Promise.resolve(done),
      "",
    );
    await p.pay("card", () => Promise.resolve(choice));
    expect(stripeFor).not.toHaveBeenCalled();
    expect(calls.askAfter).not.toHaveBeenCalled();
    expect(p.waiting.value).toEqual({ secret: "pi_1_secret_2", reference: "PAY-REF-1" });
  });
});

describe("paying with PayPal", () => {
  const byPayPal: PayChoice = { invoices: ["INV-0042"], amount: 95000, method: "paypal", token: "" };
  const opens = new ApiError(402, "PayPal opens, to approve this payment.", "payment_requires_action", {
    approve_url: "https://www.paypal.com/checkoutnow?token=5O190127TN364715T",
    reference: "PAY-REF-1",
  });

  it.each([
    ["Stripe", "pk_test_1"],
    ["the stand-in", ""],
  ])(
    "leaves for PayPal's page the server names under %s, and stays busy until the browser has gone",
    async (_, key) => {
      const { hooks, calls, p } = paying(
        () => Promise.reject(opens),
        () => Promise.resolve(done),
        key,
      );
      await p.pay("paypal", () => Promise.resolve(byPayPal));
      expect(calls.pay).toHaveBeenCalledWith(byPayPal);
      expect(leaveFor).toHaveBeenCalledWith("https://www.paypal.com/checkoutnow?token=5O190127TN364715T");
      expect(stripeFor).not.toHaveBeenCalled();
      expect(calls.askAfter).not.toHaveBeenCalled();
      expect(hooks.paid).not.toHaveBeenCalled();
      expect([p.busy.value, p.method.value, p.waiting.value, p.declined.value, p.problem.value]).toEqual([
        true,
        "paypal",
        null,
        "",
        "",
      ]);
    },
  );

  it("asks after a payment back from PayPal's page, which takes it, and says it is made", async () => {
    const { hooks, calls, p } = paying(
      () => Promise.reject(new Error("not paid again")),
      () => Promise.resolve(done),
    );
    await p.returned("PAY-REF-1", "paypal");
    expect(calls.askAfter).toHaveBeenCalledWith("PAY-REF-1");
    expect(hooks.paid).toHaveBeenCalledWith(done);
    expect([p.busy.value, p.method.value]).toEqual([false, "paypal"]);
  });

  it("says PayPal is still at it when PayPal holds the payment back, and what PayPal declined", async () => {
    const held = paying(
      () => Promise.reject(new Error("not paid again")),
      () => Promise.resolve({ reference: "PAY-REF-1", status: "processing", number: "" }),
    );
    await held.p.returned("PAY-REF-1", "paypal");
    expect(held.hooks.paid).not.toHaveBeenCalled();
    expect([held.p.processing.value, held.p.method.value]).toEqual([true, "paypal"]);

    const declinedNow = new ApiError(402, "PayPal declined the payment. Nothing was charged.", "payment_failed", {
      code: "instrument_declined",
      reference: "PAY-REF-1",
    });
    const no = paying(
      () => Promise.reject(new Error("not paid again")),
      () => Promise.reject(declinedNow),
    );
    await no.p.returned("PAY-REF-1", "paypal");
    expect([no.p.declined.value, no.p.method.value, no.p.busy.value]).toEqual(["instrument_declined", "paypal", false]);
  });

  it("takes a payment asked after with no way named as a card's", async () => {
    const { p } = paying(
      () => Promise.reject(new Error("not paid again")),
      () => Promise.resolve(done),
    );
    await p.returned("PAY-REF-1");
    expect(p.method.value).toBe("card");
  });
});
