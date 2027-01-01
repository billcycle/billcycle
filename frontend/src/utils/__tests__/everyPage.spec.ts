// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it, vi } from "vitest";

import { everyPage, PAGE } from "@/utils/everyPage";

// pages are a list of n numbered items, as a server sends them a page at a time.
const pages = (n: number) =>
  vi.fn(async (limit: number, offset: number) => ({
    items: Array.from({ length: Math.max(0, Math.min(limit, n - offset)) }, (_, i) => ({ id: offset + i })),
    total: n,
  }));

describe("every page of a list", () => {
  it("reads the list a page at a time until all of it is read", async () => {
    const read = pages(PAGE * 2 + 3);
    const all = await everyPage(read, (x) => x.id);
    expect(all).toHaveLength(PAGE * 2 + 3);
    expect(all.at(-1)).toEqual({ id: PAGE * 2 + 2 });
    expect(read.mock.calls).toEqual([
      [PAGE, 0],
      [PAGE, PAGE],
      [PAGE, PAGE * 2],
    ]);
  });

  it("reads one page of an empty list, and stops at a page with nothing on it whatever the total says", async () => {
    const none = pages(0);
    expect(await everyPage(none)).toEqual([]);
    expect(none).toHaveBeenCalledOnce();
    const shrunk = vi.fn(async () => ({ items: [], total: 40 }));
    expect(await everyPage(shrunk)).toEqual([]);
    expect(shrunk).toHaveBeenCalledOnce();
  });

  it("keeps each item once by its key, where it first came, and each as it comes without one", async () => {
    // One added while the first page was read moved the last of it onto the second.
    const moved = vi
      .fn()
      .mockResolvedValueOnce({ items: [{ id: 1 }, { id: 2 }], total: PAGE + 1 })
      .mockResolvedValueOnce({ items: [{ id: 2 }, { id: 3 }], total: PAGE + 1 });
    expect(await everyPage(moved, (x: { id: number }) => x.id)).toEqual([{ id: 1 }, { id: 2 }, { id: 3 }]);
    const same = vi
      .fn()
      .mockResolvedValueOnce({ items: [{ id: 1 }, { id: 1 }], total: PAGE + 1 })
      .mockResolvedValueOnce({ items: [{ id: 1 }], total: PAGE + 1 });
    expect(await everyPage(same)).toHaveLength(3);
  });
});
