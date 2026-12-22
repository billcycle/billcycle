// SPDX-License-Identifier: Apache-2.0

import { readNumber, typedPlain } from "@/utils/numbers";

// A clock's time as typed: "9", "9:30", "14:05".
const CLOCK = /^(\d{1,2})(?::(\d{2}))?$/;

// clock is a time typed as on a clock, in minutes from midnight, or undefined for what is not one.
function clock(typed: string): number | undefined {
  const m = CLOCK.exec(typed);
  if (!m) {
    return undefined;
  }
  const hours = Number(m[1]);
  const minutes = Number(m[2] ?? 0);
  return hours <= 24 && minutes < 60 ? hours * 60 + minutes : undefined;
}

// typedTime is the minutes an Hours field says, as Add time takes them: hours, "1.5" or "1,5"; hours and minutes,
// "1:30"; or a start and an end, "1:00–2:30", with a dash of any length or the wave that Japanese and Korean write for
// one, and spaces or none, which is the time between them. An end that is not after its start is that time the next half
// of the day ("11:00–1:00" is two hours), as somebody typing a clock's times reads them. Empty is null; undefined is
// what is none of these, which the field refuses. How long time may be is the server's to say.
export function typedTime(typed: string, locale: string): number | null | undefined {
  const text = typedPlain(typed).trim();
  if (text === "") {
    return null;
  }
  const span = text.split(/\s*[-–—~〜]\s*/);
  if (span.length === 2) {
    const from = clock(span[0]!);
    const to = clock(span[1]!);
    if (from === undefined || to === undefined || from === to) {
      return undefined;
    }
    let between = to - from;
    while (between <= 0) {
      between += 12 * 60;
    }
    return between;
  }
  const hm = /^(\d+):(\d{2})$/.exec(text);
  if (hm) {
    const minutes = Number(hm[2]);
    return minutes < 60 ? Number(hm[1]) * 60 + minutes : undefined;
  }
  const hours = readNumber(text, locale);
  return hours === null ? undefined : Math.round(hours * 60);
}

// elapsed is how long a timer has run, from when it started to now, as its clock shows it: "1:42:16", or to the minute
// as the week's cell does, "1:42". Before it started, as a clock a little behind the server's could say, it is none.
export function elapsed(startedAt: string, now: number, seconds = true): string {
  const total = Math.max(0, Math.floor((now - Date.parse(startedAt)) / 1000));
  const h = Math.floor(total / 3600);
  const m = String(Math.floor((total % 3600) / 60)).padStart(2, "0");
  const s = String(total % 60).padStart(2, "0");
  return seconds ? `${h}:${m}:${s}` : `${h}:${m}`;
}
