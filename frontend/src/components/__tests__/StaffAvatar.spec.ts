// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import StaffAvatar from "@/components/StaffAvatar.vue";

describe("a person's initials", () => {
  it("are the first letters of the first two words, without a title before the name", () => {
    const cases = [
      { name: "Sam Ortiz", want: "SO" },
      { name: "Jamie Lee Cole", want: "JL" },
      { name: "dana", want: "D" },
      { name: "Dr. Nora Fields", want: "NF" },
      { name: "Dr.", want: "D" },
      { name: "  Éva   Nagy ", want: "ÉN" },
      { name: "", want: "" },
    ];
    for (const c of cases) {
      const w = mount(StaffAvatar, { props: { name: c.name } });
      expect(w.text(), c.name).toBe(c.want);
      expect(w.attributes("aria-hidden")).toBe("true");
    }
  });

  it("are drawn in the accent colour for the person signed in, and large on a profile", () => {
    const w = mount(StaffAvatar, { props: { name: "Sam Ortiz", accent: true, size: "xl" } });
    expect(w.classes()).toEqual(["bc-av", "accent", "bc-work-avxl"]);
  });
});
