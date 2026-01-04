// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import AppToasts from "@/components/AppToasts.vue";
import { useToastsStore } from "@/stores/toasts";

describe("the notices on the page", () => {
  it("are read out as they come, each with its words, its detail and a mark beside its colour", async () => {
    const wrapper = mount(AppToasts);
    useToastsStore().error("Couldn't save.", "req-9");
    await wrapper.vm.$nextTick();
    expect(wrapper.find('[aria-live="polite"]').exists()).toBe(true);
    const toast = wrapper.get('[role="status"]');
    expect(toast.text()).toContain("Couldn't save.");
    expect(toast.text()).toContain("req-9");
    expect(toast.find(".bi-exclamation-triangle-fill").exists()).toBe(true);
  });

  it("go when their Dismiss button is pressed", async () => {
    const wrapper = mount(AppToasts);
    useToastsStore().error("Couldn't save.");
    await wrapper.vm.$nextTick();
    await wrapper.get('button[aria-label="Dismiss"]').trigger("click");
    expect(wrapper.find('[role="status"]').exists()).toBe(false);
  });
});
