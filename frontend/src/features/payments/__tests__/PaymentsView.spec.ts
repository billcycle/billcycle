// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { catchDownloads, type Saved } from "@/__tests__/download";
import { json, sam } from "@/__tests__/staff";
import PaymentsView from "@/features/payments/PaymentsView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";

import type { FailedPage, FailedTry, ListedRefund, RefundPage, ToGiveBack } from "@/features/payments/api";

import {
  failedTry,
  kestrelRef,
  listedCheck,
  listedClearing,
  listedOnline,
  listedReturned,
  listedTransfer,
  paymentPage,
} from "./payments";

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
  vi.restoreAllMocks();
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
      { path: "/payments/tries/:invoice/:attempt", name: "admin-payment-try", component: Blank },
      { path: "/invoices/:number", name: "admin-invoice", component: Blank },
      { path: "/credit-notes/:number", name: "admin-credit-note", component: Blank },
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
// The figures, by their places, each as its label, its figure and every line under it.
const figure = (at: number) => {
  const tile = wrapper!.findAll(".bc-kpi")[at]!;
  return [tile.get(".lbl").text(), tile.get(".val").text(), ...tile.findAll(".sub").map((s) => s.text())];
};
// The foot of the list: how many a search matched, or the pager of a list too long for one page.
const foot = () => wrapper!.find(".card > .border-top");

