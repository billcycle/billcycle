// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";
import { h, nextTick } from "vue";

import { readIn } from "@/__tests__/language";
import {
  addDays,
  businessDay,
  businessToday,
  calendarDay,
  clockTime,
  dayAndTime,
  dayAndYear,
  dayHeading,
  dayInFull,
  daysAgo,
  daysApart,
  dayYearAndTime,
  fromToday,
  fullDay,
  localDay,
  localTime,
  longDay,
  longDayAndTime,
  mailDate,
  monthAndYear,
  monthDay,
  monthName,
  periodStart,
  relativeDay,
  setBusinessZone,
  setChosenZone,
  shortDay,
  shortWeekday,
  timeOfDay,
  wallHour,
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
const today = "2026-12-07";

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
    expect(calendarDay("2026-12-20", today)).toBe("Dec 20");
    expect(calendarDay("2027-01-01", today)).toBe("Jan 1, 2027");
    expect(calendarDay("2025-12-31", today)).toBe("Dec 31, 2025");
  });

  it("name the month a day the server sends as a date alone falls in, in full or short", () => {
    expect(monthName("2026-12-09")).toBe("December");
    expect(monthName("2026-01-01", "short")).toBe("Jan");
    expect(monthName("2026-05-31", "short")).toBe("May");
  });

  it("say the day something should happen by its weekday, with its year when it is not this year's", () => {
    expect(weekdayAndDay("2026-12-10", today)).toBe("Thursday, December 10");
    expect(weekdayAndDay("2027-01-04", today)).toBe("Monday, January 4, 2027");
  });

  it("say a day of time logged by its short weekday, with its year when it is not this year's", () => {
    expect(shortWeekday("2026-12-03", today)).toBe("Thu, Dec 3");
    expect(shortWeekday("2027-01-04", today)).toBe("Mon, Jan 4, 2027");
  });

  it("head a week's column with its weekday and the day of the month", () => {
    expect(weekColumn("2026-11-30")).toBe("Mon 30");
    expect(weekColumn("2026-12-06")).toBe("Sun 6");
  });

  it.each([
    ["de", "Mo., 30.", "Montag, 30. Nov.", "30. Nov., 9:12", "30. November 2026, 9:12", "heute, 9:12"],
    ["fr", "lun. 30", "Lundi 30 nov.", "30 nov., 9:12", "30 novembre 2026, 9:12", "aujourd’hui, 9:12"],
    ["ja", "30日(月)", "11月30日月曜日", "11月30日 9:12", "2026年11月30日 9:12", "今日 9:12"],
    ["ko", "30일 (월)", "11월 30일 월요일", "11월 30일 오전 9:12", "2026년 11월 30일 오전 9:12", "오늘 오전 9:12"],
    ["zh-CN", "30日周一", "11月30日星期一", "11月30日 9:12", "2026年11月30日 9:12", "今天 9:12"],
  ])("write a day, and a time beside it, as %s does", (locale, column, heading, short, long, today) => {
    readIn(locale);
    const at = new Date(2026, 10, 30, 9, 12).toISOString();
    const later = new Date(2026, 11, 9);
    expect([
      weekColumn("2026-11-30"),
      dayHeading(at, later),
      dayAndTime(at, later),
      longDayAndTime(at),
      dayAndTime(at, new Date(2026, 10, 30, 18)),
    ]).toEqual([column, heading, short, long, today]);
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

  it("write a moment out as a receipt says when something was paid", () => {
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

  it("give the day and the time as a spreadsheet reads them", () => {
    expect(localDay(at(2026, 1, 5, 9, 7))).toBe("2026-01-05");
    expect(localDay(at(2026, 12, 31, 23, 59))).toBe("2026-12-31");
    expect(localTime(at(2026, 1, 5, 9, 7))).toBe("09:07");
    expect(localTime(at(2026, 1, 5, 23, 59))).toBe("23:59");
  });
});

// The business's zone is told as its store tells it; the tests run in whichever zone the machine is in, which none of
// what follows may show.
describe("times in the business's time zone, wherever the browser is", () => {
  const NEW_YORK = "America/New_York";
  const KOLKATA = "Asia/Kolkata";
  const AUCKLAND = "Pacific/Auckland";
  const instant = (iso: string): Date => new Date(iso);
  afterEach(() => void vi.useRealTimers());

  // One moment, five past one in the afternoon in UTC: the morning in New York, the evening, and half an hour off the
  // hour, in Kolkata, and past midnight, on the day after, in Auckland.
  const MOMENT = "2026-12-09T13:05:00Z";
  it.each([
    [
      NEW_YORK,
      {
        time: "8:05 AM",
        short: "Dec 9",
        full: "Wednesday, December 9, 2026",
        mail: "Wed, Dec 9, 2026, 8:05 AM",
        year: "Dec 9, 2026, 8:05 AM",
        long: "December 9, 2026, 8:05 AM",
        day: "2026-12-09",
        clock: "08:05",
      },
    ],
    [
      KOLKATA,
      {
        time: "6:35 PM",
        short: "Dec 9",
        full: "Wednesday, December 9, 2026",
        mail: "Wed, Dec 9, 2026, 6:35 PM",
        year: "Dec 9, 2026, 6:35 PM",
        long: "December 9, 2026, 6:35 PM",
        day: "2026-12-09",
        clock: "18:35",
      },
    ],
    [
      AUCKLAND,
      {
        time: "2:05 AM",
        short: "Dec 10",
        full: "Thursday, December 10, 2026",
        mail: "Thu, Dec 10, 2026, 2:05 AM",
        year: "Dec 10, 2026, 2:05 AM",
        long: "December 10, 2026, 2:05 AM",
        day: "2026-12-10",
        clock: "02:05",
      },
    ],
  ])("write a moment as it was in %s", (zone, want) => {
    setBusinessZone(zone);
    expect({
      time: timeOfDay(MOMENT),
      short: shortDay(MOMENT, instant("2026-12-20T12:00:00Z")),
      full: fullDay(MOMENT),
      mail: mailDate(MOMENT),
      year: dayYearAndTime(MOMENT),
      long: longDayAndTime(MOMENT),
      day: localDay(MOMENT),
      clock: localTime(MOMENT),
    }).toEqual(want);
  });

  it.each([
    [NEW_YORK, "today, 5:00 AM", "Today", 0],
    [KOLKATA, "yesterday, 3:30 PM", "Yesterday", 1],
    [AUCKLAND, "yesterday, 11:00 PM", "Yesterday", 1],
  ])("say today and yesterday by the days of %s", (zone, said, heading, ago) => {
    setBusinessZone(zone);
    // It is still December 8 in New York, and the 9th in the other two.
    const now = instant("2026-12-09T04:30:00Z");
    const then = "2026-12-08T10:00:00Z";
    expect(dayAndTime(then, now)).toBe(said);
    expect(relativeDay(then, now)).toBe(said.split(",")[0]);
    expect(dayHeading(then, now)).toBe(heading);
    expect(daysAgo(then, now)).toBe(ago);
  });

  it("count days by the calendar where a day has an hour less or more, not by the hours since", () => {
    setBusinessZone(NEW_YORK);
    // March 8 has 23 hours there: half past midnight and half past eleven at night are the same day, and an hour
    // before the first the day before.
    const spring = instant("2026-03-09T03:30:00Z");
    expect(dayAndTime("2026-03-08T05:30:00Z", spring)).toBe("today, 12:30 AM");
    expect(dayAndTime("2026-03-08T04:30:00Z", spring)).toBe("yesterday, 11:30 PM");
    expect(dayAndTime("2026-03-08T06:59:00Z", spring)).toBe("today, 1:59 AM");
    expect(dayAndTime("2026-03-08T07:00:00Z", spring)).toBe("today, 3:00 AM");
    // November 1 has 25, and half past one comes twice.
    const autumn = instant("2026-11-02T04:30:00Z");
    expect(dayAndTime("2026-11-01T04:30:00Z", autumn)).toBe("today, 12:30 AM");
    expect(dayAndTime("2026-11-01T05:30:00Z", autumn)).toBe("today, 1:30 AM");
    expect(dayAndTime("2026-11-01T06:30:00Z", autumn)).toBe("today, 1:30 AM");
    expect(daysAgo("2026-11-01T03:30:00Z", autumn)).toBe(1);
    expect(daysAgo("2026-11-02T05:00:00Z", autumn)).toBe(-1);
  });

  it("leave out the year by the year it is there", () => {
    // Ten at night on New Year's Eve in New York, and the afternoon of New Year's Day in Auckland.
    const now = instant("2027-01-01T03:00:00Z");
    setBusinessZone(NEW_YORK);
    expect(shortDay("2026-11-02T15:00:00Z", now)).toBe("Nov 2");
    expect(shortDay("2027-01-01T06:00:00Z", now)).toBe("Jan 1, 2027");
    expect(dayHeading("2026-11-02T15:00:00Z", now)).toBe("Monday, Nov 2");
    expect(wallTime("2027-01-01T08:00", now)).toBe("Fri, Jan 1, 2027, 8:00 AM");
    setBusinessZone(AUCKLAND);
    expect(shortDay("2026-11-02T15:00:00Z", now)).toBe("Nov 3, 2026");
    expect(shortDay("2026-12-31T12:00:00Z", now)).toBe("Jan 1");
    expect(dayHeading("2026-11-02T15:00:00Z", now)).toBe("Tuesday, Nov 3, 2026");
    expect(wallTime("2027-01-01T08:00", now)).toBe("Fri, Jan 1, 8:00 AM");
  });

  it("know the business's own today, and the day a moment falls on where it is", () => {
    const now = instant("2027-01-01T03:00:00Z");
    vi.useFakeTimers({ now });
    setBusinessZone(NEW_YORK);
    expect(businessToday()).toBe("2026-12-31");
    expect(businessDay("2026-12-09T04:30:00Z")).toBe("2026-12-08");
    // A day alone is read as it is written, and has the year when it is not this year's there.
    expect(calendarDay("2026-12-20")).toBe("Dec 20");
    expect(calendarDay("2027-01-01")).toBe("Jan 1, 2027");
    expect(shortWeekday("2027-01-01")).toBe("Fri, Jan 1, 2027");
    expect(weekdayAndDay("2026-12-20")).toBe("Sunday, December 20");
    setBusinessZone(AUCKLAND);
    expect(businessToday(now)).toBe("2027-01-01");
    expect(businessDay("2026-12-09T04:30:00Z")).toBe("2026-12-09");
    expect(calendarDay("2026-12-20")).toBe("Dec 20, 2026");
    expect(calendarDay("2027-01-01")).toBe("Jan 1");
    expect(shortWeekday("2027-01-01")).toBe("Fri, Jan 1");
    expect(weekdayAndDay("2026-12-20")).toBe("Sunday, December 20, 2026");
  });

  it.each([
    [NEW_YORK, "2026-12-09T13:00:00Z", "2026-12-03T05:00Z", "2026-11-10T05:00Z", "2026-01-01T05:00Z"],
    // Just after each change of the clocks, whose week, month and year began on the other side of it.
    [NEW_YORK, "2026-03-10T15:00:00Z", "2026-03-04T05:00Z", "2026-02-09T05:00Z", "2026-01-01T05:00Z"],
    [NEW_YORK, "2026-11-05T15:00:00Z", "2026-10-30T04:00Z", "2026-10-07T04:00Z", "2026-01-01T05:00Z"],
    // Half past one in the morning of the 10th there.
    [KOLKATA, "2026-12-09T20:00:00Z", "2026-12-03T18:30Z", "2026-11-10T18:30Z", "2025-12-31T18:30Z"],
    // One in the morning of the new year there, eleven hours before it is UTC's.
    [AUCKLAND, "2026-12-31T12:00:00Z", "2026-12-25T11:00Z", "2026-12-02T11:00Z", "2026-12-31T11:00Z"],
    [AUCKLAND, "2026-04-07T00:00:00Z", "2026-03-31T11:00Z", "2026-03-08T11:00Z", "2025-12-31T11:00Z"],
    [AUCKLAND, "2026-09-29T00:00:00Z", "2026-09-22T12:00Z", "2026-08-30T12:00Z", "2025-12-31T11:00Z"],
  ])("start a list's periods as days start in %s at %s", (zone, at, last7, last30, thisYear) => {
    setBusinessZone(zone);
    const now = instant(at);
    const starts = (period: string): string | undefined => periodStart(period, now)?.replace(":00.000Z", "Z");
    expect([starts("last7"), starts("last30"), starts("thisYear")]).toEqual([last7, last30, thisYear]);
    expect(periodStart("any", now)).toBeUndefined();
  });

  it("write what is on the page again when they are told another", async () => {
    vi.useFakeTimers({ now: instant("2026-12-09T14:00:00Z") });
    setBusinessZone(NEW_YORK);
    const page = mount({ render: () => h("p", [dayAndTime(MOMENT), " · ", calendarDay("2026-12-09")]) });
    expect(page.text()).toBe("today, 8:05 AM · Dec 9");
    setBusinessZone(AUCKLAND);
    await nextTick();
    expect(page.text()).toBe("today, 2:05 AM · Dec 9");
    setBusinessZone(KOLKATA);
    await nextTick();
    expect(page.text()).toBe("today, 6:35 PM · Dec 9");
  });

  it("stay in the browser's own while they are told none, or one the browser does not know", () => {
    const seven = at(2026, 12, 7, 7, 30);
    expect(dayAndTime(seven, now)).toBe("today, 7:30 AM");
    setBusinessZone("Mars/Olympus_Mons");
    expect(dayAndTime(seven, now)).toBe("today, 7:30 AM");
    expect(localTime(seven)).toBe("07:30");
    expect(businessToday(now)).toBe("2026-12-07");
    expect(periodStart("last7", now)).toBe(at(2026, 12, 1, 0, 0));
  });
});

// The zone somebody on staff chose is told as the session's store tells it, over the business's.
describe("times in a zone somebody chose to see them in", () => {
  const NEW_YORK = "America/New_York";
  const CHICAGO = "America/Chicago";
  const PHOENIX = "America/Phoenix";
  const KOLKATA = "Asia/Kolkata";
  const AUCKLAND = "Pacific/Auckland";
  const instant = (iso: string): Date => new Date(iso);
  afterEach(() => void vi.useRealTimers());

  // Half past ten at night on December 8 where the business is.
  const MOMENT = "2026-12-09T03:30:00Z";
  it.each([
    [CHICAGO, "today, 9:30 PM", "Today", "2026-12-08", "21:30", "2026-12-02T06:00Z"],
    [KOLKATA, "today, 9:00 AM", "Today", "2026-12-09", "09:00", "2026-12-02T18:30Z"],
    [AUCKLAND, "today, 4:30 PM", "Today", "2026-12-09", "16:30", "2026-12-02T11:00Z"],
  ])("write every moment as it was in %s, and count days by the days there", (zone, said, head, day, clock, week) => {
    const now = instant("2026-12-09T04:15:00Z");
    setBusinessZone(NEW_YORK);
    expect(dayAndTime(MOMENT, now)).toBe("today, 10:30 PM");
    setChosenZone(zone);
    expect(dayAndTime(MOMENT, now)).toBe(said);
    expect(dayHeading(MOMENT, now)).toBe(head);
    expect([localDay(MOMENT), localTime(MOMENT)]).toEqual([day, clock]);
    expect(periodStart("last7", now)?.replace(":00.000Z", "Z")).toBe(week);
    // The business's again once they choose it, or one the browser cannot write in.
    setChosenZone("Mars/Olympus_Mons");
    expect(dayAndTime(MOMENT, now)).toBe("today, 10:30 PM");
    setChosenZone(zone);
    setChosenZone("");
    expect([localDay(MOMENT), localTime(MOMENT)]).toEqual(["2026-12-08", "22:30"]);
  });

  it("leave what day it is to the business, whatever day it is for them", () => {
    // Ten at night on New Year's Eve where the business is, and the afternoon of New Year's Day in Auckland.
    const now = instant("2027-01-01T03:00:00Z");
    vi.useFakeTimers({ now });
    setBusinessZone(NEW_YORK);
    setChosenZone(AUCKLAND);
    expect([businessToday(), businessDay(MOMENT)]).toEqual(["2026-12-31", "2026-12-08"]);
    expect(calendarDay("2026-12-20")).toBe("Dec 20");
    expect(calendarDay("2027-01-01")).toBe("Jan 1, 2027");
    // A moment goes without the year of the day it is for them.
    expect(shortDay(MOMENT)).toBe("Dec 9, 2026");
    expect(shortDay("2026-12-31T12:00:00Z")).toBe("Jan 1");
  });

  // Eight in the morning where the business is, as the server sends a send set for it.
  it.each([
    [CHICAGO, "2026-12-09T08:00", "Wed, Dec 9, 7:00 AM", "Wed, Dec 9, 2026, 7:00 AM"],
    [KOLKATA, "2026-12-09T08:00", "Wed, Dec 9, 6:30 PM", "Wed, Dec 9, 2026, 6:30 PM"],
    [AUCKLAND, "2026-12-09T08:00", "Thu, Dec 10, 2:00 AM", "Thu, Dec 10, 2026, 2:00 AM"],
    // Phoenix keeps one time all year, and is two hours behind New York in winter and three in summer: the days before
    // and after New York's clocks go back, and the hour that comes twice that night, whose first is meant.
    [PHOENIX, "2026-10-31T08:00", "Sat, Oct 31, 5:00 AM", "Sat, Oct 31, 2026, 5:00 AM"],
    [PHOENIX, "2026-11-01T01:30", "Sat, Oct 31, 10:30 PM", "Sat, Oct 31, 2026, 10:30 PM"],
    [PHOENIX, "2026-11-01T08:00", "Sun, Nov 1, 6:00 AM", "Sun, Nov 1, 2026, 6:00 AM"],
    // And those before and after they go forward, over a year's turn, which is written with its year.
    [PHOENIX, "2027-03-13T08:00", "Sat, Mar 13, 2027, 6:00 AM", "Sat, Mar 13, 2027, 6:00 AM"],
    [PHOENIX, "2027-03-14T08:00", "Sun, Mar 14, 2027, 5:00 AM", "Sun, Mar 14, 2027, 5:00 AM"],
    [AUCKLAND, "2026-12-31T08:00", "Fri, Jan 1, 2027, 2:00 AM", "Fri, Jan 1, 2027, 2:00 AM"],
  ])("write in %s the time the business's clocks read %s at", (zone, local, said, mailed) => {
    const now = instant("2026-12-08T15:00:00Z");
    setBusinessZone(NEW_YORK);
    setChosenZone(zone);
    expect([wallTime(local, now), wallMailDate(local)]).toEqual([said, mailed]);
    // As it is written to everybody else, wherever they are.
    setChosenZone("");
    expect(wallTime(local, now)).toMatch(local.endsWith("08:00") ? /, 8:00 AM$/ : /, 1:30 AM$/);
  });

  it("leave the year out of a time to come by the day it falls on for them", () => {
    // The morning of New Year's Eve where the business is, and already New Year's Day in Auckland.
    const now = instant("2026-12-31T15:00:00Z");
    setBusinessZone(NEW_YORK);
    setChosenZone(AUCKLAND);
    expect(wallTime("2026-12-31T08:00", now)).toBe("Fri, Jan 1, 2:00 AM");
    expect(wallTime("2026-12-30T08:00", now)).toBe("Thu, Dec 31, 2026, 2:00 AM");
  });

  it.each([
    ["", "6:00 AM", "6:00 AM"],
    [CHICAGO, "5:00 AM", "5:00 AM"],
    // Half an hour off the hour, and an hour earlier while New York's clocks are ahead.
    [KOLKATA, "4:30 PM", "3:30 PM"],
    [AUCKLAND, "12:00 AM", "10:00 PM"],
  ])(
    "write in %s the hour of something the business does every day, as today's falls there",
    (zone, winter, summer) => {
      setBusinessZone(NEW_YORK);
      setChosenZone(zone);
      expect(wallHour("06:00", instant("2026-12-09T15:00:00Z"))).toBe(winter);
      expect(wallHour("06:00", instant("2026-07-09T15:00:00Z"))).toBe(summer);
    },
  );

  it("read a time of day chosen by the business's clock by it, whatever zone they are in", () => {
    setBusinessZone(NEW_YORK);
    setChosenZone(KOLKATA);
    expect(["00:00", "06:00", "18:30"].map(clockTime)).toEqual(["12:00 AM", "6:00 AM", "6:30 PM"]);
  });

  it("read the business's times as they are written until its zone is known", () => {
    setChosenZone(KOLKATA);
    expect(wallTime("2026-12-09T08:00", instant("2026-12-08T15:00:00Z"))).toBe("Wed, Dec 9, 8:00 AM");
    expect(wallHour("06:00")).toBe("6:00 AM");
    // A moment needs only theirs.
    expect(timeOfDay(MOMENT)).toBe("9:00 AM");
  });

  it("write what is on the page again when they choose another", async () => {
    vi.useFakeTimers({ now: instant("2026-12-09T14:00:00Z") });
    setBusinessZone(NEW_YORK);
    const page = mount({ render: () => h("p", [dayAndTime(MOMENT), " · ", wallTime("2026-12-10T08:00")]) });
    expect(page.text()).toBe("yesterday, 10:30 PM · Thu, Dec 10, 8:00 AM");
    setChosenZone(CHICAGO);
    await nextTick();
    expect(page.text()).toBe("yesterday, 9:30 PM · Thu, Dec 10, 7:00 AM");
    // The business moving changes when its eight in the morning is, and no moment.
    setBusinessZone(KOLKATA);
    await nextTick();
    expect(page.text()).toBe("yesterday, 9:30 PM · Wed, Dec 9, 8:30 PM");
    setChosenZone("");
    await nextTick();
    expect(page.text()).toBe("today, 9:00 AM · Thu, Dec 10, 8:00 AM");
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
