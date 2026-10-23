// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it, vi } from "vitest";

import { DATE_FORMATS, writeDate } from "@/utils/dateFormats";
import { NAMED_ZONES, namedZone, offsetMinutes, otherZones, todayIn } from "@/utils/zones";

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
