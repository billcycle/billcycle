// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { sam } from "@/__tests__/staff";
import type { Listed } from "@/features/quotes/api";
import QuoteTable from "@/features/quotes/components/QuoteTable.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";

import { harbor, hilltop, maple, northwind } from "./quotes";

// The days are said as this year's, which leaves the year out, on the day the list's today is.
beforeEach(() => vi.setSystemTime(new Date(2026, 11, 8, 12, 0)));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  vi.useRealTimers();
});

const biller: Staff = { ...sam, role: "billing", permissions: ["customers.read", "documents.write"] };
const viewer: Staff = { ...sam, role: "viewer", permissions: ["customers.read"] };
const Blank = { template: "<p>page</p>" };
let router: Router;

async function open(quotes: Listed[], withCustomer = true, today = "2026-12-08", me: Staff = biller): Promise<void> {
  useAdminSessionStore().me = me;
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", name: "admin-quotes", component: Blank },
      { path: "/quotes/:number", name: "admin-quote", component: Blank },
      { path: "/quotes/:number/edit", name: "admin-quote-edit", component: Blank },
    ],
  });
  await router.push("/");
  wrapper = mount(QuoteTable, {
    props: { quotes, empty: "Nothing here matches.", withCustomer, today },
    global: { plugins: [router] },
  });
}
const head = () => wrapper!.findAll("thead th").map((th) => [th.text(), th.classes().join(" ")]);
const row = (i: number) => wrapper!.findAll("tbody tr")[i]!;
const cell = (i: number, j: number) => row(i).findAll("td")[j]!;

