// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, held, sent, type Answers } from "@/__tests__/answer";
import { notices } from "@/__tests__/notices";
import { dana, jamie, viewed } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import AutopayCard from "@/features/portal-autopay/components/AutopayCard.vue";
import TurnOnModal from "@/features/portal-autopay/components/TurnOnModal.vue";
import { autopayOff, autopayOn } from "@/features/portal-autopay/__tests__/autopay";
import { care, hosting, line, old, paid, today } from "@/features/portal-subscriptions/__tests__/subscriptions";
import type { SubscriptionInvoice, SubscriptionPage } from "@/features/portal-subscriptions/api";
import PortalSubscriptionView from "@/features/portal-subscriptions/PortalSubscriptionView.vue";
import { firstStart, useBusinessStore } from "@/stores/business";
import { usePortalSessionStore, type PortalSession } from "@/stores/portalSession";
import { useTitleStore } from "@/stores/title";
import { useToastsStore } from "@/stores/toasts";
import { setBusinessZone } from "@/utils/dates";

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
    autopay: false,
  }),
  paid("INV-2026-0371", "2026-10-01", "2026-10-02", {
    method: "check",
    reference: "",
    card: "",
    bank: "",
    last4: "",
    credit: true,
    autopay: false,
  }),
  paid("INV-2026-0344", "2026-09-01", "2026-09-14", {
    method: "check",
    reference: "2901",
    card: "",
    bank: "",
    last4: "",
    credit: false,
    autopay: false,
  }),
];
const carePage: SubscriptionPage = { ...care, invoices, this_year: 12, today };

async function open(answers: Answers, at = "/subscriptions/7", me: PortalSession = dana): Promise<Router> {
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
  usePortalSessionStore().me = me;
  answer(fetchMock, { "GET /portal/autopay": autopayOff, ...answers });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/subscriptions", name: "portal-subscriptions", component: Page },
      { path: "/subscriptions/:id", name: "portal-subscription", component: PortalSubscriptionView },
      { path: "/invoices", name: "portal-invoices", component: Page },
      { path: "/invoices/:number", name: "portal-invoice", component: Page },
      { path: "/payment-methods", name: "portal-methods", component: Page },
      { path: "/quotes/:number", name: "portal-quote", component: Page },
      { path: "/:pathMatch(.*)*", name: "not-found", component: { template: "<p>Page not found</p>" } },
    ],
  });
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return router;
}

// once is when a window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(event: "shown.bs.modal" | "hidden.bs.modal", title: string): Promise<void> {
  const el = [...document.body.querySelectorAll(".modal")].find(
    (m) => m.querySelector(".modal-title")?.textContent === title,
  )!;
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
const dialog = (title: string) =>
  new DOMWrapper(
    [...document.body.querySelectorAll<HTMLElement>(".modal")].find(
      (m) => m.querySelector(".modal-title")?.textContent === title,
    )!,
  );
