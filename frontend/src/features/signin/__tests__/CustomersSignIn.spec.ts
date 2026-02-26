// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import CustomersSignIn from "@/features/signin/components/CustomersSignIn.vue";

describe("the line under staff's way in", () => {
  it("sends a customer at staff's door to the customers' sign-in, beside admin rather than in it", () => {
    const wrapper = mount(CustomersSignIn);
    expect(wrapper.get("p").text()).toBe("Paying an invoice? Customers sign in here.");
    expect(wrapper.get("p").classes()).toEqual(expect.arrayContaining(["small", "text-body-secondary", "text-center"]));
    const link = wrapper.get("p a");
    expect(link.text()).toBe("Customers sign in here");
    expect(link.attributes("href")).toBe("/sign-in");
  });
});