describe("QuoteTable", () => {
  it("has the drawing's columns, folding all but the quote, its one-time total and its status away on a phone", async () => {
    await open([northwind]);
    expect(head()).toEqual([
      ["Quote", ""],
      ["Customer", "d-none d-md-table-cell"],
      ["Sent", "d-none d-md-table-cell"],
      ["Valid until", "d-none d-lg-table-cell"],
      ["One-time", "bc-money"],
      ["Monthly", "bc-money d-none d-lg-table-cell"],
      ["Status", ""],
    ]);
    expect(wrapper!.get("table").classes()).toContain("bc-admin-tight");
  });

  it("shows a draft with no day sent, its title, or on a phone its customer, and the muted badge", async () => {
    await open([northwind]);
    expect(cell(0, 0).get(".fw-semibold").text()).toBe("QUO-2026-0093");
    expect(cell(0, 0).get(".d-md-inline").text()).toBe("Online store, wholesale portal");
    expect(cell(0, 0).get(".d-md-none").text()).toBe("Northwind Cycles");
    expect(cell(0, 1).text()).toBe("NCNorthwind Cycles");
    expect(cell(0, 2).get(".text-body-secondary").text()).toBe("—");
    expect(cell(0, 3).text()).toBe("Jan 4, 2027");
    expect(cell(0, 4).text()).toBe("$4,050.00");
    expect(cell(0, 5).text()).toBe("$150.00");
    expect(cell(0, 6).get(".bc-badge").text()).toBe("Draft");
    expect(cell(0, 6).get(".bc-badge").attributes("data-status")).toBeUndefined();
  });

  it("says how soon a quote waiting runs out: in days, amber, in its last three weeks", async () => {
    await open([harbor, { ...harbor, number: "QUO-2026-0089", valid_until: "2026-12-29" }]);
    expect(cell(0, 2).text()).toBe("Nov 30");
    expect(cell(0, 3).get(".bc-cell-sub").text()).toBe("in 3 weeks");
    expect(cell(0, 3).get(".bc-cell-sub").classes()).not.toContain("text-warning-emphasis");
    expect(cell(1, 3).get(".bc-cell-sub").text()).toBe("in 21 days");
    expect(cell(1, 3).get(".bc-cell-sub").classes()).toContain("text-warning-emphasis");
    expect(cell(0, 6).get(".bc-badge").attributes("data-status")).toBe("pending");
    // Without the business's today, nothing is said of it.
    wrapper!.unmount();
    await open([harbor], true, "");
    expect(cell(0, 3).find(".bc-cell-sub").exists()).toBe(false);
  });

  it("says the day a quote was last sent, and under one waiting whether its customer viewed it since", async () => {
    await open([{ ...harbor, sent_on: "2026-12-02" }, { ...harbor, number: "QUO-2026-0089", viewed_at: null }, maple]);
    expect(cell(0, 2).text()).toBe("Dec 2");
    expect(cell(0, 6).get(".bc-cell-sub").text()).toBe("Viewed Dec 1");
    expect(cell(0, 6).get(".bc-cell-sub").classes()).toEqual(["bc-cell-sub", "text-nowrap", "d-none", "d-md-block"]);
    expect(cell(0, 0).get(".bc-cell-sub .d-md-none").text()).toBe("Harbor & Pine Dental · viewed Dec 1");
    expect(cell(1, 6).get(".bc-cell-sub").text()).toBe("Not viewed yet");
    expect(cell(1, 0).get(".bc-cell-sub .d-md-none").text()).toBe("Harbor & Pine Dental · not viewed yet");
    // A quote answered says neither.
    expect(cell(2, 6).find(".bc-cell-sub").exists()).toBe(false);
    expect(cell(2, 0).get(".bc-cell-sub .d-md-none").text()).toBe("Maple Street Yoga");
  });

  it("badges quotes answered or run out, and dashes a monthly amount of nothing", async () => {
    await open([maple, hilltop, { ...harbor, status: "expired", valid_until: "2026-12-01" }]);
    expect(cell(0, 6).get(".bc-badge").attributes("data-status")).toBe("approved");
    expect(cell(1, 6).get(".bc-badge").attributes("data-status")).toBe("declined");
    expect(cell(1, 5).get(".text-body-secondary").text()).toBe("—");
    expect(cell(2, 6).get(".bc-badge").text()).toBe("Expired");
    expect(cell(2, 6).get(".bc-badge").attributes("data-status")).toBeUndefined();
    expect(cell(2, 3).find(".bc-cell-sub").exists()).toBe(false);
  });

  it("lists a customer's own without their name, folding its days and monthly amount away below a tablet", async () => {
    await open([harbor], false);
    expect(head()).toEqual([
      ["Quote", ""],
      ["Sent", "d-none d-md-table-cell"],
      ["Valid until", "d-none d-md-table-cell"],
      ["One-time", "bc-money"],
      ["Monthly", "bc-money d-none d-md-table-cell"],
      ["Status", ""],
    ]);
    expect(cell(0, 0).get(".bc-cell-sub").text()).toBe("Second office: network, phones and website");
    expect(cell(0, 2).text()).toBe("Dec 30");
  });

  it("opens a draft in the editor for a role that writes quotes, and a quote sent its page, from its row or number", async () => {
    await open([northwind, harbor]);
    expect(cell(0, 0).get("a").attributes("href")).toBe("/quotes/QUO-2026-0093/edit");
    expect(wrapper!.get("table").classes()).toContain("bc-rows-open");
    await row(0).trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.path).toBe("/quotes/QUO-2026-0093/edit");
    expect(cell(1, 0).get("a").attributes("href")).toBe("/quotes/QUO-2026-0090");
    await router.push("/");
    await row(1).trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.path).toBe("/quotes/QUO-2026-0090");
  });

  it("leaves a click on the number to the link, and opens nothing for a role that may not write quotes", async () => {
    await open([northwind]);
    const push = vi.spyOn(router, "push");
    await cell(0, 0).get("a span").trigger("click");
    expect(push).toHaveBeenCalledTimes(1);
    wrapper!.unmount();
    await open([northwind], true, "2026-12-08", viewer);
    expect(cell(0, 0).find("a").exists()).toBe(false);
    await row(0).trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.path).toBe("/");
  });

  it("says when there is nothing to list, across every column", async () => {
    await open([]);
    expect(cell(0, 0).text()).toBe("Nothing here matches.");
    expect(cell(0, 0).attributes("colspan")).toBe("7");
    wrapper!.unmount();
    await open([], false);
    expect(cell(0, 0).attributes("colspan")).toBe("6");
  });
});
