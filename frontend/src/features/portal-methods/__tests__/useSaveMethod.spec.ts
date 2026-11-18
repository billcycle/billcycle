// SPDX-License-Identifier: Apache-2.0
import { flushPromises } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, asked, held, sent, type Answers } from "@/__tests__/answer";
import { notices } from "@/__tests__/notices";
import { onPage } from "@/__tests__/onPage";
import { json } from "@/__tests__/staff";
import { en } from "@/content/locales/en";
import { useSaveMethod } from "@/features/portal-methods/composables/useSaveMethod";
import type { SavedMethod } from "@/features/portal-pay/api";
import { MOST_APPROVALS, NOT_APPROVED } from "@/features/portal-pay/composables/usePayOnline";
import { stripeFor, type Stripe } from "@/features/portal-pay/stripe";

vi.mock("@/features/portal-pay/stripe", () => ({ stripeFor: vi.fn() }));

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.mocked(stripeFor).mockReset();
  vi.unstubAllGlobals();
  sessionStorage.clear();
});

const SAVE = "POST /portal/payment-methods";
const SETUP = "POST /portal/payment-methods/setups/seti_1";
const BANK = "POST /dev/authentications";
const visa: SavedMethod = {
  id: 9,
  method: "card",
  brand: "visa",
  bank: "",
  last4: "4242",
  exp_month: 4,
  exp_year: 2028,
  email: "",
  saved_at: "2026-12-12T15:04:00Z",
};
// approval is the server asking for the card to be approved by its bank.
const approval = () =>
  json(
    {
      error: "Your bank wants you to approve this card.",
      code: "payment_requires_action",
      details: { client_secret: "seti_1_secret_2", setup: "seti_1" },
    },
    402,
  );
const declinedWith = (code: string) =>
  json({ error: "Your card was declined. Nothing was saved.", code: "payment_failed", details: { code } }, 402);

// saving is the composable over a server answering answers, under Stripe's key key ("" for the stand-in), on a page
// whose window is open.
function saving(answers: Answers, key = "pk_test_1") {
  answer(fetchMock, answers);
  const hooks = {
    saved: vi.fn(),
    changed: vi.fn(),
    away: vi.fn(),
    back: vi.fn(),
    wordsChanged: vi.fn(),
    seen: vi.fn(() => true),
  };
  const { made: s, leave } = onPage(() => useSaveMethod(hooks, () => key));
  return { hooks, s, leave };
}

// What Dana agreed to for autopay, and where it waits while her bank's own page is open.
const agreed = { charge_on: "due" as const, words: "You let Fjord Works charge this card for each invoice." };
const KEPT = "billcycle.autopay-agreed";

// stripe is Stripe.js as far as the bank's window goes.
function stripe(handleNextAction: Stripe["handleNextAction"]): Stripe {
  return { handleNextAction: vi.fn(handleNextAction) } as unknown as Stripe;
}

