// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { dana, fresh, late, owing, paid } from "@/__tests__/portal";
import PortalAccountCard from "@/components/PortalAccountCard.vue";
import StepsChart from "@/components/StepsChart.vue";
import type { AutopayGlance, Billing, PortalOverview } from "@/stores/portalAccount";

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
    // Close under the balance and its wave, as drawn.
    expect(pay.classes()).toEqual(expect.arrayContaining(["btn-primary", "w-100", "mt-2"]));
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

// Harbor's autopay, on with the Visa on the day each invoice is issued, Fjord Works charging a 3% card fee; and its
// subscriptions: Website care, billing on the 1st, and Old plan, which has ended.
const visa = { method: "card", brand: "visa", bank: "", last4: "4242" };
const on: AutopayGlance = {
  status: "on",
  method: visa,
  charge_on: "issued",
  card_fee: { percent: 3, fixed: 0 },
  paypal_fee: { percent: 3.5, fixed: 0 },
};
const care: Billing["subscriptions"][number] = {
  id: 7,
  name: "Website care",
  status: "active",
  charge_itself: true,
  currency: "USD",
  amount: 95000,
  every_count: 1,
  every_unit: "months",
  next: { on: "2027-01-01", due_on: "2027-01-16", total: 95000 },
};
const old: Billing["subscriptions"][number] = {
  ...care,
  id: 3,
  name: "Old plan",
  status: "ended",
  charge_itself: false,
  next: null,
};
const billing: Billing = { subscriptions: [care, old], today: "2026-12-13" };

