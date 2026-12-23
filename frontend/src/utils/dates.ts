// SPDX-License-Identifier: Apache-2.0
// Times as the pages write them, in the interface's language: "10:07 AM", "Nov 2", "today, 9:12 AM". The server sends
// every moment as an ISO string in UTC, and the pages write it in one time zone, wherever the browser is: the
// business's, as its emails and its PDFs do, or, in admin, the one whoever is signed in chose on Your profile. Until a
// page has been told the business's, it is the browser's.
//
// A day the server sends as a date alone ("2026-12-07") is no moment but a day where the business is, and is read as it
// is written. What day it is there now is businessToday, whoever is looking: what a date starts at, whether something
// has run out, and which year goes without saying.

import { computed, ref } from "vue";

import { i18n } from "@/i18n";
import { languageOf } from "@/i18n/languages";
import { upperFirst } from "@/utils/words";
import { knowsZone, momentIn, todayIn, wallIn } from "@/utils/zones";

function locale(): string {
  return i18n.global.locale.value;
}

// business is the business's time zone, and chosen the one whoever is signed in to admin has chosen to see times in,
// each by its IANA name, or "" for none. They are refs, so that a page writes what it has written again when either
// changes. shown is the zone moments are written in, "" for the browser's own.
const business = ref("");
const chosen = ref("");
const shown = computed(() => chosen.value || business.value);

// setBusinessZone and setChosenZone tell the pages the two, which the stores do as the server says them
// (stores/business.ts and stores/adminSession.ts). A zone the browser does not know is the same as none, as it can
// write nothing in it.
export function setBusinessZone(zone: string): void {
  business.value = knowsZone(zone) ? zone : "";
}

export function setChosenZone(zone: string): void {
  chosen.value = knowsZone(zone) ? zone : "";
}

// businessToday is the day it is where the business is, as the server writes a date alone, for what the business's own
// day decides rather than the reader's. Where an answer carries the server's today, a page goes by that instead.
export function businessToday(now = new Date()): string {
  return todayIn(business.value, now);
}

// businessDay is the day a moment falls on where the business is, to be counted from or to another of its days.
export function businessDay(iso: string): string {
  return todayIn(business.value, new Date(iso));
}

// written is a moment in the zone shown, by the parts of it asked for.
function written(iso: string, parts: Intl.DateTimeFormatOptions): string {
  return new Intl.DateTimeFormat(locale(), { ...parts, timeZone: shown.value || undefined }).format(new Date(iso));
}

// otherYear is how a day's year is written beside one that falls in another, and not at all in the same.
function otherYear(day: string, today: string): "numeric" | undefined {
  return day.slice(0, 4) === today.slice(0, 4) ? undefined : "numeric";
}

// timeOfDay is the time alone: "10:07 AM".
export function timeOfDay(iso: string): string {
  return written(iso, { hour: "numeric", minute: "2-digit" });
}

// shortDay is the day alone, "Nov 2", with the year when it is not this year's: "Nov 2, 2025".
export function shortDay(iso: string, now = new Date()): string {
  return written(iso, { month: "short", day: "numeric", year: otherYear(localDay(iso), dayOf(now)) });
}

// withTime is a day in words with the time of a moment after it, and between them what the language puts there: a comma
// in English, a space in Japanese. It is asked of a day and a time written together, once for each language.
const gaps = new Map<string, string>();
function withTime(day: string, iso: string): string {
  let gap = gaps.get(locale());
  if (gap === undefined) {
    const parts = new Intl.DateTimeFormat(locale(), {
      month: "short",
      day: "numeric",
      hour: "numeric",
      minute: "2-digit",
    }).formatToParts();
    // A language that writes the hour's half of the day first, as Korean does, has the gap before that. Japanese,
    // Chinese and Korean write a letter for the day there too (30日 9:12), which is the day's.
    const time = parts.findIndex((p) => p.type === "hour" || p.type === "dayPeriod");
    gap = parts[time - 1]!.value.replace(/^\p{L}+/u, "");
    gaps.set(locale(), gap);
  }
  return `${day}${gap}${timeOfDay(iso)}`;
}

// dayAndTime is a moment as a person says it: "today, 9:12 AM", "yesterday, 4:05 PM", "Nov 2, 9:12 AM".
export function dayAndTime(iso: string, now = new Date()): string {
  return withTime(relativeDay(iso, now), iso);
}

// relativeDay is the day a moment falls on as a person says it: "today", "yesterday", "Nov 2". Today and yesterday are
// the language's own words for them.
export function relativeDay(iso: string, now = new Date()): string {
  const days = daysAgo(iso, now);
  return days === 0 || days === 1
    ? new Intl.RelativeTimeFormat(locale(), { numeric: "auto" }).format(-days, "day")
    : shortDay(iso, now);
}

