// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";

import DevBankWindow from "@/features/portal-pay/components/DevBankWindow.vue";

let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  document.body.innerHTML = "";
});

// The stand-in bank's window says who asks for what: the business by name, or, before it has one, only what is asked.
// Its words are there whether or not it is open.
describe("the stand-in bank's window", () => {
  it.each([
    ["Fjord Works", false, "Fjord Works asks for $4,423.64."],
    ["Fjord Works", true, "Fjord Works asks to keep your card on file. Nothing is charged now."],
    ["", false, "You are asked for $4,423.64."],
    ["", true, "You are asked to keep your card on file. Nothing is charged now."],
  ])("says who asks, for a business named %j, saving a card %s", async (business, saving, said) => {
    wrapper = mount(DevBankWindow, {
      props: { open: false, amount: saving ? "" : "$4,423.64", business, saving },
      attachTo: document.body,
    });
    await flushPromises();
    expect(document.body.querySelector(".modal-body p")!.textContent).toBe(said);
  });
});