async function opens(button: Pick<DOMWrapper<Element>, "trigger">, title: string): Promise<DOMWrapper<HTMLElement>> {
  const shown = once("shown.bs.modal", title);
  await button.trigger("click");
  await shown;
  return dialog(title);
}
async function sends(title: string): Promise<void> {
  const hidden = once("hidden.bs.modal", title);
  await dialog(title).get("form").trigger("submit");
  await flushPromises();
  await hidden;
}
const button = (words: string) => wrapper!.findAll("button").find((b) => b.text() === words)!;
const toasts = () => useToastsStore().items.map((t) => t.message);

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

  it("names the setup from the quote that made it, and says what is in it, with the quote", async () => {
    const quoteLine = (description: string, amount: number, monthly: boolean) => ({
      ...line(description, amount),
      monthly,
    });
    const made = {
      number: "QUO-2026-0091",
      title: "Website care and setup",
      approved_by: "Hannah Lee",
      approved_on: "2026-12-03",
    };
    const maple: SubscriptionPage = {
      ...carePage,
      id: 8,
      status: "scheduled",
      amount: 7900,
      invoices: [],
      this_year: 0,
      next: {
        ...care.next!,
        lines: [line("Website care, January 2027", 7900), line("Website setup", 60000, true)],
        subtotal: 67900,
        total: 67900,
      },
      quote: made,
    };
    const quote = {
      number: made.number,
      currency: "USD",
      lines: [quoteLine("Website setup", 60000, false), quoteLine("Website care", 7900, true)],
      one_time_as: "subscription",
      subscription: { made: true },
      billed_from: { monthly: "2027-01-01", once: "2027-01-01" },
    };
    await open({ "GET /portal/subscriptions/8": maple, "GET /portal/quotes/QUO-2026-0091": quote }, "/subscriptions/8");
    const w = wrapper!;
    expect(lines(w.get('[data-test="next"]'))).toEqual([
      ["Website care, January 2027", "$79.00"],
      ["Website setup, from the quote", "$600.00"],
    ]);
    expect(w.findAll(".card-header h2").map((h) => h.text())).toEqual([
      "First invoice",
      "Autopay",
      "What's in it",
      "Invoices",
    ]);
    const card = w.get('[data-test="whats-in"]');
    const pdf = card.get(".bc-acts a");
    expect([pdf.text(), pdf.attributes("href"), pdf.attributes("target")]).toEqual([
      "Quote QUO-2026-0091",
      "/api/v1/portal/quotes/QUO-2026-0091/pdf",
      "_blank",
    ]);
    expect(lines(card)).toEqual([
      ["Website setupBilled with the first invoice, Jan 1", "$600.00"],
      ["Website careMonthly, from Jan 1, 2027", "$79.00 a month"],
    ]);
    expect(card.get("p.small").text()).toBe("From quote QUO-2026-0091, approved by Hannah Lee on December 3, 2026.");

    // One whose lines' days are not known says none under them; a quote that cannot be read leaves the card out.
    wrapper!.unmount();
    await open(
      {
        "GET /portal/subscriptions/8": maple,
        "GET /portal/quotes/QUO-2026-0091": { ...quote, one_time_as: "later", billed_from: { monthly: "", once: "" } },
      },
      "/subscriptions/8",
    );
    expect(lines(wrapper!.get('[data-test="whats-in"]'))).toEqual([
      ["Website setup", "$600.00"],
      ["Website care", "$79.00 a month"],
    ]);
    wrapper!.unmount();
    await open(
      {
        "GET /portal/subscriptions/8": maple,
        "GET /portal/quotes/QUO-2026-0091": () => json({ error: { code: "not_found", message: "No." } }, 404),
      },
      "/subscriptions/8",
    );
    expect(wrapper!.find('[data-test="whats-in"]').exists()).toBe(false);
    expect(wrapper!.find('[data-test="next"]').exists()).toBe(true);
  });

  it("opens Turning autopay on for an address asking for it, while autopay is off", async () => {
    await open({ "GET /portal/subscriptions/7": carePage }, "/subscriptions/7?autopay=on");
    expect(wrapper!.getComponent(TurnOnModal).props("open")).toBe(true);
    wrapper!.unmount();
    await open(
      { "GET /portal/subscriptions/7": carePage, "GET /portal/autopay": autopayOn },
      "/subscriptions/7?autopay=on",
    );
    expect(wrapper!.findComponent(TurnOnModal).exists() && wrapper!.getComponent(TurnOnModal).props("open")).toBe(
      false,
    );
    wrapper!.unmount();
    await open({ "GET /portal/subscriptions/7": carePage }, "/subscriptions/7");
    expect(wrapper!.getComponent(TurnOnModal).props("open")).toBe(false);
  });

  it("asks after a PayPal account saved for autopay once the customer is back from PayPal, at its own address", async () => {
    const stay = {
      ...autopayOn.method!,
      id: 12,
      method: "paypal" as const,
      brand: "",
      last4: "",
      exp_month: 0,
      exp_year: 0,
      email: "stay@blueheroninn.example",
    };
    const palOff = { ...autopayOff, kinds: ["card" as const, "paypal" as const, "bank_account" as const] };
    let autos = 0;
    const router = await open(
      {
        "GET /portal/subscriptions/7": carePage,
        "GET /portal/autopay": () => json(autos++ === 0 ? palOff : { ...palOff, status: "on", method: stay }),
        "POST /portal/payment-methods/setups/ref-care": stay,
      },
      "/subscriptions/7?saving=ref-care&approval_token_id=STDEV4A2F09C1",
    );
    expect(router.currentRoute.value.fullPath).toBe("/subscriptions/7");
    expect(asked(fetchMock)).toContain("POST /portal/payment-methods/setups/ref-care");
    expect(useToastsStore().items.map((t) => t.message)).toEqual([
      "Autopay is on. PayPal pays each invoice of this subscription.",
    ]);
    expect(wrapper!.get('[data-test="autopay"] .card-body').text()).toContain("PayPal pays each invoice");
    // Read again, the card is made afresh without asking again.
    expect(wrapper!.getComponent(AutopayCard).props("payPalBack")).toBeNull();
    wrapper!.unmount();
    fetchMock.mockClear();
    await open({ "GET /portal/subscriptions/7": carePage }, "/subscriptions/7?saving=ref-care&cancelled=1");
    expect(asked(fetchMock)).not.toContain("POST /portal/payment-methods/setups/ref-care");
    expect(wrapper!.getComponent(AutopayCard).props("payPalBack")).toEqual({ saving: "ref-care", left: true });
  });

  it("says over its invoices what each quote waiting on them would add to it, and opens the quote", async () => {
    await open({
      "GET /portal/subscriptions/7": {
        ...carePage,
        waiting: [
          { number: "QUO-2026-0090", monthly: 39_000 },
          { number: "QUO-2026-0094", monthly: 5_000 },
        ],
      },
    });
    const alerts = wrapper!.findAll('[data-test="waiting"]');
    expect(alerts.map((a) => [a.text(), a.get("a").attributes("href")])).toEqual([
      [
        "If you approve QUO-2026-0090, $390.00 a month is added when the new work starts, making this $1,340.00 a month.Review the quote",
        "/quotes/QUO-2026-0090",
      ],
      [
        "If you approve QUO-2026-0094, $50.00 a month is added when the new work starts, making this $1,000.00 a month.Review the quote",
        "/quotes/QUO-2026-0094",
      ],
    ]);
    expect(alerts[1]!.element.nextElementSibling).toBe(wrapper!.get('[data-test="invoices"]').element);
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

  it("has the account card read autopay again though the page was left while it was being turned off", async () => {
    const late = held();
    const router = await open({
      "GET /portal/autopay": autopayOn,
      "GET /portal/subscriptions": { subscriptions: [], today },
      "GET /portal/subscriptions/7": { ...carePage, charge_itself: true },
      "DELETE /portal/autopay": late.answer,
    });
    const asking = await opens(button("Turn off autopay"), "Turn off autopay?");
    await asking.get("form").trigger("submit");
    await router.push("/nowhere");
    fetchMock.mockClear();
    await late.give(autopayOff);
    expect(asked(fetchMock)).toContain("GET /portal/autopay");
    expect(notices()).toEqual(["Website care Autopay is off. Each invoice waits for you to pay it."]);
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

  it("says by autopay of an invoice autopay paid, as drawn, rather than the card it charged", async () => {
    const byAutopay = paid("INV-2026-0398", "2026-11-01", "2026-11-01", {
      method: "card",
      reference: "",
      card: "visa",
      bank: "",
      last4: "4242",
      credit: false,
      autopay: true,
    });
    await open({ "GET /portal/subscriptions/7": { ...carePage, invoices: [byAutopay] } });
    expect(rows()).toEqual([[["INV-2026-0398"], ["November 2026"], ["Nov 1", "By autopay"], ["$950.00"]]]);
  });

  it("opens an invoice from anywhere on its row", async () => {
    const router = await open({ "GET /portal/subscriptions/7": carePage });
    await wrapper!.findAll("tbody tr")[1]!.find("td:nth-child(2)").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices/INV-2026-0398");
  });

  it("opens an invoice once from the link in its row", async () => {
    const router = await open({ "GET /portal/subscriptions/7": carePage });
    const push = vi.spyOn(router, "push");
    await wrapper!.findAll("tbody tr")[1]!.get("a").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices/INV-2026-0398");
    expect(push).toHaveBeenCalledTimes(1);
  });

  it("names an invoice no run made by the month it was issued in, and one no payment paid by its day alone", async () => {
    // Brought in from what the business used before, it has no run of the subscription's, and nothing says how it was
    // paid.
    const earlier = { ...paid("INV-0398", "", "2026-11-05", null), issued_on: "2026-11-03", due_on: "2026-11-18" };
    await open({ "GET /portal/subscriptions/7": { ...carePage, invoices: [earlier] } });
    expect(rows()).toEqual([[["INV-0398"], ["November 2026"], ["Nov 5"], ["$950.00"]]]);
    wrapper!.unmount();
    await open(
      { "GET /portal/subscriptions/3": { ...old, invoices: [earlier], this_year: 0, today } },
      "/subscriptions/3",
    );
    expect(wrapper!.get('[data-test="next"] p').text()).toBe("INV-0398, for November 2026, was the last.");
    wrapper!.unmount();
    await open({
      "GET /portal/subscriptions/7": {
        ...carePage,
        invoices: [earlier],
        next: null,
        cancel_ends: null,
        cancelled: { at: "2026-12-13T13:40:00Z", ends_on: "2026-12-31" },
      },
    });
    expect(wrapper!.get('[data-test="next"] p').text()).toBe(
      "November 2026, paid on Nov 5 with INV-0398, is the last.",
    );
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
      ["Loyalty discount", "−$20.00"],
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

describe("cancelling a subscription in the portal", () => {
  // Website care as Dana cancelled it at 8:40 this morning: it runs to December 31, the end of the month billed for,
  // its December invoice still due, and the January invoice it would have sent is not sent.
  const cancelledPage: SubscriptionPage = {
    ...carePage,
    next: null,
    cancel_ends: null,
    cancelled: { at: new Date(2026, 11, 13, 8, 40).toISOString(), ends_on: "2026-12-31" },
    forgone: care.next,
  };
  // The account card beside the page reads the customer's autopay and subscriptions again once it changes.
  const glance = { "GET /portal/subscriptions": { subscriptions: [], today } };

  it("says whom to write to in place of Cancel while cancelling is turned off", async () => {
    await open({ "GET /portal/autopay": autopayOn, "GET /portal/subscriptions/7": carePage, ...glance });
    useBusinessStore().facts = { ...useBusinessStore().facts!, portal: { ...firstStart, cancel: false } };
    await flushPromises();
    const cancel = wrapper!.get("[data-test=cancel]");
    expect(cancel.find("button").exists()).toBe(false);
    expect(cancel.get('[data-test="turned-off"]').text()).toBe(
      "To cancel, write to billing@fjord.example: Fjord Works cancels it for you.",
    );
  });

  it("offers to cancel it at any time, asking first as drawn, and then says it is cancelled", async () => {
    await open({ "GET /portal/autopay": autopayOn, "GET /portal/subscriptions/7": carePage, ...glance });
    expect(wrapper!.get("[data-test=cancel]").text()).toBe(
      "Cancel at any timeIf you cancel now, it runs to December 31, 2026, the end of the month you have been billed for, then ends. Nothing more is invoiced or charged.Cancel subscription",
    );
    const asking = await opens(button("Cancel subscription"), "Cancel Website care?");
    expect(asking.get(".modal-body p").text()).toBe(
      "It runs to the end of the month you have been billed for, then ends.",
    );
    expect(asking.findAll("li").map((li) => li.text())).toEqual([
      "Your services carry on until December 31, 2026.",
      "No more invoices: the January invoice of $950.00, due to be sent on Jan 1, 2027, is not sent.",
      "No more charges: autopay stops charging Visa ••4242 for it.",
      "Fjord Works is told, and you get an email saying so. You can keep it, any time until Dec 31.",
    ]);
    expect(asking.get("li b").text()).toBe("December 31, 2026");
    expect(asking.get("label").text()).toBe("Why are you cancelling? (optional)");
    expect(asking.get(".form-text").text()).toBe("It helps Fjord Works do better.");
    expect(asking.findAll(".modal-footer button").map((b) => b.text())).toEqual([
      "Keep my subscription",
      "Cancel my subscription",
    ]);
    answer(fetchMock, {
      "GET /portal/autopay": autopayOn,
      "POST /portal/subscriptions/7/cancel": cancelledPage,
      ...glance,
    });
    await asking.get("textarea").setValue("  Moving to a yearly plan ");
    await sends("Cancel Website care?");
    expect(sent(fetchMock, "POST /portal/subscriptions/7/cancel")).toEqual({ reason: "Moving to a yearly plan" });
    expect(toasts()).toEqual(["Subscription cancelled. You'll get an email saying so."]);
    expect(asked(fetchMock)).toContain("GET /portal/subscriptions");

    const w = wrapper!;
    expect(w.get("h1 .bc-badge").text()).toBe("Cancelled");
    expect(w.get(".bc-head .bc-sub").text()).toBe(
      "$950.00 every month, on the 1st · since March 1, 2024 · ends December 31, 2026",
    );
    expect(w.find(".bc-head .bc-acts").exists()).toBe(false);
    expect(w.get(".alert-warning").text()).toBe(
      "You cancelled this subscription today at 8:40 AM. It runs to December 31, 2026, the end of the month you have been billed for, then ends. Nothing more is invoiced or charged, and Fjord Works has been told. Changed your mind? Keep it, any time until then.Keep my subscription",
    );
    expect(w.get("[data-test=next] .card-body").text()).toBe(
      "Ends December 31, 2026No more invoicesDecember 2026, INV-2026-0412, is the last, due Dec 16. The January invoice of $950.00 is not sent.",
    );
    // The number is kept whole, as drawn, so that a phone does not break it at a hyphen.
    expect(w.get("[data-test=next] .text-nowrap").text()).toBe("INV-2026-0412");
    expect(w.getComponent(AutopayCard).text()).toContain("Autopay has nothing more to pay");
    expect(w.find("[data-test=cancel]").exists()).toBe(false);
  });

  it("says what autopay will charge a PayPal account, with PayPal's fee, and its last charge once cancelled", async () => {
    const stay = {
      ...autopayOn.method!,
      id: 12,
      method: "paypal" as const,
      brand: "",
      last4: "",
      exp_month: 0,
      exp_year: 0,
      email: "stay@blueheroninn.example",
    };
    const onPal = { ...autopayOn, method: stay, methods: [stay], paypal_fee: { percent: 3.5, fixed: 0 } };
    await open({ "GET /portal/subscriptions/7": carePage, "GET /portal/autopay": onPal });
    expect(wrapper!.get('[data-test="charges"]').text()).toBe(
      "Autopay will charge $983.25 to PayPal the day it is issued, with the 3.5% PayPal fee.",
    );
    wrapper!.unmount();
    const pending = { invoice: "INV-2026-0412", amount: 45000, on: "2026-12-16" };
    await open({
      "GET /portal/autopay": { ...onPal, charge_on: "due" },
      "GET /portal/subscriptions/7": { ...carePage, pending },
      ...glance,
    });
    expect(wrapper!.get('[data-test="charges"]').text()).toBe(
      "Autopay will charge $983.25 to PayPal on Jan 16, 2027, its due date, with the 3.5% PayPal fee.",
    );
    const asking = await opens(button("Cancel subscription"), "Cancel Website care?");
    expect(asking.findAll("li")[2]!.text()).toBe(
      "One last charge: autopay charges $465.75 to PayPal on Dec 16 for INV-2026-0412, with the 3.5% PayPal fee, then stops charging it for this subscription.",
    );
  });

  it("says autopay still charges what is owed, before cancelling and after, while it is to charge what it sent", async () => {
    // December's invoice, part paid, is still to be charged by autopay on its due date: it stays owed once cancelled.
    const pending = { invoice: "INV-2026-0412", amount: 45000, on: "2026-12-16" };
    await open({
      "GET /portal/autopay": autopayOn,
      "GET /portal/subscriptions/7": { ...carePage, pending },
      ...glance,
    });
    expect(wrapper!.get("[data-test=cancel] .small").text()).toBe(
      "If you cancel now, it runs to December 31, 2026, the end of the month you have been billed for, then ends. Nothing more is invoiced, and autopay charges only what is owed.",
    );
    const asking = await opens(button("Cancel subscription"), "Cancel Website care?");
    expect(asking.findAll("li").map((li) => li.text())).toEqual([
      "Your services carry on until December 31, 2026.",
      "No more invoices: the January invoice of $950.00, due to be sent on Jan 1, 2027, is not sent.",
      "One last charge: autopay charges $463.50 to Visa ••4242 on Dec 16 for INV-2026-0412, with the 3% card fee, then stops charging it for this subscription.",
      "Fjord Works is told, and you get an email saying so. You can keep it, any time until Dec 31.",
    ]);
    answer(fetchMock, {
      "GET /portal/autopay": autopayOn,
      "POST /portal/subscriptions/7/cancel": { ...cancelledPage, pending },
      ...glance,
    });
    await sends("Cancel Website care?");
    const w = wrapper!;
    expect(w.get(".alert-warning").text()).toBe(
      "You cancelled this subscription today at 8:40 AM. It runs to December 31, 2026, the end of the month you have been billed for, then ends. Nothing more is invoiced, and autopay charges only what is owed. Fjord Works has been told. Changed your mind? Keep it, any time until then.Keep my subscription",
    );
    expect(w.get('[data-test="owed"]').text()).toContain(
      "It will charge $463.50 to Visa ••4242 on Dec 16, for INV-2026-0412, with the 3% card fee.",
    );
    wrapper!.unmount();
    // With autopay off, the invoice waits to be paid by hand, and nothing more is charged, as drawn; and without a
    // name for the business, the notice says the same.
    fetchMock.mockReset();
    await open({ "GET /portal/subscriptions/7": { ...cancelledPage, pending } });
    expect(wrapper!.get(".alert-warning").text()).toContain("Nothing more is invoiced or charged, and Fjord Works");
    wrapper!.unmount();
    fetchMock.mockReset();
    await open({ "GET /portal/autopay": autopayOn, "GET /portal/subscriptions/7": { ...cancelledPage, pending } });
    useBusinessStore().facts = null;
    await flushPromises();
    expect(wrapper!.get(".alert-warning").text()).toContain(
      "Nothing more is invoiced, and autopay charges only what is owed. Changed your mind?",
    );
  });

  it("says the period paid for once its last invoice is paid, and that it was cancelled yesterday or before", async () => {
    const paidUp = { ...invoices[1]!, number: "INV-2026-0412", run_on: "2026-12-01", paid_on: "2026-12-01" };
    await open({
      "GET /portal/subscriptions/7": {
        ...cancelledPage,
        invoices: [paidUp],
        cancelled: { at: new Date(2026, 11, 12, 16, 5).toISOString(), ends_on: "2026-12-31" },
        forgone: null,
      },
    });
    expect(wrapper!.get(".alert-warning").text()).toContain(
      "You cancelled this subscription yesterday at 4:05 PM. It runs to December 31, 2026, the end of the month you have paid for, then ends.",
    );
    expect(wrapper!.get("[data-test=next] .card-body").text()).toBe(
      "Ends December 31, 2026No more invoicesDecember 2026, paid on Dec 1 with INV-2026-0412, is the last.",
    );
    wrapper!.unmount();
    fetchMock.mockReset();
    await open({
      "GET /portal/subscriptions/7": {
        ...cancelledPage,
        invoices: [],
        cancelled: { at: new Date(2026, 11, 4, 9, 30).toISOString(), ends_on: "2026-12-31" },
      },
    });
    expect(wrapper!.get(".alert-warning b").text()).toBe("You cancelled this subscription on Dec 4 at 9:30 AM.");
    expect(wrapper!.get("[data-test=next] .card-body").text()).toBe(
      "Ends December 31, 2026No more invoicesThe January invoice of $950.00 is not sent.",
    );
  });

  it("says when it was cancelled by the business's clock, wherever whoever reads it is", async () => {
    // Nine in the evening of the 13th in New York, and half past seven in the morning of the 14th in Kolkata.
    vi.setSystemTime(new Date("2026-12-14T02:00:00Z"));
    const cancelled = { at: "2026-12-13T13:40:00Z", ends_on: "2026-12-31" };
    await open({ "GET /portal/subscriptions/7": { ...cancelledPage, cancelled } });
    const head = () => wrapper!.get(".alert-warning b").text();
    setBusinessZone("America/New_York");
    await flushPromises();
    expect(head()).toBe("You cancelled this subscription today at 8:40 AM.");
    setBusinessZone("Asia/Kolkata");
    await flushPromises();
    expect(head()).toBe("You cancelled this subscription yesterday at 7:10 PM.");
    vi.setSystemTime(new Date("2026-12-16T02:00:00Z"));
    setBusinessZone("Pacific/Auckland");
    await flushPromises();
    expect(head()).toBe("You cancelled this subscription on Dec 14 at 2:40 AM.");
  });

  it("keeps it, once cancelled, and says so; and says why it could not", async () => {
    await open({
      "GET /portal/subscriptions/7": cancelledPage,
      "POST /portal/subscriptions/7/keep": carePage,
      ...glance,
    });
    await button("Keep my subscription").trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain("POST /portal/subscriptions/7/keep");
    expect(toasts()).toEqual(["Your subscription carries on as before."]);
    expect(wrapper!.find(".alert-warning").exists()).toBe(false);
    expect(wrapper!.get("h1 .bc-badge").text()).toBe("Active");
    expect(wrapper!.find("[data-test=cancel]").exists()).toBe(true);

    wrapper!.unmount();
    fetchMock.mockReset();
    useToastsStore().items.splice(0);
    await open({
      "GET /portal/subscriptions/7": cancelledPage,
      "POST /portal/subscriptions/7/keep": () =>
        json({ error: "It has ended, and cannot be kept going now.", code: "conflict" }, 409),
    });
    await button("Keep my subscription").trigger("click");
    await flushPromises();
    expect(toasts()).toEqual(["It has ended, and cannot be kept going now."]);
    expect(wrapper!.find(".alert-warning").exists()).toBe(true);
  });

  it("says which carries on once the page has been left", async () => {
    const late = held();
    const router = await open({
      "GET /portal/subscriptions/7": cancelledPage,
      "POST /portal/subscriptions/7/keep": late.answer,
      ...glance,
    });
    await button("Keep my subscription").trigger("click");
    await router.push("/nowhere");
    await late.give(carePage);
    expect(notices()).toEqual(["Website care Your subscription carries on as before."]);
  });

  it("keeps it once, however often Keep my subscription is pressed", async () => {
    await open({
      "GET /portal/subscriptions/7": cancelledPage,
      "POST /portal/subscriptions/7/keep": carePage,
      ...glance,
    });
    const keep = button("Keep my subscription");
    void keep.trigger("click");
    await keep.trigger("click");
    await flushPromises();
    expect(asked(fetchMock).filter((a) => a === "POST /portal/subscriptions/7/keep")).toHaveLength(1);
    expect(toasts()).toEqual(["Your subscription carries on as before."]);
  });

  it("cancels it once, however often the window's button is pressed", async () => {
    await open({
      "GET /portal/subscriptions/7": carePage,
      "POST /portal/subscriptions/7/cancel": cancelledPage,
      ...glance,
    });
    const title = "Cancel Website care?";
    const asking = await opens(button("Cancel subscription"), title);
    const hidden = once("hidden.bs.modal", title);
    void asking.get("form").trigger("submit");
    await asking.get("form").trigger("submit");
    await hidden;
    expect(asked(fetchMock).filter((a) => a === "POST /portal/subscriptions/7/cancel")).toHaveLength(1);
    expect(toasts()).toEqual(["Subscription cancelled. You'll get an email saying so."]);
  });

  it("cancels nothing when the window is closed by Keep my subscription, and forgets the reason typed", async () => {
    await open({ "GET /portal/subscriptions/7": carePage });
    const title = "Cancel Website care?";
    const asking = await opens(button("Cancel subscription"), title);
    await asking.get("textarea").setValue("The price");
    const hidden = once("hidden.bs.modal", title);
    await asking.get('[data-bs-dismiss="modal"].btn-outline-secondary').trigger("click");
    await hidden;
    expect(asked(fetchMock)).toEqual(["GET /portal/subscriptions/7", "GET /portal/autopay"]);
    expect(toasts()).toEqual([]);
    expect(wrapper!.get("h1 .bc-badge").text()).toBe("Active");
    const again = await opens(button("Cancel subscription"), title);
    expect((again.get("textarea").element as HTMLTextAreaElement).value).toBe("");
  });

  it("says one last charge without a fee where the method carries none", async () => {
    const bank = { ...autopayOn.method!, method: "bank_account" as const, brand: "", bank: "Ledyard Bank" };
    await open({
      "GET /portal/autopay": { ...autopayOn, method: bank },
      "GET /portal/subscriptions/7": {
        ...carePage,
        pending: { invoice: "INV-2026-0412", amount: 45000, on: "2026-12-16" },
      },
    });
    const asking = await opens(button("Cancel subscription"), "Cancel Website care?");
    expect(asking.get('[data-test="owed"]').text()).toBe(
      "One last charge: autopay charges $450.00 to Ledyard Bank ••4242 on Dec 16 for INV-2026-0412, then stops charging it for this subscription.",
    );
  });

  it("says in the window why it could not be cancelled, and stays open", async () => {
    await open({
      "GET /portal/subscriptions/7": carePage,
      "POST /portal/subscriptions/7/cancel": () =>
        json({ error: "Only a subscription that is running can be cancelled.", code: "conflict" }, 409),
    });
    const asking = await opens(button("Cancel subscription"), "Cancel Website care?");
    await asking.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "POST /portal/subscriptions/7/cancel")).toEqual({ reason: "" });
    expect(asking.get(".alert-danger").text()).toBe("Only a subscription that is running can be cancelled.");
    expect(asking.classes()).toContain("show");
  });

  it("says it is cancelled after its window was closed while it was being cancelled", async () => {
    let release: (r: Response) => void = () => {};
    await open({
      "GET /portal/subscriptions/7": carePage,
      "POST /portal/subscriptions/7/cancel": () =>
        new Promise<Response>((resolve) => (release = resolve)) as unknown as Response,
      ...glance,
    });
    const title = "Cancel Website care?";
    const asking = await opens(button("Cancel subscription"), title);
    await asking.get("form").trigger("submit");
    await flushPromises();
    const hidden = once("hidden.bs.modal", title);
    await asking.get('[data-bs-dismiss="modal"]').trigger("click");
    await hidden;
    expect(toasts()).toEqual([]);
    release(json(cancelledPage));
    await flushPromises();
    expect(toasts()).toEqual(["Subscription cancelled. You'll get an email saying so."]);
    expect(wrapper!.get("h1 .bc-badge").text()).toBe("Cancelled");
  });

  it("asks staff for a change in the drawing's window, and says the request went", async () => {
    await open({
      "GET /portal/subscriptions/7": carePage,
      "POST /portal/subscriptions/7/change": () => new Response(null, { status: 204 }),
    });
    const asking = await opens(button("Ask for a change"), "Ask for a change");
    expect(asking.get(".modal-body p").text()).toBe(
      "For Website care, now $950.00 a month. Fjord Works replies by email, usually within a business day, and nothing changes until you agree to it.",
    );
    expect(asking.findAll("label").map((l) => l.text())).toEqual([
      "What would you like?",
      "Tell us more",
      "From when? (optional)",
    ]);
    expect(asking.findAll("option").map((o) => o.text())).toEqual([
      "Add seats or services",
      "Remove seats or services",
      "Pause it for a while",
      "Something else",
    ]);
    expect(asking.get(".form-text").text()).toBe("To end it, use Cancel subscription on this page.");
    expect(asking.get("input[type=date]").attributes("min")).toBe(today);
    await asking.get("select").setValue("remove");
    await asking.get("textarea").setValue(" One seat fewer ");
    await asking.get("input[type=date]").setValue("2027-01-01");
    await sends("Ask for a change");
    expect(sent(fetchMock, "POST /portal/subscriptions/7/change")).toEqual({
      what: "remove",
      more: "One seat fewer",
      from: "2027-01-01",
    });
    expect(toasts()).toEqual(["Request sent. Fjord Works replies by email."]);
  });

  it("says the request went after its window was closed while it was going", async () => {
    let release: (r: Response) => void = () => {};
    await open({
      "GET /portal/subscriptions/7": carePage,
      "POST /portal/subscriptions/7/change": () =>
        new Promise<Response>((resolve) => (release = resolve)) as unknown as Response,
    });
    const asking = await opens(button("Ask for a change"), "Ask for a change");
    await asking.get("form").trigger("submit");
    await flushPromises();
    const hidden = once("hidden.bs.modal", "Ask for a change");
    await asking.get('[data-bs-dismiss="modal"]').trigger("click");
    await hidden;
    expect(toasts()).toEqual([]);
    release(new Response(null, { status: 204 }));
    await flushPromises();
    expect(toasts()).toEqual(["Request sent. Fjord Works replies by email."]);
  });

  it("asks for the change once, however often Send request is pressed", async () => {
    await open({
      "GET /portal/subscriptions/7": carePage,
      "POST /portal/subscriptions/7/change": () => new Response(null, { status: 204 }),
    });
    const asking = await opens(button("Ask for a change"), "Ask for a change");
    const hidden = once("hidden.bs.modal", "Ask for a change");
    void asking.get("form").trigger("submit");
    await asking.get("form").trigger("submit");
    await hidden;
    expect(asked(fetchMock).filter((a) => a === "POST /portal/subscriptions/7/change")).toHaveLength(1);
    expect(toasts()).toEqual(["Request sent. Fjord Works replies by email."]);
  });

  it("asks for nothing when the window is closed by its own button, and starts it afresh the next time", async () => {
    await open({ "GET /portal/subscriptions/7": carePage });
    const asking = await opens(button("Ask for a change"), "Ask for a change");
    await asking.get("select").setValue("pause");
    await asking.get("textarea").setValue("From January to March");
    const hidden = once("hidden.bs.modal", "Ask for a change");
    await asking.get('[data-bs-dismiss="modal"].btn-outline-secondary').trigger("click");
    await hidden;
    expect(asked(fetchMock)).toEqual(["GET /portal/subscriptions/7", "GET /portal/autopay"]);
    expect(toasts()).toEqual([]);
    const again = await opens(button("Ask for a change"), "Ask for a change");
    expect((again.get("select").element as HTMLSelectElement).value).toBe("add");
    expect((again.get("textarea").element as HTMLTextAreaElement).value).toBe("");
  });

  it("names no one in either window, or in what is said after, while the business is not known", async () => {
    await open({
      "GET /portal/subscriptions/7": carePage,
      "POST /portal/subscriptions/7/change": () => new Response(null, { status: 204 }),
    });
    useBusinessStore().facts = null;
    await flushPromises();
    const asking = await opens(button("Ask for a change"), "Ask for a change");
    expect(asking.get(".modal-body p").text()).toBe(
      "For Website care, now $950.00 a month. You get a reply by email, usually within a business day, and nothing changes until you agree to it.",
    );
    await sends("Ask for a change");
    expect(toasts()).toEqual(["Request sent. You get a reply by email."]);
    const cancelling = await opens(button("Cancel subscription"), "Cancel Website care?");
    expect(cancelling.findAll("li").at(-1)!.text()).toBe(
      "You get an email saying so, and can keep it, any time until Dec 31.",
    );
    expect(cancelling.find(".form-text").exists()).toBe(false);
    expect(cancelling.get("textarea").attributes("aria-describedby")).toBeUndefined();
  });

  it("says under the field, or under them all, why a change asked for was refused", async () => {
    await open({
      "GET /portal/subscriptions/7": carePage,
      "POST /portal/subscriptions/7/change": () =>
        json({ error: "Choose today or a later day.", code: "validation_failed", details: { field: "from" } }, 422),
    });
    const asking = await opens(button("Ask for a change"), "Ask for a change");
    await asking.get("form").trigger("submit");
    await flushPromises();
    expect(asking.get(".invalid-feedback").text()).toBe("Choose today or a later day.");
    for (const [field, error] of [
      ["what", "Choose what you would like."],
      ["more", "Say it in at most 2000 characters."],
    ]) {
      answer(fetchMock, {
        "POST /portal/subscriptions/7/change": () =>
          json({ error, code: "validation_failed", details: { field } }, 422),
      });
      await asking.get("form").trigger("submit");
      await flushPromises();
      expect(asking.findAll(".invalid-feedback").map((f) => f.text())).toEqual([error]);
      expect(asking.get(field === "what" ? "select" : "textarea").classes()).toContain("is-invalid");
      expect(asking.find(".alert-danger").exists()).toBe(false);
    }
    answer(fetchMock, {
      "POST /portal/subscriptions/7/change": () =>
        json({ error: "You have asked for 5 changes in the last hour.", code: "rate_limited" }, 429),
    });
    await asking.get("form").trigger("submit");
    await flushPromises();
    expect(asking.find(".invalid-feedback").exists()).toBe(false);
    expect(asking.get(".alert-danger").text()).toBe("You have asked for 5 changes in the last hour.");
  });

  it("offers a paused one a change but not cancelling, and one yet to start neither", async () => {
    await open({
      "GET /portal/subscriptions/7": { ...carePage, status: "paused", paused_until: "2027-02-01", cancel_ends: null },
    });
    expect(wrapper!.find("[data-test=cancel]").exists()).toBe(false);
    const asking = await opens(button("Ask for a change"), "Ask for a change");
    expect(asking.find(".form-text").exists()).toBe(false);
    wrapper!.unmount();
    fetchMock.mockReset();
    await open(
      { "GET /portal/subscriptions/9": { ...hosting, invoices: [], this_year: 0, today, cancel_ends: null } },
      "/subscriptions/9",
    );
    expect(wrapper!.find(".bc-head .bc-acts").exists()).toBe(false);
    expect(wrapper!.find("[data-test=cancel]").exists()).toBe(false);
  });

  it("shows staff viewing the portal each button, off", async () => {
    await open({ "GET /portal/subscriptions/7": carePage }, "/subscriptions/7", viewed);
    expect(button("Ask for a change").attributes("disabled")).toBeDefined();
    expect(button("Cancel subscription").attributes("disabled")).toBeDefined();
    const titles = [...document.body.querySelectorAll(".modal-title")].map((m) => m.textContent);
    expect(titles).not.toContain("Cancel Website care?");
    expect(titles).not.toContain("Ask for a change");
    wrapper!.unmount();
    fetchMock.mockReset();
    await open({ "GET /portal/subscriptions/7": cancelledPage }, "/subscriptions/7", viewed);
    expect(button("Keep my subscription").attributes("disabled")).toBeDefined();
  });

  it("leaves changing it to the roles that may, and autopay's buttons and its quotes to theirs", async () => {
    await open(
      {
        "GET /portal/subscriptions/7": {
          ...carePage,
          waiting: [{ number: "QUO-2026-0090", monthly: 39_000 }],
          quote: { number: "QUO-2026-0091", title: "Website", approved_by: "Dana Whitlock", approved_on: "2026-12-01" },
        },
        "GET /portal/autopay": autopayOn,
      },
      "/subscriptions/7",
      jamie,
    );
    const w = wrapper!;
    expect(w.findAll("button").map((b) => b.text())).not.toContain("Ask for a change");
    expect(w.find('[data-test="cancel"]').exists()).toBe(false);
    expect(w.find('[data-test="waiting"]').exists()).toBe(false);
    expect(w.getComponent(AutopayCard).props("manage")).toBe(false);
    const titles = [...document.body.querySelectorAll(".modal-title")].map((m) => m.textContent);
    expect(titles).not.toContain("Cancel Website care?");
    expect(titles).not.toContain("Ask for a change");
    expect(w.find('[data-test="whats-in"]').exists()).toBe(false);
    expect(asked(fetchMock)).not.toContain("GET /portal/quotes/QUO-2026-0091");
    w.unmount();
    fetchMock.mockReset();
    await open({ "GET /portal/subscriptions/7": cancelledPage }, "/subscriptions/7", jamie);
    expect(wrapper!.findAll("button").map((b) => b.text())).not.toContain("Keep my subscription");
    expect(wrapper!.text()).toContain("Cancelled");
  });
});
