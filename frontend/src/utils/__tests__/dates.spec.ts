// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import {
  addDays,
  calendarDay,
  dayAndTime,
  dayHeading,
  fullDay,
  localDay,
  localTime,
  monthAndYear,
  shortDay,
  timeOfDay,
} from "@/utils/dates";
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

  it("say a day the server sends as a date alone as it is written, with the year when it is not this year's", () => {
    expect(calendarDay("2026-12-20", now)).toBe("Dec 20");
    expect(calendarDay("2027-01-01", now)).toBe("Jan 1, 2027");
    expect(calendarDay("2025-12-31", now)).toBe("Dec 31, 2025");
  });

  it("count days on from a day the server sends as a date alone, across months and years, wherever the browser is", () => {
    expect(addDays("2026-12-07", 15)).toBe("2026-12-22");
    expect(addDays("2026-12-07", 0)).toBe("2026-12-07");
    expect(addDays("2026-12-20", 30)).toBe("2027-01-19");
    expect(addDays("2028-02-15", 14)).toBe("2028-02-29");
    expect(addDays("2026-03-01", -1)).toBe("2026-02-28");
  });

  it("say today and yesterday in words", () => {
    expect(dayAndTime(at(2026, 12, 7, 9, 12), now)).toBe("today, 9:12 AM");
    expect(dayAndTime(at(2026, 12, 6, 16, 5), now)).toBe("yesterday, 4:05 PM");
    expect(dayAndTime(at(2026, 12, 2, 9, 12), now)).toBe("Dec 2, 9:12 AM");
  });
});

describe("days as a list grouped by day heads them", () => {
  it("say today and yesterday in words, starting with a capital", () => {
    expect(dayHeading(at(2026, 12, 7, 0, 1), now)).toBe("Today");
    expect(dayHeading(at(2026, 12, 6, 23, 59), now)).toBe("Yesterday");
  });

  it("say any other day with its weekday, and the year when it is not this year's", () => {
    expect(dayHeading(at(2026, 12, 1, 9, 0), now)).toBe("Tuesday, Dec 1");
    expect(dayHeading(at(2025, 12, 1, 9, 0), now)).toBe("Monday, Dec 1, 2025");
  });

  it("write a day out in full", () => {
    expect(fullDay(at(2026, 12, 7, 15, 0))).toBe("Monday, December 7, 2026");
  });

  it("give the day and the time in the browser's zone as a spreadsheet reads them", () => {
    expect(localDay(at(2026, 1, 5, 9, 7))).toBe("2026-01-05");
    expect(localDay(at(2026, 12, 31, 23, 59))).toBe("2026-12-31");
    expect(localTime(at(2026, 1, 5, 9, 7))).toBe("09:07");
    expect(localTime(at(2026, 1, 5, 23, 59))).toBe("23:59");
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