// dayHeading is a day as a list grouped by day heads its part of it: "Today", "Yesterday", "Monday, Dec 1", with the
// year when it is not this year's: "Monday, Dec 1, 2025".
export function dayHeading(iso: string, now = new Date()): string {
  const days = daysAgo(iso, now);
  if (days === 0 || days === 1) {
    return upperFirst(new Intl.RelativeTimeFormat(locale(), { numeric: "auto" }).format(-days, "day"));
  }
  const day = written(iso, {
    weekday: "long",
    month: "short",
    day: "numeric",
    year: otherYear(localDay(iso), dayOf(now)),
  });
  // A heading starts with a capital in every language, and a weekday, in most, does not.
  return upperFirst(day);
}

// fullDay is a day written out in full: "Monday, December 7, 2026".
export function fullDay(iso: string): string {
  return written(iso, { weekday: "long", month: "long", day: "numeric", year: "numeric" });
}

// mailDate is a moment as a mail app heads a message with it: "Wed, Nov 18, 2026, 10:24 AM".
export function mailDate(iso: string): string {
  return written(iso, {
    weekday: "short",
    month: "short",
    day: "numeric",
    year: "numeric",
    hour: "numeric",
    minute: "2-digit",
  });
}

// dayYearAndTime is a moment as a record's details say when it happened: "Dec 6, 2026, 10:21 AM".
export function dayYearAndTime(iso: string): string {
  return withTime(written(iso, { month: "short", day: "numeric", year: "numeric" }), iso);
}

// longDayAndTime is a moment written out as a receipt says when something was paid: "December 6, 2026, 10:21 AM".
export function longDayAndTime(iso: string): string {
  return withTime(written(iso, { month: "long", day: "numeric", year: "numeric" }), iso);
}

// localDay and localTime are a moment as a spreadsheet reads it, in the zone shown: "2026-12-07" and "14:05". The day is
// also how a list tells which day a moment falls on.
export function localDay(iso: string): string {
  return dayOf(new Date(iso));
}

export function localTime(iso: string): string {
  return wallIn(shown.value, new Date(iso)).slice(11);
}

function dayOf(at: Date): string {
  return todayIn(shown.value, at);
}

// daysAgo is how many days ago a moment was, by the days of the zone shown rather than the hours since: 0 for any time
// today, 1 for yesterday, and below 0 for a day to come.
export function daysAgo(iso: string, now = new Date()): number {
  return daysApart(localDay(iso), dayOf(now));
}

// periodStart is when the period a list's When filter names began, as the server takes a moment, or undefined for any
// time. A period is of whole days in the zone shown, as the list writes them: the last 7 days are today and the six
// before it, the last 30 today and the 29, as Payment events counts them (services/payments, eventsSince), and this year
// is since January 1. Each starts as its first day does there, whatever the clocks have done since.
export function periodStart(period: string, now = new Date()): string | undefined {
  const today = dayOf(now);
  const from = (day: string): string => momentIn(shown.value, `${day}T00:00`).toISOString();
  switch (period) {
    case "last7":
      return from(addDays(today, -6));
    case "last30":
      return from(addDays(today, -29));
    case "thisYear":
      return from(`${today.slice(0, 4)}-01-01`);
    default:
      return undefined;
  }
}

// monthAndYear is a day the server sends as a date alone ("2026-12-07"), as the month and year it falls in: "Dec 2026",
// or written out, as a subscription's run names the month it bills: "December 2026". The day is the business's, not a
// moment, so it is read as it is written rather than moved into the zone shown.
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
// year when it is not this year's where the business is: "Jan 1, 2027". Like monthAndYear, it is read as it is written.
// An answer that says its own today has its days written by that.
export function calendarDay(day: string, today = businessToday()): string {
  const [year, month, date] = day.split("-").map(Number);
  return new Intl.DateTimeFormat(locale(), { month: "short", day: "numeric", year: otherYear(day, today) }).format(
    new Date(year!, month! - 1, date!),
  );
}

// dayAndYear is a day the server sends as a date alone ("2026-11-18") as a short date with its year, this year's too:
// "Nov 18, 2026". It is how the portal says when an invoice was sent, which the year makes plain at a glance.
export function dayAndYear(day: string, inLocale = locale()): string {
  const [year, month, date] = day.split("-").map(Number);
  return new Intl.DateTimeFormat(inLocale, { month: "short", day: "numeric", year: "numeric" }).format(
    new Date(year!, month! - 1, date!),
  );
}