describe("Payments", () => {
  it("lists this year's payments under the year's count, what came in over the last 30 days and what it cost, as the drawing has it", async () => {
    await open();
    expect(asked(fetchMock)).toEqual([`GET ${LIST}`]);
    expect(wrapper!.get("h1").text()).toBe("Payments");
    expect(wrapper!.get(".bc-sub").text()).toBe("14 payments this year · $21,145.90 in the last 30 days");
    const action = wrapper!.get(".bc-head .bc-acts a");
    expect(action.text()).toBe("Record a payment");
    expect(action.attributes("href")).toBe("/payments/new");
    expect(action.find(".bi-cash-coin").exists()).toBe(true);
    // All, Failed, Clearing and Refunds, each counted.
    expect(tabs().map((a) => a.text())).toEqual(["All 2", "Failed 0", "Clearing 0", "Refunds 0"]);
    expect(tabs()[0]!.attributes("aria-current")).toBe("page");
    expect(tabs()[0]!.attributes("href")).toBe("/payments");
    expect(tabs()[1]!.attributes("aria-current")).toBeUndefined();
    expect(tabs()[1]!.attributes("href")).toBe("/payments?show=failed");
    expect(tabs()[2]!.attributes("aria-current")).toBeUndefined();
    expect(tabs()[2]!.attributes("href")).toBe("/payments?show=pending");
    expect(tabs()[3]!.attributes("aria-current")).toBeUndefined();
    expect(tabs()[3]!.attributes("href")).toBe("/payments?show=refunds");
    expect(kpi().get(".lbl").text()).toBe("Collected, last 30 days");
    expect(kpi().find(".lbl .bi-cash-coin").exists()).toBe(true);
    expect(kpi().get(".val").text()).toBe("$21,145.90");
    expect(
      kpi()
        .findAll(".sub")
        .map((s) => s.text()),
    ).toEqual(["9 payments"]);
    // The processing fees customers paid this year, and on what; and what the providers kept, and each of them, as the
    // drawing's second and third figures have them.
    expect(figure(1)).toEqual([
      "Processing fees collected",
      "$3,877.34",
      "This year: $3,584.25 on cards, $293.09 on PayPal",
    ]);
    expect(wrapper!.findAll(".bc-kpi")[1]!.find(".lbl .bi-credit-card").exists()).toBe(true);
    expect(figure(2)).toEqual(["What the providers kept", "$4,460.44", "This year: Stripe $4,151.11, PayPal $309.33"]);
    expect(wrapper!.findAll(".bc-kpi")[2]!.find(".lbl .bi-bank").exists()).toBe(true);
    // What is clearing, in the drawing's fourth place; it opens the Clearing tab.
    const clearingTile = wrapper!.findAll(".bc-kpi")[3]!;
    expect(clearingTile.get(".lbl").text()).toBe("Clearing");
    expect(clearingTile.find(".lbl .bi-hourglass-split").exists()).toBe(true);
    expect(clearingTile.get(".val").text()).toBe("$0.00");
    expect(clearingTile.findAll(".sub").map((s) => s.text())).toEqual(["0 bank payments"]);
    const opens = wrapper!.get("a.bc-kpi-link");
    expect(opens.attributes("href")).toBe("/payments?show=pending");
    expect(wrapper!.findAll(".row > div").map((d) => d.classes().join(" "))).toEqual(
      Array(4).fill("col-sm-6 col-lg-3"),
    );
    // The filters: a search, the ways a payment comes, online and then by hand, as drawn, the server's providers and by
    // hand, and the periods, this year chosen.
    expect(find().attributes("placeholder")).toBe("Find a customer or reference");
    expect(find().attributes("aria-label")).toBe("Find a customer or reference");
    expect(options(0)).toEqual([
      "Any method",
      "Card",
      "Bank account",
      "PayPal",
      "Check",
      "Bank transfer",
      "Cash",
      "Other",
    ]);
    expect(chosen(0)).toBe("");
    expect(options(1)).toEqual(["Any provider", "Stripe", "PayPal", "By hand"]);
    expect(selects()[1]!.attributes("aria-label")).toBe("Provider");
    expect(chosen(1)).toBe("");
    expect(options(2)).toEqual(["This year", "Last 30 days", "Last quarter", "Any time"]);
    expect(chosen(2)).toBe("this-year");
    expect(wrapper!.findAll("tbody tr")).toHaveLength(2);
    // Under the list, as the drawing has it, how many it shows of how many; one page has no numbers.
    expect(wrapper!.find(".pagination").exists()).toBe(false);
    expect(foot().text()).toBe("2 of 2 payments");
    expect(wrapper!.find(".alert").exists()).toBe(false);
  });

  it("has no Record a payment for a role that may not record one, and says one payment in the singular", async () => {
    await open("/payments", viewer, {
      "GET /admin/payments": paymentPage([listedCheck], { this_year: 1, collected_count: 1 }),
    });
    expect(wrapper!.findAll(".bc-head .bc-acts > *").map((e) => e.text())).toEqual(["Export"]);
    expect(wrapper!.get(".bc-sub").text()).toBe("1 payment this year · $21,145.90 in the last 30 days");
    expect(tabs().map((a) => a.text())).toEqual(["All 1", "Failed 0", "Clearing 0", "Refunds 0"]);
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
    expect(tabs()[1]!.attributes("href")).toBe("/payments?method=check&show=failed");
    expect(tabs()[2]!.attributes("href")).toBe("/payments?method=check&show=pending");
    expect(tabs()[3]!.attributes("href")).toBe("/payments?method=check&show=refunds");
    await selects()[0]!.setValue("");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({});
    expect(asked(fetchMock).at(-1)).toBe(`GET ${LIST}`);
    // A way online narrows it as one by hand does.
    await selects()[0]!.setValue("paypal");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ method: "paypal" });
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/payments?method=paypal&limit=50&offset=0");
    expect(chosen(0)).toBe("paypal");
  });

  it("treats a way it does not offer as any way", async () => {
    await open("/payments?method=venmo");
    expect(asked(fetchMock)).toEqual([`GET ${LIST}`]);
    expect(chosen(0)).toBe("");
  });

  it("lists another period's, and this year's again without it in the address", async () => {
    const router = await open();
    await selects()[2]!.setValue("any-time");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ when: "any-time" });
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/payments?when=any-time&limit=50&offset=0");
    await selects()[2]!.setValue("this-year");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({});
    expect(asked(fetchMock).at(-1)).toBe(`GET ${LIST}`);
    // A period it does not know is this year.
    await router.push("/payments?when=fortnight");
    await flushPromises();
    expect(chosen(2)).toBe("this-year");
  });

  it("narrows the list to the payments through one provider, or to those recorded by hand, and lists all again", async () => {
    const router = await open();
    await selects()[1]!.setValue("paypal");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ provider: "paypal" });
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/payments?provider=paypal&limit=50&offset=0");
    expect(chosen(1)).toBe("paypal");
    expect(tabs()[1]!.attributes("href")).toBe("/payments?provider=paypal&show=failed");
    await selects()[1]!.setValue("by-hand");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ provider: "by-hand" });
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/payments?provider=by-hand&limit=50&offset=0");
    await selects()[1]!.setValue("");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({});
    expect(asked(fetchMock).at(-1)).toBe(`GET ${LIST}`);
    // Nothing through it says the filters left nothing, rather than that nothing came this year.
    answer(fetchMock, { "GET /admin/payments": paymentPage([]) });
    await router.push("/payments?provider=stripe");
    await flushPromises();
    expect(wrapper!.get("tbody").text()).toBe("Nothing here matches. Try other filters.");
  });

  it("offers the stand-ins on a development server, and the provider an address names that this server lacks", async () => {
    await open("/payments", biller, {
      "GET /admin/payments": paymentPage([listedCheck], {
        providers: ["dev", "dev_paypal"],
        kept_by: [
          { provider: "dev", sums: [{ currency: "USD", amount: 0 }] },
          { provider: "dev_paypal", sums: [{ currency: "USD", amount: 988 }] },
        ],
        kept: [{ currency: "USD", amount: 988 }],
      }),
    });
    expect(options(1)).toEqual(["Any provider", "Stripe stand-in", "PayPal stand-in", "By hand"]);
    expect(figure(2)).toEqual([
      "What the providers kept",
      "$9.88",
      "This year: Stripe stand-in $0.00, PayPal stand-in $9.88",
    ]);
    wrapper!.unmount();
    // An address made on a server with Stripe lists what came through it, and the filter says so.
    await open("/payments?provider=stripe", biller, {
      "GET /admin/payments": paymentPage([], { providers: ["dev", "dev_paypal"] }),
    });
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/payments?provider=stripe&limit=50&offset=0");
    expect(options(1)).toEqual(["Any provider", "Stripe stand-in", "PayPal stand-in", "Stripe", "By hand"]);
    expect(chosen(1)).toBe("stripe");
  });

  it("treats a provider it has no name for as any provider", async () => {
    await open("/payments?provider=venmo");
    expect(asked(fetchMock)).toEqual([`GET ${LIST}`]);
    expect(chosen(1)).toBe("");
  });

  it("says the fees and what the providers kept in every currency, never converted, the business's first", async () => {
    await open("/payments", biller, {
      "GET /admin/payments": paymentPage([listedCheck], {
        fees: [
          { currency: "USD", amount: 3760 },
          { currency: "EUR", amount: 600 },
        ],
        fees_by: [
          {
            method: "card",
            sums: [
              { currency: "USD", amount: 2850 },
              { currency: "EUR", amount: 600 },
            ],
          },
          { method: "paypal", sums: [{ currency: "USD", amount: 910 }] },
        ],
        kept: [
          { currency: "USD", amount: 4018 },
          { currency: "EUR", amount: 325 },
        ],
        kept_by: [
          {
            provider: "stripe",
            sums: [
              { currency: "USD", amount: 3030 },
              { currency: "EUR", amount: 325 },
            ],
          },
          { provider: "paypal", sums: [{ currency: "USD", amount: 988 }] },
        ],
      }),
    });
    expect(figure(1)).toEqual([
      "Processing fees collected",
      "$37.60",
      "This year: $28.50 + €6.00 on cards, $9.10 on PayPal",
      "+ €6.00",
    ]);
    expect(figure(2)).toEqual([
      "What the providers kept",
      "$40.18",
      "This year: Stripe $30.30 + €3.25, PayPal $9.88",
      "+ €3.25",
    ]);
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
    // Unsearched, the line says how many the list shows, of how many.
    expect(foot().text()).toMatch(/^\d+ of \d+ payments?$/);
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
    expect(tabs().map((a) => a.text())).toEqual(["All 0", "Failed 0", "Clearing 0", "Refunds 0"]);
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
    // No search, so no line saying how many it matched, and nothing listed, so no count of what is shown.
    expect(foot().exists()).toBe(false);
  });

  it("pages through a long list, and starts a new filter at its first page, read once", async () => {
    const router = await open("/payments?q=check", biller, {
      "GET /admin/payments": paymentPage([listedCheck], { total: 120 }),
    });
    expect(wrapper!.find(".pagination").exists()).toBe(true);
    // The pager says which of them are shown, in place of how many the search matched.
    expect(foot().find(".pagination").exists()).toBe(true);
    expect(foot().get("span").text()).toBe("50 of 120 payments");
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
      "GET /admin/payments": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find(".bc-sub").exists()).toBe(false);
    expect(tabs().map((a) => a.text())).toEqual(["All", "Failed", "Clearing", "Refunds"]);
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

// refundOf is $405.00 given back by Sam Ortiz on July 18 from Pinecrest Montessori's check, for a reason he wrote,
// unless more says otherwise.
const refundOf = (more: Partial<ListedRefund> = {}): ListedRefund => ({
  payment: "PAY-2026-0222",
  credit_note: "",
  customer: { slug: "pinecrest-montessori", name: "Pinecrest Montessori" },
  method: "check",
  reference: "2210",
  provider: "",
  card: "",
  bank: "",
  last4: "",
  currency: "USD",
  amount: 40500,
  reason: "other",
  note: "Booking widget dropped from the project",
  refunded_on: "2026-07-18",
  refunded_by: "Sam Ortiz",
  ...more,
});
// twoRefunds are the drawing's two, the latest first: $210.00 of Kestrel Law's check on November 27, because they
// asked, and the one above; $615.00 this year, unless more says otherwise.
const twoRefunds = (more: Partial<RefundPage> = {}): RefundPage => ({
  items: [
    refundOf({
      payment: "PAY-2026-0414",
      customer: kestrelRef,
      amount: 21000,
      reason: "customer_asked",
      note: "",
      refunded_on: "2026-11-27",
      refunded_by: "Lee Chen",
    }),
    refundOf(),
  ],
  total: 2,
  limit: 50,
  offset: 0,
  this_year: [{ currency: "USD", amount: 61500 }],
  to_give_back: [],
  give_back: [{ currency: "USD", amount: 0 }],
  ...more,
});
const REFUNDS = "/admin/payments/refunds?limit=50&offset=0";
// toGiveBack is money marked to give back: the drawing's $75.00 left over from Copperline Logistics's check on December
// 6, unless more says otherwise.
const toGiveBack = (more: Partial<ToGiveBack> = {}): ToGiveBack => ({
  payment: "PAY-2026-0415",
  customer: { slug: "copperline-logistics", name: "Copperline Logistics" },
  received_on: "2026-12-06",
  method: "check",
  reference: "10482",
  recorded_by: "Sam Ortiz",
  currency: "USD",
  amount: 7500,
  ...more,
});

// unoffered are two refunds no one gave in the refund window, with no note: $500.00 Stripe gave back of Willow Creek
// Vineyard's card payment on December 3, in its own dashboard, and the one above, a credit note's credit given back.
const unoffered: ListedRefund[] = [
  refundOf({
    payment: "PAY-2026-0301",
    customer: { slug: "willow-creek-vineyard", name: "Willow Creek Vineyard" },
    method: "card",
    reference: "",
    provider: "stripe",
    card: "mastercard",
    last4: "8812",
    amount: 50000,
    reason: "at_provider",
    note: "",
    refunded_on: "2026-12-03",
    refunded_by: "Stripe",
  }),
  refundOf({ credit_note: "CN-2026-0006", reason: "credit_note", note: "" }),
];

describe("Payments' Refunds tab", () => {
  it("lists every refund under what this year's came to, the latest first, as the drawing has it", async () => {
    const router = await open("/payments?show=refunds", viewer, {
      "GET /admin/payments": paymentPage([listedCheck], { refunds: 2 }),
      "GET /admin/payments/refunds": twoRefunds(),
    });
    expect(asked(fetchMock)).toEqual([`GET ${REFUNDS}`, `GET ${LIST}`]);
    // The head and the tabs are the page's, whichever tab is shown.
    expect(wrapper!.get(".bc-head .bc-sub").text()).toBe("14 payments this year · $21,145.90 in the last 30 days");
    expect(tabs().map((a) => a.text())).toEqual(["All 1", "Failed 0", "Clearing 0", "Refunds 2"]);
    expect(tabs()[0]!.attributes("aria-current")).toBeUndefined();
    expect(tabs()[0]!.attributes("href")).toBe("/payments");
    expect(tabs()[3]!.attributes("aria-current")).toBe("page");
    expect(tabs()[3]!.classes()).toContain("active");
    // The figures and the filters are about payments, so the tab has neither.
    expect(wrapper!.find(".bc-kpi").exists()).toBe(false);
    expect(wrapper!.find(".bc-filters").exists()).toBe(false);
    const card = wrapper!.get(".card");
    expect(card.get(".card-header h2").text()).toBe("$615.00 refunded this year");
    expect(card.get(".card-header .bc-sub").text()).toBe(
      "A refund goes back the way it was paid, and the provider keeps its own fee.",
    );
    expect(card.findAll("th").map((th) => th.text())).toEqual(["Refund of", "Customer", "Date", "To", "Amount", "Why"]);
    // Whose it was, the day and why show from 768px, and where the money went from 992px, as drawn.
    expect(card.findAll("th").map((th) => th.classes().find((c) => /^d-(md|lg)-table-cell$/.test(c)) ?? "")).toEqual([
      "",
      "d-md-table-cell",
      "d-md-table-cell",
      "d-lg-table-cell",
      "",
      "d-md-table-cell",
    ]);
    const rows = card.findAll("tbody tr");
    // Each row: the payment, who gave it back, and on a phone whose it was; whose, the day, where the money went, how
    // much and why: what was written, or else the reason.
    expect(rows.map((tr) => tr.findAll("td").map((td) => td.text()))).toEqual([
      ["PAY-2026-0414By Lee ChenKestrel Law", "KLKestrel Law", "Nov 27", "By hand", "$210.00", "Customer asked"],
      [
        "PAY-2026-0222By Sam OrtizPinecrest Montessori",
        "PMPinecrest Montessori",
        "Jul 18",
        "By hand",
        "$405.00",
        "Booking widget dropped from the project",
      ],
    ]);
    expect(rows[0]!.get("a").attributes("href")).toBe("/payments/PAY-2026-0414");
    // A row opens the payment it was of.
    await rows[1]!.get("td:nth-child(4)").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/payments/PAY-2026-0222");
  });

  it("lists the money marked to give back over the refunds, the one waiting longest first, on a card of its own", async () => {
    const router = await open("/payments?show=refunds", viewer, {
      "GET /admin/payments": paymentPage([listedCheck], { refunds: 4 }),
      "GET /admin/payments/refunds": twoRefunds({
        to_give_back: [
          toGiveBack(),
          toGiveBack({
            payment: "PAY-2026-0417",
            customer: kestrelRef,
            received_on: "2026-12-07",
            reference: "",
            method: "transfer",
            recorded_by: "Lee Chen",
            amount: 2000,
          }),
        ],
        give_back: [{ currency: "USD", amount: 9500 }],
      }),
    });
    expect(tabs().map((a) => a.text())).toEqual(["All 1", "Failed 0", "Clearing 0", "Refunds 4"]);
    const cards = wrapper!.findAll(".card");
    expect(cards).toHaveLength(2);
    const marked = cards[0]!;
    expect(marked.get(".card-header h2").text()).toBe("$95.00 to give back");
    expect(marked.get(".card-header .bc-sub").text()).toBe(
      "Left over from payments, and marked to give back when they were recorded. Each is listed here until it is refunded from its payment.",
    );
    expect(marked.findAll("th").map((th) => th.text())).toEqual(["Payment", "Customer", "Date", "Method", "Amount"]);
    const rows = marked.findAll("tbody tr");
    // Each row: the payment, who marked it, and on a phone whose it is; whose, the day it came in, how, and how much.
    expect(rows.map((tr) => tr.findAll("td").map((td) => td.text()))).toEqual([
      [
        "PAY-2026-0415Marked by Sam OrtizCopperline Logistics",
        "CLCopperline Logistics",
        "Dec 6",
        "Check 10482",
        "$75.00",
      ],
      ["PAY-2026-0417Marked by Lee ChenKestrel Law", "KLKestrel Law", "Dec 7", "Bank transfer", "$20.00"],
    ]);
    expect(rows[0]!.get("a").attributes("href")).toBe("/payments/PAY-2026-0415");
    expect(cards[1]!.get(".card-header h2").text()).toBe("$615.00 refunded this year");
    // A row opens the payment, where the refund is given; a click on its link is the link's.
    await rows[1]!.get("td:nth-child(3)").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/payments/PAY-2026-0417");
  });

  it("lists a credit note's credit given back by the credit note, with why it was given, and opens it", async () => {
    const router = await open("/payments?show=refunds", viewer, {
      "GET /admin/payments/refunds": twoRefunds({
        items: [
          refundOf({
            payment: "PAY-2026-0301",
            credit_note: "CN-2026-0006",
            customer: { slug: "willow-creek-vineyard", name: "Willow Creek Vineyard" },
            method: "card",
            reference: "",
            provider: "stripe",
            card: "mastercard",
            last4: "8812",
            amount: 21000,
            reason: "credit_note",
            note: "Wine club page late for the fall release",
            refunded_on: "2026-11-27",
          }),
        ],
      }),
    });
    const row = wrapper!.get(".card tbody tr");
    expect(row.findAll("td").map((td) => td.text())).toEqual([
      "CN-2026-0006By Sam OrtizWillow Creek Vineyard",
      "WCWillow Creek Vineyard",
      "Nov 27",
      "MCMastercard ••8812",
      "$210.00",
      "Wine club page late for the fall release",
    ]);
    expect(row.get("a").attributes("href")).toBe("/credit-notes/CN-2026-0006");
    await row.get("td:nth-child(3)").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/credit-notes/CN-2026-0006");
  });

  it("says why money went back that the refund window never offers: at the payment provider, or a credit note's credit", async () => {
    await open("/payments?show=refunds", viewer, { "GET /admin/payments/refunds": twoRefunds({ items: unoffered }) });
    expect(wrapper!.findAll(".card tbody tr").map((tr) => tr.get("td:last-child").text())).toEqual([
      "Given back at the payment provider",
      "A credit note's credit given back",
    ]);
  });

  // A PayPal payment has no card or last four, and read "By hand"; a bank account was named without its bank.
  it.each([
    ["its card", { method: "card", provider: "stripe", card: "visa", last4: "4242" }, "VISAVisa ••4242", ""],
    [
      "its bank account",
      { method: "bank_account", provider: "stripe", bank: "Ledyard Bank", last4: "3307" },
      "Ledyard Bank ••3307",
      "bank",
    ],
    ["PayPal", { method: "paypal", provider: "paypal" }, "PayPal", "paypal"],
  ])(
    "says a refund of a payment paid online went back to %s, as the payments list names it",
    async (_, way, said, icon) => {
      await open("/payments?show=refunds", viewer, {
        "GET /admin/payments/refunds": twoRefunds({ items: [refundOf({ reference: "", ...way })] }),
      });
      const cell = wrapper!.get(".card tbody tr").findAll("td")[3]!;
      expect(cell.text()).toBe(said);
      expect(cell.find(".bc-brand").exists()).toBe(true);
      expect(cell.find(".bc-brand .bi").exists() ? cell.get(".bc-brand .bi").classes() : []).toEqual(
        icon ? ["bi", `bi-${icon}`] : [],
      );
      expect(cell.find(".text-body-secondary").exists()).toBe(false);
    },
  );

  it("says the money a dispute lost took back went back for that", async () => {
    await open("/payments?show=refunds", viewer, {
      "GET /admin/payments/refunds": twoRefunds({
        items: [refundOf({ reason: "dispute_lost", note: "", refunded_by: "Stripe" })],
      }),
    });
    expect(wrapper!.get(".card tbody tr").findAll("td").at(-1)!.text()).toBe("Dispute lost");
  });

  it("says what went back this year in each currency, and nothing for a reason it has no words for", async () => {
    await open("/payments?show=refunds", biller, {
      "GET /admin/payments/refunds": twoRefunds({
        items: [refundOf({ reason: "lost" as ListedRefund["reason"], note: "" })],
        total: 1,
        this_year: [
          { currency: "USD", amount: 61500 },
          { currency: "CAD", amount: 4000 },
        ],
      }),
    });
    expect(wrapper!.get(".card-header h2").text()).toBe("$615.00 + CA$40.00 refunded this year");
    expect(wrapper!.get("tbody td:last-child").text()).toBe("");
  });

  it("says that nothing has been refunded yet, and nothing this year", async () => {
    await open("/payments?show=refunds", biller, {
      "GET /admin/payments/refunds": twoRefunds({ items: [], total: 0, this_year: [{ currency: "USD", amount: 0 }] }),
    });
    expect(wrapper!.get(".card-header h2").text()).toBe("$0.00 refunded this year");
    expect(wrapper!.get("tbody").text()).toBe("Nothing refunded yet. Money given back from a payment is listed here.");
    expect(wrapper!.find(".pagination").exists()).toBe(false);
  });

  it("goes to the refunds and back to All, keeping the filters, and reads the refunds each time their tab is shown", async () => {
    const router = await open("/payments?method=check", biller, { "GET /admin/payments/refunds": twoRefunds() });
    expect(asked(fetchMock)).toEqual(["GET /admin/payments?method=check&limit=50&offset=0"]);
    await tabs()[3]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ method: "check", show: "refunds" });
    expect(asked(fetchMock).at(-1)).toBe(`GET ${REFUNDS}`);
    expect(wrapper!.findAll("tbody tr")).toHaveLength(2);
    expect(tabs()[0]!.attributes("href")).toBe("/payments?method=check");
    await tabs()[0]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ method: "check" });
    expect(wrapper!.find(".bc-filters").exists()).toBe(true);
    expect(chosen(0)).toBe("check");
    const before = asked(fetchMock).length;
    await tabs()[3]!.trigger("click");
    await flushPromises();
    expect(asked(fetchMock).slice(before)).toEqual([`GET ${REFUNDS}`]);
  });

  it("pages through many refunds, and starts at the first page each time the tab is shown again", async () => {
    const router = await open("/payments?show=refunds", biller, {
      "GET /admin/payments/refunds": twoRefunds({ total: 120 }),
    });
    expect(foot().get("span").text()).toBe("50 of 120 refunds");
    await wrapper!.get('button[aria-label="Next page"]').trigger("click");
    await flushPromises();
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/payments/refunds?limit=50&offset=50");
    await router.push("/payments");
    await flushPromises();
    const before = asked(fetchMock).length;
    await router.push("/payments?show=refunds");
    await flushPromises();
    expect(asked(fetchMock).slice(before)).toEqual([`GET ${REFUNDS}`]);
  });

  it("says when the refunds could not be read", async () => {
    await open("/payments?show=refunds", biller, {
      "GET /admin/payments/refunds": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find(".card").exists()).toBe(false);
  });
});

