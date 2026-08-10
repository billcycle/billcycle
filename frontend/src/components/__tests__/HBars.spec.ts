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

  it("draws nothing longer than its track when every row is none", () => {
    const w = mount(HBars, { props: { rows: [{ label: "No project", value: 0, shown: "0 h" }] } });
    expect(w.get(".bc-bar-fill").attributes("style")).toBe("width: 0%;");
  });
});
