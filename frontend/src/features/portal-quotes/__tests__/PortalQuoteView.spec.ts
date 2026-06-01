// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import type { OpenedQuote } from "@/features/links/api";
import PortalQuoteView from "@/features/portal-quotes/PortalQuoteView.vue";
import { sentQuote } from "@/features/quotes/__tests__/quotes";
import QuoteSheet from "@/features/quotes/components/QuoteSheet.vue";
import { useTitleStore } from "@/stores/title";

const fetchMock = vi.fn<typeof fetch>();
// The days are said as this year's, which leaves the year out, on the day the quote's today is.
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

const QUOTE = "/portal/quotes/QUO-2026-0090";

// opened is Harbor & Pine Dental's quote as the portal shows it on December 8.
function opened(more: Partial<OpenedQuote> = {}): OpenedQuote {
  const q = sentQuote();
  return {
    number: q.number,
    status: "pending",
    today: q.today,
    title: q.title,
    issued_on: q.issued_on,
    valid_until: q.valid_until,
    currency: q.currency,
    note: q.note,
    lines: q.lines,
    taxes: q.taxes,
    subtotal: q.subtotal,
    tax_total: q.tax_total,
    total: q.total,
    monthly_total: q.monthly_total,
    deposit_percent: q.deposit_percent,
    deposit: q.deposit,
    sent_on: q.sent_on,
    sent_as: q.sent_as!,
    version: 1,
    one_time_as: q.one_time_as,
    monthly_as: q.monthly_as,
    subscription: null,
    terms: "Approving this quote accepts the work and the prices above.",
    signer: "Dana Whitlock",
    billed_in: "USD",
    decision: null,
    started: [],
    ...more,
  };
}

async function open(answers: Answers, at = "/quotes/QUO-2026-0090"): Promise<Router> {
  answer(fetchMock, answers);
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/quotes", name: "portal-quotes", component: { template: "<p>quotes</p>" } },
      { path: "/quotes/:number", name: "portal-quote", component: PortalQuoteView },
      { path: "/:pathMatch(.*)*", name: "not-found", component: { template: "<p>Page not found</p>" } },
    ],
  });
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] } });
  await flushPromises();
  return router;
}

// box is the box across the top as it reads, a part to a line.
const box = (w: VueWrapper) => w.findAll(".card-body .row > div").map((col) => col.text());

