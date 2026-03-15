// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import PaymentsView from "@/features/payments/PaymentsView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";

import { listedCheck, listedTransfer, paymentPage } from "./payments";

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

// The roles, by what they may do with payments: a biller records them, and a viewer reads them.
const biller: Staff = { ...sam, role: "billing", permissions: ["customers.read", "payments.record"] };
const viewer: Staff = { ...sam, role: "viewer", permissions: ["customers.read"] };

const LIST = "/admin/payments?limit=50&offset=0";
const both = paymentPage([listedCheck, listedTransfer]);

const Blank = { template: "<p>page</p>" };
async function open(at = "/payments", me: Staff = biller, answers: Answers = {}): Promise<Router> {
  useAdminSessionStore().me = me;
  answer(fetchMock, { "GET /admin/payments": both, ...answers });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/payments", name: "admin-payments", component: PaymentsView },
      { path: "/payments/new", name: "admin-payment-new", component: Blank },
      { path: "/payments/:number", name: "admin-payment", component: Blank },
    ],
  });
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] } });
  await flushPromises();
  return router;
}

const tabs = () => wrapper!.findAll(".bc-tabs a");
const selects = () => wrapper!.findAll(".bc-filters select");
const options = (at: number) =>
  selects()
    [at]!.findAll("option")
    .map((o) => o.text());
const chosen = (at: number) => (selects()[at]!.element as HTMLSelectElement).value;
const find = () => wrapper!.get<HTMLInputElement>(".bc-filters input");
const kpi = () => wrapper!.get(".bc-kpi");
// The foot of the list: how many a search matched, or the pager of a list too long for one page.
const foot = () => wrapper!.find(".card > .border-top");

