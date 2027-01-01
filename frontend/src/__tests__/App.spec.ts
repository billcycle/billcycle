// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { nextTick } from "vue";
import { describe, expect, it } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import App from "@/App.vue";
import { useToastsStore } from "@/stores/toasts";

const Page = { template: '<main id="main" tabindex="-1">The invoices</main>' };

describe("the frame round every page", () => {
  it("draws the page at the address, below a link that skips to it, and the notices over it", async () => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: "/invoices", component: Page, meta: { title: "invoices.title" } }],
    });
    await router.push("/invoices");
    const wrapper = mount(App, { global: { plugins: [router] } });
    expect(wrapper.text()).toContain("The invoices");
    expect(document.title).toBe("Invoices · BillCycle");

    // The first thing a keyboard reaches, which leads to the region the page marks as its own.
    const [first] = wrapper.findAll("a, button, input, [tabindex]");
    expect(first!.text()).toBe("Skip to the content");
    expect(wrapper.find(first!.attributes("href")!).text()).toBe("The invoices");

    useToastsStore().success("Saved.");
    await nextTick();
    expect(wrapper.get('[aria-live="polite"]').text()).toBe("Saved.");
  });

  it("draws the page anew for each thing its address names", async () => {
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: "/i/:token", component: Page }] });
    await router.push("/i/kq3v9d");
    const wrapper = mount(App, { global: { plugins: [router] } });
    const page = wrapper.get("main").element;
    await router.push("/i/p7w2hm");
    await nextTick();
    expect(wrapper.get("main").element).not.toBe(page);
  });
});
