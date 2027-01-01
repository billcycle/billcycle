// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";
import { createApp, defineComponent, h } from "vue";

import { hoursTyped, typedHours, useProjectWords } from "@/features/projects/composables/useProjectWords";
import { i18n } from "@/i18n";

import { backups, move, portal } from "./projects";

// The words, as a page that uses them has them.
function words(): ReturnType<typeof useProjectWords> {
  let got: ReturnType<typeof useProjectWords> | null = null;
  const app = createApp(
    defineComponent({
      setup() {
        got = useProjectWords();
        return () => h("div");
      },
    }),
  );
  app.use(i18n);
  app.mount(document.createElement("div"));
  return got!;
}

describe("a project's facts in words", () => {
  it("say how it is billed, at its rate or its price", () => {
    const w = words();
    expect([w.billing(move), w.billing(portal), w.billing(backups)]).toEqual([
      "By the hour, $125.00",
      "Fixed price, $12,000.00",
      "Internal, not billed",
    ]);
  });

  it("say a time in hours, to the quarter as the drawings write them", () => {
    const w = words();
    expect([w.hours(24 * 60), w.hours(450), w.hours(15), w.hours(80)]).toEqual(["24 h", "7.5 h", "0.25 h", "1.33 h"]);
  });

  it("say where it stands, under way in green and done in the muted colour", () => {
    const w = words();
    expect([w.status("active"), w.status("done")]).toEqual(["Active", "Done"]);
    expect([w.tone("active"), w.tone("done")]).toEqual(["ok", undefined]);
  });
});

describe("hours typed", () => {
  it.each([
    ["24", 1440],
    [" 7.5 ", 450],
    ["7,5", 450],
    ["0.25", 15],
    ["", null],
    ["  ", null],
    ["a day", undefined],
    ["-2", undefined],
    ["1.2.3", undefined],
  ])("%j are %s minutes", (typed, minutes) => {
    expect(typedHours(typed, "en-US")).toBe(minutes);
  });

  it.each([
    ["7,5", 450],
    ["7.5", 450],
    ["1.200", 72_000],
  ])("%j are %s minutes in German", (typed, minutes) => {
    expect(typedHours(typed, "de-DE")).toBe(minutes);
  });

  it.each([
    [1440, "24"],
    [450, "7.5"],
    [80, "1.33"],
    [null, ""],
  ])("%s minutes are typed %j", (minutes, typed) => {
    expect(hoursTyped(minutes, "en-US")).toBe(typed);
  });

  it("are typed with the reader's decimal mark", () => {
    expect([hoursTyped(450, "de-DE"), hoursTyped(72_000, "de-DE")]).toEqual(["7,5", "1200"]);
  });
});
