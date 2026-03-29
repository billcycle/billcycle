// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { askAfter, payOnline } from "@/features/portal-pay/api";
import { usePayOnline } from "@/features/portal-pay/composables/usePayOnline";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

describe("paying online", () => {
  it("takes an answer for the bank with nothing waiting as nothing, and asks nobody", async () => {
    const paid = vi.fn();
    const p = usePayOnline({ paid, changed: vi.fn() }, { pay: payOnline, askAfter });
    await p.answer(true);
    await p.answer(null);
    expect(fetchMock).not.toHaveBeenCalled();
    expect(paid).not.toHaveBeenCalled();
    expect([p.busy.value, p.declined.value, p.problem.value, p.processing.value]).toEqual([false, "", "", false]);
  });
});
