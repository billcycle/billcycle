// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { computed, defineComponent, type Component } from "vue";
import { createMemoryHistory, createRouter, RouterView, useRoute, useRouter, type Router } from "vue-router";

import { useSearchWords } from "@/composables/useSearchWords";

const searches = vi.fn<(words: string) => void>();
// A list that keeps what it is searched for in its address, beside its tab.
const List = defineComponent({
  setup() {
    const route = useRoute();
    const router = useRouter();
    const words = useSearchWords(
      computed(() => String(route.query.q ?? "")),
      (q) => {
        searches(q);
        void router.replace({ query: { ...route.query, q: q || undefined } });
      },
    );
    return { words };
  },
  template: '<input v-model="words" />',
});

let wrapper: VueWrapper | null = null;
beforeEach(() => {
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  vi.useRealTimers();
  searches.mockClear();
});

// open opens the list. The customer's page beside it is one nobody has been to yet: its code comes when a test says so
// (arrive).
let arrive!: () => void;
async function open(address = "/projects"): Promise<Router> {
  const customer = () =>
    new Promise<Component>((resolve) => (arrive = () => resolve({ template: "<p>Harbor Lights</p>" })));
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/projects", component: List },
      { path: "/customers/harbor-lights", component: customer },
    ],
  });
  await router.push(address);
  wrapper = mount(RouterView, { global: { plugins: [router] } });
  return router;
}
const box = () => wrapper!.get("input").element.value;
const type = (words: string) => wrapper!.get("input").setValue(words);
async function pass(ms: number): Promise<void> {
  await vi.advanceTimersByTimeAsync(ms);
  await flushPromises();
}

describe("the words in a list's search box", () => {
  it("are searched for once, a moment after typing stops", async () => {
    const router = await open();
    await type("har");
    await pass(200);
    await type("harbor ");
    await pass(249);
    expect(searches).not.toHaveBeenCalled();
    await pass(1);
    expect(searches.mock.calls).toEqual([["harbor"]]);
    expect(router.currentRoute.value.fullPath).toBe("/projects?q=harbor");
    expect(box()).toBe("harbor ");
    await pass(1000);
    expect(searches).toHaveBeenCalledTimes(1);
  });

  it("are the address's to begin with, and again once it has others", async () => {
    const router = await open("/projects?q=harbor");
    expect(box()).toBe("harbor");
    await router.push("/projects?q=kestrel");
    await flushPromises();
    expect(box()).toBe("kestrel");
  });

  it("do not keep somebody on the list who follows a link before they are searched for", async () => {
    const router = await open();
    await type("harbor");
    void router.push("/customers/harbor-lights");
    await pass(1000);
    expect(router.currentRoute.value.path).toBe("/projects");
    arrive();
    await flushPromises();
    expect(wrapper!.text()).toBe("Harbor Lights");
    await pass(1000);
    expect(router.currentRoute.value.fullPath).toBe("/customers/harbor-lights");
    expect(searches).not.toHaveBeenCalled();
  });

  it("are searched for a moment after the list has changed its address for something else", async () => {
    const router = await open();
    await type("harbor");
    await pass(200);
    await router.push("/projects?status=done");
    await pass(249);
    expect(searches).not.toHaveBeenCalled();
    await pass(1);
    expect(router.currentRoute.value.query).toEqual({ status: "done", q: "harbor" });
  });

  it("are let go with the list", async () => {
    await open();
    await type("harbor");
    wrapper!.unmount();
    wrapper = null;
    await pass(1000);
    expect(searches).not.toHaveBeenCalled();
  });
});
