// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import PayPalButton from "@/features/portal-pay/components/PayPalButton.vue";

describe("PayPal's button", () => {
  it("shows PayPal's wordmark, says what it does to a screen reader, and pays when pressed", async () => {
    const w = mount(PayPalButton);
    const b = w.get("button");
    expect(b.classes()).toContain("bc-portal-paypal");
    expect(b.attributes("aria-label")).toBe("Pay with PayPal");
    expect(b.text()).toBe("PayPal");
    expect(b.get(".bc-portal-pal").text()).toBe("Pal");
    expect(b.find(".bi-paypal").exists()).toBe(true);
    expect(b.attributes("aria-busy")).toBeUndefined();
    await b.trigger("click");
    expect(w.emitted("pay")).toHaveLength(1);
  });

  it("can't be pressed while off", async () => {
    const w = mount(PayPalButton, { props: { disabled: true } });
    expect(w.get("button").attributes("disabled")).toBeDefined();
    await w.get("button").trigger("click");
    expect(w.emitted("pay")).toBeUndefined();
  });

  it("waits while the payment is being made, with a spinner in place of PayPal's mark", () => {
    const w = mount(PayPalButton, { props: { busy: true } });
    const b = w.get("button");
    expect(b.attributes("disabled")).toBeDefined();
    expect(b.attributes("aria-busy")).toBe("true");
    expect(b.find(".spinner-border").exists()).toBe(true);
    expect(b.find(".bi-paypal").exists()).toBe(false);
  });
});