describe("a quote in the portal", () => {
  it("shows a quote waiting as drawn: what it comes to, until when it is valid, its PDF and the quote", async () => {
    await open({ [`GET ${QUOTE}`]: opened() });
    const w = wrapper!;
    expect(asked(fetchMock)).toEqual([`GET ${QUOTE}`]);
    const back = w.get("a.link-secondary");
    expect(back.text()).toBe("Quotes");
    expect(back.attributes("href")).toBe("/quotes");
    expect(w.get("h1").text()).toBe("QUO-2026-0090Pending");
    expect(w.get("h1 .bc-badge").attributes("data-status")).toBe("pending");
    expect(w.get(".bc-head .bc-sub").text()).toBe("Second office: network, phones and website · sent Nov 30, 2026");
    expect(useTitleStore().own).toBe("Quote QUO-2026-0090");

    expect(w.get(".bc-label").text()).toBe("One-time total");
    expect(w.get(".bc-figure-plain").text()).toBe("$9,138.95");
    expect(w.get(".card-body .col-md-4 p").text()).toBe("then $390.00 a month");
    expect(w.findAll(".bc-row-line span").map((s) => s.text())).toEqual(["Valid until", "Dec 30 · in 3 weeks"]);
    const buttons = w.findAll(".card-body .btn");
    expect(buttons.map((b) => b.text())).toEqual(["Download PDF"]);
    expect(buttons[0]!.attributes("href")).toBe("/api/v1/portal/quotes/QUO-2026-0090/pdf?download=1");
    expect(w.findAll(".card-body .row > div").map((c) => c.classes().filter((k) => k.startsWith("order")))).toEqual([
      [],
      ["order-2", "order-md-1"],
      ["order-1", "order-md-2"],
    ]);

    const sheet = w.getComponent(QuoteSheet);
    expect(sheet.props("quote")).toMatchObject({ number: "QUO-2026-0090", total: 913_895 });
    expect(sheet.props("business")).toMatchObject({ name: "Fjord Works" });
    expect(sheet.props("showRates")).toBe(false);
  });

  it("says when nothing is monthly, and names an untitled quote's sending alone", async () => {
    await open({ [`GET ${QUOTE}`]: opened({ monthly_total: 0, title: "" }) });
    expect(wrapper!.get(".card-body .col-md-4 p").text()).toBe("Nothing monthly");
    expect(wrapper!.get(".bc-head .bc-sub").text()).toBe("Sent Nov 30, 2026");
  });

  it("says a quote ran out as its link does, with Ask for a new quote", async () => {
    await open({ [`GET ${QUOTE}`]: opened({ status: "expired", today: "2027-01-20" }) });
    const w = wrapper!;
    expect(w.get("h1").text()).toBe("QUO-2026-0090Expired");
    expect(w.get("h1 .bc-badge").attributes("data-status")).toBeUndefined();
    expect(box(w)).toEqual([
      "Expired$9,138.95It was valid until December 30, 2026, 3 weeks ago.",
      "Prices and plans may have changed since it was written, so it can no longer be approved. Ask for a fresh one, and Fjord Works will send it.",
      "Ask for a new quoteDownload PDF",
    ]);
    expect(w.get(".card-body .col-md-4 p").classes()).toEqual(expect.arrayContaining(["text-danger", "fw-semibold"]));
    expect(w.get(".card-body .btn-primary").attributes("href")).toBe(
      "mailto:billing@fjordworks.example?subject=A%20new%20quote%20in%20place%20of%20QUO-2026-0090",
    );
    expect(w.find(".bc-row-line").exists()).toBe(false);
  });

  it("leaves Ask for a new quote out when the business has no address to ask", async () => {
    const q = opened({ status: "expired", today: "2027-01-20" });
    q.sent_as = { ...q.sent_as, business: { ...q.sent_as.business, email: "" } };
    await open({ [`GET ${QUOTE}`]: q });
    expect(wrapper!.findAll(".card-body .btn").map((b) => b.text())).toEqual(["Download PDF"]);
  });

  it("leaves until when out for a quote that was answered", async () => {
    await open({ [`GET ${QUOTE}`]: opened({ status: "approved" }) });
    expect(wrapper!.find(".bc-row-line").exists()).toBe(false);
    expect(wrapper!.get(".bc-label").text()).toBe("One-time total");
  });

  it("reads the quote again when the address names another", async () => {
    const router = await open({
      [`GET ${QUOTE}`]: opened(),
      "GET /portal/quotes/QUO-2026-0091": opened({ number: "QUO-2026-0091" }),
    });
    await router.push("/quotes/QUO-2026-0091");
    await flushPromises();
    expect(wrapper!.get("h1").text()).toBe("QUO-2026-0091Pending");
  });

  it("is the not-found page for a number that is not one of the customer's quotes", async () => {
    const router = await open({
      [`GET ${QUOTE}`]: () => json({ error: "There is no quote QUO-2026-0090.", code: "not_found" }, 404),
    });
    expect(router.currentRoute.value.name).toBe("not-found");
    expect(router.currentRoute.value.fullPath).toBe("/quotes/QUO-2026-0090");
    expect(wrapper!.text()).toBe("Page not found");
  });

  it("says why a quote cannot be shown", async () => {
    await open({ [`GET ${QUOTE}`]: () => json({ error: "internal error", code: "internal_error" }, 500) });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find("h1").exists()).toBe(false);
  });
});
