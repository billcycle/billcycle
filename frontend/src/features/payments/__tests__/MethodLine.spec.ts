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
    wrapper = mount(MethodLine, { props: { way: { method, reference } } });
    expect(wrapper.text()).toBe(label);
    expect(wrapper.get(".bc-brand i").classes()).toEqual(["bi", `bi-${icon}`]);
    // The mark is for the eye: the words say it all, so a screen reader is not given it.
    expect(wrapper.get(".bc-brand").attributes("aria-hidden")).toBe("true");
  });

  it.each([
    ["a card of a brand the drawing marks, by its short word", "visa", "4242", "VISA", "Visa ••4242"],
    ["a Mastercard", "mastercard", "5100", "MC", "Mastercard ••5100"],
    ["a card of a brand it has no word for, as the provider names it", "elo", "1234", "CARD", "elo ••1234"],
    ["a card the provider gave no brand for", "", "1234", "CARD", "Card ••1234"],
  ])("says %s, paid online", (_, card, last4, mark, label) => {
    wrapper = mount(MethodLine, { props: { way: { method: "card", reference: "", card, last4 } } });
    expect(wrapper.text()).toBe(`${mark}${label}`);
    expect(wrapper.get(".bc-brand").text()).toBe(mark);
    expect(wrapper.find(".bc-brand i").exists()).toBe(false);
    expect(wrapper.get(".bc-brand").attributes("aria-hidden")).toBe("true");
  });

  it("marks a card it knows nothing of by its icon, as any way", () => {
    wrapper = mount(MethodLine, { props: { way: { method: "card", reference: "" } } });
    expect(wrapper.text()).toBe("Card");
    expect(wrapper.get(".bc-brand i").classes()).toContain("bi-credit-card");
  });

  it("follows the payment it is given as that changes", async () => {
    wrapper = mount(MethodLine, { props: { way: { method: "check", reference: "3134" } } });
    await wrapper.setProps({ way: { method: "cash", reference: "" } });
    expect(wrapper.text()).toBe("Cash");
    expect(wrapper.get(".bc-brand i").classes()).toContain("bi-cash");
  });
});