const CLEARING = "/admin/payments?show=pending&limit=50&offset=0";
// clearingPage is the bank payments clearing as the tab is sent them: Osprey's, unless items says otherwise, counted
// with what they are for, as every page of payments is.
const clearingPage = (items = [listedClearing], more = {}) =>
  paymentPage(items, { clearing: [{ currency: "USD", amount: 65000 }], clearing_count: items.length, ...more });

describe("Payments' Clearing tab", () => {
  it("lists the bank payments clearing under how many there are and what they are for, as the drawing has it", async () => {
    const router = await open("/payments?show=pending", viewer, {
      "GET /admin/payments": paymentPage([listedCheck, listedClearing], {
        clearing: [{ currency: "USD", amount: 65000 }],
        clearing_count: 1,
      }),
      [`GET ${CLEARING}`]: clearingPage(),
    });
    expect(asked(fetchMock)).toEqual([`GET ${CLEARING}`, `GET ${LIST}`]);
    expect(wrapper!.get(".bc-head .bc-sub").text()).toBe("14 payments this year · $21,145.90 in the last 30 days");
    expect(tabs().map((a) => a.text())).toEqual(["All 2", "Failed 0", "Clearing 1", "Refunds 0"]);
    expect(tabs()[2]!.attributes("aria-current")).toBe("page");
    expect(tabs()[2]!.classes()).toContain("active");
    // The figures and the filters are about every payment, so the tab has neither.
    expect(wrapper!.find(".bc-kpi").exists()).toBe(false);
    expect(wrapper!.find(".bc-filters").exists()).toBe(false);
    const alert = wrapper!.get(".alert-info");
    expect(alert.attributes("role")).toBe("status");
    expect(alert.find(".bi-hourglass-split").exists()).toBe(true);
    expect(alert.get("b").text()).toBe("1 bank payment clearing, $650.00.");
    expect(alert.text()).toBe(
      "1 bank payment clearing, $650.00. A bank payment takes about four business days. Its invoice shows it as " +
        "clearing until the bank confirms; if the bank returns it, the invoice is due again and the customer is emailed.",
    );
    const rows = wrapper!.findAll(".card tbody tr");
    expect(rows).toHaveLength(1);
    expect(rows[0]!.findAll("td").at(-1)!.text()).toBe("PendingClears about Dec 10");
    // A row opens the payment.
    await rows[0]!.get("td:nth-child(5)").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/payments/PAY-2026-0412");
  });

  it("says how many are clearing in the plural, and what they are for in each currency it is clearing in", async () => {
    await open("/payments?show=pending", biller, {
      [`GET ${CLEARING}`]: clearingPage([listedClearing, { ...listedClearing, number: "PAY-2026-0413" }], {
        clearing: [
          { currency: "CAD", amount: 0 },
          { currency: "USD", amount: 130000 },
        ],
      }),
    });
    expect(wrapper!.get(".alert-info b").text()).toBe("2 bank payments clearing, $1,300.00.");
  });

  it("says that nothing is clearing, with no alert", async () => {
    await open("/payments?show=pending", biller, { [`GET ${CLEARING}`]: clearingPage([], { clearing_count: 0 }) });
    expect(wrapper!.find(".alert-info").exists()).toBe(false);
    expect(wrapper!.get("tbody").text()).toBe(
      "Nothing is clearing. A bank payment is listed here from the day it starts until its bank confirms it.",
    );
    expect(wrapper!.find(".pagination").exists()).toBe(false);
  });

  it("opens from the Clearing figure, which says what is clearing in each currency", async () => {
    const router = await open("/payments", biller, {
      "GET /admin/payments": paymentPage([listedCheck], {
        clearing: [
          { currency: "USD", amount: 65000 },
          { currency: "CAD", amount: 5000 },
        ],
        clearing_count: 2,
      }),
      [`GET ${CLEARING}`]: clearingPage(),
    });
    const tile = wrapper!.get("a.bc-kpi-link");
    expect(tile.get(".val").text()).toBe("$650.00");
    expect(tile.findAll(".sub").map((s) => s.text())).toEqual(["2 bank payments", "+ CA$50.00"]);
    expect(tabs()[2]!.text()).toBe("Clearing 2");
    await tile.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ show: "pending" });
    expect(asked(fetchMock).at(-1)).toBe(`GET ${CLEARING}`);
    expect(wrapper!.find(".bc-kpi").exists()).toBe(false);
  });

  it("pages through many, and starts at the first page each time the tab is shown again", async () => {
    const router = await open("/payments?show=pending", biller, {
      [`GET ${CLEARING}`]: clearingPage([listedClearing], { total: 120 }),
    });
    expect(foot().get("span").text()).toBe("50 of 120 bank payments clearing");
    await wrapper!.get('button[aria-label="Next page"]').trigger("click");
    await flushPromises();
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/payments?show=pending&limit=50&offset=50");
    await router.push("/payments");
    await flushPromises();
    const before = asked(fetchMock).length;
    await router.push("/payments?show=pending");
    await flushPromises();
    expect(asked(fetchMock).slice(before)).toEqual([`GET ${CLEARING}`]);
  });

  it("says when the payments clearing could not be read", async () => {
    await open("/payments?show=pending", biller, {
      [`GET ${CLEARING}`]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find(".card").exists()).toBe(false);
  });
});

