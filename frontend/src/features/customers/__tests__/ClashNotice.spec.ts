// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import type { Clash } from "@/features/customers/api";
import ClashNotice from "@/features/customers/components/ClashNotice.vue";

// Days are said as this year's, which leaves the year out, so the clock is held at a day in the year they are of.
beforeEach(() => vi.setSystemTime(new Date(2026, 11, 8, 12, 0)));
afterEach(() => vi.useRealTimers());

const router = createRouter({
  history: createMemoryHistory(),
  routes: [{ path: "/customers/:slug", name: "admin-customer", component: { template: "<p />" } }],
});
const clash = (field: Clash["field"]): Clash => ({
  field,
  slug: "harbor-pine-dental",
  name: "Harbor & Pine Dental",
  added_by: "Sam Ortiz",
  added_at: "2026-11-02T14:00:00Z",
});

describe("the notice of a customer already there", () => {
  it.each([
    ["the name", [clash("name")], "with the same name."],
    ["the email", [clash("email")], "with the same email."],
    ["both", [clash("name"), clash("email")], "with the same name and email."],
  ])("says who has %s, who added them and when, with the way to them", (_, clashes, same) => {
    const wrapper = mount(ClashNotice, { props: { clashes }, global: { plugins: [router] } });
    expect(wrapper.find("b").text()).toBe("Harbor & Pine Dental is already a customer.");
    expect(wrapper.text()).toContain(`Sam Ortiz added it on Nov 2, ${same}`);
    expect(wrapper.find("a").text()).toBe("Open it");
    expect(wrapper.find("a").attributes("href")).toBe("/customers/harbor-pine-dental");
    expect(wrapper.attributes("role")).toBe("alert");
  });
});
