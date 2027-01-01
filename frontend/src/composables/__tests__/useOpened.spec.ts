// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { lee, sam } from "@/__tests__/staff";
import { useOpened } from "@/composables/useOpened";
import { app } from "@/content/app";
import { useAdminSessionStore } from "@/stores/adminSession";

beforeEach(() => localStorage.clear());
afterEach(() => vi.restoreAllMocks());

const kept = (id: number): unknown => JSON.parse(localStorage.getItem(`${app.openedKey}-${id}`) ?? "null");

describe("what was opened lately", () => {
  it("is nothing at first", () => {
    useAdminSessionStore().me = sam;
    expect(useOpened().read()).toEqual([]);
  });

  it("puts the latest first, once, and keeps eight", () => {
    useAdminSessionStore().me = sam;
    const opened = useOpened();
    for (const ref of ["customer:a", "invoice:1", "customer:b", "invoice:2", "customer:c"]) {
      opened.note(ref);
    }
    opened.note("invoice:1");
    expect(opened.read()).toEqual(["invoice:1", "customer:c", "invoice:2", "customer:b", "customer:a"]);
    for (let i = 3; i <= 9; i++) {
      opened.note(`invoice:${i}`);
    }
    expect(opened.read()).toEqual([
      "invoice:9",
      "invoice:8",
      "invoice:7",
      "invoice:6",
      "invoice:5",
      "invoice:4",
      "invoice:3",
      "invoice:1",
    ]);
    expect(kept(sam.id)).toEqual(opened.read());
  });

  it("is each member of staff's own, in a browser they share", () => {
    const session = useAdminSessionStore();
    session.me = sam;
    useOpened().note("customer:harbor-pine-dental");
    session.me = lee;
    expect(useOpened().read()).toEqual([]);
    useOpened().note("invoice:7");
    expect([kept(sam.id), kept(lee.id)]).toEqual([["customer:harbor-pine-dental"], ["invoice:7"]]);
  });

  it("keeps nothing for nobody signed in", () => {
    useOpened().note("customer:harbor-pine-dental");
    expect(localStorage.length).toBe(0);
    expect(useOpened().read()).toEqual([]);
  });

  it.each([
    ["not a list", '{"customer":"a"}', []],
    ["not read at all", "[customer:a", []],
    ["a list with something else in it", '["customer:a", 7, null, "invoice:2"]', ["customer:a", "invoice:2"]],
  ])("reads what was kept when it is %s as what it can", (_, stored, want) => {
    useAdminSessionStore().me = sam;
    localStorage.setItem(`${app.openedKey}-${sam.id}`, stored);
    expect(useOpened().read()).toEqual(want);
  });

  it("does without, in a browser that keeps nothing", () => {
    useAdminSessionStore().me = sam;
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new DOMException("The operation is insecure.", "SecurityError");
    });
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new DOMException("The quota has been exceeded.", "QuotaExceededError");
    });
    const opened = useOpened();
    expect(() => opened.note("customer:a")).not.toThrow();
    expect(opened.read()).toEqual([]);
  });
});
