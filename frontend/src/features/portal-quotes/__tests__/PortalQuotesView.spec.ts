// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { dana, nora } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import type { PortalQuote, PortalQuotes } from "@/features/portal-quotes/api";
import PortalQuotesView from "@/features/portal-quotes/PortalQuotesView.vue";
import { firstStart, useBusinessStore } from "@/stores/business";
import { usePortalQuotesStore } from "@/stores/portalQuotes";
import { usePortalSessionStore } from "@/stores/portalSession";

const fetchMock = vi.fn<typeof fetch>();
// The days are said as this year's, which leaves the year out, on the drawing's day, December 8, 2026.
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

// Harbor & Pine Dental's quotes, as the drawing lists them: one waiting, and three earlier, approved, declined and
// expired.
const waiting: PortalQuote = {
  number: "QUO-2026-0090",
  status: "pending",
  title: "Second office: network, phones and website",
  sent_on: "2026-11-30",
  valid_until: "2026-12-30",
  currency: "USD",
  total: 913_895,
  monthly_total: 39_000,
  deposit_percent: 0,
  deposit: 0,
};
const earlier: PortalQuote[] = [
  {
    number: "QUO-2026-0074",
    status: "approved",
    title: "New website",
    sent_on: "2026-09-23",
    valid_until: "2026-10-23",
    currency: "USD",
    total: 594_000,
    monthly_total: 0,
    deposit_percent: 0,
    deposit: 0,
  },
  {
    number: "QUO-2026-0008",
    status: "declined",
    title: "Online store",
    sent_on: "2026-01-30",
    valid_until: "2026-03-01",
    currency: "USD",
    total: 360_000,
    monthly_total: 15_000,
    deposit_percent: 0,
    deposit: 0,
  },
  {
    number: "QUO-2026-0002",
    status: "expired",
    title: "Online store",
    sent_on: "2026-01-08",
    valid_until: "2026-01-29",
    currency: "USD",
    total: 360_000,
    monthly_total: 15_000,
    deposit_percent: 0,
    deposit: 0,
  },
];
// Those who can approve them are the drawing's: Dana Whitlock, the account owner, and Dr. Nora Fields.
const drawn: PortalQuotes = {
  waiting: [waiting],
  earlier,
  today: "2026-12-08",
  approvers: ["Dana Whitlock", "Dr. Nora Fields"],
};

async function open(answers: Answers): Promise<Router> {
  useBusinessStore().facts = {
    name: "Fjord Works",
    email: "billing@fjord.example",
    phone: "",
    version: "1.0.0",
    site: "billing.fjord.example",
    time_zone: "",
    brand: null,
    portal: firstStart,
    notice: "",
    can_pay: false,
  };
  answer(fetchMock, answers);
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/quotes", name: "portal-quotes", component: PortalQuotesView },
      { path: "/quotes/:number", name: "portal-quote", component: { template: "<p>quote</p>" } },
      { path: "/people", name: "portal-people", component: { template: "<p>people</p>" } },
    ],
  });
  await router.push("/quotes");
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] } });
  await flushPromises();
  return router;
}

const rows = (w: VueWrapper) => w.findAll("tbody tr").map((tr) => tr.findAll("td").map((td) => td.text()));

