// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { dana } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import AutopayCard from "@/features/portal-autopay/components/AutopayCard.vue";
import { autopayOff, autopayOn } from "@/features/portal-autopay/__tests__/autopay";
import { care, hosting, old, paid, today } from "@/features/portal-subscriptions/__tests__/subscriptions";
import type { SubscriptionInvoice, SubscriptionPage } from "@/features/portal-subscriptions/api";
import PortalSubscriptionView from "@/features/portal-subscriptions/PortalSubscriptionView.vue";
import { useBusinessStore } from "@/stores/business";
import { usePortalSessionStore } from "@/stores/portalSession";
import { useTitleStore } from "@/stores/title";

const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.setSystemTime(new Date(2026, 11, 13, 9));
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const Page = { template: "<p>page</p>" };

// Website care's latest invoices: November's and October's paid, by card and by credit, September's by check, and
// December's still due, part paid.
const december: SubscriptionInvoice = {
  ...paid("INV-2026-0412", "2026-12-01", "", null),
  due_on: "2026-12-16",
  standing: "due",
  balance: 45000,
};
const invoices: SubscriptionInvoice[] = [
  december,
  paid("INV-2026-0398", "2026-11-01", "2026-11-05", {
    method: "card",
    reference: "",
    card: "visa",
    bank: "",
    last4: "4242",
    credit: false,
  }),
  paid("INV-2026-0371", "2026-10-01", "2026-10-02", {
    method: "check",
    reference: "",
    card: "",
    bank: "",
    last4: "",
    credit: true,
  }),
  paid("INV-2026-0344", "2026-09-01", "2026-09-14", {
    method: "check",
    reference: "2901",
    card: "",
    bank: "",
    last4: "",
    credit: false,
  }),
];
const carePage: SubscriptionPage = { ...care, invoices, this_year: 12, today };

async function open(answers: Answers, at = "/subscriptions/7"): Promise<Router> {
  useBusinessStore().facts = { name: "Fjord Works", email: "billing@fjord.example", phone: "", version: "1.0.0" };
  usePortalSessionStore().me = dana;
  answer(fetchMock, { "GET /portal/autopay": autopayOff, ...answers });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/subscriptions", name: "portal-subscriptions", component: Page },
      { path: "/subscriptions/:id", name: "portal-subscription", component: PortalSubscriptionView },
      { path: "/invoices", name: "portal-invoices", component: Page },
      { path: "/invoices/:number", name: "portal-invoice", component: Page },
      { path: "/payment-methods", name: "portal-methods", component: Page },
      { path: "/:pathMatch(.*)*", name: "not-found", component: { template: "<p>Page not found</p>" } },
    ],
  });
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] } });
  await flushPromises();
  return router;
}

// rows are the Invoices card's rows, each cell's own words then the line under them.
const rows = () =>
  wrapper!.findAll("tbody tr").map((tr) =>
    tr.findAll("td").map((td) => {
      const subs = td.findAll(".bc-cell-sub").map((s) => s.text());
      const own = subs.reduce((text, sub) => text.replace(sub, ""), td.text()).trim();
      return [own, ...subs];
    }),
  );

const lines = (card: ReturnType<VueWrapper["get"]>) =>
  card.findAll(".bc-row-line").map((l) => l.findAll(":scope > span").map((s) => s.text()));

