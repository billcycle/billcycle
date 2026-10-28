// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import { timeAmount, timeLines, timeQuantity, type LineWords } from "@/features/projects/invoicing";

import { unbilledMove } from "./projects";

const words: LineWords = {
  all: (project, days) => `${project}, ${days}`,
  task: (project) => `${project} (task)`,
  entry: (day, who) => `${day} · ${who}`,
  day: (day) => day.slice(5),
};

describe("time invoiced", () => {
  it("bills minutes to the thousandth of an hour, and what they come to rounded half up", () => {
    const cases: [number, number, number, number][] = [
      // minutes, rate, quantity, amount
      [60, 12500, 1000, 12500],
      [25, 12500, 417, 5213],
      [1, 15000, 17, 255],
      [520, 12500, 8667, 108338],
      [0, 12500, 0, 0],
    ];
    for (const [minutes, rate, quantity, amount] of cases) {
      expect(timeQuantity(minutes)).toBe(quantity);
      expect(timeAmount(minutes, rate)).toBe(amount);
    }
  });

  it("writes the lines as the server does, each way", () => {
    const u = unbilledMove();
    const lines = (how: "all" | "task" | "entry", ids = u.entries.map((e) => e.id)) =>
      timeLines(
        u,
        u.entries.filter((e) => ids.includes(e.id)),
        how,
        words,
      ).map((l) => `${l.description} | ${l.details} | ${l.minutes}`);
    expect(lines("all")).toEqual(["Web development | Office move, network and phones, 11-23–12-08 | 520"]);
    // One day is said once.
    expect(lines("all", [101])).toEqual(["Web development | Office move, network and phones, 12-08 | 75"]);
    expect(lines("task")).toEqual([
      "Survey new office | Office move, network and phones (task) | 180",
      "Move day: network and phones | Office move, network and phones (task) | 315",
      "Web development | Office move, network and phones (task) | 25",
    ]);
    expect(lines("entry")).toEqual([
      "Survey new office | 11-23 · Sam Ortiz | 180",
      "Move day: network and phones | 11-25 · Priya Nair | 240",
      "Called the landlord | 12-02 · Sam Ortiz | 25",
      "Move day: network and phones | 12-08 · Sam Ortiz | 75",
    ]);
    expect(lines("entry", [])).toEqual([]);
    // Oldest first, however the entries come.
    u.entries.reverse();
    expect(lines("entry", [101, 103])).toEqual([
      "Move day: network and phones | 11-25 · Priya Nair | 240",
      "Move day: network and phones | 12-08 · Sam Ortiz | 75",
    ]);
  });

  it("calls an entry on no task with no note by the line's name, and puts the same day's in the order made", () => {
    const u = unbilledMove();
    u.entries = [
      { ...u.entries[1]!, id: 107, note: "" },
      { ...u.entries[1]!, id: 106, note: "Second call" },
    ];
    expect(timeLines(u, u.entries, "entry", words).map((l) => l.description)).toEqual([
      "Second call",
      "Web development",
    ]);
  });
});
