// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it } from "vitest";

import PortalTurnedOff from "@/components/PortalTurnedOff.vue";
import { firstStart, useBusinessStore, type Switch } from "@/stores/business";

beforeEach(() => setActivePinia(createPinia()));

describe("the line where a control is turned off", () => {
  it.each<[Switch, string]>([
    ["pay", "To pay, write to billing@fjord.example: Fjord Works takes payment for you."],
    ["approve", "To approve or decline, write to billing@fjord.example: Fjord Works records your answer for you."],
    ["save_methods", "Payment methods are not saved here. To change how you pay, write to billing@fjord.example."],
    ["autopay", "To turn autopay on or off, write to billing@fjord.example: Fjord Works does it for you."],
    ["company_details", "To change these details, write to billing@fjord.example: Fjord Works changes them for you."],
    [
      "people",
      "To add or remove someone, or change what they get, write to billing@fjord.example: Fjord Works does it for you.",
    ],
    ["cancel", "To cancel, write to billing@fjord.example: Fjord Works cancels it for you."],
    [
      "approve_from_link",
      "To approve or decline, write to billing@fjord.example: Fjord Works records your answer for you.",
    ],
    [
      "pay_from_link",
      "To pay by check or bank transfer, write to billing@fjord.example: Fjord Works says where to send it.",
    ],
  ])("says, where %s would be, that the business does it, and where to write", (what, says) => {
    useBusinessStore().facts = {
      name: "Fjord Works",
      email: "billing@fjord.example",
      phone: "",
      version: "1.0.0",
      site: "billing.fjord.example",
      time_zone: "",
      brand: null,
      portal: firstStart,
      notice: "",
      can_pay: false,
    };
    const wrapper = mount(PortalTurnedOff, { props: { what } });
    expect(wrapper.text()).toBe(says);
    expect(wrapper.get("a").attributes("href")).toBe("mailto:billing@fjord.example");
  });

  it("names the business where its email would be, before the server has said one", () => {
    useBusinessStore().facts = {
      name: "Fjord Works",
      email: "",
      phone: "",
      version: "1.0.0",
      site: "",
      time_zone: "",
      brand: null,
      portal: firstStart,
      notice: "",
      can_pay: false,
    };
    const wrapper = mount(PortalTurnedOff, { props: { what: "cancel" } });
    expect(wrapper.text()).toBe("To cancel, write to Fjord Works: Fjord Works cancels it for you.");
    expect(wrapper.find("a").exists()).toBe(false);
  });
});
