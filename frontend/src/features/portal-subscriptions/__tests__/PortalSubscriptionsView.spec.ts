// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { dana, jamie } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import { autopayOff, autopayOn, visa } from "@/features/portal-autopay/__tests__/autopay";
import type { Autopay } from "@/features/portal-autopay/api";
import type { SavedMethod } from "@/features/portal-pay/api";
import { care, hosting, old, support, today } from "@/features/portal-subscriptions/__tests__/subscriptions";
import type { PortalSubscription } from "@/features/portal-subscriptions/api";
import PortalSubscriptionsView from "@/features/portal-subscriptions/PortalSubscriptionsView.vue";
import { firstStart, useBusinessStore } from "@/stores/business";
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
  useBusinessStore().facts = {
    name: business,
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
      { path: "/payment-methods", name: "portal-methods", component: Page },
      { path: "/quotes/:number", name: "portal-quote", component: Page },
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
        paid: ["Paid this year", "$10,450.00", "11 invoices, all by autopay"],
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

  it("says under a subscription what each quote waiting on them would add to it, and opens the quote", async () => {
    const waiting = { ...care, waiting: [{ number: "QUO-2026-0090", monthly: 39_000 }] };
    const w = await open([waiting, support], { "GET /portal/autopay": autopayOn });
    const alerts = w.findAll('[data-test="waiting"]');
    expect(alerts.map((a) => a.text())).toEqual([
      "If you approve QUO-2026-0090, $390.00 a month is added when the new work starts, making this $1,340.00 a month.Review the quote",
    ]);
    // It follows the card of the subscription it would add to.
    expect(alerts[0]!.element.previousElementSibling).toBe(w.findAll('[data-test="subscription"]')[0]!.element);
    expect(alerts[0]!.get("b").text()).toBe("QUO-2026-0090");
    expect(alerts[0]!.get("a").attributes("href")).toBe("/quotes/QUO-2026-0090");

    // Not for a person whose role does not answer quotes.
    usePortalSessionStore().me = jamie;
    await flushPromises();
    expect(w.find('[data-test="waiting"]').exists()).toBe(false);
  });

  it("says how many of the invoices paid this year autopay paid: all, some, or none", async () => {
    const w = await open(
      [
        care,
        { ...care, id: 8, name: "Hosting", paid: { count: 4, total: 120000, autopay: 3 } },
        { ...care, id: 9, name: "Support hours", paid: { count: 1, total: 10000, autopay: 1 } },
        { ...care, id: 10, name: "Backups", paid: { count: 2, total: 2000, autopay: 0 } },
      ],
      { "GET /portal/autopay": autopayOn },
    );
    expect(w.findAll('[data-test="subscription"]').map((c) => card(c).paid[2])).toEqual([
      "11 invoices, all by autopay",
      "4 invoices, 3 by autopay",
      "1 invoice, by autopay",
      "2 invoices",
    ]);
  });

  it("says autopay is off, or paused for want of a method and why, and leaves it out of one that has ended", async () => {
    let w = await open([care, old]);
    const autopay = () => w.findAll('[data-test="subscription"]').map((c) => card(c).autopay);
    expect(autopay()).toEqual([["Autopay", "Off", "Each invoice waits for you"], []]);
    w.unmount();
    w = await open([care], { "GET /portal/autopay": { ...autopayOn, status: "paused", method: null } });
    expect(autopay()).toEqual([["Autopay", "Paused", "Its card or bank account is gone"]]);
    expect(w.find('[data-test="autopay"] .bi-exclamation-triangle-fill.text-warning').exists()).toBe(true);
    w.unmount();
    // A decline pauses it too, naming the invoice.
    w = await open([care], {
      "GET /portal/autopay": { ...autopayOn, status: "paused", method: null, gave_up: "INV-2026-0434" },
    });
    expect(autopay()).toEqual([["Autopay", "Paused", "The last try at INV-2026-0434 was declined"]]);
    // So does the business once it keeps autopay from the method, and a currency the method can't pay.
    for (const [by, why] of [
      ["bank_account", "It no longer charges bank accounts"],
      ["paypal", "It no longer charges PayPal accounts"],
      ["currency", "Its method can't pay in your currency"],
    ]) {
      w.unmount();
      w = await open([care], {
        "GET /portal/autopay": { ...autopayOn, status: "paused", method: null, left_out: by },
      });
      expect(autopay()).toEqual([["Autopay", "Paused", why]]);
    }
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

  it("names nobody when the business has no name yet, or until it is known", async () => {
    const w = await open([care], {}, "");
    expect(w.get(".bc-head .bc-sub").text()).toBe("What you are billed for every month");
    useBusinessStore().facts = null;
    await flushPromises();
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

  describe("How autopay works", () => {
    // how is what each of its lines says; icons the icon beside each.
    const how = (w: VueWrapper) => w.findAll('[data-test="how-autopay"] li').map((li) => li.text());
    const icons = (w: VueWrapper) =>
      w.findAll('[data-test="how-autopay"] li > .bi').map((i) => i.classes().find((c) => c.startsWith("bi-")));
    const drawn = [
      "Each month's invoice is emailed on the 1st, and autopay pays it with Visa ••4242 that day, or on its due date if you choose. You get an email three days before each charge.",
      "If a charge fails, it is tried again 3, 7 and 14 days later, and you are emailed each time.",
      "A card adds the 3% card fee, $28.50 a month here. A bank account has none. Add a bank account",
      "Turn autopay off at any time. Each invoice then waits for you to pay it.",
    ];

    it("says, as drawn, when autopay charges, the email before, the retries, the card fee and turning it off", async () => {
      const w = await open([care, old], { "GET /portal/autopay": autopayOn });
      expect(w.get('[data-test="how-autopay"] h2').text()).toBe("How autopay works");
      expect(how(w)).toEqual(drawn);
      expect(w.get('[data-test="how-fee"] a').attributes("href")).toBe("/payment-methods?add=bank");
      // A person whose role does not keep the payment methods is told the same, without the way there.
      usePortalSessionStore().me = jamie;
      await flushPromises();
      expect(how(w)[2]).toBe("A card adds the 3% card fee, $28.50 a month here. A bank account has none.");
      expect(w.find('[data-test="how-fee"] a').exists()).toBe(false);
      usePortalSessionStore().me = dana;
      await flushPromises();
      expect(icons(w)).toEqual(["bi-envelope", "bi-arrow-repeat", "bi-credit-card", "bi-toggle-off"]);
      expect(w.get('[data-test="how-fee"] a').attributes("href")).toBe("/payment-methods?add=bank");
      // It comes after the subscriptions.
      const page = w.get('[data-test="how-autopay"]').element;
      expect(page.previousElementSibling?.getAttribute("data-test")).toBe("subscription");
    });

    it("says the day autopay charges as the customer chose it, or as the business fixes it for everyone", async () => {
      const w = await open([care], { "GET /portal/autopay": { ...autopayOn, charge_on: "due" } });
      expect(how(w)[0]).toBe(
        "Each month's invoice is emailed on the 1st, and autopay pays it with Visa ••4242 on its due date, 15 days later, or the day it is issued if you choose. You get an email three days before each charge.",
      );
      w.unmount();
      wrapper = await open([care], { "GET /portal/autopay": { ...autopayOn, fixed: true } });
      expect(how(wrapper)[0]).toBe(
        "Each month's invoice is emailed on the 1st, and autopay pays it with Visa ••4242 that day. You get an email three days before each charge.",
      );
    });

    it("says each invoice, and the fee's terms alone, for more than one subscription, or one billed otherwise", async () => {
      const w = await open([care, hosting], { "GET /portal/autopay": { ...autopayOn, charge_on: "due" } });
      expect(how(w)[0]).toBe(
        "Each invoice is emailed the day it is issued, and autopay pays it with Visa ••4242 on its due date, or the day it is issued if you choose. You get an email three days before each charge.",
      );
      expect(how(w)[2]).toBe("A card adds the 3% card fee. A bank account has none. Add a bank account");
      w.unmount();
      wrapper = await open([hosting], { "GET /portal/autopay": autopayOn });
      expect(how(wrapper)[0]).toBe(
        "Each invoice is emailed the day it is issued, and autopay pays it with Visa ••4242 that day, or on its due date if you choose. You get an email three days before each charge.",
      );
      expect(how(wrapper)[2]).toBe(
        "A card adds the 3% card fee, $9.54 a quarter here. A bank account has none. Add a bank account",
      );
      wrapper.unmount();
      // With its runs waiting, the one subscription has no invoice to put a fee on, nor terms to count.
      wrapper = await open([{ ...care, next: null }], { "GET /portal/autopay": { ...autopayOn, charge_on: "due" } });
      expect(how(wrapper)[0]).toContain("autopay pays it with Visa ••4242 on its due date, or the day it is issued");
      expect(how(wrapper)[2]).toBe("A card adds the 3% card fee. A bank account has none. Add a bank account");
    });

    it("says how long before each charge the email goes, and nothing of one while none goes", async () => {
      const first = async (email_before: number) => {
        wrapper?.unmount();
        wrapper = await open([care], { "GET /portal/autopay": { ...autopayOn, email_before } });
        return how(wrapper)[0]!.replace(/^.* if you choose\. ?/, "");
      };
      expect(await first(1)).toBe("You get an email a day before each charge.");
      expect(await first(7)).toBe("You get an email a week before each charge.");
      expect(await first(5)).toBe("You get an email 5 days before each charge.");
      expect(await first(0)).toBe("");
    });

    it("says what happens when a charge fails, by the retry days and whether the customer is emailed", async () => {
      const failing = async (retries: number[], email_failed: boolean) => {
        wrapper?.unmount();
        wrapper = await open([care], { "GET /portal/autopay": { ...autopayOn, retries, email_failed } });
        return how(wrapper)[1];
      };
      expect(await failing([3, 7, 14], false)).toBe("If a charge fails, it is tried again 3, 7 and 14 days later.");
      expect(await failing([1], true)).toBe(
        "If a charge fails, it is tried again 1 day later, and you are emailed each time.",
      );
      expect(await failing([2, 5], true)).toBe(
        "If a charge fails, it is tried again 2 and 5 days later, and you are emailed each time.",
      );
      expect(await failing([], true)).toBe(
        "If a charge fails, you are emailed, and the invoice waits for you to pay it.",
      );
      expect(await failing([], false)).toBe("If a charge fails, the invoice waits for you to pay it.");
    });

    it("says what the card fee is as the business sets it, and none for a bank account", async () => {
      const fee = async (a: Partial<Autopay>) => {
        wrapper?.unmount();
        wrapper = await open([care], { "GET /portal/autopay": { ...autopayOn, ...a } });
        return wrapper.find('[data-test="how-fee"]');
      };
      expect((await fee({ card_fee: { percent: 3, fixed: 30 } })).text()).toBe(
        "A card adds the 3% + $0.30 card fee, $28.80 a month here. A bank account has none. Add a bank account",
      );
      // A bank account cannot be saved for autopay, so nothing says to add one.
      const cardOnly = await fee({ kinds: ["card"] });
      expect([cardOnly.text(), cardOnly.find("a").exists()]).toEqual([
        "A card adds the 3% card fee, $28.50 a month here.",
        false,
      ]);
      const bank: SavedMethod = { ...visa, id: 4, method: "bank_account", brand: "", bank: "TEST BANK", last4: "6789" };
      expect((await fee({ method: bank, methods: [visa, bank] })).text()).toBe(
        "Your bank account adds no fee, where a card adds the 3% card fee.",
      );
      expect((await fee({ card_fee: { percent: 0, fixed: 0 } })).exists()).toBe(false);
      expect(how(wrapper!)).toEqual([drawn[0], drawn[1], drawn[3]]);
      // A PayPal account adds PayPal's fee, and a bank account none; with no PayPal fee, nothing is said of one.
      const stay: SavedMethod = { ...visa, id: 12, method: "paypal", brand: "", last4: "", email: "stay@example.com" };
      const pal = { method: stay, methods: [stay], paypal_fee: { percent: 3.5, fixed: 0 } };
      expect((await fee(pal)).text()).toBe(
        "Your PayPal account adds the 3.5% PayPal fee, $33.25 a month here. A bank account has none. Add a bank account",
      );
      expect(how(wrapper!)[0]).toContain("autopay pays it with PayPal that day");
      expect((await fee({ ...pal, kinds: ["card", "paypal"] })).text()).toBe(
        "Your PayPal account adds the 3.5% PayPal fee, $33.25 a month here.",
      );
      expect((await fee({ ...pal, paypal_fee: { percent: 0, fixed: 0 } })).exists()).toBe(false);
      wrapper!.unmount();
      wrapper = await open([care, hosting], { "GET /portal/autopay": { ...autopayOn, ...pal } });
      expect(wrapper.get('[data-test="how-fee"]').text()).toBe(
        "Your PayPal account adds the 3.5% PayPal fee. A bank account has none. Add a bank account",
      );
    });

    it("is not there while autopay pays none of the subscriptions", async () => {
      const shown = async (subs: PortalSubscription[], a: Autopay) => {
        wrapper?.unmount();
        wrapper = await open(subs, { "GET /portal/autopay": a });
        return wrapper.find('[data-test="how-autopay"]').exists();
      };
      expect(await shown([care], autopayOff)).toBe(false);
      expect(await shown([care], { ...autopayOn, status: "paused", method: null })).toBe(false);
      expect(await shown([{ ...care, charge_itself: false }], autopayOn)).toBe(false);
      expect(await shown([old], autopayOn)).toBe(false);
      const cancelled = { ...care, cancelled: { at: "2026-12-13T13:40:00Z", ends_on: "2026-12-31" } };
      expect(await shown([cancelled], autopayOn)).toBe(false);
      expect(await shown([], autopayOn)).toBe(false);
      expect(await shown([support], autopayOn)).toBe(true);
    });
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
