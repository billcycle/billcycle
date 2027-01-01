// SPDX-License-Identifier: Apache-2.0
import { createApp, defineComponent, h, nextTick, ref } from "vue";
import { describe, expect, it } from "vitest";

import { usePageTitle } from "@/composables/usePageTitle";
import { useTitleStore } from "@/stores/title";

// Draws a page that gives the tab a title, and says how to take the page away again.
function page(title: () => string): { unmount: () => void } {
  const app = createApp(
    defineComponent({
      setup() {
        usePageTitle(title);
        return () => h("div");
      },
    }),
  );
  app.mount(document.createElement("div"));
  return { unmount: () => app.unmount() };
}

describe("the title a page gives itself", () => {
  it("is nothing until a page says it", () => {
    expect(useTitleStore().own).toBe("");
  });

  it("is what the page says, at once, and follows it as it changes", async () => {
    const number = ref("INV-0007");
    const titles = useTitleStore();
    page(() => `${number.value} · Invoices`);
    expect(titles.own).toBe("INV-0007 · Invoices");
    number.value = "INV-0008";
    await nextTick();
    expect(titles.own).toBe("INV-0008 · Invoices");
  });

  it("is taken away when the page goes, so the next page's route is what the tab says", () => {
    const titles = useTitleStore();
    const shown = page(() => "INV-0007");
    expect(titles.own).toBe("INV-0007");
    shown.unmount();
    expect(titles.own).toBe("");
  });
});
