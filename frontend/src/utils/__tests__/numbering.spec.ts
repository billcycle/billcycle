// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import { around, formatNumber, padded } from "@/utils/numbering";

describe("formatNumber", () => {
  // The same cases as the server's own (services/counters TestFormat), so that the page shows what the server gives.
  it.each([
    ["INV-{year}-{number}", 4, 2026, 436, "INV-2026-0436"],
    ["INV-{year}-{number}", 4, 2026, 12345, "INV-2026-12345"],
    ["{year}-{number}", 5, 2026, 436, "2026-00436"],
    ["{number}-{year}", 3, 2027, 1, "001-2027"],
    ["INV-{number}", 6, 2026, 42, "INV-000042"],
    ["INV-{year}-{number}", 1, 2026, 80, "INV-2026-80"],
  ])("writes %s in %i digits for %i, place %i, as %s", (form, digits, year, seq, want) => {
    expect(formatNumber(form, digits, year, seq)).toBe(want);
  });
});

describe("padded", () => {
  it("puts zeros in front up to the digits, and keeps a longer place whole", () => {
    expect(padded(436, 4)).toBe("0436");
    expect(padded(500, 3)).toBe("500");
    expect(padded(12345, 4)).toBe("12345");
  });
});

describe("around", () => {
  it("is what a number says either side of its place, with the year written in", () => {
    expect(around("INV-{year}-{number}", 2026)).toEqual({ before: "INV-2026-", after: "" });
    expect(around("{number}/{year}", 2027)).toEqual({ before: "", after: "/2027" });
    expect(around("INV-{year}", 2026)).toEqual({ before: "INV-2026", after: "" });
  });
});