describe("Payments", () => {
  it("lists this year's payments under the year's count and what came in over the last 30 days, as the drawing has it", async () => {
    await open();
    expect(asked(fetchMock)).toEqual([`GET ${LIST}`]);
    expect(wrapper!.get("h1").text()).toBe("Payments");
    expect(wrapper!.get(".bc-sub").text()).toBe("14 payments this year · $21,145.90 in the last 30 days");
    const action = wrapper!.get(".bc-head .bc-acts a");
    expect(action.text()).toBe("Record a payment");
    expect(action.attributes("href")).toBe("/payments/new");
    expect(action.find(".bi-cash-coin").exists()).toBe(true);
    // All is the one tab until payments through a provider and refunds bring the drawing's others.
    expect(tabs().map((a) => a.text())).toEqual(["All 2"]);
    expect(tabs()[0]!.attributes("aria-current")).toBe("page");
    expect(tabs()[0]!.attributes("href")).toBe("/payments");
    expect(kpi().get(".lbl").text()).toBe("Collected, last 30 days");
    expect(kpi().find(".lbl .bi-cash-coin").exists()).toBe(true);
    expect(kpi().get(".val").text()).toBe("$21,145.90");
    expect(
      kpi()
        .findAll(".sub")
        .map((s) => s.text()),
    ).toEqual(["9 payments"]);
    // The filters: a search, the ways a payment comes, and the periods, this year chosen.
    expect(find().attributes("placeholder")).toBe("Find a customer or reference");
    expect(find().attributes("aria-label")).toBe("Find a customer or reference");
    expect(options(0)).toEqual(["Any method", "Check", "Bank transfer", "Cash", "Other"]);
    expect(chosen(0)).toBe("");
    expect(options(1)).toEqual(["This year", "Last 30 days", "Last quarter", "Any time"]);
    expect(chosen(1)).toBe("this-year");
    expect(wrapper!.findAll("tbody tr")).toHaveLength(2);
    expect(wrapper!.find(".pagination").exists()).toBe(false);
    expect(foot().exists()).toBe(false);
    expect(wrapper!.find(".alert").exists()).toBe(false);
  });

  it("has no Record a payment for a role that may not record one, and says one payment in the singular", async () => {
    await open("/payments", viewer, {
      "GET /admin/payments": paymentPage([listedCheck], { this_year: 1, collected_count: 1 }),
    });
    expect(wrapper!.find(".bc-head .bc-acts").exists()).toBe(false);
    expect(wrapper!.get(".bc-sub").text()).toBe("1 payment this year · $21,145.90 in the last 30 days");
    expect(tabs().map((a) => a.text())).toEqual(["All 1"]);
    expect(
      kpi()
        .findAll(".sub")
        .map((s) => s.text()),
    ).toEqual(["1 payment"]);
  });

  it("says what came in over the last 30 days in each currency, the business's first, or that nothing did", async () => {
    await open("/payments", biller, {
      "GET /admin/payments": paymentPage([listedCheck], {
        collected: [
          { currency: "USD", amount: 250000 },
          { currency: "CAD", amount: 30000 },
        ],
        collected_count: 3,
      }),
    });
    expect(wrapper!.get(".bc-sub").text()).toBe("14 payments this year · $2,500.00 + CA$300.00 in the last 30 days");
    // The figure is never converted: the other currency has a line of its own under it.
    expect(kpi().get(".val").text()).toBe("$2,500.00");
    expect(
      kpi()
        .findAll(".sub")
        .map((s) => s.text()),
    ).toEqual(["3 payments", "+ CA$300.00"]);
    wrapper!.unmount();

    // The business's currency is there even at nothing.
    await open("/payments", biller, {
      "GET /admin/payments": paymentPage([listedCheck], {
        collected: [{ currency: "USD", amount: 0 }],
        collected_count: 0,
      }),
    });
    expect(wrapper!.get(".bc-sub").text()).toBe("14 payments this year · nothing in the last 30 days");
    expect(kpi().get(".val").text()).toBe("$0.00");
    expect(
      kpi()
        .findAll(".sub")
        .map((s) => s.text()),
    ).toEqual(["0 payments"]);
  });

  it("narrows the list to one way they came, keeps the filters in the tab, and lists every way again", async () => {
    const router = await open();
    await selects()[0]!.setValue("check");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ method: "check" });
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/payments?method=check&limit=50&offset=0");
    expect(chosen(0)).toBe("check");
    expect(tabs()[0]!.attributes("href")).toBe("/payments?method=check");
    await selects()[0]!.setValue("");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({});
    expect(asked(fetchMock).at(-1)).toBe(`GET ${LIST}`);
  });

  it("treats a way it does not offer as any way", async () => {
    await open("/payments?method=card");
    expect(asked(fetchMock)).toEqual([`GET ${LIST}`]);
    expect(chosen(0)).toBe("");
  });

  it("lists another period's, and this year's again without it in the address", async () => {
    const router = await open();
    await selects()[1]!.setValue("any-time");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ when: "any-time" });
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/payments?when=any-time&limit=50&offset=0");
    await selects()[1]!.setValue("this-year");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({});
    expect(asked(fetchMock).at(-1)).toBe(`GET ${LIST}`);
    // A period it does not know is this year.
    await router.push("/payments?when=fortnight");
    await flushPromises();
    expect(chosen(1)).toBe("this-year");
  });

  it("puts the words typed in the address a moment after typing stops, and says how many matched", async () => {
    const router = await open();
    vi.useFakeTimers();
    await find().setValue(" 3134 ");
    await vi.advanceTimersByTimeAsync(249);
    expect(router.currentRoute.value.query.q).toBeUndefined();
    await vi.advanceTimersByTimeAsync(1);
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ q: "3134" });
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/payments?q=3134&limit=50&offset=0");
    // The box keeps what was typed, spaces and all, rather than the words the address took from it.
    expect(find().element.value).toBe(" 3134 ");
    expect(foot().text()).toBe("2 payments match “3134”, by number, reference, customer, invoice or amount");
    await find().setValue("");
    await vi.advanceTimersByTimeAsync(250);
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({});
    expect(foot().exists()).toBe(false);
  });

  it("asks once for words typed quickly, after the last key", async () => {
    const router = await open();
    vi.useFakeTimers();
    await find().setValue("31");
    await vi.advanceTimersByTimeAsync(200);
    await find().setValue("3134");
    await vi.advanceTimersByTimeAsync(200);
    expect(router.currentRoute.value.query.q).toBeUndefined();
    await vi.advanceTimersByTimeAsync(50);
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ q: "3134" });
    expect(asked(fetchMock)).toEqual([`GET ${LIST}`, "GET /admin/payments?q=3134&limit=50&offset=0"]);
  });

  it("puts the words of an address it is sent back to in the box, and says when nothing matches", async () => {
    const router = await open("/payments?q=3134", biller, {
      "GET /admin/payments": paymentPage([listedCheck]),
    });
    expect(asked(fetchMock)).toEqual(["GET /admin/payments?q=3134&limit=50&offset=0"]);
    expect(find().element.value).toBe("3134");
    expect(foot().text()).toBe("1 payment matches “3134”, by number, reference, customer, invoice or amount");
    answer(fetchMock, { "GET /admin/payments": paymentPage([]) });
    await router.push("/payments?q=zebra");
    await flushPromises();
    expect(find().element.value).toBe("zebra");
    expect(wrapper!.get("tbody").text()).toBe("Nothing here matches. Try other filters.");
    expect(foot().text()).toBe("0 payments match “zebra”, by number, reference, customer, invoice or amount");
  });

  it("says what the list is for while no payment has come in this year, and that nothing matches once filtered", async () => {
    const none = paymentPage([], { this_year: 0, collected: [{ currency: "USD", amount: 0 }], collected_count: 0 });
    const router = await open("/payments", biller, { "GET /admin/payments": none });
    expect(wrapper!.get(".bc-sub").text()).toBe("0 payments this year · nothing in the last 30 days");
    expect(tabs().map((a) => a.text())).toEqual(["All 0"]);
    expect(wrapper!.get("tbody").text()).toBe(
      "No payments this year. Checks, transfers and cash are recorded here as they come in.",
    );
    // A way chosen, or another period, is a filter that matched nothing, rather than a year without payments.
    await router.push("/payments?method=cash");
    await flushPromises();
    expect(wrapper!.get("tbody").text()).toBe("Nothing here matches. Try other filters.");
    await router.push("/payments?when=last-quarter");
    await flushPromises();
    expect(wrapper!.get("tbody").text()).toBe("Nothing here matches. Try other filters.");
    // No search, so no line saying how many it matched.
    expect(foot().exists()).toBe(false);
  });

  it("pages through a long list, and starts a new filter at its first page, read once", async () => {
    const router = await open("/payments?q=check", biller, {
      "GET /admin/payments": paymentPage([listedCheck], { total: 120 }),
    });
    expect(wrapper!.find(".pagination").exists()).toBe(true);
    // The pager says which of them are shown, in place of how many the search matched.
    expect(foot().find(".pagination").exists()).toBe(true);
    expect(foot().text()).toBe("1–50 of 120");
    await wrapper!.get('button[aria-label="Next page"]').trigger("click");
    await flushPromises();
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/payments?q=check&limit=50&offset=50");
    const before = asked(fetchMock).length;
    await router.push("/payments?method=check");
    await flushPromises();
    expect(asked(fetchMock).slice(before)).toEqual(["GET /admin/payments?method=check&limit=50&offset=0"]);
    // On the first page, a new filter reads it again.
    await router.push("/payments");
    await flushPromises();
    expect(asked(fetchMock).at(-1)).toBe(`GET ${LIST}`);
  });

  it("says when the list could not be read", async () => {
    await open("/payments", biller, {
      "GET /admin/payments": () => json({ error: "The database is not answering.", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("The database is not answering.");
    expect(wrapper!.find(".bc-sub").exists()).toBe(false);
    expect(tabs().map((a) => a.text())).toEqual(["All"]);
    expect(kpi().get(".val").text()).toBe("");
    expect(
      kpi()
        .findAll(".sub")
        .map((s) => s.text()),
    ).toEqual(["0 payments"]);
    expect(wrapper!.find("table").exists()).toBe(false);
  });

  it("forgets words typed when the page is left before they reach the address", async () => {
    const router = await open();
    vi.useFakeTimers();
    await find().setValue("3134");
    wrapper!.unmount();
    wrapper = null;
    await vi.advanceTimersByTimeAsync(250);
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({});
    expect(asked(fetchMock)).toEqual([`GET ${LIST}`]);
  });
});
