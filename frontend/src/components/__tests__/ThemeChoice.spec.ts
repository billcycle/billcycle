// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { beforeEach, describe, expect, it } from "vitest";

import ThemeChoice from "@/components/ThemeChoice.vue";

beforeEach(() => {
  localStorage.clear();
  document.documentElement.removeAttribute("data-bs-theme");
});

describe("the colour choice", () => {
  it("offers Light, Dark and System as a labelled group, with System pressed until a choice is made", () => {
    const wrapper = mount(ThemeChoice);
    expect(wrapper.get('[role="group"]').attributes("aria-label")).toBe("Colour");
    const buttons = wrapper.findAll("button");
    expect(buttons.map((b) => b.text())).toEqual(["Light", "Dark", "System"]);
    expect(buttons.map((b) => b.attributes("aria-pressed"))).toEqual(["false", "false", "true"]);
  });

  it("presses the button chosen, and draws the page in that mode", async () => {
    const wrapper = mount(ThemeChoice);
    await wrapper.findAll("button")[1]!.trigger("click");
    const buttons = wrapper.findAll("button");
    expect(buttons.map((b) => b.attributes("aria-pressed"))).toEqual(["false", "true", "false"]);
    expect(buttons[1]!.classes()).toContain("active");
    expect(document.documentElement.getAttribute("data-bs-theme")).toBe("dark");
  });
});
