// SPDX-License-Identifier: Apache-2.0
import { createApp, defineComponent, h, nextTick, ref } from "vue";
import { describe, expect, it } from "vitest";

import { usePageCrumb, usePageTrail } from "@/composables/usePageCrumb";
import { useTitleStore, type Crumb } from "@/stores/title";

// Draws a page that gives admin's bar its words, and says how to take the page away again.
function page(words: () => string): { unmount: () => void } {
  const app = createApp(
    defineComponent({
      setup() {
        usePageCrumb(words);
        return () => h("div");
      },
    }),
  );
  app.mount(document.createElement("div"));
  return { unmount: () => app.unmount() };
}

describe("the words a page gives admin's bar", () => {
  it("are nothing until a page says them", () => {
    expect(useTitleStore().crumb).toBe("");
  });

  it("are what the page says, at once, and follow it as it changes", async () => {
    const heading = ref("Welcome to BillCycle");
    const titles = useTitleStore();
    page(() => heading.value);
    expect(titles.crumb).toBe("Welcome to BillCycle");
    heading.value = "Hello, Sam";
    await nextTick();
    expect(titles.crumb).toBe("Hello, Sam");
  });

  it("are taken away when the page goes, so the next page's bar ends with its own title", () => {
    const titles = useTitleStore();
    const shown = page(() => "Welcome to BillCycle");
    shown.unmount();
    expect(titles.crumb).toBe("");
  });
});

// Draws a page that puts places in admin's bar above its own, and says how to take the page away again.
function under(places: () => Crumb[]): { unmount: () => void } {
  const app = createApp(
    defineComponent({
      setup() {
        usePageTrail(places);
        return () => h("div");
      },
    }),
  );
  app.mount(document.createElement("div"));
  return { unmount: () => app.unmount() };
}

describe("the places a page puts above itself in admin's bar", () => {
  it("are none until a page says them", () => {
    expect(useTitleStore().trail).toEqual([]);
  });

  it("are what the page says, and follow it as it changes", async () => {
    const name = ref("");
    const titles = useTitleStore();
    under(() =>
      name.value ? [{ words: name.value, to: { name: "admin-customer", params: { slug: "harbor" } } }] : [],
    );
    expect(titles.trail).toEqual([]);
    name.value = "Harbor & Pine Dental";
    await nextTick();
    expect(titles.trail).toEqual([
      { words: "Harbor & Pine Dental", to: { name: "admin-customer", params: { slug: "harbor" } } },
    ]);
  });

  it("are taken away when the page goes", () => {
    const titles = useTitleStore();
    const shown = under(() => [{ words: "Harbor & Pine Dental", to: "/customers/harbor" }]);
    shown.unmount();
    expect(titles.trail).toEqual([]);
  });
});