describe("a subscription in the portal", () => {
  it("shows what it bills and how often, its next invoice line by line, and the invoices it sent", async () => {
    await open({ "GET /portal/subscriptions/7": carePage });
    const w = wrapper!;
    expect(asked(fetchMock)).toEqual(["GET /portal/subscriptions/7", "GET /portal/autopay"]);
    expect(useTitleStore().own).toBe("Website care");
    const back = w.get(".mb-2 a");
    expect(back.text()).toBe("Subscriptions");
    expect(back.attributes("href")).toBe("/subscriptions");
    expect(w.get("h1").text()).toBe("Website careActive");
    expect(w.get(".bc-head .bc-sub").text()).toBe("$950.00 every month, on the 1st · since March 1, 2024");

    const next = w.get('[data-test="next"]');
    expect(next.get(".card-header h2").text()).toBe("Next invoice");
    expect(next.get(".bc-label").text()).toBe("January 1, 2027, in 3 weeks");
    expect(next.get(".bc-figure-plain").text()).toBe("$950.00");
    expect(lines(next)).toEqual([["Website care, January 2027", "$950.00"]]);

    const list = w.get('[data-test="invoices"]');
    expect(list.get(".card-header h2").text()).toBe("Invoices");
    expect(list.get(".card-header .bc-sub").text()).toBe("The last 4 of 12 this year");
    const all = list.get(".bc-acts a");
    expect(all.text()).toBe("All invoices");
    expect(all.attributes("href")).toBe("/invoices");
    expect(list.findAll("thead th").map((th) => th.text())).toEqual(["Invoice", "Month", "Paid", "Amount"]);
    expect(rows()).toEqual([
      [["INV-2026-0412"], ["December 2026"], ["Part paid"], ["$950.00"]],
      [["INV-2026-0398"], ["November 2026"], ["Nov 5", "Visa ••4242"], ["$950.00"]],
      [["INV-2026-0371"], ["October 2026"], ["Oct 2", "Account credit"], ["$950.00"]],
      [["INV-2026-0344"], ["September 2026"], ["Sep 14", "Check 2901"], ["$950.00"]],
    ]);
    expect(list.get("tbody a").attributes("href")).toBe("/invoices/INV-2026-0412");
  });

  it("has the customer's autopay beside the next invoice, and says what it will charge for it", async () => {
    await open({ "GET /portal/subscriptions/7": carePage, "GET /portal/autopay": autopayOn });
    const w = wrapper!;
    expect(w.get('[data-test="autopay"] .card-header h2').text()).toBe("Autopay");
    expect(w.get('[data-test="charges"]').text()).toBe(
      "Autopay will charge $978.50 to Visa ••4242 the day it is issued, with the 3% card fee.",
    );
  });

  it("says what autopay will charge on the due date, and no fee for a bank account", async () => {
    const bank = { ...autopayOn.method!, method: "bank_account" as const, brand: "", bank: "Ledyard Bank" };
    await open({
      "GET /portal/subscriptions/7": carePage,
      "GET /portal/autopay": { ...autopayOn, method: bank, charge_on: "due" },
    });
    expect(wrapper!.get('[data-test="charges"]').text()).toBe(
      "Autopay will charge $950.00 to Ledyard Bank ••4242 on Jan 16, 2027, its due date.",
    );
  });

  it("says nothing of a charge for a subscription staff took off autopay", async () => {
    await open({
      "GET /portal/subscriptions/7": { ...carePage, charge_itself: false },
      "GET /portal/autopay": autopayOn,
    });
    expect(wrapper!.find('[data-test="charges"]').exists()).toBe(false);
    expect(wrapper!.get('[data-test="autopay"]').text()).toContain("Autopay is off for this subscription");
  });

  it("says nothing of autopay's charge while it is off, and leaves its card out once ended with it off", async () => {
    await open({ "GET /portal/subscriptions/7": carePage });
    expect(wrapper!.find('[data-test="charges"]').exists()).toBe(false);
    expect(wrapper!.get('[data-test="autopay"]').text()).toContain("Autopay is off");
    wrapper!.unmount();
    await open({ "GET /portal/subscriptions/7": { ...carePage, status: "ended", next: null } });
    expect(wrapper!.find('[data-test="autopay"]').exists()).toBe(false);
  });

  it("shows autopay as a change to it answered, reads the page again, and has the account card read it", async () => {
    // Turning autopay on sets the subscription to charge itself, which the page learns by reading it again: until then
    // it is a subscription autopay leaves alone.
    let on = false;
    await open({
      "GET /portal/subscriptions/7": () => json({ ...carePage, charge_itself: on }),
      "GET /portal/autopay": () => json(on ? autopayOn : autopayOff),
      "GET /portal/subscriptions": { subscriptions: [], today },
    });
    on = true;
    wrapper!.getComponent(AutopayCard).vm.$emit("changed", autopayOn);
    await flushPromises();
    expect(wrapper!.get('[data-test="autopay"]').text()).toContain("Autopay is on");
    expect(wrapper!.get('[data-test="autopay"]').text()).not.toContain("off for this subscription");
    expect(wrapper!.find('[data-test="charges"]').exists()).toBe(true);
    expect(asked(fetchMock).slice(-4).sort()).toEqual([
      "GET /portal/autopay",
      "GET /portal/autopay",
      "GET /portal/subscriptions",
      "GET /portal/subscriptions/7",
    ]);
  });

  it("keeps the change and the subscription it has when reading the page again fails", async () => {
    let reads = 0;
    await open({
      "GET /portal/subscriptions/7": () => (reads++ === 0 ? json(carePage) : json({ error: "internal" }, 500)),
      "GET /portal/subscriptions": { subscriptions: [], today },
    });
    wrapper!.getComponent(AutopayCard).vm.$emit("changed", autopayOn);
    await flushPromises();
    expect(wrapper!.find(".alert-danger").exists()).toBe(false);
    expect(wrapper!.get('[data-test="autopay"]').text()).toContain("Autopay is on");
    expect(wrapper!.find('[data-test="charges"]').exists()).toBe(true);
  });

  it("opens an invoice from anywhere on its row", async () => {
    const router = await open({ "GET /portal/subscriptions/7": carePage });
    await wrapper!.findAll("tbody tr")[1]!.find("td:nth-child(2)").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices/INV-2026-0398");
  });

  it("says a part paid invoice is part paid, and one due or late where it stands", async () => {
    const overdue = { ...december, standing: "overdue" as const, balance: 95000 };
    await open({
      "GET /portal/subscriptions/7": { ...carePage, invoices: [{ ...december, balance: 95000 }, overdue] },
    });
    expect(rows().map((r) => r[2])).toEqual([["Due"], ["Overdue"]]);
  });

  it("says how many it sent this year when it lists them all, and nothing before the first this year", async () => {
    await open({ "GET /portal/subscriptions/7": { ...carePage, this_year: 4 } });
    expect(wrapper!.get('[data-test="invoices"] .card-header .bc-sub').text()).toBe("4 this year");
    wrapper!.unmount();
    await open({ "GET /portal/subscriptions/7": { ...carePage, this_year: 0 } });
    expect(wrapper!.find('[data-test="invoices"] .card-header .bc-sub').exists()).toBe(false);
  });

  it("shows the first invoice of one yet to start, with its tax, and when it comes", async () => {
    await open(
      { "GET /portal/subscriptions/9": { ...hosting, invoices: [], this_year: 0, today } },
      "/subscriptions/9",
    );
    const w = wrapper!;
    expect(w.get(".bc-head .bc-sub").text()).toBe("$300.00 every quarter, on the 15th · starts January 15, 2027");
    const next = w.get('[data-test="next"]');
    expect(next.get(".card-header h2").text()).toBe("First invoice");
    expect(next.get(".bc-label").text()).toBe("January 15, 2027, in 5 weeks");
    expect(next.get(".bc-figure-plain").text()).toBe("$318.00");
    expect(lines(next)).toEqual([
      ["Hosting, January to March", "$320.00"],
      ["Loyalty discount", "-$20.00"],
      ["Vermont sales tax 6%", "$18.00"],
    ]);
    const list = w.get('[data-test="invoices"]');
    expect(list.find("table").exists()).toBe(false);
    expect(list.find(".bc-acts").exists()).toBe(false);
    expect(list.get(".bc-empty-title").text()).toBe("No invoices yet");
    expect(list.get(".bc-empty p").text()).toBe(
      "The first comes on January 15, 2027, then every quarter, on the 15th.",
    );
  });

  it("says one that has ended has no more invoices, and names the last", async () => {
    await open(
      { "GET /portal/subscriptions/3": { ...old, invoices: [invoices[1]!], this_year: 0, today } },
      "/subscriptions/3",
    );
    const next = wrapper!.get('[data-test="next"]');
    expect(next.find(".bc-figure-plain").exists()).toBe(false);
    expect(next.get(".h3").text()).toBe("No more invoices");
    expect(next.get("p").text()).toBe("INV-2026-0398, for November 2026, was the last.");
  });

  it("says one whose runs wait has no invoice to come for now", async () => {
    await open({ "GET /portal/subscriptions/7": { ...carePage, next: null } });
    const next = wrapper!.get('[data-test="next"]');
    expect(next.get(".h3").text()).toBe("None for now");
    expect(next.find("p").exists()).toBe(false);
  });

  it("is the not-found page, at the address asked for, for a subscription that is not theirs", async () => {
    const router = await open(
      {
        "GET /portal/subscriptions/8": () => json({ error: "There is no such subscription.", code: "not_found" }, 404),
      },
      "/subscriptions/8",
    );
    expect(router.currentRoute.value.name).toBe("not-found");
    expect(router.currentRoute.value.fullPath).toBe("/subscriptions/8");
    expect(wrapper!.text()).toBe("Page not found");
  });

  it("is the not-found page for an address with no number in it, without asking", async () => {
    const router = await open({}, "/subscriptions/care");
    expect(asked(fetchMock)).toEqual([]);
    expect(router.currentRoute.value.name).toBe("not-found");
    expect(router.currentRoute.value.fullPath).toBe("/subscriptions/care");
  });

  it("says what went wrong when it cannot be read, and tries again", async () => {
    await open({
      "GET /portal/subscriptions/7": () => json({ error: "The server could not answer.", code: "internal" }, 500),
    });
    const w = wrapper!;
    expect(w.get(".alert-danger").text()).toContain("The server could not answer.");
    expect(w.find("h1").exists()).toBe(false);
    answer(fetchMock, { "GET /portal/subscriptions/7": carePage, "GET /portal/autopay": autopayOff });
    await w.get(".alert-danger button").trigger("click");
    await flushPromises();
    expect(w.find(".alert-danger").exists()).toBe(false);
    expect(w.get("h1").text()).toBe("Website careActive");
  });
});
