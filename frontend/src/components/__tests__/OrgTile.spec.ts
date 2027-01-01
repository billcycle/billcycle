// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import OrgTile from "@/components/OrgTile.vue";

describe("a business's tile", () => {
  it.each([
    ["Harbor & Pine Dental", "HP"],
    ["Birchwood Books", "BB"],
    ["3M Company", "C"],
    ["maple street yoga", "MS"],
    ["Ölmühle am Bach", "ÖB"],
    ["Juniper", "J"],
  ])("holds the initials of %s", (name, initials) => {
    expect(mount(OrgTile, { props: { name } }).text()).toBe(initials);
  });

  it("is not read out, and comes larger at the head of a page", () => {
    const small = mount(OrgTile, { props: { name: "Birchwood Books" } });
    expect(small.attributes("aria-hidden")).toBe("true");
    expect(small.classes()).not.toContain("lg");
    expect(mount(OrgTile, { props: { name: "Birchwood Books", size: "lg" } }).classes()).toContain("lg");
  });
});
