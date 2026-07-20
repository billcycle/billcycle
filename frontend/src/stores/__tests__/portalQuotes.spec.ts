// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { dana, jamie } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import { usePortalQuotesStore } from "@/stores/portalQuotes";
import { usePortalSessionStore } from "@/stores/portalSession";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

describe("the portal's quotes waiting", () => {
  it("counts the quotes waiting for the customer, as the server says", async () => {
    fetchMock.mockResolvedValue(json({ count: 1 }));
    const quotes = usePortalQuotesStore();
    await quotes.load();
    expect(String(fetchMock.mock.calls[0]![0])).toBe("/api/v1/portal/quotes/waiting");
    expect(quotes.count).toBe(1);
  });

  it("keeps the count it has when the server cannot say", async () => {
    const quotes = usePortalQuotesStore();
    quotes.count = 2;
    fetchMock.mockRejectedValue(new Error("offline"));
    await quotes.load();
    expect(quotes.count).toBe(2);
  });

  it("keeps the answer to the newest question, however late an older one's comes", async () => {
    let late: (r: Response) => void = () => {};
    fetchMock.mockImplementationOnce(() => new Promise((resolve) => (late = resolve)));
    fetchMock.mockResolvedValueOnce(json({ count: 1 }));
    const quotes = usePortalQuotesStore();
    const first = quotes.load();
    await quotes.load();
    late(json({ count: 5 }));
    await first;
    expect(quotes.count).toBe(1);
  });

  it("forgets the count, and an answer that comes after", async () => {
    let late: (r: Response) => void = () => {};
    fetchMock.mockImplementationOnce(() => new Promise((resolve) => (late = resolve)));
    const quotes = usePortalQuotesStore();
    quotes.count = 3;
    const asked = quotes.load();
    quotes.forget();
    late(json({ count: 4 }));
    await asked;
    expect(quotes.count).toBe(0);
  });

  it("asks only for a person whose role answers quotes, and counts none for anybody else", async () => {
    fetchMock.mockResolvedValue(json({ count: 1 }));
    const session = usePortalSessionStore();
    const quotes = usePortalQuotesStore();
    session.me = jamie;
    quotes.count = 2;
    await quotes.load();
    expect(fetchMock).not.toHaveBeenCalled();
    expect(quotes.count).toBe(0);
    session.me = dana;
    await quotes.load();
    expect(quotes.count).toBe(1);
  });
});
