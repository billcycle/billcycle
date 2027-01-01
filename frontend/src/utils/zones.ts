// SPDX-License-Identifier: Apache-2.0
// Time zones as Settings › General offers them: the five zones of the mainland US and Arizona first, by the names
// people know them by, then every other zone the browser knows, by its IANA name. The server checks the zone chosen
// against its own copy of the zone database, so a zone offered here that it does not know is refused there.
//
// And what a zone's clocks read: the day it is there, how far they are from UTC, and the moment they read a day and a
// time. utils/dates.ts writes every time by them. "" is the browser's own zone in each.

const MINUTE = 60_000;
const DAY = 86_400_000;

// NAMED_ZONES are the zones a US business is most likely in, each with the key of its everyday name in the words
// (zones.eastern is "Eastern"), in the order the country runs from east to west.
export const NAMED_ZONES = [
  { zone: "America/New_York", name: "eastern" },
  { zone: "America/Chicago", name: "central" },
  { zone: "America/Denver", name: "mountain" },
  { zone: "America/Phoenix", name: "arizona" },
  { zone: "America/Los_Angeles", name: "pacific" },
] as const;

// namedZone is the key of a zone's everyday name, or "" for a zone that is called by its IANA name.
export function namedZone(zone: string): string {
  return NAMED_ZONES.find((z) => z.zone === zone)?.name ?? "";
}

// otherZones are the zones offered after the named ones: UTC, then every zone the browser knows in alphabetical order.
// The zones given join them when the browser does not list them (the one saved, the default), so that a select always
// holds the value it shows: a browser lists the zones by their current names, and Chrome leaves out UTC.
export function otherZones(include: string[] = []): string[] {
  const named = new Set<string>(NAMED_ZONES.map((z) => z.zone));
  const known = typeof Intl.supportedValuesOf === "function" ? Intl.supportedValuesOf("timeZone") : [];
  const rest = new Set([...known, ...include.filter(Boolean)]);
  rest.delete("UTC");
  return ["UTC", ...[...rest].filter((z) => !named.has(z)).sort((a, b) => a.localeCompare(b))];
}

// knowsZone is whether this browser can write a time in a zone. The server's copy of the zone database may be newer than
// the browser's, and a browser asked for a zone it does not have throws, wherever a time was to be written.
export function knowsZone(zone: string): boolean {
  if (zone === "") {
    return false;
  }
  try {
    clock(zone);
    return true;
  } catch {
    return false;
  }
}

// todayIn is the day it is in a zone at a moment, as the server writes a date alone ("2026-12-13"): the business's
// today, for a page that works days out from it. A zone the browser does not know is taken for UTC.
export function todayIn(zone: string, at = new Date()): string {
  return wallIn(zone, at).slice(0, 10);
}

// wallIn is what a zone's clocks read at a moment, as the server writes a day and a time ("2026-12-13T21:05"). A zone the
// browser does not know is taken for UTC.
export function wallIn(zone: string, at = new Date()): string {
  let offset = 0;
  try {
    offset = offsetMinutes(zone, at);
  } catch {
    // An unknown zone throws; the server checks every zone it keeps, so this is a browser without it.
  }
  return new Date(at.getTime() + offset * MINUTE).toISOString().slice(0, 16);
}

// momentIn is the moment a zone's clocks read a day and a time ("2026-12-09T08:00"). On the night the clocks go back
// they read an hour twice, and it is the first; on the night they go forward they skip one, and a time in it is as far
// past the change as it is into the hour skipped, so that a day whose midnight is skipped starts when it does.
export function momentIn(zone: string, wall: string): Date {
  const read = Date.parse(`${wall}Z`);
  // The clocks change at most once in the two days round a time, so these are the only two it can be read by. The one
  // before the change is the further ahead when they go back, and gives the earlier moment.
  const [before, after] = [read - DAY, read + DAY].map((at) => read - offsetMinutes(zone, new Date(at)) * MINUTE);
  const reads = (at: number): boolean => at + offsetMinutes(zone, new Date(at)) * MINUTE === read;
  return new Date(!reads(before!) && reads(after!) ? after! : before!);
}

// offsetMinutes is how far a zone's clocks are ahead of UTC at a moment, in minutes: -300 for New York in winter, 330
// for Kolkata. A zone that keeps summer time has two, which is why the moment is asked for.
export function offsetMinutes(zone: string, at = new Date()): number {
  const parts = clock(zone).formatToParts(at);
  const part = (type: Intl.DateTimeFormatPartTypes) => Number(parts.find((p) => p.type === type)?.value ?? 0);
  const wall = Date.UTC(part("year"), part("month") - 1, part("day"), part("hour"), part("minute"), part("second"));
  // The parts are whole seconds, so the moment is too.
  return Math.round((wall - Math.floor(at.getTime() / 1000) * 1000) / MINUTE);
}

// clock is what reads a zone's clocks, kept once it is made: making one takes far longer than reading by it, and a
// download reads the clocks for thousands of moments. The browser's own is made each time, as a laptop taken to another
// zone moves it.
const clocks = new Map<string, Intl.DateTimeFormat>();
function clock(zone: string): Intl.DateTimeFormat {
  const kept = clocks.get(zone);
  if (kept) {
    return kept;
  }
  const made = new Intl.DateTimeFormat("en-US", {
    timeZone: zone || undefined,
    hourCycle: "h23",
    year: "numeric",
    month: "numeric",
    day: "numeric",
    hour: "numeric",
    minute: "numeric",
    second: "numeric",
  });
  if (zone) {
    clocks.set(zone, made);
  }
  return made;
}
