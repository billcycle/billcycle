// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { json } from "@/__tests__/staff";
import { useWaitingQuotesStore } from "@/stores/waitingQuotes";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

describe("waiting quotes", () => {
  it("counts the quotes waiting on customers, as the server says", async () => {
    fetchMock.mockResolvedValue(json({ count: 3 }));
    const waiting = useWaitingQuotesStore();
    await waiting.load();
    expect(String(fetchMock.mock.calls[0]![0])).toBe("/api/v1/admin/quotes/waiting");
    expect(waiting.count).toBe(3);
  });

  it("keeps the count it has when the server cannot say", async () => {
    const waiting = useWaitingQuotesStore();
    waiting.count = 2;
    fetchMock.mockRejectedValue(new Error("offline"));
    await waiting.load();
    expect(waiting.count).toBe(2);
  });

  it("keeps the answer to the newest question, however late an older one's comes", async () => {
    let late: (r: Response) => void = () => {};
    fetchMock.mockImplementationOnce(() => new Promise((resolve) => (late = resolve)));
    fetchMock.mockResolvedValueOnce(json({ count: 1 }));
    const waiting = useWaitingQuotesStore();
    const first = waiting.load();
    await waiting.load();
    late(json({ count: 5 }));
    await first;
    expect(waiting.count).toBe(1);
  });
});
