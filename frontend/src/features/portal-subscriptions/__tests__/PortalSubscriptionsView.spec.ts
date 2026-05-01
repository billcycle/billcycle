// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { dana } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import { autopayOff, autopayOn } from "@/features/portal-autopay/__tests__/autopay";
import { care, hosting, old, support, today } from "@/features/portal-subscriptions/__tests__/subscriptions";
import type { PortalSubscription } from "@/features/portal-subscriptions/api";
import PortalSubscriptionsView from "@/features/portal-subscriptions/PortalSubscriptionsView.vue";
import { useBusinessStore } from "@/stores/business";
import { usePortalSessionStore } from "@/stores/portalSession";

const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const Page = { template: "<p>page</p>" };

// open shows Subscriptions for Dana, with subs, the server answering as answers say, from a business called business.
async function open(subs: PortalSubscription[], answers: Answers = {}, business = "Fjord Works"): Promise<VueWrapper> {
  useBusinessStore().facts = { name: business, email: "billing@fjord.example", phone: "", version: "1.0.0" };
  usePortalSessionStore().me = dana;
  answer(fetchMock, {
    "GET /portal/subscriptions": { subscriptions: subs, today },
    "GET /portal/autopay": autopayOff,
    ...answers,
  });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/subscriptions", name: "portal-subscriptions", component: PortalSubscriptionsView },
      { path: "/subscriptions/:id", name: "portal-subscription", component: Page },
    ],
  });
  await router.push("/subscriptions");
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] } });
  await flushPromises();
  return wrapper;
}

// card is what a subscription's card says: its name, its badge, the line under them, where Manage goes and what a
// screen reader hears of it, and each column's label and lines.
const card = (c: ReturnType<VueWrapper["get"]>) => ({
  name: c.get("h2").text(),
  badge: c.get(".bc-badge").text(),
  line: c.get("h2").element.parentElement!.nextElementSibling!.textContent,
  manage: [c.get("a.btn").attributes("href"), c.get("a.btn").text()],
  next: c
    .get('[data-test="next"]')
    .findAll("div")
    .map((d) => d.text()),
  autopay: c.findAll('[data-test="autopay"] > div').map((d) => d.text()),
  paid: c
    .get('[data-test="paid"]')
    .findAll("div")
    .map((d) => d.text()),
});

