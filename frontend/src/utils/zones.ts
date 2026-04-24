// SPDX-License-Identifier: Apache-2.0
// Time zones as Settings › General offers them: the five zones of the mainland US and Arizona first, by the names
// people know them by, then every other zone the browser knows, by its IANA name. The server checks the zone chosen
// against its own copy of the zone database, so a zone offered here that it does not know is refused there.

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

// todayIn is the day it is in a zone at a moment, as the server writes a date alone ("2026-12-13"): the business's
// today, for a page that works days out from it. A zone the browser does not know is taken for UTC.
export function todayIn(zone: string, at = new Date()): string {
  let offset = 0;
  try {
    offset = offsetMinutes(zone, at);
  } catch {
    // An unknown zone throws; the server checks every zone it keeps, so this is a browser without it.
  }
  return new Date(at.getTime() + offset * 60_000).toISOString().slice(0, 10);
}

// offsetMinutes is how far a zone's clocks are ahead of UTC at a moment, in minutes: -300 for New York in winter, 330
// for Kolkata. A zone that keeps summer time has two, which is why the moment is asked for.
export function offsetMinutes(zone: string, at = new Date()): number {
  const parts = new Intl.DateTimeFormat("en-US", {
    timeZone: zone,
    hourCycle: "h23",
    year: "numeric",
    month: "numeric",
    day: "numeric",
    hour: "numeric",
    minute: "numeric",
    second: "numeric",
  }).formatToParts(at);
  const part = (type: Intl.DateTimeFormatPartTypes) => Number(parts.find((p) => p.type === type)?.value ?? 0);
  const wall = Date.UTC(part("year"), part("month") - 1, part("day"), part("hour"), part("minute"), part("second"));
  // The parts are whole seconds, so the moment is too.
  return Math.round((wall - Math.floor(at.getTime() / 1000) * 1000) / 60_000);
}