describe("autopay on the account card", () => {
  async function glance(autopay: AutopayGlance | null, b: Billing | null = billing, manage = true) {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: "/", component: { template: "<p>page</p>" } },
        { path: "/subscriptions", name: "portal-subscriptions", component: { template: "<p>list</p>" } },
        { path: "/subscriptions/:id", name: "portal-subscription", component: { template: "<p>one</p>" } },
      ],
    });
    await router.push("/");
    return mount(PortalAccountCard, {
      props: { customer: dana.customer, overview: owing, autopay, billing: b, manage },
      global: { plugins: [router] },
    });
  }
  const said = (w: Awaited<ReturnType<typeof glance>>) =>
    w.find('[data-test="account-autopay"]').exists()
      ? w
          .get('[data-test="account-autopay"]')
          .findAll("div")
          .map((d) => d.text())
      : null;

  it("says it is on, with what it charges, and the next charge with the card fee", async () => {
    const w = await glance(on);
    expect(said(w)).toEqual(["Autopay on · Visa ••4242", "Next charge $978.50 on Jan 1, 2027, with the 3% card fee"]);
    expect(w.find('[data-test="account-autopay"] .bi-check-circle-fill.text-success').exists()).toBe(true);
    expect(w.find('[data-test="account-autopay"] hr').exists()).toBe(true);
  });

  it("charges the soonest, on its due date when autopay charges then, with no fee for a bank account", async () => {
    const bank = { method: "bank_account", brand: "", bank: "Ledyard Bank", last4: "3307" };
    const soon = { ...care, id: 9, next: { on: "2026-12-20", due_on: "2027-01-04", total: 30000 } };
    const paused: Billing["subscriptions"][number] = {
      ...care,
      id: 11,
      status: "paused",
      next: { on: "2026-12-15", due_on: "2026-12-30", total: 10000 },
    };
    const w = await glance(
      { ...on, method: bank, charge_on: "due" },
      { subscriptions: [care, soon, paused], today: "2026-12-13" },
    );
    expect(said(w)).toEqual(["Autopay on · Ledyard Bank ••3307", "Next charge $300.00 on Jan 4, 2027"]);
    // With no fee, or nothing to come, it says only what it would charge.
    expect(said(await glance({ ...on, card_fee: { percent: 0, fixed: 0 } }))).toEqual([
      "Autopay on · Visa ••4242",
      "Next charge $950.00 on Jan 1, 2027",
    ]);
    expect(said(await glance(on, { subscriptions: [old], today: "2026-12-13" }))).toEqual(["Autopay on · Visa ••4242"]);
  });

  it("says the first listed of two charged on the same day", async () => {
    const same = { ...care, id: 9, next: { on: "2027-01-01", due_on: "2027-01-16", total: 30000 } };
    expect(said(await glance(on, { subscriptions: [care, same], today: "2026-12-13" }))![1]).toContain("$978.50");
    expect(said(await glance(on, { subscriptions: [same, care], today: "2026-12-13" }))![1]).toContain("$309.00");
  });

  it("names a PayPal account autopay charges as PayPal, with PayPal's fee, as drawn", async () => {
    const pal = { method: "paypal", brand: "", bank: "", last4: "" };
    expect(said(await glance({ ...on, method: pal }))).toEqual([
      "Autopay on · PayPal",
      "Next charge $983.25 on Jan 1, 2027, with the 3.5% PayPal fee",
    ]);
    expect(said(await glance({ ...on, method: pal, paypal_fee: { percent: 0, fixed: 0 } }))).toEqual([
      "Autopay on · PayPal",
      "Next charge $950.00 on Jan 1, 2027",
    ]);
  });

  it("leaves out a subscription staff took off autopay, whose invoices are emailed to pay", async () => {
    const sooner = {
      ...care,
      id: 9,
      charge_itself: false,
      next: { on: "2026-12-20", due_on: "2027-01-04", total: 30000 },
    };
    expect(said(await glance(on, { subscriptions: [sooner, care], today: "2026-12-13" }))).toEqual([
      "Autopay on · Visa ••4242",
      "Next charge $978.50 on Jan 1, 2027, with the 3% card fee",
    ]);
  });

  it("says it is off, leading to the subscription to turn it on, or to Subscriptions for several", async () => {
    let w = await glance({ ...on, status: "off", method: null });
    expect(said(w)).toEqual(["Autopay off", "Turn it on to pay your subscription automatically."]);
    expect(w.get('[data-test="account-autopay"] a').attributes("href")).toBe("/subscriptions/7");
    expect(w.find('[data-test="account-autopay"] .bi-dash-circle').exists()).toBe(true);
    w = await glance({ ...on, status: "off", method: null }, { subscriptions: [care, { ...care, id: 9 }], today: "x" });
    expect(said(w)).toEqual(["Autopay off", "Turn it on to pay your subscriptions automatically."]);
    expect(w.get('[data-test="account-autopay"] a').attributes("href")).toBe("/subscriptions");
  });

  it("only says where it stands to a person whose role does not manage autopay, as a bookkeeper's does not", async () => {
    expect(said(await glance({ ...on, status: "off", method: null }, billing, false))).toEqual(["Autopay off"]);
    const w = await glance({ ...on, status: "paused", method: null }, billing, false);
    expect(said(w)).toEqual(["Autopay paused"]);
    expect(w.find('[data-test="account-autopay"] a').exists()).toBe(false);
  });

  it("says it waits for a method, with the way to choose one", async () => {
    const w = await glance({ ...on, status: "paused", method: null });
    expect(said(w)).toEqual(["Autopay paused", "Choose a card or bank account for it to pay your subscription again."]);
    expect(w.get('[data-test="account-autopay"] a').text()).toBe("Choose a card or bank account");
    // While autopay may charge a PayPal account, which may be the one taken off in PayPal's own settings, it says so.
    const pal = await glance({ ...on, status: "paused", method: null, kinds: ["card", "paypal", "bank_account"] });
    expect(said(pal)).toEqual([
      "Autopay paused",
      "Choose a card, bank account or PayPal account for it to pay your subscription again.",
    ]);
    // While autopay is kept from the one it charged, another like it would not do, so none is named.
    const kept = await glance({ ...on, status: "paused", method: null, left_out: "bank_account" });
    expect(said(kept)).toEqual(["Autopay paused", "Choose another method for it to pay your subscription again."]);
    expect(kept.get('[data-test="account-autopay"] a').text()).toBe("Choose another method");
    expect(w.find('[data-test="account-autopay"] .bi-exclamation-triangle-fill.text-warning').exists()).toBe(true);
  });

  it("says there are no more charges once each subscription it would charge is cancelled, by the day the last ends", async () => {
    const ending = { ...care, next: null, cancelled: { ends_on: "2026-12-31" } };
    expect(said(await glance(on, { subscriptions: [ending, old], today: "2026-12-13" }))).toEqual([
      "Autopay on · Visa ••4242",
      "No more charges: it ends Dec 31",
    ]);
    const later = { ...ending, id: 9, cancelled: { ends_on: "2027-01-14" } };
    expect(said(await glance(on, { subscriptions: [later, ending], today: "2026-12-13" }))).toEqual([
      "Autopay on · Visa ••4242",
      "No more charges: the last ends Jan 14, 2027",
    ]);
    // One still to charge comes first; and with autopay off, a cancelled one is not one to turn it on for.
    expect(said(await glance(on, { subscriptions: [ending, care], today: "2026-12-13" }))).toEqual([
      "Autopay on · Visa ••4242",
      "Next charge $978.50 on Jan 1, 2027, with the 3% card fee",
    ]);
    expect(
      said(await glance({ ...on, status: "off", method: null }, { subscriptions: [ending], today: "2026-12-13" })),
    ).toBeNull();
  });

  it("says the charge still to come for an invoice sent, a cancelled one's too, in place of no more charges", async () => {
    // A cancelled one's last invoice stays owed, and autopay charges it on Dec 16, its due date.
    const ending = {
      ...care,
      next: null,
      cancelled: { ends_on: "2026-12-31" },
      pending: { amount: 95000, on: "2026-12-16" },
    };
    expect(said(await glance(on, { subscriptions: [ending, old], today: "2026-12-13" }))).toEqual([
      "Autopay on · Visa ••4242",
      "Next charge $978.50 on Dec 16, with the 3% card fee",
    ]);
    // Sooner than the next run's, one being tried again is the next charge; later, it waits its turn.
    const retrying = { ...care, pending: { amount: 30000, on: "2026-12-15" } };
    expect(said(await glance(on, { subscriptions: [retrying], today: "2026-12-13" }))).toEqual([
      "Autopay on · Visa ••4242",
      "Next charge $309.00 on Dec 15, with the 3% card fee",
    ]);
    const later = { ...care, pending: { amount: 30000, on: "2027-01-05" } };
    expect(said(await glance(on, { subscriptions: [later], today: "2026-12-13" }))).toEqual([
      "Autopay on · Visa ••4242",
      "Next charge $978.50 on Jan 1, 2027, with the 3% card fee",
    ]);
    // One staff took off autopay has its invoices emailed to pay instead.
    expect(
      said(await glance(on, { subscriptions: [{ ...ending, charge_itself: false }, old], today: "2026-12-13" })),
    ).toEqual(["Autopay on · Visa ••4242"]);
  });

  it("says nothing of autopay while it is off with nothing to pay, or until the server has said", async () => {
    expect(said(await glance({ ...on, status: "off", method: null }, { subscriptions: [old], today: "x" }))).toBeNull();
    expect(said(await glance(null))).toBeNull();
    expect(said(await glance(on, null))).toBeNull();
  });
});