const FAILED = "/admin/payments/tries?limit=50&offset=0";
// twoTries are Harbor & Pine Dental's two tries at INV-2026-0004 the bank declined, the latest first: Sam Ortiz tried the
// second now, yesterday, and autopay tries again on December 9.
const twoTries = (): FailedTry[] => [
  failedTry(2, 7, { next: "2026-12-09", by: "Sam Ortiz" }),
  failedTry(1, 2, {
    method: "bank_account",
    card: "",
    bank: "Ledyard Bank",
    last4: "3307",
    fee: 0,
    code: "",
    reason: "",
  }),
];
const failedPage = (items = twoTries(), more: Partial<FailedPage> = {}): FailedPage => ({
  items,
  total: items.length,
  limit: 50,
  offset: 0,
  ...more,
});

describe("Payments' Failed tab", () => {
  it("lists autopay's declined tries under the latest it is still retrying, as the drawing has it", async () => {
    const router = await open("/payments?show=failed", viewer, {
      "GET /admin/payments": paymentPage([listedCheck], { failed: 2 }),
      [`GET ${FAILED}`]: failedPage(),
    });
    expect(asked(fetchMock)).toEqual([`GET ${FAILED}`, `GET ${LIST}`]);
    expect(tabs().map((a) => a.text())).toEqual(["All 1", "Failed 2", "Clearing 0", "Refunds 0"]);
    expect(tabs()[1]!.attributes("aria-current")).toBe("page");
    expect(tabs()[1]!.classes()).toContain("active");
    // The figures and the filters are about every payment, so the tab has neither.
    expect(wrapper!.find(".bc-kpi").exists()).toBe(false);
    expect(wrapper!.find(".bc-filters").exists()).toBe(false);
    const alert = wrapper!.get("[data-test=failed-notice]");
    expect(alert.classes()).toEqual(expect.arrayContaining(["alert-danger", "bc-alert-acts"]));
    expect(alert.attributes("role")).toBe("status");
    expect(alert.find(".bi-exclamation-octagon-fill").exists()).toBe(true);
    expect(alert.get("b").text()).toBe("Autopay for Harbor & Pine Dental was declined twice.");
    expect(alert.get(".flex-grow-1").text()).toBe(
      "Autopay for Harbor & Pine Dental was declined twice. Visa ••4242, for INV-2026-0004. The next try is " +
        "December 9, 2026, the third of 4. A failed try moves no money.",
    );
    const invoice = alert.get(".bc-alert-act a");
    expect(invoice.text()).toBe("Open the invoice");
    expect(invoice.classes()).toEqual(expect.arrayContaining(["btn", "btn-outline-secondary", "btn-sm"]));
    expect(invoice.attributes("href")).toBe("/invoices/INV-2026-0004");
    expect(wrapper!.findAll("thead th").map((th) => th.text())).toEqual([
      "Payment",
      "Customer",
      "Date",
      "Method",
      "Amount",
      "Fee",
      "Status",
    ]);
    const cells = (row: number) =>
      wrapper!
        .findAll("tbody tr")
        [row]!.findAll("td")
        .map((td) => td.text());
    // Each try's number, with what it is, or on a phone whose it is; what it tried to charge toward the invoice,
    // the card fee on top, and what the bank said, with who tried it now.
    expect(cells(0)).toEqual([
      "ATT-2Autopay tryHarbor & Pine Dental",
      "HPHarbor & Pine Dental",
      "Dec 7",
      "VISAVisa ••4242",
      "$1,038.69",
      "$31.16",
      "FailedDeclined. Your card has insufficient funds. Tried now by Sam Ortiz.",
    ]);
    expect(cells(1)).toEqual([
      "ATT-1Autopay tryHarbor & Pine Dental",
      "HPHarbor & Pine Dental",
      "Dec 2",
      "Ledyard Bank ••3307",
      "$1,069.85",
      "—",
      "FailedDeclined",
    ]);
    expect(wrapper!.findAll("tbody .bc-badge").map((b) => b.attributes("data-tone"))).toEqual(["danger", "danger"]);
    expect(
      wrapper!.findAll("tbody td:nth-child(7) .bc-cell-sub").every((s) => s.classes().includes("text-danger")),
    ).toBe(true);
    // The number is the link to the try's page, and a row opens it.
    expect(wrapper!.findAll("tbody a").map((a) => a.attributes("href"))).toEqual([
      "/payments/tries/INV-2026-0004/2",
      "/payments/tries/INV-2026-0004/1",
    ]);
    await wrapper!.findAll("tbody tr")[1]!.get("td:nth-child(5)").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/payments/tries/INV-2026-0004/1");
  });

  it("has no alert while autopay is retrying none of them, nor on a later page", async () => {
    const router = await open("/payments?show=failed", biller, {
      [`GET ${FAILED}`]: failedPage([failedTry(4, 7), failedTry(3, 5)]),
    });
    expect(wrapper!.find("[data-test=failed-notice]").exists()).toBe(false);
    expect(wrapper!.findAll("tbody tr")).toHaveLength(2);
    await router.push("/payments");
    await flushPromises();
    answer(fetchMock, {
      "GET /admin/payments": both,
      [`GET ${FAILED}`]: failedPage(twoTries(), { total: 120 }),
      "GET /admin/payments/tries?limit=50&offset=50": failedPage(twoTries(), { total: 120, offset: 50 }),
    });
    await router.push("/payments?show=failed");
    await flushPromises();
    expect(wrapper!.find("[data-test=failed-notice]").exists()).toBe(true);
    expect(foot().get("span").text()).toBe("50 of 120 declined tries");
    await wrapper!.get('button[aria-label="Next page"]').trigger("click");
    await flushPromises();
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/payments/tries?limit=50&offset=50");
    expect(wrapper!.find("[data-test=failed-notice]").exists()).toBe(false);
  });

  it("says that autopay has had no try declined, with no alert", async () => {
    await open("/payments?show=failed", biller, { [`GET ${FAILED}`]: failedPage([]) });
    expect(wrapper!.find(".alert").exists()).toBe(false);
    expect(wrapper!.get("tbody").text()).toBe(
      "Autopay has had no try declined. A try the bank declines is listed here, with what the bank said.",
    );
    expect(wrapper!.find(".pagination").exists()).toBe(false);
  });

  it("says when autopay's tries could not be read", async () => {
    await open("/payments?show=failed", biller, {
      [`GET ${FAILED}`]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find(".card").exists()).toBe(false);
  });
});

describe("Payments' rows", () => {
  // The number in a row is the link to what the row opens, for the keyboard: a click on it is the link's own, so that
  // what it leads to is opened once, and in a tab of its own when that is asked.
  it.each<[string, string, Answers, number, string]>([
    [
      "money marked to give back",
      "refunds",
      { "GET /admin/payments/refunds": twoRefunds({ to_give_back: [toGiveBack()] }) },
      0,
      "/payments/PAY-2026-0415",
    ],
    ["a refund", "refunds", { "GET /admin/payments/refunds": twoRefunds() }, 1, "/payments/PAY-2026-0222"],
    [
      "a credit note's credit given back",
      "refunds",
      { "GET /admin/payments/refunds": twoRefunds({ items: [unoffered[1]!] }) },
      0,
      "/credit-notes/CN-2026-0006",
    ],
    ["a declined try", "failed", { [`GET ${FAILED}`]: failedPage() }, 0, "/payments/tries/INV-2026-0004/2"],
  ])("opens %s once from the number in its row", async (_, show, answers, row, to) => {
    const router = await open(`/payments?show=${show}`, viewer, answers);
    const push = vi.spyOn(router, "push");
    await wrapper!.findAll("tbody tr")[row]!.get("a").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe(to);
    expect(push).toHaveBeenCalledTimes(1);
  });
});

describe("Payments' export", () => {
  let saved: () => Saved | null;
  beforeEach(() => {
    saved = catchDownloads();
  });
  const exported = async (): Promise<string[]> => {
    await wrapper!.get(".bc-head .bc-acts button").trigger("click");
    await flushPromises();
    return saved()!.lines();
  };

  it("gives All's payments as the search and the filters have them, in the list's columns", async () => {
    const EXPORT = "GET /admin/payments?q=harbor&method=card&provider=stripe&when=any-time&limit=500&offset=0";
    await open("/payments?q=harbor&method=card&provider=stripe&when=any-time", viewer, {
      [EXPORT]: paymentPage([listedCheck, listedOnline, listedClearing, listedReturned], { limit: 500 }),
    });
    const lines = await exported();
    expect(asked(fetchMock).at(-1)).toBe(EXPORT);
    expect(saved()!.name).toBe("payments-2026-12-08.csv");
    expect(lines).toEqual([
      '\uFEFF"Payment","Receipt","Customer","Date","How it came","Method","Currency","Amount","Fee","Status",' +
        '"Clears about","Why it failed"',
      '"PAY-2026-0414","RCT-2026-0414","Kestrel Law","2026-12-06","Recorded by Sam Ortiz","Check 3134","USD",' +
        '"1156.25","0.00","Succeeded","",""',
      '"PAY-2026-0398","RCT-2026-0398","Harbor & Pine Dental","2026-12-01","Paid online","Visa ••4242","USD",' +
        '"950.00","28.50","Succeeded","",""',
      '"PAY-2026-0412","","Osprey Charter Services","2026-12-04","Paid online","Ledyard Bank ••3307","USD",' +
        '"650.00","0.00","Pending","2026-12-10",""',
      '"PAY-2026-0409","","Harbor & Pine Dental","2026-12-02","Paid online","Ledyard Bank ••3307","USD","1200.00",' +
        '"0.00","Failed","","The bank account has insufficient funds to cover this payment."',
      "",
    ]);
  });

  it("gives the payments clearing on Clearing, whatever All's filters", async () => {
    const EXPORT = "GET /admin/payments?show=pending&limit=500&offset=0";
    await open("/payments?show=pending&method=check", biller, {
      [`GET ${CLEARING}`]: clearingPage(),
      [EXPORT]: clearingPage([listedClearing], { limit: 500 }),
    });
    const lines = await exported();
    expect(asked(fetchMock).at(-1)).toBe(EXPORT);
    expect(saved()!.name).toBe("payments-clearing-2026-12-08.csv");
    expect(lines).toHaveLength(3);
    expect(lines[1]!.startsWith('"PAY-2026-0412","",')).toBe(true);
  });

  it("gives autopay's declined tries on Failed, each by its number at its invoice", async () => {
    const EXPORT = "GET /admin/payments/tries?limit=500&offset=0";
    await open("/payments?show=failed", viewer, {
      [`GET ${FAILED}`]: failedPage(),
      [EXPORT]: failedPage(twoTries(), { limit: 500 }),
    });
    const lines = await exported();
    expect(asked(fetchMock).at(-1)).toBe(EXPORT);
    expect(saved()!.name).toBe("payments-failed-2026-12-08.csv");
    expect(lines).toEqual([
      '\uFEFF"Try","Invoice","Customer","Date","Method","Currency","Amount","Fee","Status","Why"',
      '"ATT-2","INV-2026-0004","Harbor & Pine Dental","2026-12-07","Visa ••4242","USD","1038.69","31.16","Failed",' +
        '"Declined. Your card has insufficient funds. Tried now by Sam Ortiz."',
      '"ATT-1","INV-2026-0004","Harbor & Pine Dental","2026-12-02","Ledyard Bank ••3307","USD","1069.85","0.00",' +
        '"Failed","Declined"',
      "",
    ]);
  });

  it("gives every refund on Refunds, without the money still to give back", async () => {
    const EXPORT = "GET /admin/payments/refunds?limit=500&offset=0";
    const card = refundOf({
      payment: "PAY-2026-0398",
      credit_note: "CN-2026-0002",
      customer: { slug: "harbor-pine-dental", name: "Harbor & Pine Dental" },
      method: "card",
      reference: "",
      provider: "stripe",
      card: "visa",
      last4: "4242",
      amount: 9500,
      reason: "billed_by_mistake",
      note: "",
      refunded_on: "2026-12-03",
    });
    const bank = refundOf({
      payment: "PAY-2026-0401",
      customer: { slug: "harbor-pine-dental", name: "Harbor & Pine Dental" },
      method: "bank_account",
      reference: "",
      provider: "stripe",
      bank: "Ledyard Bank",
      last4: "3307",
      amount: 12000,
      reason: "customer_asked",
      note: "",
      refunded_on: "2026-12-02",
    });
    const payPal = refundOf({
      payment: "PAY-2026-0400",
      customer: kestrelRef,
      method: "paypal",
      reference: "",
      provider: "paypal",
      amount: 6000,
      reason: "customer_asked",
      note: "",
      refunded_on: "2026-12-01",
    });
    await open("/payments?show=refunds", viewer, {
      "GET /admin/payments/refunds": twoRefunds({ to_give_back: [toGiveBack()] }),
      [EXPORT]: twoRefunds({ items: [card, bank, payPal, ...twoRefunds().items], total: 5, limit: 500 }),
    });
    const lines = await exported();
    expect(asked(fetchMock).at(-1)).toBe(EXPORT);
    expect(saved()!.name).toBe("refunds-2026-12-08.csv");
    expect(lines).toEqual([
      '\uFEFF"Refund of","Customer","Date","To","Currency","Amount","Why","By"',
      '"CN-2026-0002","Harbor & Pine Dental","2026-12-03","Visa ••4242","USD","95.00","Billed by mistake","Sam Ortiz"',
      '"PAY-2026-0401","Harbor & Pine Dental","2026-12-02","Ledyard Bank ••3307","USD","120.00","Customer asked",' +
        '"Sam Ortiz"',
      '"PAY-2026-0400","Kestrel Law","2026-12-01","PayPal","USD","60.00","Customer asked","Sam Ortiz"',
      '"PAY-2026-0414","Kestrel Law","2026-11-27","By hand","USD","210.00","Customer asked","Lee Chen"',
      '"PAY-2026-0222","Pinecrest Montessori","2026-07-18","By hand","USD","405.00",' +
        '"Booking widget dropped from the project","Sam Ortiz"',
      "",
    ]);
  });

  it("says why money went back that the refund window never offers, as an export's refunds.csv does", async () => {
    const EXPORT = "GET /admin/payments/refunds?limit=500&offset=0";
    await open("/payments?show=refunds", viewer, {
      "GET /admin/payments/refunds": twoRefunds(),
      [EXPORT]: twoRefunds({ items: unoffered, limit: 500 }),
    });
    expect(await exported()).toEqual([
      '\uFEFF"Refund of","Customer","Date","To","Currency","Amount","Why","By"',
      '"PAY-2026-0301","Willow Creek Vineyard","2026-12-03","Mastercard ••8812","USD","500.00",' +
        '"Given back at the payment provider","Stripe"',
      '"CN-2026-0006","Pinecrest Montessori","2026-07-18","By hand","USD","405.00","A credit note\'s credit given back",' +
        '"Sam Ortiz"',
      "",
    ]);
  });

  it("says when the tab could not be read for it, and gives nothing", async () => {
    await open("/payments", biller, {
      "GET /admin/payments?limit=500&offset=0": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    await wrapper!.get(".bc-head .bc-acts button").trigger("click");
    await flushPromises();
    expect(saved()).toBeNull();
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
  });
});
