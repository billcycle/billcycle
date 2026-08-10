// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import {
  addDays,
  calendarDay,
  dayAndTime,
  dayAndYear,
  dayHeading,
  dayInFull,
  daysApart,
  dayYearAndTime,
  fromToday,
  fullDay,
  localDay,
  longDay,
  longDayAndTime,
  localTime,
  mailDate,
  monthAndYear,
  monthDay,
  monthName,
  relativeDay,
  shortDay,
  shortWeekday,
  timeOfDay,
  wallMailDate,
  wallTime,
  weekColumn,
  weekday,
  weekdayAndDay,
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

  it("name the month a day the server sends as a date alone falls in, in full or short", () => {
    expect(monthName("2026-12-09")).toBe("December");
    expect(monthName("2026-01-01", "short")).toBe("Jan");
    expect(monthName("2026-05-31", "short")).toBe("May");
  });

  it("say the day something should happen by its weekday, with its year when it is not this year's", () => {
    const now = new Date(2026, 11, 6, 10, 21);
    expect(weekdayAndDay("2026-12-10", now)).toBe("Thursday, December 10");
    expect(weekdayAndDay("2027-01-04", now)).toBe("Monday, January 4, 2027");
  });

  it("say a day of time logged by its short weekday, with its year when it is not this year's", () => {
    expect(shortWeekday("2026-12-03", now)).toBe("Thu, Dec 3");
    expect(shortWeekday("2027-01-04", now)).toBe("Mon, Jan 4, 2027");
  });

  it("head a week's column with its weekday and the day of the month", () => {
    expect(weekColumn("2026-11-30")).toBe("Mon 30");
    expect(weekColumn("2026-12-06")).toBe("Sun 6");
  });

  it("write a day the server sends as a date alone in full, as the home page dates itself", () => {
    expect(dayInFull("2026-12-09")).toBe("Wednesday, December 9, 2026");
    expect(dayInFull("2027-01-01")).toBe("Friday, January 1, 2027");
  });

  it("say a day the server sends as a date alone with its year, this year's too", () => {
    expect(dayAndYear("2026-11-18")).toBe("Nov 18, 2026");
    expect(dayAndYear("2027-01-02")).toBe("Jan 2, 2027");
  });

  it("say a day the server sends as a date alone short and without its year, as a document prints a late fee's", () => {
    expect(monthDay("2026-11-28")).toBe("Nov 28");
    expect(monthDay("2025-01-02")).toBe("Jan 2");
  });

  it("count days on from a day the server sends as a date alone, across months and years, wherever the browser is", () => {
    expect(addDays("2026-12-07", 15)).toBe("2026-12-22");
    expect(addDays("2026-12-07", 0)).toBe("2026-12-07");
    expect(addDays("2026-12-20", 30)).toBe("2027-01-19");
    expect(addDays("2028-02-15", 14)).toBe("2028-02-29");
    expect(addDays("2026-03-01", -1)).toBe("2026-02-28");
  });

  it("write a moment out as a receipt says when something was paid, in the browser's zone", () => {
    expect(longDayAndTime(at(2026, 12, 6, 10, 21))).toBe("December 6, 2026, 10:21 AM");
    expect(longDayAndTime(at(2027, 1, 2, 16, 5))).toBe("January 2, 2027, 4:05 PM");
  });

  it("say when a record's moment was, with its year and time, as its details do", () => {
    expect(dayYearAndTime(at(2026, 12, 6, 10, 21))).toBe("Dec 6, 2026, 10:21 AM");
    expect(dayYearAndTime(at(2027, 1, 2, 16, 5))).toBe("Jan 2, 2027, 4:05 PM");
  });

  it("write a day the server sends as a date alone out in full, with its year", () => {
    expect(longDay("2026-12-23")).toBe("December 23, 2026");
    expect(longDay("2027-01-01")).toBe("January 1, 2027");
  });

  it("count the days from one day the server sends as a date alone to another, across months, years and clock changes", () => {
    expect(daysApart("2026-11-19", "2026-12-08")).toBe(19);
    expect(daysApart("2026-12-08", "2026-12-08")).toBe(0);
    expect(daysApart("2026-12-08", "2026-11-19")).toBe(-19);
    expect(daysApart("2026-12-20", "2027-01-19")).toBe(30);
    expect(daysApart("2026-03-07", "2026-03-09")).toBe(2);
    expect(daysApart("2028-02-28", "2028-03-01")).toBe(2);
  });

  it("say how far a day is from today as a person says it: days under two weeks, then weeks, then months", () => {
    const today = "2026-12-08";
    expect(fromToday("2026-12-08", today)).toBe("today");
    expect(fromToday("2026-12-09", today)).toBe("tomorrow");
    expect(fromToday("2026-12-07", today)).toBe("yesterday");
    expect(fromToday("2026-12-21", today)).toBe("in 13 days");
    expect(fromToday("2026-12-22", today)).toBe("in 2 weeks");
    expect(fromToday("2026-11-19", today)).toBe("3 weeks ago");
    expect(fromToday("2027-02-05", today)).toBe("in 8 weeks");
    expect(fromToday("2027-02-06", today)).toBe("in 2 months");
    expect(fromToday("2026-09-08", today)).toBe("3 months ago");
  });

  it("say a day and a time where the business is as they are written, with the year when it is not this year's", () => {
    expect(wallTime("2026-12-09T08:00", now)).toBe("Wed, Dec 9, 8:00 AM");
    expect(wallTime("2026-12-09T14:30", now)).toBe("Wed, Dec 9, 2:30 PM");
    expect(wallTime("2027-01-08T08:00", now)).toBe("Fri, Jan 8, 2027, 8:00 AM");
    // Eight on the morning the clocks go forward, and at half past one on the night they go back, read as eight and
    // half past one wherever the browser is.
    expect(wallTime("2027-03-14T08:00", now)).toBe("Sun, Mar 14, 2027, 8:00 AM");
    expect(wallTime("2026-11-01T01:30", now)).toBe("Sun, Nov 1, 1:30 AM");
  });

  it("say a day and a time where the business is as a mail app dates a message, always with the year", () => {
    expect(wallMailDate("2026-12-15T07:00")).toBe("Tue, Dec 15, 2026, 7:00 AM");
    expect(wallMailDate("2027-03-14T07:00")).toBe("Sun, Mar 14, 2027, 7:00 AM");
  });

  it("say the day of the week a day the server sends as a date alone falls on, wherever the browser is", () => {
    expect(weekday("2026-12-13")).toBe(0);
    expect(weekday("2026-12-14")).toBe(1);
    expect(weekday("2026-12-08")).toBe(2);
    expect(weekday("2026-12-19")).toBe(6);
    expect(weekday("2028-02-29")).toBe(2);
  });

  it("say today and yesterday in words", () => {
    expect(dayAndTime(at(2026, 12, 7, 9, 12), now)).toBe("today, 9:12 AM");
    expect(dayAndTime(at(2026, 12, 6, 16, 5), now)).toBe("yesterday, 4:05 PM");
    expect(dayAndTime(at(2026, 12, 2, 9, 12), now)).toBe("Dec 2, 9:12 AM");
    expect(relativeDay(at(2026, 12, 7, 23, 59), now)).toBe("today");
    expect(relativeDay(at(2026, 12, 6, 0, 0), now)).toBe("yesterday");
    expect(relativeDay(at(2025, 12, 5, 9, 12), now)).toBe("Dec 5, 2025");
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

  it("head a message as a mail app does", () => {
    expect(mailDate(at(2026, 11, 18, 10, 24))).toBe("Wed, Nov 18, 2026, 10:24 AM");
    expect(mailDate(at(2027, 1, 4, 17, 5))).toBe("Mon, Jan 4, 2027, 5:05 PM");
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
