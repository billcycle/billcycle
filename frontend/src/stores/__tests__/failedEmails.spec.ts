// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { json } from "@/__tests__/staff";
import { useFailedEmailsStore } from "@/stores/failedEmails";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

describe("the failed emails nobody has dealt with", () => {
  it("are none until the server has said, and then what it said", async () => {
    fetchMock.mockResolvedValue(json({ count: 2 }));
    const failed = useFailedEmailsStore();
    expect(failed.count).toBe(0);
    await failed.load();
    expect(fetchMock.mock.calls[0]![0]).toBe("/api/v1/admin/emails/failed");
    expect(failed.count).toBe(2);
  });

  it("keep the count they have when the server could not give one", async () => {
    fetchMock
      .mockResolvedValueOnce(json({ count: 2 }))
      .mockResolvedValueOnce(json({ error: "The database is not answering.", code: "internal_error" }, 500))
      .mockRejectedValueOnce(new TypeError("Failed to fetch"));
    const failed = useFailedEmailsStore();
    await failed.load();
    await failed.load();
    await failed.load();
    expect(failed.count).toBe(2);
  });

  it("are what the latest question was answered, however late an older answer comes", async () => {
    let first: (r: Response) => void = () => {};
    fetchMock
      .mockReturnValueOnce(new Promise<Response>((resolve) => (first = resolve)))
      .mockResolvedValueOnce(json({ count: 0 }));
    const failed = useFailedEmailsStore();
    const older = failed.load();
    await failed.load();
    first(json({ count: 4 }));
    await older;
    expect(failed.count).toBe(0);
  });

  it("are what a page counted, over an answer still on its way", async () => {
    let asked: (r: Response) => void = () => {};
    fetchMock.mockReturnValueOnce(new Promise<Response>((resolve) => (asked = resolve)));
    const failed = useFailedEmailsStore();
    const pending = failed.load();
    failed.heard(1);
    asked(json({ count: 3 }));
    await pending;
    expect(failed.count).toBe(1);
  });
});
