// SPDX-License-Identifier: Apache-2.0
// Times as the pages write them, in the interface's language and the browser's time zone: "10:07 AM", "Nov 2",
// "today, 9:12 AM". The server sends every time as an ISO string in UTC.

import { i18n } from "@/i18n";
import { upperFirst } from "@/utils/words";

function locale(): string {
  return i18n.global.locale.value;
}

// timeOfDay is the time alone: "10:07 AM".
export function timeOfDay(iso: string): string {
  return new Intl.DateTimeFormat(locale(), { hour: "numeric", minute: "2-digit" }).format(new Date(iso));
}

// shortDay is the day alone, "Nov 2", with the year when it is not this year's: "Nov 2, 2025".
export function shortDay(iso: string, now = new Date()): string {
  const d = new Date(iso);
  const sameYear = d.getFullYear() === now.getFullYear();
  return new Intl.DateTimeFormat(locale(), {
    month: "short",
    day: "numeric",
    year: sameYear ? undefined : "numeric",
  }).format(d);
}

// dayAndTime is a moment as a person says it: "today, 9:12 AM", "yesterday, 4:05 PM", "Nov 2, 9:12 AM".
export function dayAndTime(iso: string, now = new Date()): string {
  return `${relativeDay(iso, now)}, ${timeOfDay(iso)}`;
}

// relativeDay is the day a moment falls on as a person says it: "today", "yesterday", "Nov 2". Today and yesterday are
// the language's own words for them.
export function relativeDay(iso: string, now = new Date()): string {
  const days = Math.round((startOfDay(now) - startOfDay(new Date(iso))) / 86_400_000);
  return days === 0 || days === 1
    ? new Intl.RelativeTimeFormat(locale(), { numeric: "auto" }).format(-days, "day")
    : shortDay(iso, now);
}

// dayHeading is a day as a list grouped by day heads its part of it: "Today", "Yesterday", "Monday, Dec 1", with the
// year when it is not this year's: "Monday, Dec 1, 2025".
export function dayHeading(iso: string, now = new Date()): string {
  const d = new Date(iso);
  const days = Math.round((startOfDay(now) - startOfDay(d)) / 86_400_000);
  if (days === 0 || days === 1) {
    return upperFirst(new Intl.RelativeTimeFormat(locale(), { numeric: "auto" }).format(-days, "day"));
  }
  return new Intl.DateTimeFormat(locale(), {
    weekday: "long",
    month: "short",
    day: "numeric",
    year: d.getFullYear() === now.getFullYear() ? undefined : "numeric",
  }).format(d);
}

// fullDay is a day written out in full: "Monday, December 7, 2026".
export function fullDay(iso: string): string {
  return new Intl.DateTimeFormat(locale(), { weekday: "long", month: "long", day: "numeric", year: "numeric" }).format(
    new Date(iso),
  );
}

// mailDate is a moment as a mail app heads a message with it: "Wed, Nov 18, 2026, 10:24 AM".
export function mailDate(iso: string): string {
  return new Intl.DateTimeFormat(locale(), {
    weekday: "short",
    month: "short",
    day: "numeric",
    year: "numeric",
    hour: "numeric",
    minute: "2-digit",
  }).format(new Date(iso));
}

// dayYearAndTime is a moment as a record's details say when it happened: "Dec 6, 2026, 10:21 AM".
export function dayYearAndTime(iso: string): string {
  const day = new Intl.DateTimeFormat(locale(), { month: "short", day: "numeric", year: "numeric" }).format(
    new Date(iso),
  );
  return `${day}, ${timeOfDay(iso)}`;
}

// longDayAndTime is a moment written out as a receipt says when something was paid: "December 6, 2026, 10:21 AM".
export function longDayAndTime(iso: string): string {
  const day = new Intl.DateTimeFormat(locale(), { month: "long", day: "numeric", year: "numeric" }).format(
    new Date(iso),
  );
  return `${day}, ${timeOfDay(iso)}`;
}

