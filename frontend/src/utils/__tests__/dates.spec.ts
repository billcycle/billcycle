// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import { dayAndTime, monthAndYear, shortDay, timeOfDay } from "@/utils/dates";
import { safeNext } from "@/utils/links";

// A local time on a day, as the server would send it.
const at = (y: number, m: number, d: number, h: number, min: number): string =>
  new Date(y, m - 1, d, h, min).toISOString();
const now = new Date(2026, 11, 7, 15, 0);

describe("times as the pages write them", () => {
  it("say the time of day", () => {
    expect(timeOfDay(at(2026, 12, 7, 10, 7))).toBe("10:07 AM");
  });

  it("say the day, with the year when it is not this year's", () => {
    expect(shortDay(at(2026, 11, 2, 9, 0), now)).toBe("Nov 2");
    expect(shortDay(at(2025, 11, 2, 9, 0), now)).toBe("Nov 2, 2025");
  });

  it("say a day the server sends as a date alone as its month and year, wherever the browser is", () => {
    expect(monthAndYear("2026-12-07")).toBe("Dec 2026");
    expect(monthAndYear("2027-01-01")).toBe("Jan 2027");
    expect(monthAndYear("2026-11-30")).toBe("Nov 2026");
  });

  it("say today and yesterday in words", () => {
    expect(dayAndTime(at(2026, 12, 7, 9, 12), now)).toBe("today, 9:12 AM");
    expect(dayAndTime(at(2026, 12, 6, 16, 5), now)).toBe("yesterday, 4:05 PM");
    expect(dayAndTime(at(2026, 12, 2, 9, 12), now)).toBe("Dec 2, 9:12 AM");
  });
});

describe("where to go after signing in", () => {
  it.each([
    ["/settings/team", "/settings/team"],
    ["/profile?tab=password", "/profile?tab=password"],
    [undefined, "/"],
    ["https://evil.example", "/"],
    ["//evil.example", "/"],
    ["/\\evil.example", "/"],
    [["/profile"], "/"],
  ])("is %s as %s", (next, want) => {
    expect(safeNext(next)).toBe(want);
  });
});