describe("the portal's subscriptions", () => {
  it("says one the customer cancelled has no more invoices, by the day it ends, and nothing for autopay to pay", async () => {
    const ending: PortalSubscription = {
      ...care,
      next: null,
      cancel_ends: null,
      cancelled: { at: "2026-12-13T13:40:00Z", ends_on: "2026-12-31" },
      forgone: care.next,
    };
    const w = await open([ending], { "GET /portal/autopay": autopayOn });
    const c = card(w.get('[data-test="subscription"]'));
    expect([c.badge, c.line, c.next, c.autopay]).toEqual([
      "Cancelled",
      "$950.00 every month, on the 1st · since March 1, 2024 · ends December 31, 2026",
      ["Next invoice", "No more invoices", "Ends December 31, 2026"],
      [],
    ]);
    expect(w.get('[data-test="subscription"] .bc-badge').attributes("data-tone")).toBe("warn");
  });

  it("shows each with what it bills and how often, its next invoice and what it paid this year", async () => {
    const w = await open([care, support], { "GET /portal/autopay": autopayOn });
    expect(asked(fetchMock)).toEqual(["GET /portal/subscriptions", "GET /portal/autopay"]);
    expect(w.get("h1").text()).toBe("Subscriptions");
    expect(w.get(".bc-head .bc-sub").text()).toBe("What Fjord Works bills you for every month");
    const cards = w.findAll('[data-test="subscription"]');
    expect(cards.map(card)).toEqual([
      {
        name: "Website care",
        badge: "Active",
        line: "$950.00 every month, on the 1st · since March 1, 2024",
        manage: ["/subscriptions/7", "Manage Website care"],
        next: ["Next invoice", "January 1, 2027", "$950.00, in 3 weeks"],
        autopay: ["Autopay", "On", "Visa ••4242"],
        paid: ["Paid this year", "$10,450.00", "11 invoices"],
      },
      {
        name: "Support hours",
        badge: "Paused",
        line: "$100.00 every month, on the 1st · since September 1, 2025 · ends June 30, 2027",
        manage: ["/subscriptions/11", "Manage Support hours"],
        next: ["Next invoice", "February 1, 2027", "$100.00, in 7 weeks"],
        autopay: ["Autopay", "On", "Visa ••4242"],
        paid: ["Paid this year", "$100.00", "1 invoice"],
      },
    ]);
    // Manage names the subscription for a screen reader alone.
    expect(cards[0]!.get("a.btn .visually-hidden").text()).toBe("Website care");
    expect(cards[0]!.find(".bc-org .bi-arrow-repeat").exists()).toBe(true);
    expect(cards[0]!.find('[data-test="autopay"] .bi-check-circle-fill.text-success').exists()).toBe(true);
  });

  it("says autopay is off, or paused for want of a method, and leaves it out of one that has ended", async () => {
    let w = await open([care, old]);
    const autopay = () => w.findAll('[data-test="subscription"]').map((c) => card(c).autopay);
    expect(autopay()).toEqual([["Autopay", "Off", "Each invoice waits for you"], []]);
    w.unmount();
    w = await open([care], { "GET /portal/autopay": { ...autopayOn, status: "paused", method: null } });
    expect(autopay()).toEqual([["Autopay", "Paused", "Its card or bank account is gone"]]);
    expect(w.find('[data-test="autopay"] .bi-exclamation-triangle-fill.text-warning').exists()).toBe(true);
  });

  it("says autopay is off for a subscription staff took off it, while it pays the others", async () => {
    const w = await open([care, { ...care, id: 8, name: "Hosting", charge_itself: false }], {
      "GET /portal/autopay": autopayOn,
    });
    expect(w.findAll('[data-test="subscription"]').map((c) => card(c).autopay)).toEqual([
      ["Autopay", "On", "Visa ••4242"],
      ["Autopay", "Off", "Each invoice waits for you"],
    ]);
  });

  it("says a subscription yet to start has its first invoice to come, tax in, and when it starts", async () => {
    const w = await open([hosting]);
    expect(w.get(".bc-head .bc-sub").text()).toBe("What Fjord Works bills you for on a schedule");
    expect(card(w.get('[data-test="subscription"]'))).toMatchObject({
      badge: "Scheduled",
      line: "$300.00 every quarter, on the 15th · starts January 15, 2027",
      next: ["First invoice", "January 15, 2027", "$318.00, in 5 weeks"],
      paid: ["Paid this year", "$0.00", "0 invoices"],
    });
  });

  it("says one that has ended has no more invoices, and when it started", async () => {
    const w = await open([old]);
    expect(card(w.get('[data-test="subscription"]'))).toMatchObject({
      badge: "Ended",
      line: "$50.00 every month, on the 1st · started June 1, 2023",
      next: ["Next invoice", "No more invoices"],
    });
  });

  it("says one whose runs wait has no invoice to come for now", async () => {
    const w = await open([{ ...care, next: null }]);
    expect(card(w.get('[data-test="subscription"]')).next).toEqual(["Next invoice", "None for now"]);
  });

  it("names nobody when the business has no name yet", async () => {
    const w = await open([care], {}, "");
    expect(w.get(".bc-head .bc-sub").text()).toBe("What you are billed for every month");
    wrapper!.unmount();
    wrapper = await open([hosting], {}, "");
    expect(wrapper.get(".bc-head .bc-sub").text()).toBe("What you are billed for on a schedule");
  });

  it("says when the customer has none, and that they show here", async () => {
    const w = await open([]);
    expect(w.find('[data-test="subscription"]').exists()).toBe(false);
    expect(w.get(".bc-empty-title").text()).toBe("No subscriptions");
    expect(w.get(".bc-empty p").text()).toBe("When Fjord Works bills you on a schedule, it shows here.");
    wrapper!.unmount();
    wrapper = await open([], {}, "");
    expect(wrapper.get(".bc-empty p").text()).toBe("When you are billed on a schedule, it shows here.");
  });

  it("says what went wrong when they cannot be read, and tries again", async () => {
    const w = await open([], {
      "GET /portal/subscriptions": () => json({ error: "The server could not answer.", code: "internal" }, 500),
    });
    expect(w.get(".alert-danger").text()).toContain("The server could not answer.");
    expect(w.find(".bc-head .bc-sub").exists()).toBe(false);
    answer(fetchMock, {
      "GET /portal/subscriptions": { subscriptions: [care], today },
      "GET /portal/autopay": autopayOff,
    });
    await w.get(".alert-danger button").trigger("click");
    await flushPromises();
    expect(w.find(".alert-danger").exists()).toBe(false);
    expect(w.findAll('[data-test="subscription"]')).toHaveLength(1);
  });
});
