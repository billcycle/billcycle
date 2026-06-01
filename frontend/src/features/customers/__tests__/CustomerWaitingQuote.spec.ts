// SPDX-License-Identifier: Apache-2.0
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import CustomerWaitingQuote from "@/features/customers/components/CustomerWaitingQuote.vue";
import { harbor } from "@/features/quotes/__tests__/quotes";
import type { Listed } from "@/features/quotes/api";

// The days are said as this year's, which leaves the year out.
beforeEach(() => vi.setSystemTime(new Date(2026, 11, 8, 12, 0)));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  vi.useRealTimers();
});

async function open(quote: Listed): Promise<void> {
  const Blank = { template: "<p>page</p>" };
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: "/quotes/:number", name: "admin-quote", component: Blank }],
  });
  await router.push("/quotes/x");
  wrapper = mount(CustomerWaitingQuote, { props: { quote }, global: { plugins: [router] } });
}
const lines = () => wrapper!.findAll(".card-body .flex-grow-1 > div").map((d) => d.text());

describe("the quote waiting on a customer", () => {
  it("says what it is for and comes to, whether they viewed it and how long it is valid, as drawn", async () => {
    await open(harbor);
    expect(wrapper!.get("h2").text()).toBe("Waiting on them Pending");
    expect(wrapper!.get("h2 .bc-badge").attributes("data-status")).toBe("pending");
    expect(wrapper!.get("h2 .bc-badge").classes()).toEqual(["bc-badge", "sm", "ms-1"]);
    expect(wrapper!.find(".bc-org .bi-file-earmark-text").exists()).toBe(true);
    expect(lines()).toEqual([
      "Second office: network, phones and website",
      "QUO-2026-0090 · $9,138.95 once, then $390.00 a month",
      "Viewed Dec 1 · valid until Dec 30",
    ]);
    const openIt = wrapper!.get("a.btn");
    expect([openIt.text(), openIt.attributes("href")]).toEqual(["Open", "/quotes/QUO-2026-0090"]);
  });

  it("names one without a title by its number, and says when it bills nothing monthly and was not viewed", async () => {
    await open({ ...harbor, title: "", monthly_total: 0, viewed_at: null });
    expect(lines()).toEqual(["QUO-2026-0090", "QUO-2026-0090 · $9,138.95 once", "Not viewed yet · valid until Dec 30"]);
  });

  it("says the deposit it asks for after what it comes to", async () => {
    await open({ ...harbor, deposit_percent: 25 });
    expect(lines()[1]).toBe("QUO-2026-0090 · $9,138.95 once, then $390.00 a month · 25% deposit");
  });
});