describe("saving a card or bank account", () => {
  it("takes an answer for the bank with nothing waiting as nothing, and asks nobody", async () => {
    const { hooks, s } = saving({});
    await s.answer(true);
    await s.answer(null);
    expect(fetchMock).not.toHaveBeenCalled();
    expect(hooks.back).not.toHaveBeenCalled();
    expect([s.busy.value, s.declined.value, s.problem.value]).toEqual([false, "", ""]);
  });

  it("waits while the field makes its token, then saves it in the place of the one it replaces", async () => {
    const { hooks, s } = saving({ [SAVE]: () => json(visa, 201) });
    let made!: (token: string) => void;
    const going = s.save("card", 7, () => new Promise<string>((resolve) => (made = resolve)));
    expect(s.busy.value).toBe(true);
    expect(fetchMock).not.toHaveBeenCalled();
    made("ctok_1");
    await going;
    expect(sent(fetchMock, SAVE)).toEqual({ method: "card", token: "ctok_1", replaces: 7 });
    expect(hooks.saved).toHaveBeenCalledWith(visa, 7, false);
    expect([s.busy.value, hooks.away.mock.calls.length, hooks.back.mock.calls.length]).toEqual([false, 0, 0]);
  });

  it("saves nothing when the field made no token, and says a field that failed outright", async () => {
    const { hooks, s } = saving({});
    await s.save("card", 0, () => Promise.resolve(null));
    expect([s.busy.value, s.problem.value]).toEqual([false, ""]);
    await s.save("bank_account", 0, () => Promise.reject(new Error("Stripe.js broke")));
    expect([s.busy.value, s.problem.value, s.method.value]).toEqual([
      false,
      en.stripeField.unchecked.bank_account,
      "bank_account",
    ]);
    expect(fetchMock).not.toHaveBeenCalled();
    expect(hooks.saved).not.toHaveBeenCalled();
  });

  it("says what the bank declined, and details the provider could not use, bringing the page's window back", async () => {
    const { hooks, s: first } = saving({ [SAVE]: () => declinedWith("") });
    await first.save("card", 0, () => Promise.resolve("ctok_1"));
    expect(first.declined.value).toBe("card_declined");
    expect(hooks.back).toHaveBeenCalledTimes(1);
    // A decline the server gives no code of is one all the same.
    answer(fetchMock, { [SAVE]: () => json({ error: "Your card was declined.", code: "payment_failed" }, 402) });
    await first.save("card", 0, () => Promise.resolve("ctok_1"));
    expect(first.declined.value).toBe("card_declined");
    const { s } = saving({
      [SAVE]: () => json({ error: "Those details can't be used.", code: "card_details", details: {} }, 422),
    });
    await s.save("card", 0, () => Promise.resolve("ctok_1"));
    expect(s.declined.value).toBe("card_details");
    // The next try starts afresh.
    answer(fetchMock, { [SAVE]: () => json(visa, 201) });
    await s.save("card", 0, () => Promise.resolve("ctok_2"));
    expect([s.declined.value, s.problem.value]).toEqual(["", ""]);
  });

  it("says in the server's words what else went wrong, and reads again what has changed", async () => {
    let { hooks, s } = saving({
      [SAVE]: () => json({ error: "Cards and bank accounts can't be saved just now.", code: "unavailable" }, 503),
    });
    await s.save("card", 0, () => Promise.resolve("ctok_1"));
    expect([s.problem.value, hooks.changed.mock.calls.length]).toEqual([
      "Cards and bank accounts can't be saved just now.",
      0,
    ]);
    ({ hooks, s } = saving({
      [SAVE]: () => json({ error: "Choose a way to pay that is offered.", code: "validation_failed" }, 422),
    }));
    await s.save("bank_account", 0, () => Promise.resolve("ctok_1"));
    expect(s.problem.value).toBe("Choose a way to pay that is offered.");
    expect(hooks.changed).toHaveBeenCalledTimes(1);
    expect(hooks.back).toHaveBeenCalledTimes(1);
  });

  it("says in a notice what was refused once its window was closed, or its page left", async () => {
    const [closed, gone] = [held(), held()];
    const first = saving({ [SAVE]: closed.answer });
    void first.s.save("card", 0, () => Promise.resolve("ctok_1"));
    await flushPromises();
    first.hooks.seen.mockReturnValue(false);
    await closed.give(declinedWith(""));
    expect(first.s.declined.value).toBe("card_declined");
    expect(notices()).toEqual(["Your card was declined. Nothing was saved."]);

    const second = saving({ [SAVE]: gone.answer });
    void second.s.save("bank_account", 0, () => Promise.resolve("ctok_2"));
    await flushPromises();
    second.leave();
    await gone.give(json({ error: "Bank accounts can't be saved just now.", code: "unavailable" }, 503));
    expect(notices().slice(1)).toEqual(["Bank accounts can't be saved just now."]);
  });

  it("says in the window alone what was refused when the page brings it back for that", async () => {
    const { hooks, s } = saving({ [SAVE]: () => declinedWith("") });
    hooks.seen.mockReturnValue(false);
    hooks.back.mockImplementation(() => void hooks.seen.mockReturnValue(true));
    await s.save("card", 0, () => Promise.resolve("ctok_1"));
    expect(s.declined.value).toBe("card_declined");
    expect(notices()).toEqual([]);
  });

  it("says in a notice that a card was not checked, when it was left while the field checked it", async () => {
    const { s, leave } = saving({});
    const checks: ((token: string | null) => void)[] = [];
    const choose = () => new Promise<string | null>((resolve) => checks.push(resolve));
    const going = s.save("card", 0, choose);
    leave();
    checks[0]!(null);
    await going;
    expect(notices()).toEqual([en.stripeField.unchecked.card]);
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("puts the page's window away and opens the bank's with Stripe.js under Stripe, then asks after the setup", async () => {
    const s0 = stripe(() => Promise.resolve({}));
    vi.mocked(stripeFor).mockResolvedValue(s0);
    const { hooks, s } = saving({ [SAVE]: approval, [SETUP]: visa });
    await s.save("card", 3, () => Promise.resolve("ctok_1"));
    expect(hooks.away).toHaveBeenCalledTimes(1);
    expect(stripeFor).toHaveBeenCalledWith("pk_test_1");
    expect(s0.handleNextAction).toHaveBeenCalledWith({ clientSecret: "seti_1_secret_2" });
    expect(sent(fetchMock, SETUP)).toEqual({ replaces: 3 });
    expect(hooks.saved).toHaveBeenCalledWith(visa, 3, false);
    // The window was Stripe's, and the page opens none of its own.
    expect(s.waiting.value).toBeNull();
    expect(hooks.back).not.toHaveBeenCalled();
  });

  it("says Stripe.js could not be loaded for the bank's window, and asks after nothing", async () => {
    vi.mocked(stripeFor).mockResolvedValue(null);
    const { hooks, s } = saving({ [SAVE]: approval });
    await s.save("card", 0, () => Promise.resolve("ctok_1"));
    expect(asked(fetchMock)).toEqual([SAVE]);
    expect([s.busy.value, s.problem.value]).toEqual([false, en.stripeField.unreachable.card]);
    expect(hooks.back).toHaveBeenCalledTimes(1);
  });

  it("stops opening the bank's window after the most it is opened for, and says the card was not approved", async () => {
    const s0 = stripe(() => Promise.resolve({}));
    vi.mocked(stripeFor).mockResolvedValue(s0);
    const { hooks, s } = saving({ [SAVE]: approval, [SETUP]: approval });
    await s.save("card", 0, () => Promise.resolve("ctok_1"));
    expect(s0.handleNextAction).toHaveBeenCalledTimes(MOST_APPROVALS);
    expect(asked(fetchMock).filter((a) => a === SETUP)).toHaveLength(MOST_APPROVALS);
    expect(hooks.saved).not.toHaveBeenCalled();
    expect([s.busy.value, s.declined.value]).toEqual([false, NOT_APPROVED]);
    expect(hooks.back).toHaveBeenCalledTimes(1);
  });

  it("leaves the bank's window to the page under the stand-in, and asks after the setup once it is answered", async () => {
    const { hooks, s } = saving(
      { [SAVE]: approval, [BANK]: () => new Response(null, { status: 204 }), [SETUP]: visa },
      "",
    );
    await s.save("card", 5, () => Promise.resolve("ctok_dev_4000002500003155_12_2030"));
    expect(stripeFor).not.toHaveBeenCalled();
    expect(s.waiting.value).toEqual({ secret: "seti_1_secret_2", reference: "seti_1" });
    expect(hooks.away).toHaveBeenCalledTimes(1);
    await s.answer(true);
    expect(sent(fetchMock, BANK)).toEqual({ client_secret: "seti_1_secret_2", approve: true });
    expect(sent(fetchMock, SETUP)).toEqual({ replaces: 5 });
    expect(hooks.saved).toHaveBeenCalledWith(visa, 5, false);
    expect(s.waiting.value).toBeNull();
  });

  it("says a card whose bank's window was closed unanswered was not approved, and asks nothing", async () => {
    const { hooks, s } = saving({ [SAVE]: approval }, "");
    await s.save("card", 0, () => Promise.resolve("ctok_1"));
    await s.answer(null);
    expect(asked(fetchMock)).toEqual([SAVE]);
    expect([s.declined.value, s.waiting.value]).toEqual([NOT_APPROVED, null]);
    expect(hooks.back).toHaveBeenCalledTimes(1);
  });

  it("asks after a card the customer is back from approving on their bank's own page", async () => {
    const { hooks, s } = saving({ [SETUP]: visa });
    await s.returned("seti_1", 7);
    expect(sent(fetchMock, SETUP)).toEqual({ replaces: 7 });
    expect(hooks.saved).toHaveBeenCalledWith(visa, 7, false);
    expect(s.method.value).toBe("card");
  });

  it("saves one for autopay with what was agreed to, and tells the page it was", async () => {
    const { hooks, s } = saving({ [SAVE]: () => json(visa, 201) });
    await s.save("card", 7, () => Promise.resolve("ctok_1"), agreed);
    expect(sent(fetchMock, SAVE)).toEqual({ method: "card", token: "ctok_1", replaces: 7, autopay: agreed });
    expect(hooks.saved).toHaveBeenCalledWith(visa, 7, true);
    expect(sessionStorage.getItem(KEPT)).toBeNull();
  });

  it("asks after the setup with what was agreed to once the stand-in's bank window is answered", async () => {
    const { hooks, s } = saving(
      { [SAVE]: approval, [BANK]: () => new Response(null, { status: 204 }), [SETUP]: visa },
      "",
    );
    await s.save("card", 0, () => Promise.resolve("ctok_dev_4000002500003155_12_2030"), agreed);
    await s.answer(true);
    expect(sent(fetchMock, SETUP)).toEqual({ replaces: 0, autopay: agreed });
    expect(hooks.saved).toHaveBeenCalledWith(visa, 0, true);
  });

  it("keeps what was agreed to over the bank's own page, and asks after the setup with it once back", async () => {
    // Stripe.js takes the customer to their bank's page, and the page goes with them: the window never answers.
    vi.mocked(stripeFor).mockResolvedValue(stripe(() => new Promise(() => {})));
    const going = saving({ [SAVE]: approval });
    void going.s.save("card", 7, () => Promise.resolve("ctok_1"), agreed);
    await flushPromises();
    expect(going.hooks.away).toHaveBeenCalledTimes(1);
    expect(JSON.parse(sessionStorage.getItem(KEPT)!)).toEqual(agreed);

    const { hooks, s } = saving({ [SETUP]: visa });
    await s.returned("seti_1", 7);
    expect(sent(fetchMock, SETUP)).toEqual({ replaces: 7, autopay: agreed });
    expect(hooks.saved).toHaveBeenCalledWith(visa, 7, true);
    expect(sessionStorage.getItem(KEPT)).toBeNull();
  });

  it("asks after a setup with nothing agreed to when what was kept is not whole", async () => {
    for (const kept of ['{"charge_on":"weekly","words":"x"}', '{"charge_on":"due","words":""}', "[1]", "{"]) {
      sessionStorage.setItem(KEPT, kept);
      const { hooks, s } = saving({ [SETUP]: visa });
      await s.returned("seti_1", 7);
      expect(sent(fetchMock, SETUP)).toEqual({ replaces: 7 });
      expect(hooks.saved).toHaveBeenCalledWith(visa, 7, false);
      expect(sessionStorage.getItem(KEPT)).toBeNull();
      fetchMock.mockReset();
    }
  });

  it("says the words agreed to changed since the page showed them, with the words as they are now", async () => {
    const { hooks, s } = saving({
      [SAVE]: () =>
        json(
          {
            error: "What you agree to has changed. Read it again before you turn autopay on.",
            code: "words_changed",
            details: { words: "I agree to be charged." },
          },
          409,
        ),
    });
    await s.save("card", 0, () => Promise.resolve("ctok_1"), agreed);
    expect(s.problem.value).toBe("What you agree to has changed. Read it again before you turn autopay on.");
    expect(hooks.wordsChanged).toHaveBeenCalledWith("I agree to be charged.");
    expect(hooks.back).toHaveBeenCalledTimes(1);
    expect(hooks.saved).not.toHaveBeenCalled();
  });
});
