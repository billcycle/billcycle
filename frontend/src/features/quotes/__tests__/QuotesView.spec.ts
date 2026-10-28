// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import QuotesView from "@/features/quotes/QuotesView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useWaitingQuotesStore } from "@/stores/waitingQuotes";

import { figures, harbor, hilltop, maple, northwind, quoteList } from "./quotes";

const fetchMock = vi.fn<typeof fetch>();
// The days are said as this year's, which leaves the year out, on the tests' today.
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.setSystemTime(new Date(2026, 11, 8, 12, 0));
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const viewer: Staff = { ...sam, role: "viewer", permissions: ["customers.read"] };
const biller: Staff = { ...sam, role: "billing", permissions: ["customers.read", "documents.write"] };
const LIST = "/admin/quotes?limit=50&offset=0";
const Blank = { template: "<p>page</p>" };

async function open(at = "/quotes", answers: Answers = {}, me: Staff = viewer): Promise<Router> {
  useAdminSessionStore().me = me;
  answer(fetchMock, { "GET /admin/quotes": quoteList([northwind, harbor, maple, hilltop]), ...answers });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/quotes", name: "admin-quotes", component: QuotesView },
      { path: "/quotes/new", name: "admin-quote-new", component: Blank },
      { path: "/quotes/:number", name: "admin-quote", component: Blank },
      { path: "/quotes/:number/edit", name: "admin-quote-edit", component: Blank },
      { path: "/settings/invoicing", name: "admin-settings-invoicing", component: Blank },
    ],
  });
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] } });
  await flushPromises();
  return router;
}

const tabs = () => wrapper!.findAll(".bc-tabs a");
const tiles = () =>
  wrapper!
    .findAll(".bc-kpi")
    .map((k) => [k.get(".lbl").text(), k.get(".val").text(), ...k.findAll(".sub").map((s) => s.text())]);
const rows = () => wrapper!.findAll("tbody tr");
const selects = () => wrapper!.findAll<HTMLSelectElement>(".bc-filters select");

