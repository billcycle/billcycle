// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { beforeEach, describe, expect, it } from "vitest";

import ThemeMenu from "@/components/ThemeMenu.vue";

beforeEach(() => {
  localStorage.clear();
  document.documentElement.removeAttribute("data-bs-theme");
});

describe("the colour menu", () => {
  it("is one button, named and drawn for the mode in use, System until a choice is made", () => {
    const wrapper = mount(ThemeMenu);
    const button = wrapper.get("[data-bs-toggle=dropdown]");
    expect(button.attributes("aria-label")).toBe("Colour: System");
    expect(button.find("i").classes()).toContain("bi-circle-half");
  });

  it("offers Light, Dark and System, with the one in use marked", () => {
    const wrapper = mount(ThemeMenu);
    const items = wrapper.findAll(".dropdown-item");
    expect(items.map((i) => i.text())).toEqual(["Light", "Dark", "System"]);
    expect(items.map((i) => i.attributes("aria-current"))).toEqual([undefined, undefined, "true"]);
  });

  it("draws the page in the mode chosen, and says so on its button", async () => {
    const wrapper = mount(ThemeMenu);
    await wrapper.findAll(".dropdown-item")[1]!.trigger("click");
    expect(document.documentElement.getAttribute("data-bs-theme")).toBe("dark");
    const button = wrapper.get("[data-bs-toggle=dropdown]");
    expect(button.attributes("aria-label")).toBe("Colour: Dark");
    expect(button.find("i").classes()).toContain("bi-moon-stars");
    expect(wrapper.findAll(".dropdown-item")[1]!.classes()).toContain("active");
  });
});
