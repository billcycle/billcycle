// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { json } from "@/__tests__/staff";
import { useFailingAutopayStore } from "@/stores/failingAutopay";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

describe("how many subscriptions autopay is failing for", () => {
  it("is none until the server has said, and then what it said", async () => {
    fetchMock.mockResolvedValue(json({ count: 2 }));
    const failing = useFailingAutopayStore();
    expect(failing.count).toBe(0);
    await failing.load();
    expect(fetchMock.mock.calls[0]![0]).toBe("/api/v1/admin/subscriptions/failing");
    expect(failing.count).toBe(2);
  });

  it("keeps the count it has when the server could not give one", async () => {
    fetchMock
      .mockResolvedValueOnce(json({ count: 1 }))
      .mockResolvedValueOnce(json({ error: "internal error", code: "internal_error" }, 500));
    const failing = useFailingAutopayStore();
    await failing.load();
    await failing.load();
    expect(failing.count).toBe(1);
  });

  it("is what the latest question was answered, however late an older answer comes", async () => {
    let first: (r: Response) => void = () => {};
    fetchMock
      .mockReturnValueOnce(new Promise<Response>((resolve) => (first = resolve)))
      .mockResolvedValueOnce(json({ count: 0 }));
    const failing = useFailingAutopayStore();
    const older = failing.load();
    await failing.load();
    first(json({ count: 3 }));
    await older;
    expect(failing.count).toBe(0);
  });
});
