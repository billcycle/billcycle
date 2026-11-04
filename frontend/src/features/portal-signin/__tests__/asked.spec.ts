// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { app } from "@/content/app";
import { noteAsked, wasAsked } from "@/features/portal-signin/asked";

beforeEach(() => vi.setSystemTime(new Date(2026, 11, 9, 9, 2)));
afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
  localStorage.clear();
});

describe("the mark a link asked for leaves in the browser", () => {
  it("vouches once for a link to the address it was asked for, however it is typed", () => {
    noteAsked("  Office@HarborPine.example ", 15);
    expect(wasAsked("office@harborpine.example")).toBe(true);
    expect(wasAsked("office@harborpine.example")).toBe(false);
  });

  it("vouches for no other address, and stays for the link still to come", () => {
    noteAsked("office@harborpine.example", 15);
    expect(wasAsked("second@kestrel.example")).toBe(false);
    expect(wasAsked("office@harborpine.example")).toBe(true);
  });

  it("is of the address asked for last", () => {
    noteAsked("office@harborpine.example", 15);
    noteAsked("jamie.cole@bookkeeping.example", 15);
    expect(wasAsked("office@harborpine.example")).toBe(false);
    expect(wasAsked("jamie.cole@bookkeeping.example")).toBe(true);
  });

  it("is worth nothing once a link has had time to run out", () => {
    noteAsked("office@harborpine.example", 15);
    vi.setSystemTime(new Date(2026, 11, 9, 9, 16, 59));
    expect(wasAsked("office@harborpine.example")).toBe(true);
    noteAsked("office@harborpine.example", 15);
    vi.setSystemTime(new Date(2026, 11, 9, 9, 31, 59));
    expect(wasAsked("office@harborpine.example")).toBe(false);
    expect(localStorage.getItem(app.linkAskedKey)).toBeNull();
  });

  it.each(["", "not JSON", "5", "null", '{"email":"office@harborpine.example"}', '{"until":9999999999999}'])(
    "is worth nothing when what is kept is no mark: %j",
    (kept) => {
      localStorage.setItem(app.linkAskedKey, kept);
      expect(wasAsked("office@harborpine.example")).toBe(false);
    },
  );

  it("is not left, and vouches for nothing, in a browser that keeps nothing", () => {
    const refuse = () => {
      throw new Error("The operation is insecure.");
    };
    vi.stubGlobal("localStorage", { getItem: refuse, setItem: refuse, removeItem: refuse });
    expect(() => noteAsked("office@harborpine.example", 15)).not.toThrow();
    expect(wasAsked("office@harborpine.example")).toBe(false);
  });
});