// monthDay is a day the server sends as a date alone ("2026-11-28"), short and without its year, as a document prints the
// day a late fee was added beside it: "Nov 28", as the PDF does. Like calendarDay, it is read as it is written.
export function monthDay(day: string, inLocale = locale()): string {
  const [year, month, date] = day.split("-").map(Number);
  return new Intl.DateTimeFormat(inLocale, { month: "short", day: "numeric" }).format(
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
export function longDay(day: string, inLocale = locale()): string {
  const [year, month, date] = day.split("-").map(Number);
  return new Intl.DateTimeFormat(inLocale, { month: "long", day: "numeric", year: "numeric" }).format(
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
export function weekdayAndDay(day: string, today = businessToday()): string {
  const [year, month, date] = day.split("-").map(Number);
  return new Intl.DateTimeFormat(locale(), {
    weekday: "long",
    month: "long",
    day: "numeric",
    year: otherYear(day, today),
  }).format(new Date(year!, month! - 1, date!));
}

// shortWeekday is a day the server sends as a date alone, as a project's Time card dates the time logged on it: "Thu,
// Dec 3", with the year when it is not this year's: "Mon, Jan 4, 2027". Like longDay, it is read as it is written.
export function shortWeekday(day: string, today = businessToday()): string {
  const [year, month, date] = day.split("-").map(Number);
  return new Intl.DateTimeFormat(locale(), {
    weekday: "short",
    month: "short",
    day: "numeric",
    year: otherYear(day, today),
  }).format(new Date(year!, month! - 1, date!));
}

// weekColumn is a day the server sends as a date alone, as a week's column heads it: its weekday and the day of the
// month, "Mon 30", or as the language writes the two together: "30日(月)". English itself would write "30 Mon", which
// nobody says. Like longDay, it is read as it is written.
export function weekColumn(day: string): string {
  const [year, month, date] = day.split("-").map(Number);
  const at = new Date(year!, month! - 1, date!);
  if (languageOf(locale()) !== "en") {
    return new Intl.DateTimeFormat(locale(), { weekday: "short", day: "numeric" }).format(at);
  }
  return `${new Intl.DateTimeFormat(locale(), { weekday: "short" }).format(at)} ${date}`;
}

// wallTime is a day and a time the server sends as they read where the business is ("2026-12-09T08:00"), as the drawing
// writes a time to come: "Wed, Dec 9, 8:00 AM", with the year when it is not this year's: "Fri, Jan 8, 2027, 8:00 AM".
// It is a moment, so it is written in the zone shown as every other is: a send set for eight in the morning where the
// business is says 8:00 AM wherever the browser is, and 7:00 AM to whoever chose to see times an hour behind.
export function wallTime(local: string, now = new Date()): string {
  return wallWritten(local, (day) => otherYear(day, dayOf(now)));
}

// wallMailDate is a day and a time the server sends as they read where the business is, as a mail app heads a message
// with it, always with its year, as mailDate writes a moment: "Tue, Dec 15, 2026, 7:00 AM".
export function wallMailDate(local: string): string {
  return wallWritten(local, () => "numeric");
}

// wallHour is the time of day that something happens at every day where the business is, as the server's workers keep
// theirs ("06:00"), as today's falls in the zone shown: "6:00 AM", or "5:00 AM" an hour behind.
export function wallHour(time: string, now = new Date()): string {
  return asRead(shownWall(`${businessToday(now)}T${time}`), { hour: "numeric", minute: "2-digit" });
}

// clockTime is a time of day as the server keeps it ("06:00") as a clock where the business is reads it, whatever zone
// times are shown in: "6:00 AM". It is how a time is chosen that everything follows there, and said once it is changed.
export function clockTime(time: string): string {
  return asRead(`2000-01-01T${time}`, { hour: "numeric", minute: "2-digit" });
}

// wallWritten writes local, a day and a time where the business is, in the zone shown, with its year as year says of the
// day it falls on there.
function wallWritten(local: string, year: (day: string) => "numeric" | undefined): string {
  const read = shownWall(local);
  return asRead(read, {
    weekday: "short",
    month: "short",
    day: "numeric",
    year: year(read),
    hour: "numeric",
    minute: "2-digit",
  });
}

// shownWall is what the clocks of the zone shown read when the business's read local. In the business's own zone that is
// local itself, as it also is until the business's zone is known.
function shownWall(local: string): string {
  return business.value === "" || shown.value === business.value
    ? local
    : wallIn(shown.value, momentIn(business.value, local));
}

// asRead is a day and a time as they are read off a clock, by the parts of them asked for. They are written in UTC,
// where no change of the clocks can move eight o'clock to nine.
function asRead(local: string, parts: Intl.DateTimeFormatOptions): string {
  return new Intl.DateTimeFormat(locale(), { ...parts, timeZone: "UTC" }).format(new Date(`${local}Z`));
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
