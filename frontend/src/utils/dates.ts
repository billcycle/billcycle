// SPDX-License-Identifier: Apache-2.0
// Times as the pages write them, in the interface's language and the browser's time zone: "10:07 AM", "Nov 2",
// "today, 9:12 AM". The server sends every time as an ISO string in UTC.

import { i18n } from "@/i18n";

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

// dayAndTime is a moment as a person says it: "today, 9:12 AM", "yesterday, 4:05 PM", "Nov 2, 9:12 AM". Today and
// yesterday are the language's own words for them.
export function dayAndTime(iso: string, now = new Date()): string {
  const d = new Date(iso);
  const days = Math.round((startOfDay(now) - startOfDay(d)) / 86_400_000);
  const day =
    days === 0 || days === 1
      ? new Intl.RelativeTimeFormat(locale(), { numeric: "auto" }).format(-days, "day")
      : shortDay(iso, now);
  return `${day}, ${timeOfDay(iso)}`;
}

function startOfDay(d: Date): number {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
}

// monthAndYear is a day the server sends as a date alone ("2026-12-07"), as the month and year it falls in: "Dec 2026".
// The day is the business's, not a moment, so it is read as it is written rather than moved into the browser's zone.
export function monthAndYear(day: string): string {
  const [year, month] = day.split("-").map(Number);
  return new Intl.DateTimeFormat(locale(), { month: "short", year: "numeric" }).format(new Date(year!, month! - 1, 1));
}
