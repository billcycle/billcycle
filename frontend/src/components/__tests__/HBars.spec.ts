// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import HBars from "@/components/HBars.vue";

describe("bars across", () => {
  it("draws each row's bar as long as its share of the longest, in its colour, with its name and figure", () => {
    const w = mount(HBars, {
      props: {
        rows: [
          { label: "Fleet dashboard, version 2", value: 990, shown: "16.5 h", color: "var(--bc-accent)" },
          { label: "No project", value: 240, shown: "4 h", color: "var(--bc-accent-track)" },
          { label: "Nothing", value: 0, shown: "0 h" },
          { label: "Less than nothing", value: -5, shown: "-0.08 h" },
        ],
      },
    });
    const rows = w.findAll(".bc-bar-row");
    expect(rows.map((r) => [r.get("span").text(), r.get(".bc-money").text()])).toEqual([
      ["Fleet dashboard, version 2", "16.5 h"],
      ["No project", "4 h"],
      ["Nothing", "0 h"],
      ["Less than nothing", "-0.08 h"],
    ]);
    expect(w.findAll(".bc-bar-fill").map((f) => f.attributes("style"))).toEqual([
      "width: 100%; --c: var(--bc-accent);",
      "width: 24.2%; --c: var(--bc-accent-track);",
      "width: 0%;",
      "width: 0%;",
    ]);
    // The track names its row and figure when pointed at, and a screen reader reads them beside it instead.
    const track = rows[1]!.get(".bc-bar-track");
    expect(track.attributes("title")).toBe("No project: 4 h");
    expect(track.attributes("aria-hidden")).toBe("true");
  });

  // An icon before a row's name is for the eye, and the name alone is read.
  it("marks a row with its icon before its name", () => {
    const w = mount(HBars, {
      props: {
        rows: [
          { label: "Card", value: 100, shown: "$1.00", icon: "credit-card" },
          { label: "Check", value: 50, shown: "$0.50" },
        ],
      },
    });
    const names = w.findAll(".bc-bar-row > span:first-child");
    expect(names[0]!.get("i").attributes()).toMatchObject({ class: "bi bi-credit-card", "aria-hidden": "true" });
    expect(names[0]!.element.textContent).toBe(" Card");
    expect(names[1]!.find("i").exists()).toBe(false);
  });

  it("draws nothing longer than its track when every row is none", () => {
    const w = mount(HBars, { props: { rows: [{ label: "No project", value: 0, shown: "0 h" }] } });
    expect(w.get(".bc-bar-fill").attributes("style")).toBe("width: 0%;");
  });
});
