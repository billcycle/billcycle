// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { dana, fresh, late, owing, paid } from "@/__tests__/portal";
import PortalAccountCard from "@/components/PortalAccountCard.vue";
import StepsChart from "@/components/StepsChart.vue";
import type { PortalOverview } from "@/stores/portalAccount";

beforeEach(() => vi.setSystemTime(new Date(2026, 11, 6, 9, 2)));
afterEach(() => vi.useRealTimers());

const card = (overview: PortalOverview | null) =>
  mount(PortalAccountCard, { props: { customer: dana.customer, overview } });

describe("the account card", () => {
  it("names the customer and since when they have been billed, and keeps the figure's room until it is known", () => {
    const w = card(null);
    expect(w.get(".bc-org").text()).toBe("HP");
    expect(w.text()).toContain("Harbor & Pine Dental");
    expect(w.text()).toContain("Account since Apr 2023");
    expect(w.text()).toContain("Balance due");
    expect(w.get(".bc-figure").classes()).toContain("placeholder-glow");
    expect(w.findComponent(StepsChart).exists()).toBe(false);
  });

  it("says what is owed, how many invoices that is and when the next is due, over the year drawn small", () => {
    const w = card(owing);
    expect(w.get(".bc-figure").text()).toBe("$4,294.80");
    expect(w.text()).toContain("2 invoices · next due Dec 18");
    const wave = w.getComponent(StepsChart);
    expect(wave.props()).toMatchObject({ history: owing.history, currency: "USD", bare: true, height: 34 });
    expect(wave.props("label")).toBe("Your balance over the last year");
  });

  it("says how many are late and since when, rather than a next due day gone by", () => {
    expect(card(late).text()).toContain("2 invoices · 2 overdue since Nov 14");
    const one = { ...late, open: late.open.slice(0, 1), overdue: 1 };
    expect(card(one).text()).toContain("1 invoice · 1 overdue since Nov 14");
  });

  it("thanks a customer who owes nothing, in their own currency", () => {
    const w = card({ ...paid, currency: "CAD" });
    expect(w.get(".bc-figure").text()).toBe("CA$0.00");
    expect(w.text()).toContain("Nothing to pay. Thank you.");
    expect(w.findComponent(StepsChart).exists()).toBe(true);
  });

  it("draws no year for a customer who has not been sent an invoice", () => {
    expect(card(fresh).findComponent(StepsChart).exists()).toBe(false);
  });

  it("adds what is owed in other currencies after the figure", () => {
    const w = card({
      ...owing,
      owed: [
        { currency: "USD", total: 429480 },
        { currency: "CAD", total: 65000 },
        { currency: "EUR", total: 80000 },
      ],
    });
    expect(w.get(".bc-figure").text()).toBe("$4,294.80");
    expect(w.text()).toContain("plus CA$650.00 and €800.00");
    expect(card(owing).text()).not.toContain("plus");
  });

  it("offers Pay now, opening the Pay page, once what is owed can be paid online", async () => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: "/", component: { template: "<p>page</p>" } },
        { path: "/pay", name: "portal-pay", component: { template: "<p>pay</p>" } },
      ],
    });
    await router.push("/");
    const w = mount(PortalAccountCard, {
      props: { customer: dana.customer, overview: owing, payable: true },
      global: { plugins: [router] },
    });
    const pay = w.get("a.btn");
    expect(pay.text()).toBe("Pay now");
    expect(pay.attributes("href")).toBe("/pay");
    expect(pay.classes()).toEqual(expect.arrayContaining(["btn-primary", "w-100"]));
    // Until then, and while the figure is still being asked for, there is none.
    expect(card(owing).find("a").exists()).toBe(false);
    expect(
      mount(PortalAccountCard, {
        props: { customer: dana.customer, overview: null, payable: true },
        global: { plugins: [router] },
      })
        .find("a")
        .exists(),
    ).toBe(false);
  });
});