describe("the portal's quotes", () => {
  it("shows the quote waiting as drawn, and the earlier ones, and counts those waiting in the nav", async () => {
    usePortalSessionStore().me = dana;
    await open({ "GET /portal/quotes": drawn });
    const w = wrapper!;
    expect(asked(fetchMock)).toEqual(["GET /portal/quotes"]);
    expect(w.get("h1").text()).toBe("Quotes");
    expect(w.get(".bc-head .bc-sub").text()).toBe("Approve or decline the quotes Fjord Works sends you.");
    expect(w.get(".card-footer").text()).toBe(
      "Dana Whitlock and Dr. Nora Fields can approve quotes for Harbor & Pine Dental. Change who",
    );
    expect(w.get(".card-footer i").classes()).toEqual(["bi", "bi-people", "me-1"]);
    expect(w.get(".card-footer a").text()).toBe("Change who");
    expect(w.get(".card-footer a").attributes("href")).toBe("/people");
    expect(w.findAll(".card-header h2").map((h) => h.text())).toEqual(["Waiting for you 1", "Earlier quotes"]);
    expect(w.get(".card-header h2 .badge").classes()).toEqual(["badge", "rounded-pill", "text-bg-primary", "ms-1"]);
    expect(w.get(".card-header .bc-sub").text()).toBe("Kept here with their PDFs, whatever was decided.");
    expect(usePortalQuotesStore().count).toBe(1);

    const item = w.get("[data-test=waiting]");
    expect(item.get(".bc-org").classes()).toContain("d-none");
    expect(item.get(".fw-semibold").text()).toBe("Second office: network, phones and website");
    expect(item.get(".small").text()).toBe("QUO-2026-0090 · sent Nov 30 · valid until December 30, 2026, in 3 weeks");
    expect(
      item.findAll(".d-flex.gap-4 > div").map((d) => [d.get(".bc-label").text(), d.get(".bc-money").text()]),
    ).toEqual([
      ["One-time", "$9,138.95"],
      ["Then every month", "$390.00"],
    ]);
    const [review, pdf] = item.findAll(".btn");
    expect(review!.text()).toBe("Review and approve QUO-2026-0090");
    expect(review!.attributes("href")).toBe("/quotes/QUO-2026-0090");
    expect(review!.classes()).toContain("btn-primary");
    expect(pdf!.text()).toBe("PDF QUO-2026-0090");
    expect(pdf!.attributes("href")).toBe("/api/v1/portal/quotes/QUO-2026-0090/pdf?download=1");

    expect(w.findAll("thead th").map((th) => th.text())).toEqual(["Quote", "For", "Sent", "One-time", "Status"]);
    expect(rows(w)).toEqual([
      ["QUO-2026-0074", "New website", "Sep 23, 2026", "$5,940.00", "Approved"],
      ["QUO-2026-0008", "Online store then $150.00 a month", "Jan 30, 2026", "$3,600.00", "Declined"],
      ["QUO-2026-0002", "Online store then $150.00 a month", "Jan 8, 2026", "$3,600.00", "Expired"],
    ]);
    expect(w.findAll("tbody .bc-badge").map((b) => b.attributes("data-status"))).toEqual([
      "approved",
      "declined",
      undefined,
    ]);
    // On a phone, what each was for and when it was sent are left out.
    expect(w.findAll("thead th").map((th) => th.classes().includes("d-none"))).toEqual([
      false,
      true,
      true,
      false,
      false,
    ]);
  });

  it("rules off each quote waiting after the first, leaving out what is not monthly and naming one untitled by its number", async () => {
    const second: PortalQuote = { ...waiting, number: "QUO-2026-0091", title: "", monthly_total: 0 };
    await open({ "GET /portal/quotes": { ...drawn, waiting: [waiting, second], earlier: [] } });
    const items = wrapper!.findAll("[data-test=waiting]");
    expect(items.map((i) => i.classes().includes("border-top"))).toEqual([false, true]);
    expect(items[1]!.get(".fw-semibold").text()).toBe("QUO-2026-0091");
    expect(items[1]!.findAll(".bc-label").map((l) => l.text())).toEqual(["One-time"]);
    expect(wrapper!.get(".card-header h2").text()).toBe("Waiting for you 2");
    expect(usePortalQuotesStore().count).toBe(2);
  });

  it("leaves out a one-time figure that is nothing, as it does a monthly one", async () => {
    const monthly: PortalQuote = { ...waiting, number: "QUO-2026-0092", total: 0 };
    const nothing: PortalQuote = { ...waiting, number: "QUO-2026-0093", total: 0, monthly_total: 0 };
    await open({ "GET /portal/quotes": { ...drawn, waiting: [monthly, nothing], earlier: [] } });
    const items = wrapper!.findAll("[data-test=waiting]");
    expect(items[0]!.findAll(".bc-label").map((l) => l.text())).toEqual(["Then every month"]);
    expect(items[1]!.find(".d-flex.gap-4").exists()).toBe(false);
  });

  it("says the deposit approving a quote invoices beside what it comes to", async () => {
    await open({
      "GET /portal/quotes": { ...drawn, waiting: [{ ...waiting, deposit_percent: 25, deposit: 228_474 }] },
    });
    expect(
      wrapper!
        .get("[data-test=waiting]")
        .findAll(".d-flex.gap-4 > div")
        .map((d) => [d.get(".bc-label").text(), d.get(".bc-money").text()]),
    ).toEqual([
      ["One-time", "$9,138.95"],
      ["Then every month", "$390.00"],
      ["Deposit on approval, 25%", "$2,284.74"],
    ]);
  });

  it("names everybody who can approve them, without Change who for somebody who does not manage the account", async () => {
    usePortalSessionStore().me = nora;
    await open({
      "GET /portal/quotes": { ...drawn, approvers: ["Dana Whitlock", "Dr. Nora Fields", "ap@harborpine.example"] },
    });
    const foot = wrapper!.get(".card-footer");
    expect(foot.text()).toBe(
      "Dana Whitlock, Dr. Nora Fields and ap@harborpine.example can approve quotes for Harbor & Pine Dental.",
    );
    expect(foot.find("a").exists()).toBe(false);
  });

  it("names nobody while nobody can approve them", async () => {
    usePortalSessionStore().me = dana;
    await open({ "GET /portal/quotes": { ...drawn, approvers: [] } });
    expect(wrapper!.find(".card-footer").exists()).toBe(false);
  });

  it("says when nothing waits, and leaves Earlier quotes out while there are none", async () => {
    usePortalQuotesStore().count = 1;
    await open({ "GET /portal/quotes": { waiting: [], earlier: [], today: "2026-12-08" } });
    const w = wrapper!;
    expect(w.findAll(".card-header h2").map((h) => h.text())).toEqual(["Waiting for you"]);
    expect(w.get(".card p").text()).toBe("No quotes waiting for you.");
    expect(w.find("table").exists()).toBe(false);
    expect(usePortalQuotesStore().count).toBe(0);
  });

  it("opens an earlier quote from anywhere on its row, and leaves a click on its link to the link", async () => {
    const router = await open({ "GET /portal/quotes": drawn });
    await wrapper!.findAll("tbody tr")[1]!.findAll("td")[3]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/quotes/QUO-2026-0008");
    await router.push("/quotes");
    await flushPromises();
    const push = vi.spyOn(router, "push");
    await wrapper!.get("tbody a").trigger("click");
    expect(push).toHaveBeenCalledTimes(1);
    expect(wrapper!.get("tbody a").attributes("href")).toBe("/quotes/QUO-2026-0074");
  });

  it("leaves the sub out until the business is known", async () => {
    await open({ "GET /portal/quotes": drawn });
    useBusinessStore().facts = null;
    await flushPromises();
    expect(wrapper!.find(".bc-head .bc-sub").exists()).toBe(false);
  });

  it("says whose quotes they are plainly while the business has no name", async () => {
    await open({ "GET /portal/quotes": drawn });
    useBusinessStore().facts!.name = "";
    await flushPromises();
    expect(wrapper!.get(".bc-head .bc-sub").text()).toBe("Approve or decline the quotes sent to you.");
  });

  it("says when the quotes cannot be read, and reads them again on asking", async () => {
    await open({ "GET /portal/quotes": () => json({ error: "internal error", code: "internal_error" }, 500) });
    const w = wrapper!;
    expect(w.get(".alert-danger").text()).toContain("Something went wrong on the server. Try again in a moment.");
    expect(w.find(".card").exists()).toBe(false);
    answer(fetchMock, { "GET /portal/quotes": drawn });
    await w.get(".alert-danger button").trigger("click");
    await flushPromises();
    expect(w.find(".alert-danger").exists()).toBe(false);
    expect(w.findAll("[data-test=waiting]")).toHaveLength(1);
  });
});
