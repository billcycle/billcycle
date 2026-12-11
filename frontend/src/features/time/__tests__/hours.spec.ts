// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import { elapsed, typedTime } from "@/features/time/hours";

describe("the hours typed", () => {
  it.each<[string, number | null | undefined]>([
    ["", null],
    ["   ", null],
    ["1.5", 90],
    ["1,5", 90],
    [".25", 15],
    ["2", 120],
    ["0.01", 1],
    ["1:30", 90],
    ["0:05", 5],
    ["1:60", undefined],
    ["1:00–2:30", 90],
    ["1:00-2:30", 90],
    ["9 — 17", 480],
    ["11:00–1:00", 120],
    ["16:00–9:00", 300],
    ["9–9", undefined],
    ["25:00–26:00", undefined],
    ["9:75–10", undefined],
    ["1–2–3", undefined],
    ["about two", undefined],
    ["-1", undefined],
    ["1.5h", undefined],
  ])("reads %j as %j minutes", (typed, minutes) => {
    expect(typedTime(typed, "en-US")).toBe(minutes);
  });

  // A half is one with either mark in every language, and a keyboard for Japanese or Korean types its own digits,
  // colon, dash and wave.
  it.each<[string, string, number]>([
    ["1.5", "de-DE", 90],
    ["1,5", "de-DE", 90],
    ["１．５", "ja-JP", 90],
    ["１：３０", "ja-JP", 90],
    ["9:00〜17:30", "ja-JP", 510],
    ["９：００～１７：３０", "ja-JP", 510],
    ["9:00 ~ 17:30", "ko-KR", 510],
    ["９：００－１７：３０", "zh-CN", 510],
  ])("reads %j in %s as %j minutes", (typed, locale, minutes) => {
    expect(typedTime(typed, locale)).toBe(minutes);
  });
});

describe("a timer's clock", () => {
  const started = "2026-12-06T12:30:00Z";
  const at = (iso: string) => Date.parse(iso);

  it.each<[string, boolean, string]>([
    ["2026-12-06T14:12:16Z", true, "1:42:16"],
    ["2026-12-06T14:12:16Z", false, "1:42"],
    ["2026-12-06T12:30:09Z", true, "0:00:09"],
    ["2026-12-07T15:31:00Z", true, "27:01:00"],
    // A clock a little behind the server's says none.
    ["2026-12-06T12:29:00Z", true, "0:00:00"],
  ])("at %s shows %s", (now, seconds, shown) => {
    expect(elapsed(started, at(now), seconds)).toBe(shown);
  });

  it("shows the seconds unless told not to", () => {
    expect(elapsed(started, at("2026-12-06T12:31:05Z"))).toBe("0:01:05");
  });
});
