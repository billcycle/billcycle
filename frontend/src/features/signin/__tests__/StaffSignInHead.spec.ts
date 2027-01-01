// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import StaffSignInHead from "@/features/signin/components/StaffSignInHead.vue";
import { firstStart, useBusinessStore } from "@/stores/business";

const facts = {
  email: "accounts@larkspur.example",
  phone: "",
  version: "1.0.0",
  site: "billing.fjord.example",
  time_zone: "",
  brand: null,
  portal: firstStart,
  notice: "",
  can_pay: false,
};

describe("the heading of staff's way in", () => {
  it("says whose billing this is, under Staff sign-in", () => {
    useBusinessStore().facts = { ...facts, name: "Larkspur Studio" };
    const wrapper = mount(StaffSignInHead);
    expect(wrapper.get("h1").text()).toBe("Staff sign-in");
    expect(wrapper.get("p").text()).toBe("Larkspur Studio billing");
  });

  it("keeps the line's room while the business's facts are on their way, so the form does not jump", () => {
    const wrapper = mount(StaffSignInHead);
    expect(wrapper.get("p").text()).toBe("");
    expect(wrapper.get("h1").classes()).toContain("mb-1");
  });

  it("gives the line up for a business with no name yet", () => {
    useBusinessStore().facts = { ...facts, name: "" };
    const wrapper = mount(StaffSignInHead);
    expect(wrapper.find("p").exists()).toBe(false);
    expect(wrapper.get("h1").classes()).toContain("mb-4");
  });
});
