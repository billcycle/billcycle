// SPDX-License-Identifier: Apache-2.0
import { createApp, defineComponent, h, nextTick, ref } from "vue";
import { describe, expect, it } from "vitest";

import { usePageCrumb } from "@/composables/usePageCrumb";
import { useTitleStore } from "@/stores/title";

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
