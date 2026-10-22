// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { nextTick } from "vue";
import { describe, expect, it } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { useTabTitle } from "@/composables/useTabTitle";
import { useTitleStore } from "@/stores/title";

const Blank = { template: "<p>page</p>" };

// open draws the root of an application that keeps the tab's title, at path.
async function open(path: string): Promise<Router> {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/invoices", component: Blank, meta: { title: "invoices.title" } },
      { path: "/i/:token", component: Blank },
    ],
  });
  await router.push(path);
  mount({ setup: () => (useTabTitle(), () => null) }, { global: { plugins: [router] } });
  return router;
}

describe("the title of the tab", () => {
  it("is what the page is and the product's name", async () => {
    await open("/invoices");
    expect(document.title).toBe("Invoices · BillCycle");
  });

  it("is what the page says of itself once it has, in place of its route's, and follows the page", async () => {
    const router = await open("/invoices");
    const titles = useTitleStore();
    titles.setOwn("INV-2026-0406");
    await nextTick();
    expect(document.title).toBe("INV-2026-0406 · BillCycle");
    titles.setOwn("");
    await router.push("/i/a-token");
    await nextTick();
    expect(document.title).toBe("BillCycle");
  });
});
