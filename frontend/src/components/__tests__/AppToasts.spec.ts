// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import AppToasts from "@/components/AppToasts.vue";
import { useToastsStore } from "@/stores/toasts";

describe("the notices on the page", () => {
  it("are read out as they come, each with its words, its detail and a mark beside its colour", async () => {
    const wrapper = mount(AppToasts);
    useToastsStore().error("Couldn't save.", "Try again in a minute.");
    await wrapper.vm.$nextTick();
    expect(wrapper.find('[aria-live="polite"]').exists()).toBe(true);
    const toast = wrapper.get('[role="status"]');
    expect(toast.text()).toContain("Couldn't save. Try again in a minute.");
    expect(toast.find(".bi-exclamation-triangle-fill").exists()).toBe(true);
  });

  it("lead with what happened, in bold, when there is more to say, and not otherwise", async () => {
    const wrapper = mount(AppToasts);
    useToastsStore().success("Password changed.", "You were signed out on your phone.");
    useToastsStore().success("Saved.");
    await wrapper.vm.$nextTick();
    const [more, alone] = wrapper.findAll('[role="status"]');
    expect(more!.get("b").text()).toBe("Password changed.");
    expect(alone!.find("b").exists()).toBe(false);
  });

  it("go when their Dismiss button is pressed", async () => {
    const wrapper = mount(AppToasts);
    useToastsStore().error("Couldn't save.");
    await wrapper.vm.$nextTick();
    await wrapper.get('button[aria-label="Dismiss"]').trigger("click");
    expect(wrapper.find('[role="status"]').exists()).toBe(false);
  });
});