describe("Quotes", () => {
  it("lists the quotes under the drawing's figures, with every tab's count", async () => {
    await open();
    expect(asked(fetchMock)).toEqual([`GET ${LIST}`]);
    expect(wrapper!.get("h1").text()).toBe("Quotes");
    expect(wrapper!.get(".bc-sub").text()).toBe("93 quotes this year · 46 approved");
    expect(tabs().map((a) => a.text())).toEqual([
      "All 93",
      "Drafts 1",
      "Pending 3",
      "Approved 46",
      "Declined 14",
      "Expired 29",
    ]);
    expect(tabs()[0]!.attributes("aria-current")).toBe("page");
    expect(tabs()[2]!.attributes("href")).toBe("/quotes?status=pending");
    expect(tiles()).toEqual([
      ["Waiting on customers", "$21,178.95", "3 quotes · and $485.00 a month"],
      ["Approved this year", "$143,202.50", "46 quotes, one-time totals", "+ CA$1,200.00"],
      ["Approval rate", "52%", "46 approved of 89 decided"],
      ["Drafts", "1", "QUO-2026-0093 · Northwind Cycles"],
    ]);
    // What waits opens Pending.
    expect(wrapper!.get(".bc-kpis a").attributes("href")).toBe("/quotes?status=pending");
    expect(rows()).toHaveLength(4);
    expect(wrapper!.get(".bc-filters input").attributes("placeholder")).toBe("Find a quote, customer or amount");
    expect(
      selects()[0]!
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["All customers", "Harbor & Pine Dental", "Northwind Cycles"]);
    expect(
      selects()[1]!
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["This year", "Last 90 days", "Last year", "Any time"]);
    // The rail counts what the figures say waits.
    expect(useWaitingQuotesStore().count).toBe(3);
    // A viewer writes no quote, and the newest draft is no link for them.
    expect(wrapper!.find(".bc-head .btn-primary").exists()).toBe(false);
    expect(wrapper!.findAll(".bc-kpis a")).toHaveLength(1);
  });

  it("offers New quote, and opens the newest draft from its figure, for a role that writes quotes", async () => {
    await open("/quotes", {}, biller);
    expect(wrapper!.get(".bc-head .btn-primary").text()).toBe("New quote");
    expect(wrapper!.get(".bc-head .btn-primary").attributes("href")).toBe("/quotes/new");
    expect(wrapper!.findAll(".bc-kpis a").map((a) => a.attributes("href"))).toEqual([
      "/quotes?status=pending",
      "/quotes/QUO-2026-0093/edit",
    ]);
  });

  it("says what the figures are while nothing was decided, nothing waits monthly and there is no draft", async () => {
    await open("/quotes", {
      "GET /admin/quotes": quoteList([maple], {
        figures: {
          ...figures,
          waiting: { count: 1, once: [{ currency: "USD", amount: 60000 }], monthly: [{ currency: "USD", amount: 0 }] },
          approved: { count: 0, once: [{ currency: "USD", amount: 0 }], monthly: [{ currency: "USD", amount: 0 }] },
          decided: 0,
          drafts: 0,
          newest: null,
        },
      }),
    });
    expect(tiles()).toEqual([
      ["Waiting on customers", "$600.00", "1 quote"],
      ["Approved this year", "$0.00", "0 quotes, one-time totals"],
      ["Approval rate", "—", "None decided yet"],
      ["Drafts", "0"],
    ]);
  });

  it("lists a tab's quotes, with what waits over Pending in place of the figures", async () => {
    const router = await open("/quotes?status=pending", {
      "GET /admin/quotes": quoteList([harbor]),
    });
    expect(asked(fetchMock)).toEqual(["GET /admin/quotes?status=pending&limit=50&offset=0"]);
    expect(tabs()[2]!.attributes("aria-current")).toBe("page");
    expect(wrapper!.find(".bc-kpis").exists()).toBe(false);
    const reminder = "Customers get a reminder a week before a quote runs out, as Settings › Invoices & quotes has it.";
    expect(wrapper!.get(".alert-info").text()).toBe(
      `3 quotes waiting: $21,178.95 once and $485.00 a month. ${reminder}`,
    );
    expect(wrapper!.get(".alert-info b").text()).toBe("3 quotes waiting: $21,178.95 once and $485.00 a month.");
    expect(wrapper!.get(".alert-info a").attributes("href")).toBe("/settings/invoicing");
    // Nothing billed monthly is left unsaid, and a quote in another currency is said beside it.
    answer(fetchMock, {
      "GET /admin/quotes": quoteList([harbor], {
        figures: {
          ...figures,
          waiting: {
            count: 2,
            once: [
              { currency: "USD", amount: 0 },
              { currency: "EUR", amount: 90000 },
            ],
            monthly: [{ currency: "USD", amount: 0 }],
          },
        },
      }),
    });
    await router.push("/quotes?status=pending&q=office");
    await flushPromises();
    expect(wrapper!.get(".alert-info b").text()).toBe("2 quotes waiting: €900.00 once.");
    // Nothing billed once is said as nothing, in the business's currency.
    answer(fetchMock, {
      "GET /admin/quotes": quoteList([harbor], {
        figures: { ...figures, waiting: { ...figures.waiting, count: 1, once: [{ currency: "USD", amount: 0 }] } },
      }),
    });
    await router.push("/quotes?status=pending");
    await flushPromises();
    expect(wrapper!.get(".alert-info b").text()).toBe("1 quote waiting: $0.00 once and $485.00 a month.");
    // Another tab has neither.
    await router.push("/quotes?status=draft");
    await flushPromises();
    expect(wrapper!.find(".bc-kpis").exists()).toBe(false);
    expect(wrapper!.find(".alert-info").exists()).toBe(false);
  });

  it("says nothing over Pending while nothing waits", async () => {
    await open("/quotes?status=pending", {
      "GET /admin/quotes": quoteList([], {
        figures: { ...figures, waiting: { count: 0, once: [{ currency: "USD", amount: 0 }], monthly: [] } },
      }),
    });
    expect(wrapper!.find(".alert-info").exists()).toBe(false);
    expect(wrapper!.get("tbody").text()).toBe("Nothing here matches. Try other filters.");
  });

  it("treats a status it does not offer as all of them", async () => {
    await open("/quotes?status=won");
    expect(asked(fetchMock)).toEqual([`GET ${LIST}`]);
    expect(tabs()[0]!.attributes("aria-current")).toBe("page");
  });

  it("narrows the list to a customer's, and keeps one in the address the filter does not offer", async () => {
    const router = await open();
    await selects()[0]!.setValue("northwind-cycles");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ customer: "northwind-cycles" });
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/quotes?customer=northwind-cycles&limit=50&offset=0");
    await selects()[0]!.setValue("");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({});
    await router.push("/quotes?customer=gone-co");
    await flushPromises();
    expect(selects()[0]!.findAll("option").at(-1)!.text()).toBe("gone-co");
    expect((selects()[0]!.element as HTMLSelectElement).value).toBe("gone-co");
  });

  it("lists another period's, and this year's again without it in the address", async () => {
    const router = await open();
    await selects()[1]!.setValue("last-90-days");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ when: "last-90-days" });
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/quotes?when=last-90-days&limit=50&offset=0");
    await selects()[1]!.setValue("this-year");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({});
    expect(asked(fetchMock).at(-1)).toBe(`GET ${LIST}`);
    await router.push("/quotes?when=fortnight");
    await flushPromises();
    expect((selects()[1]!.element as HTMLSelectElement).value).toBe("this-year");
  });

  it("puts the words typed in the address a moment after typing stops, and says how many matched", async () => {
    const router = await open();
    vi.useFakeTimers();
    await wrapper!.get(".bc-filters input").setValue(" portal ");
    await vi.advanceTimersByTimeAsync(249);
    expect(router.currentRoute.value.query.q).toBeUndefined();
    await vi.advanceTimersByTimeAsync(1);
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ q: "portal" });
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/quotes?q=portal&limit=50&offset=0");
    expect(wrapper!.get(".card .border-top").text()).toBe(
      "4 quotes match “portal”, by number, title, customer or amount",
    );
    await wrapper!.get(".bc-filters input").setValue("");
    await vi.advanceTimersByTimeAsync(250);
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({});
    // Unsearched, the list says how many it shows, of how many, as every list does.
    expect(wrapper!.get(".card .border-top").text()).toMatch(/^\d+ of \d+ quotes?$/);
    // Back to an address with words in it puts them in the box.
    await router.push("/quotes?q=store");
    await flushPromises();
    expect((wrapper!.get(".bc-filters input").element as HTMLInputElement).value).toBe("store");
  });

  it("pages through a long list, and starts a new filter at its first page, read once", async () => {
    const router = await open("/quotes", { "GET /admin/quotes": quoteList([northwind], { total: 120 }) });
    expect(wrapper!.find(".pagination").exists()).toBe(true);
    await wrapper!.get('button[aria-label="Next page"]').trigger("click");
    await flushPromises();
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/quotes?limit=50&offset=50");
    const before = asked(fetchMock).length;
    await router.push("/quotes?status=draft");
    await flushPromises();
    expect(asked(fetchMock).slice(before)).toEqual(["GET /admin/quotes?status=draft&limit=50&offset=0"]);
  });

  it("says what a quote is while there is none, in place of the tabs, with New quote for a role that writes them", async () => {
    await open("/quotes", { "GET /admin/quotes": quoteList([], { customers: [] }) }, biller);
    expect(wrapper!.find(".bc-head .btn-primary").exists()).toBe(false);
    expect(wrapper!.get(".bc-empty .btn-primary").attributes("href")).toBe("/quotes/new");
    expect(wrapper!.find(".bc-sub").exists()).toBe(false);
    expect(wrapper!.find(".bc-tabs").exists()).toBe(false);
    expect(wrapper!.get(".bc-empty-title").text()).toBe("No quotes yet");
    expect(wrapper!.get(".bc-empty p").text()).toBe(
      "A quote can mix one-time work and monthly services, ask for a deposit, and start the subscription when the customer approves it.",
    );
  });

  it("says when the list could not be read", async () => {
    await open("/quotes", {
      "GET /admin/quotes": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find(".bc-sub").exists()).toBe(false);
  });
});