// localDay and localTime are a moment as a spreadsheet reads it, in the browser's zone: "2026-12-07" and "14:05". The
// day is also how a list tells which day a moment falls on, wherever the browser is.
export function localDay(iso: string): string {
  const d = new Date(iso);
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

export function localTime(iso: string): string {
  const d = new Date(iso);
  return `${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

const pad = (n: number): string => String(n).padStart(2, "0");

function startOfDay(d: Date): number {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
}

// monthAndYear is a day the server sends as a date alone ("2026-12-07"), as the month and year it falls in: "Dec 2026",
// or written out, as a subscription's run names the month it bills: "December 2026". The day is the business's, not a
// moment, so it is read as it is written rather than moved into the browser's zone.
export function monthAndYear(day: string, width: "short" | "long" = "short"): string {
  const [year, month] = day.split("-").map(Number);
  return new Intl.DateTimeFormat(locale(), { month: width, year: "numeric" }).format(new Date(year!, month! - 1, 1));
}

// monthName is the month a day the server sends as a date alone falls in, written out ("December"), or short, as a
// chart's axis writes it ("Dec"). Like monthAndYear, it is read as it is written.
export function monthName(day: string, width: "long" | "short" = "long"): string {
  const [year, month] = day.split("-").map(Number);
  return new Intl.DateTimeFormat(locale(), { month: width }).format(new Date(year!, month! - 1, 1));
}

// calendarDay is a day the server sends as a date alone ("2027-01-01"), as the pages write a day: "Jan 1", with the
// year when it is not this year's: "Jan 1, 2027". Like monthAndYear, it is read as it is written.
export function calendarDay(day: string, now = new Date()): string {
  const [year, month, date] = day.split("-").map(Number);
  return new Intl.DateTimeFormat(locale(), {
    month: "short",
    day: "numeric",
    year: year === now.getFullYear() ? undefined : "numeric",
  }).format(new Date(year!, month! - 1, date!));
}

// dayAndYear is a day the server sends as a date alone ("2026-11-18") as a short date with its year, this year's too:
// "Nov 18, 2026". It is how the portal says when an invoice was sent, which the year makes plain at a glance.
export function dayAndYear(day: string): string {
  const [year, month, date] = day.split("-").map(Number);
  return new Intl.DateTimeFormat(locale(), { month: "short", day: "numeric", year: "numeric" }).format(
    new Date(year!, month! - 1, date!),
  );
}

// monthDay is a day the server sends as a date alone ("2026-11-28"), short and without its year, as a document prints the
// day a late fee was added beside it: "Nov 28", as the PDF does. Like calendarDay, it is read as it is written.
export function monthDay(day: string): string {
  const [year, month, date] = day.split("-").map(Number);
  return new Intl.DateTimeFormat(locale(), { month: "short", day: "numeric" }).format(
    new Date(year!, month! - 1, date!),
  );
}

// addDays is the day n days after a day the server sends as a date alone ("2026-12-08"), written the same way: the day
// an invoice dated then falls due on terms of n days. It is counted on the calendar alone, so that no time zone or
// change of the clocks can move it.
export function addDays(day: string, n: number): string {
  const [year, month, date] = day.split("-").map(Number);
  return new Date(Date.UTC(year!, month! - 1, date! + n)).toISOString().slice(0, 10);
}

// longDay is a day the server sends as a date alone, written out as a document says when something is due: "December
// 23, 2026". Like calendarDay, it is read as it is written.
export function longDay(day: string): string {
  const [year, month, date] = day.split("-").map(Number);
  return new Intl.DateTimeFormat(locale(), { month: "long", day: "numeric", year: "numeric" }).format(
    new Date(year!, month! - 1, date!),
  );
}

// dayInFull is a day the server sends as a date alone, written out in full, as the home page dates itself: "Wednesday,
// December 9, 2026". Like longDay, it is read as it is written.
export function dayInFull(day: string): string {
  const [year, month, date] = day.split("-").map(Number);
  return new Intl.DateTimeFormat(locale(), { weekday: "long", month: "long", day: "numeric", year: "numeric" }).format(
    new Date(year!, month! - 1, date!),
  );
}

// weekdayAndDay is a day the server sends as a date alone, as a sentence says when something should happen: "Thursday,
// December 10", with the year when it is not this year's: "Monday, January 4, 2027". Like longDay, it is read as it is
// written.
export function weekdayAndDay(day: string, now = new Date()): string {
  const [year, month, date] = day.split("-").map(Number);
  return new Intl.DateTimeFormat(locale(), {
    weekday: "long",
    month: "long",
    day: "numeric",
    year: year === now.getFullYear() ? undefined : "numeric",
  }).format(new Date(year!, month! - 1, date!));
}

// shortWeekday is a day the server sends as a date alone, as a project's Time card dates the time logged on it: "Thu,
// Dec 3", with the year when it is not this year's: "Mon, Jan 4, 2027". Like longDay, it is read as it is written.
export function shortWeekday(day: string, now = new Date()): string {
  const [year, month, date] = day.split("-").map(Number);
  return new Intl.DateTimeFormat(locale(), {
    weekday: "short",
    month: "short",
    day: "numeric",
    year: year === now.getFullYear() ? undefined : "numeric",
  }).format(new Date(year!, month! - 1, date!));
}

// weekColumn is a day the server sends as a date alone, as a week's column heads it: its weekday and the day of the
// month, "Mon 30". Like longDay, it is read as it is written.
export function weekColumn(day: string): string {
  const [year, month, date] = day.split("-").map(Number);
  const weekdayName = new Intl.DateTimeFormat(locale(), { weekday: "short" }).format(
    new Date(year!, month! - 1, date!),
  );
  return `${weekdayName} ${date}`;
}

// wallTime is a day and a time the server sends as they read where the business is ("2026-12-09T08:00"), as the drawing
// writes a time to come: "Wed, Dec 9, 8:00 AM", with the year when it is not this year's: "Fri, Jan 8, 2027, 8:00 AM".
// Like calendarDay, it is read as it is written rather than moved into the browser's zone: a send set for eight in the
// morning where the business is says 8:00 AM wherever it is read.
export function wallTime(local: string, now = new Date()): string {
  return wallWritten(local, (year) => year !== now.getFullYear());
}

// wallMailDate is a day and a time the server sends as they read where the business is, as a mail app heads a message
// with it, always with its year, as mailDate writes a moment: "Tue, Dec 15, 2026, 7:00 AM". Like wallTime, it is read
// as it is written: an email that goes at seven in the morning where the business is is dated 7:00 AM wherever it is
// read.
export function wallMailDate(local: string): string {
  return wallWritten(local, () => true);
}

// wallWritten writes local, a day and a time where the business is, with its year when withYear says so of the year.
function wallWritten(local: string, withYear: (year: number) => boolean): string {
  const [day = "", time = ""] = local.split("T");
  const [year, month, date] = day.split("-").map(Number);
  const [hour, minute] = time.split(":").map(Number);
  // Written in UTC, where no change of the clocks can move eight o'clock to nine.
  return new Intl.DateTimeFormat(locale(), {
    timeZone: "UTC",
    weekday: "short",
    month: "short",
    day: "numeric",
    year: withYear(year!) ? "numeric" : undefined,
    hour: "numeric",
    minute: "2-digit",
  }).format(new Date(Date.UTC(year!, month! - 1, date!, hour!, minute!)));
}

// weekday is the day of the week a day the server sends as a date alone falls on, from 0 for Sunday to 6 for Saturday.
// Like addDays, it is counted on the calendar alone.
export function weekday(day: string): number {
  const [year, month, date] = day.split("-").map(Number);
  return new Date(Date.UTC(year!, month! - 1, date!)).getUTCDay();
}

// daysApart is how many days after the day from the day to is, both as the server sends a day alone, counted on the
// calendar as addDays counts them: below zero when to comes first.
export function daysApart(from: string, to: string): number {
  const utc = (day: string): number => {
    const [year, month, date] = day.split("-").map(Number);
    return Date.UTC(year!, month! - 1, date!);
  };
  return Math.round((utc(to) - utc(from)) / 86_400_000);
}

// fromToday is how far a day is from today, both as the server sends a day alone, as a person says it: "today",
// "tomorrow", "in 5 days", "3 weeks ago". Under two weeks it counts days, under two months weeks, and past that months.
export function fromToday(day: string, today: string): string {
  const n = daysApart(today, day);
  const say = new Intl.RelativeTimeFormat(locale(), { numeric: "auto" });
  const far = Math.abs(n);
  if (far < 14) {
    return say.format(n, "day");
  }
  return far < 60 ? say.format(Math.round(n / 7), "week") : say.format(Math.round(n / 30), "month");
}
