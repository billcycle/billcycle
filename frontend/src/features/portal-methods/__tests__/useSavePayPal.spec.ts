// SPDX-License-Identifier: Apache-2.0
import { flushPromises } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, held, sent } from "@/__tests__/answer";
import { notices } from "@/__tests__/notices";
import { onPage } from "@/__tests__/onPage";
import { json } from "@/__tests__/staff";
import { useSavePayPal } from "@/features/portal-methods/composables/useSavePayPal";
import { leaveFor } from "@/utils/leave";

vi.mock("@/utils/leave", () => ({ leaveFor: vi.fn() }));

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.mocked(leaveFor).mockClear();
  vi.unstubAllGlobals();
});

const SAVE = "POST /portal/payment-methods";
const PAGE = "https://www.paypal.com/agreements/approve?ba_token=BA-8A802366G0648845Y";
// opens is the server's answer that PayPal's page is to take the account.
const opens = () =>
  json(
    {
      error: "PayPal opens, to save your PayPal account.",
      code: "payment_requires_action",
      details: { approve_url: PAGE, setup: "seti_9" },
    },
    402,
  );

// saving is the composable on a page whose window is open, and whose try the test answers with late.
function saving() {
  const late = held();
  answer(fetchMock, { [SAVE]: late.answer });
  const hooks = { saved: vi.fn(), changed: vi.fn(), back: vi.fn(), seen: vi.fn(() => true) };
  const { made: s, leave } = onPage(() => useSavePayPal(hooks));
  return { hooks, s, leave, late };
}

describe("saving a PayPal account", () => {
  it("goes to PayPal's page from its window, waiting until the browser has gone", async () => {
    const { hooks, s, late } = saving();
    void s.start();
    await late.give(opens());
    expect(sent(fetchMock, SAVE)).toEqual({ method: "paypal", token: "", replaces: 0 });
    expect(leaveFor).toHaveBeenCalledExactlyOnceWith(PAGE);
    expect([s.busy.value, hooks.back.mock.calls.length]).toEqual([true, 0]);
  });

  it("stays where it is once the window was closed, or the page left, before PayPal's address came", async () => {
    const closed = saving();
    void closed.s.start();
    closed.hooks.seen.mockReturnValue(false);
    await closed.late.give(opens());
    // The button can be pressed again, as nothing is under way.
    expect([closed.s.busy.value, closed.hooks.back.mock.calls.length, notices()]).toEqual([false, 0, []]);

    const gone = saving();
    void gone.s.start();
    gone.leave();
    await gone.late.give(opens());
    expect(leaveFor).not.toHaveBeenCalled();
  });

  it("goes back to PayPal's page from the address it sent the customer to, where no window is open yet", async () => {
    const { hooks, s } = saving();
    hooks.seen.mockReturnValue(false);
    answer(fetchMock, { "POST /portal/payment-methods/setups/seti_9": opens });
    void s.returned("seti_9");
    await flushPromises();
    expect(leaveFor).toHaveBeenCalledExactlyOnceWith(PAGE);
  });

  it("says in a notice why it was not saved, once the page has been left", async () => {
    const { s, leave, late } = saving();
    void s.start();
    leave();
    const why = "PayPal didn't save your PayPal account. Nothing was saved.";
    await late.give(json({ error: why, code: "payment_failed", details: {} }, 402));
    expect(notices()).toEqual([why]);
  });
});
