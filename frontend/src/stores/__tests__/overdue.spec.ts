// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { json } from "@/__tests__/staff";
import { useOverdueStore } from "@/stores/overdue";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

describe("what is overdue", () => {
  it("is nothing until the server has said, and then what it said", async () => {
    fetchMock.mockResolvedValue(
      json({ count: 3, totals: [{ currency: "USD", total: 611250 }], remind_after: [3, 7, 14], fees_after: 14 }),
    );
    const overdue = useOverdueStore();
    expect([overdue.count, overdue.totals, overdue.remindAfter, overdue.feesAfter]).toEqual([0, [], [], null]);
    await overdue.load();
    expect(fetchMock.mock.calls[0]![0]).toBe("/api/v1/admin/invoices/overdue");
    expect([overdue.count, overdue.totals, overdue.remindAfter, overdue.feesAfter]).toEqual([
      3,
      [{ currency: "USD", total: 611250 }],
      [3, 7, 14],
      14,
    ]);
  });

  it("keeps the count it has when the server could not give one", async () => {
    fetchMock
      .mockResolvedValueOnce(json({ count: 2 }))
      .mockResolvedValueOnce(json({ error: "internal error", code: "internal_error" }, 500))
      .mockRejectedValueOnce(new TypeError("Failed to fetch"));
    const overdue = useOverdueStore();
    await overdue.load();
    await overdue.load();
    await overdue.load();
    expect(overdue.count).toBe(2);
  });

  it("is what the latest question was answered, however late an older answer comes", async () => {
    let first: (r: Response) => void = () => {};
    fetchMock
      .mockReturnValueOnce(new Promise<Response>((resolve) => (first = resolve)))
      .mockResolvedValueOnce(json({ count: 0 }));
    const overdue = useOverdueStore();
    const older = overdue.load();
    await overdue.load();
    first(json({ count: 4 }));
    await older;
    expect(overdue.count).toBe(0);
  });
});
