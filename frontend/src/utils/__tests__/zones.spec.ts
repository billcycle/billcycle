// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it, vi } from "vitest";

import { DATE_FORMATS, writeDate } from "@/utils/dateFormats";
import { knowsZone, momentIn, NAMED_ZONES, namedZone, offsetMinutes, otherZones, todayIn, wallIn } from "@/utils/zones";

describe("time zones", () => {
  it.each([
    ["New York in winter", "America/New_York", "2026-12-07T12:00:00Z", -300],
    ["New York in summer", "America/New_York", "2026-07-07T12:00:00Z", -240],
    ["Phoenix, which keeps no summer time", "America/Phoenix", "2026-07-07T12:00:00Z", -420],
    ["Kolkata, half an hour off the hour", "Asia/Kolkata", "2026-12-07T12:00:00Z", 330],
    ["Kathmandu, a quarter off", "Asia/Kathmandu", "2026-12-07T12:00:00Z", 345],
    ["UTC", "UTC", "2026-12-07T12:00:00.750Z", 0],
  ])("say how far %s is ahead of UTC", (_, zone, at, want) => {
    expect(offsetMinutes(zone, new Date(at))).toBe(want);
  });

  it.each([
    ["New York, still the day before", "America/New_York", "2026-12-14T03:00:00Z", "2026-12-13"],
    ["UTC", "UTC", "2026-12-14T03:00:00Z", "2026-12-14"],
    ["Kolkata, already the day after", "Asia/Kolkata", "2026-12-13T20:00:00Z", "2026-12-14"],
    ["a zone nobody knows, taken for UTC", "Mars/Olympus_Mons", "2026-12-13T23:30:00Z", "2026-12-13"],
  ])("say what day it is in %s", (_, zone, at, want) => {
    expect(todayIn(zone, new Date(at))).toBe(want);
  });

  it.each([
    ["New York in winter", "America/New_York", "2026-12-09T13:00:30Z", "2026-12-09T08:00"],
    ["New York in summer", "America/New_York", "2026-07-09T12:00:00Z", "2026-07-09T08:00"],
    ["Kolkata, half an hour off the hour", "Asia/Kolkata", "2026-12-09T13:00:00Z", "2026-12-09T18:30"],
    ["Auckland, already the day after", "Pacific/Auckland", "2026-12-09T13:00:00Z", "2026-12-10T02:00"],
    ["a zone nobody knows, taken for UTC", "Mars/Olympus_Mons", "2026-12-09T13:00:00Z", "2026-12-09T13:00"],
  ])("say what the clocks read in %s", (_, zone, at, want) => {
    expect(wallIn(zone, new Date(at))).toBe(want);
  });

  it("say what the browser's own clock reads when no zone is named", () => {
    const at = new Date(2026, 11, 9, 8, 5);
    expect(wallIn("", at)).toBe("2026-12-09T08:05");
    expect(todayIn("", at)).toBe("2026-12-09");
    expect(offsetMinutes("", at)).toBe(0 - at.getTimezoneOffset());
    expect(momentIn("", "2026-12-09T08:05")).toEqual(at);
  });

  it.each([
    ["New York in winter", "America/New_York", "2026-12-09T08:00", "2026-12-09T13:00:00.000Z"],
    ["New York in summer", "America/New_York", "2026-07-09T08:00", "2026-07-09T12:00:00.000Z"],
    ["Kolkata", "Asia/Kolkata", "2026-12-09T08:00", "2026-12-09T02:30:00.000Z"],
    ["Auckland, the day before in UTC", "Pacific/Auckland", "2026-12-09T08:00", "2026-12-08T19:00:00.000Z"],
    ["UTC", "UTC", "2026-12-09T08:00", "2026-12-09T08:00:00.000Z"],
    // The clocks go forward from 2:00 to 3:00 in New York on March 8 and in Auckland on September 27.
    ["New York before the clocks go forward", "America/New_York", "2026-03-08T01:59", "2026-03-08T06:59:00.000Z"],
    ["New York once they have", "America/New_York", "2026-03-08T03:00", "2026-03-08T07:00:00.000Z"],
    ["Auckland before the clocks go forward", "Pacific/Auckland", "2026-09-27T01:59", "2026-09-26T13:59:00.000Z"],
    ["Auckland once they have", "Pacific/Auckland", "2026-09-27T03:00", "2026-09-26T14:00:00.000Z"],
    // A time in the hour they skip is as far past the change as it is into the hour: 2:30 is 3:30.
    ["New York in the hour skipped", "America/New_York", "2026-03-08T02:30", "2026-03-08T07:30:00.000Z"],
    ["Auckland in the hour skipped", "Pacific/Auckland", "2026-09-27T02:30", "2026-09-26T14:30:00.000Z"],
    // They go back from 2:00 to 1:00 in New York on November 1, and from 3:00 to 2:00 in Auckland on April 5.
    [
      "New York in the hour read twice, the first time",
      "America/New_York",
      "2026-11-01T01:30",
      "2026-11-01T05:30:00.000Z",
    ],
    ["New York once it has been", "America/New_York", "2026-11-01T02:00", "2026-11-01T07:00:00.000Z"],
    [
      "Auckland in the hour read twice, the first time",
      "Pacific/Auckland",
      "2026-04-05T02:30",
      "2026-04-04T13:30:00.000Z",
    ],
    ["Auckland once it has been", "Pacific/Auckland", "2026-04-05T03:00", "2026-04-04T15:00:00.000Z"],
    // In Santiago they change at midnight, so a day can start at one in the morning, or after two elevens at night.
    ["Santiago on the day that has no midnight", "America/Santiago", "2026-09-06T00:00", "2026-09-06T04:00:00.000Z"],
    ["Santiago after eleven at night twice", "America/Santiago", "2026-04-05T00:00", "2026-04-05T04:00:00.000Z"],
  ])("say when the clocks read a time in %s", (_, zone, wall, want) => {
    expect(momentIn(zone, wall).toISOString()).toBe(want);
  });

  it("tell a zone this browser can write a time in from one it cannot", () => {
    expect(knowsZone("America/New_York")).toBe(true);
    expect(knowsZone("UTC")).toBe(true);
    expect(knowsZone("Mars/Olympus_Mons")).toBe(false);
    expect(knowsZone("")).toBe(false);
  });

  it("call the US zones by their everyday names, and the rest by their own", () => {
    expect(namedZone("America/Chicago")).toBe("central");
    expect(namedZone("Europe/London")).toBe("");
  });

  it("offer UTC first, then every other zone in order, with those that must be there", () => {
    const zones = otherZones(["Etc/GMT+5", ""]);
    expect(zones[0]).toBe("UTC");
    expect(zones.filter((z) => z === "UTC")).toHaveLength(1);
    expect(zones).toContain("Europe/London");
    expect(zones).toContain("Etc/GMT+5");
    expect(zones).not.toContain("");
    for (const named of NAMED_ZONES) {
      expect(zones).not.toContain(named.zone);
    }
    const rest = zones.slice(1);
    expect(rest).toEqual([...rest].sort((a, b) => a.localeCompare(b)));
  });

  it("offer UTC and those that must be there in a browser that lists none", () => {
    vi.stubGlobal("Intl", { ...Intl, supportedValuesOf: undefined });
    expect(otherZones(["Europe/London", "America/New_York"])).toEqual(["UTC", "Europe/London"]);
    vi.unstubAllGlobals();
  });
});

describe("the ways English writes a date", () => {
  it.each([
    ["month_day_year", "Dec 7, 2026"],
    ["day_month_year", "7 Dec 2026"],
    ["numeric", "12/07/2026"],
    ["iso", "2026-12-07"],
  ])("write %s as %s", (format, want) => {
    expect(writeDate(format, new Date(2026, 11, 7))).toBe(want);
  });

  it("are the four the server takes", () => {
    expect(DATE_FORMATS).toEqual(["month_day_year", "day_month_year", "numeric", "iso"]);
  });

  it("shorten September as America does", () => {
    expect(writeDate("day_month_year", new Date(2026, 8, 3))).toBe("3 Sep 2026");
  });
});
