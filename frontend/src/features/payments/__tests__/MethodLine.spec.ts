// SPDX-License-Identifier: Apache-2.0
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";

import MethodLine from "@/features/payments/components/MethodLine.vue";

let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
});

describe("how a payment came", () => {
  it.each([
    ["a check, by its number", "check", "3134", "envelope-paper", "Check 3134"],
    ["a bank transfer, by the way's name alone", "transfer", "Wire 88213", "arrow-left-right", "Bank transfer"],
    ["cash", "cash", "", "cash", "Cash"],
    ["some other way, by what staff wrote with it", "other", "Venmo @kestrel", "three-dots", "Venmo @kestrel"],
    ["a way it does not know yet, by its name", "barter", "4242", "cash-coin", "barter"],
  ])("says %s, beside the way's mark", (_, method, reference, icon, label) => {
    wrapper = mount(MethodLine, { props: { method, reference } });
    expect(wrapper.text()).toBe(label);
    expect(wrapper.get(".bc-brand i").classes()).toEqual(["bi", `bi-${icon}`]);
    // The mark is for the eye: the words say it all, so a screen reader is not given it.
    expect(wrapper.get(".bc-brand").attributes("aria-hidden")).toBe("true");
  });

  it("follows the payment it is given as that changes", async () => {
    wrapper = mount(MethodLine, { props: { method: "check", reference: "3134" } });
    await wrapper.setProps({ method: "cash", reference: "" });
    expect(wrapper.text()).toBe("Cash");
    expect(wrapper.get(".bc-brand i").classes()).toContain("bi-cash");
  });
});
