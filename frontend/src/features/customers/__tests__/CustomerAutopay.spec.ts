// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import CustomerView from "@/features/customers/CustomerView.vue";
import { invoicePage } from "@/features/invoices/__tests__/invoices";
import {
  autopaid,
  autopayByCode,
  autopayOff,
  bankKept,
  byCode,
  kept,
  palKept,
  paymentPage,
  staffAutopay,
  visaKept,
} from "@/features/payments/__tests__/payments";
import type { StaffAutopay } from "@/features/payments/api";
import type { Charges } from "@/features/subscriptions/api";
import { quoteList } from "@/features/quotes/__tests__/quotes";
import { listed, subscriptionList } from "@/features/subscriptions/__tests__/subscriptions";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

import { harbor, harborAccount } from "./customers";

// A customer's autopay on their page: its card on the Overview and the day it charges in Details while it is on or
// paused; how each subscription that charges itself is paid, on the Subscriptions tab; and on the Payment methods tab,
// each method chipped by whether autopay charges it, Remove kept from the one it does, and its own card, from which a
// role that may charge saved methods turns it off.

const fetchMock = vi.fn<typeof fetch>();
// Days are said as this year's, which leaves the year out, so the clock is held at a day in the year they are of.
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

// A viewer, who sees autopay; and a member of Billing, who charges saved methods, and so turns it off.
const viewer: Staff = { ...sam, role: "viewer", permissions: ["customers.read", "records.read"] };
const charger: Staff = { ...viewer, role: "billing", permissions: [...viewer.permissions, "payments.charge"] };

const HARBOR = "/admin/customers/harbor-pine-dental";
const AUTOPAY = "/admin/payments/autopay/harbor-pine-dental";
const SUBSCRIPTIONS = "GET /admin/subscriptions?customer=harbor-pine-dental&limit=50";
const ACTIVITY = `GET ${HARBOR}/activity?limit=20`;
const OVERVIEW = "/customers/harbor-pine-dental";
const METHODS = "/customers/harbor-pine-dental/payment-methods";
const TAB = "/customers/harbor-pine-dental/subscriptions";
// Their autopay is on, charging their Visa for Managed IT & website care, unless a test says otherwise.
const answers = (more: Answers = {}): Answers => ({
  [`GET ${HARBOR}`]: harbor,
  [ACTIVITY]: { items: [] },
  [`GET ${HARBOR}/account`]: harborAccount,
  "GET /admin/invoices": invoicePage([]),
  "GET /admin/payments": paymentPage([], {
    this_year: 0,
    paid: [{ currency: "USD", amount: 0 }],
    collected: [{ currency: "USD", amount: 0 }],
    collected_count: 0,
  }),
  "GET /admin/subscriptions": subscriptionList([]),
  "GET /admin/quotes": quoteList([]),
  "GET /admin/payments/methods/harbor-pine-dental": kept({ saved: [visaKept, bankKept] }),
  [`GET ${AUTOPAY}`]: staffAutopay(),
  [`GET ${HARBOR}/projects`]: { items: [] },
  ...more,
});

const Blank = { template: "<p>page</p>" };
async function open(at: string, me: Staff = charger, more: Answers = {}): Promise<void> {
  useAdminSessionStore().me = me;
  answer(fetchMock, answers(more));
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/customers", name: "admin-customers", component: Blank },
      { path: "/customers/:slug", name: "admin-customer", component: CustomerView },
      { path: "/customers/:slug/invoices", name: "admin-customer-invoices", component: CustomerView },
      { path: "/customers/:slug/quotes", name: "admin-customer-quotes", component: CustomerView },
      { path: "/quotes/new", name: "admin-quote-new", component: Blank },
      { path: "/quotes/:number", name: "admin-quote", component: Blank },
      { path: "/quotes/:number/edit", name: "admin-quote-edit", component: Blank },
      { path: "/customers/:slug/subscriptions", name: "admin-customer-subscriptions", component: CustomerView },
      { path: "/subscriptions/new", name: "admin-subscription-new", component: Blank },
      { path: "/subscriptions/:id", name: "admin-subscription", component: Blank },
      { path: "/subscriptions/:id/edit", name: "admin-subscription-edit", component: Blank },
      { path: "/customers/:slug/payments", name: "admin-customer-payments", component: CustomerView },
      { path: "/customers/:slug/credit", name: "admin-customer-credit", component: CustomerView },
      { path: "/customers/:slug/payment-methods", name: "admin-customer-methods", component: CustomerView },
      { path: "/customers/:slug/people", name: "admin-customer-people", component: CustomerView },
      { path: "/customers/:slug/projects", name: "admin-customer-projects", component: CustomerView },
      { path: "/payments/new", name: "admin-payment-new", component: Blank },
      { path: "/payments/:number", name: "admin-payment", component: Blank },
      { path: "/customers/:slug/notes", name: "admin-customer-notes", component: CustomerView },
      { path: "/invoices/new", name: "admin-invoice-new", component: Blank },
      { path: "/invoices/drafts/:id", name: "admin-invoice-draft", component: Blank },
      { path: "/customers/:slug/edit", name: "admin-customer-edit", component: Blank },
      { path: "/activity", name: "admin-activity", component: Blank },
      { path: "/invoices/:number", name: "admin-invoice", component: Blank },
      { path: "/:pathMatch(.*)*", name: "admin-not-found", component: Blank },
    ],
  });
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
}

// A card by its title, and what Details says for a term.
const card = (title: string) =>
  wrapper!.findAll(".card").find((c) => c.findAll(".card-header h2")[0]?.text() === title);
function detail(term: string): string | undefined {
  const dt = card("Details")!
    .findAll("dt")
    .find((d) => d.text() === term);
  return dt?.element.nextElementSibling?.textContent?.trim();
}

describe("a customer's autopay on their Overview", () => {
  it("shows it on, as the drawing has it, and the day it charges in Details", async () => {
    await open(OVERVIEW);
    const narrow = wrapper!.get(".col-xl-4");
    expect(narrow.findAll(".card-header h2").map((h) => h.text())).toEqual(["Autopay", "Details", "Activity"]);
    const a = card("Autopay")!;
    expect(a.get(".bc-sub").text()).toBe("On, turned on in the portal");
    expect(a.get(".bc-acts a").text()).toBe("Manage");
    expect(a.get(".bc-acts a").attributes("href")).toBe("/customers/harbor-pine-dental/payment-methods");
    expect(a.get(".bc-brand").text()).toBe("VISA");
    expect(a.get(".card-body .fw-semibold").text()).toBe("Visa ••4242");
    expect(a.get(".card-body .small").text()).toBe("Expires 08/28 · saved by Dana Whitlock");
    const lines = a.findAll(".bc-row-line");
    expect(lines.map((l) => l.get("span").text())).toEqual(["Pays", "Next charge", "This year"]);
    expect(lines[0]!.get(".text-end").text()).toBe("Managed IT & website care");
    expect(lines[1]!.get(".text-end").text()).toBe("$978.50, Jan 1, 2027 · with the card fee");
    expect(lines[1]!.get(".bc-money").text()).toBe("$978.50");
    expect(lines[2]!.get(".text-end").text()).toBe("11 charges, none failed");
    expect(detail("Autopay charges")).toBe("On the issue date, Dana's choice");
  });

  it("says how it was turned on, the method it charges, what it pays and when", async () => {
    const two = [autopaid(1), autopaid(2, { name: "Backups" })];
    const cases: [string, Partial<StaffAutopay>, string, string, string, string][] = [
      [
        "a bank account, by a support code, with no fee",
        {
          method: bankKept,
          agreement: { how: "support_code", agreed_by: "Dana Whitlock", agreed_at: "2026-12-01T15:05:00Z" },
          next: { subscription: 1, on: "2027-01-01", total: 95000, fee: 0, amount: 95000, currency: "USD" },
        },
        "On, turned on with a support code",
        "US bank account · saved by Dana Whitlock",
        "Managed IT & website care",
        "$950.00, Jan 1, 2027",
      ],
      [
        "a card that never runs out, for two",
        { method: { ...visaKept, exp_month: 0, exp_year: 0 }, subscriptions: two, agreement: null },
        "On, turned on in the portal",
        "Saved by Dana Whitlock",
        "Managed IT & website care and Backups",
        "$978.50, Jan 1, 2027 · with the card fee",
      ],
      [
        "a PayPal account, by its address, with PayPal's fee",
        {
          method: palKept,
          next: { subscription: 1, on: "2027-01-01", total: 95000, fee: 3325, amount: 98325, currency: "USD" },
        },
        "On, turned on in the portal",
        "office@harborpine.example · saved by Dana Whitlock",
        "Managed IT & website care",
        "$983.25, Jan 1, 2027 · with the PayPal fee",
      ],
      [
        "none of theirs, with nothing to come",
        { subscriptions: [autopaid(1, { charges: false })], next: null },
        "On, turned on in the portal",
        "Expires 08/28 · saved by Dana Whitlock",
        "None of their subscriptions",
        "None to come",
      ],
      [
        "no subscription at all",
        { subscriptions: [], next: null },
        "On, turned on in the portal",
        "Expires 08/28 · saved by Dana Whitlock",
        "No subscription yet",
        "None to come",
      ],
    ];
    for (const [name, more, sub, line, pays, next] of cases) {
      await open(OVERVIEW, charger, { [`GET ${AUTOPAY}`]: staffAutopay(more) });
      const a = card("Autopay")!;
      expect(a.get(".bc-sub").text(), name).toBe(sub);
      expect(a.get(".card-body .small").text(), name).toBe(line);
      const lines = a.findAll(".bc-row-line");
      expect(lines[0]!.get(".text-end").text(), name).toBe(pays);
      expect(lines[1]!.get(".text-end").text(), name).toBe(next);
      wrapper!.unmount();
      wrapper = null;
    }
  });

  it("says how many charges it made this year, and how many failed, paused too", async () => {
    const cases: [string, Partial<StaffAutopay>, string][] = [
      ["none yet", { this_year: { charges: 0, failed: 0 } }, "No charges yet"],
      ["one", { this_year: { charges: 1, failed: 0 } }, "1 charge, none failed"],
      ["one that failed", { this_year: { charges: 1, failed: 1 } }, "1 charge, 1 failed"],
      ["some failed", { this_year: { charges: 14, failed: 2 } }, "14 charges, 2 failed"],
      ["a thousand", { this_year: { charges: 1200, failed: 0 } }, "1,200 charges, none failed"],
      [
        "paused after a decline",
        { status: "paused", method: null, next: null, gave_up: "INV-2026-0434", this_year: { charges: 3, failed: 2 } },
        "3 charges, 2 failed",
      ],
    ];
    for (const [name, more, want] of cases) {
      await open(OVERVIEW, viewer, { [`GET ${AUTOPAY}`]: staffAutopay(more) });
      const year = card("Autopay")!
        .findAll(".bc-row-line")
        .find((l) => l.get("span").text() === "This year");
      expect(year?.get(".text-end").text(), name).toBe(want);
      wrapper!.unmount();
      wrapper = null;
    }
  });

  it("says in Details the day it charges, the customer's or as Settings › Autopay fixes it", async () => {
    const cases: [Partial<StaffAutopay>, string][] = [
      [{ charge_on: "due" }, "On the due date, Dana's choice"],
      [{ fixed: true }, "On the issue date, as Settings › Autopay fixes it"],
      [{ charge_on: "due", fixed: true }, "On the due date, as Settings › Autopay fixes it"],
    ];
    for (const [more, want] of cases) {
      await open(OVERVIEW, viewer, { [`GET ${AUTOPAY}`]: staffAutopay(more) });
      expect(detail("Autopay charges"), want).toBe(want);
      wrapper!.unmount();
      wrapper = null;
    }
    // A customer who names no contact has the day called theirs by their own name.
    await open(OVERVIEW, viewer, { [`GET ${HARBOR}`]: { ...harbor, contact: " " } });
    expect(detail("Autopay charges")).toBe("On the issue date, Harbor & Pine Dental's choice");
  });

  it("says why it waits for another method while it is paused, and leaves it out while it is off", async () => {
    const cases: [string, Partial<StaffAutopay>, string][] = [
      ["its method gone", {}, "The method it charged is gone. It waits for Dana to choose another in the portal."],
      [
        "its last try declined",
        { gave_up: "INV-2026-0434" },
        "The last try at INV-2026-0434 was declined. It waits for Dana to choose another method in the portal.",
      ],
      [
        "kept from bank accounts",
        { left_out: "bank_account" },
        "Settings › Autopay & retries doesn't let autopay charge bank accounts. It waits for Dana to choose another " +
          "method in the portal.",
      ],
      [
        "kept from PayPal accounts",
        { left_out: "paypal" },
        "Settings › Payments doesn't let autopay charge PayPal accounts. It waits for Dana to choose another method " +
          "in the portal.",
      ],
      [
        "billed in a currency it can't pay",
        { left_out: "currency" },
        "The method it charged can't pay in the currency they are billed in. It waits for Dana to choose another " +
          "method in the portal.",
      ],
    ];
    for (const [name, why, waits] of cases) {
      const paused = staffAutopay({ status: "paused", method: null, next: null, ...why });
      await open(OVERVIEW, viewer, { [`GET ${AUTOPAY}`]: paused });
      const a = card("Autopay")!;
      expect(a.get(".bc-sub").text(), name).toBe("Paused, waiting for another method");
      expect(a.find(".bc-brand").exists(), name).toBe(false);
      expect(a.get(".card-body p").text(), name).toBe(waits);
      expect(
        a.findAll(".bc-row-line").map((l) => l.get("span").text()),
        name,
      ).toEqual(["Pays", "This year"]);
      expect(detail("Autopay charges"), name).toBe("On the issue date, Dana's choice");
      wrapper!.unmount();
      wrapper = null;
    }
    await open(OVERVIEW, viewer, { [`GET ${AUTOPAY}`]: autopayOff() });
    expect(wrapper!.findAll(".col-xl-4 .card-header h2").map((h) => h.text())).toEqual(["Details", "Activity"]);
    expect(detail("Autopay charges")).toBeUndefined();
  });

  it("says when it could not be read, on the Overview and the Payment methods tab", async () => {
    const failing = { [`GET ${AUTOPAY}`]: () => json({ error: "Something went wrong.", code: "internal" }, 500) };
    await open(OVERVIEW, charger, failing);
    expect(wrapper!.get(".col-xl-4 .alert-danger").text()).toBe("Something went wrong.");
    expect(card("Autopay")).toBeUndefined();
    expect(detail("Autopay charges")).toBeUndefined();
    wrapper!.unmount();
    await open(METHODS, charger, failing);
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong.");
    // The methods are listed all the same, unchipped, each with its Remove.
    const rows = wrapper!.findAll(".card li");
    expect(rows.map((r) => r.findAll(".badge").length)).toEqual([0, 0]);
    expect(rows.map((r) => r.get("button").element.disabled)).toEqual([false, false]);
    expect(wrapper!.find("[data-test=autopay]").exists()).toBe(false);
  });
});

describe("a customer's subscriptions that charge themselves", () => {
  const visa: Charges = { status: "on", method: visaKept, charge_on: "issued", fixed: false };
  const paused: Charges = { ...visa, status: "paused", method: null };
  const items = () => wrapper!.findAll(".card-body > .d-flex");

  it("says autopay charges them, on its day, and how each invoice goes, or that it waits", async () => {
    await open(TAB, viewer, {
      [SUBSCRIPTIONS]: subscriptionList([
        listed(1, { charges: visa }),
        listed(2, { send_itself: false, charges: { ...visa, method: bankKept, charge_on: "due" } }),
        listed(3, { charges: { ...visa, fixed: true } }),
        listed(4, { charges: { ...visa, charge_on: "due", fixed: true } }),
        listed(5, { charges: paused }),
        listed(6, { send_itself: false, charges: paused }),
        listed(7),
      ]),
    });
    expect(items().map((i) => i.get(".small.mt-2").text())).toEqual([
      "Charged to Visa ••4242 by autopay on the issue date, the customer's choice, and each invoice emailed to billing@harborpine.example and 1 other",
      "Charged to Ledyard Bank ••3307 by autopay on the due date, the customer's choice, and each invoice made as a draft, for you to check and send",
      "Charged to Visa ••4242 by autopay on the issue date, as Settings › Autopay fixes it, and each invoice emailed to billing@harborpine.example and 1 other",
      "Charged to Visa ••4242 by autopay on the due date, as Settings › Autopay fixes it, and each invoice emailed to billing@harborpine.example and 1 other",
      "Autopay waits for the customer to choose another method, and each invoice is emailed to billing@harborpine.example and 1 other",
      "Autopay waits for the customer to choose another method, and each invoice is made as a draft",
      "Each invoice emailed to billing@harborpine.example and 1 other",
    ]);
    const icons = items().map((i) => i.get(".small.mt-2 i").classes());
    expect(icons[0]).toContain("bi-check-circle-fill");
    expect(icons[4]).toEqual(expect.arrayContaining(["bi-pause-circle", "text-warning"]));
  });
});

describe("a customer's autopay on their Payment methods tab", () => {
  const rows = () => wrapper!.findAll(".card li");
  const autopayCard = () => wrapper!.get("[data-test=autopay]");

  it("chips the method autopay charges, which staff may remove too, and says autopay is on", async () => {
    await open(METHODS);
    expect(rows().map((r) => r.findAll(".badge").map((b) => b.text()))).toEqual([
      ["Pays by autopay"],
      ["Saved, not on autopay"],
    ]);
    expect(rows()[0]!.get(".badge").classes()).toContain("text-success-emphasis");
    expect(rows()[1]!.get(".badge").classes()).toContain("text-secondary-emphasis");
    expect(rows().map((r) => r.get("button").element.disabled)).toEqual([false, false]);
    expect(autopayCard().get("h2").text()).toBe("Autopay");
    expect(autopayCard().get(".card-body i").classes()).toContain("bi-check-circle-fill");
    expect(autopayCard().get(".fw-semibold").text()).toBe("Autopay is on");
    expect(autopayCard().get("p").text()).toBe(
      "Managed IT & website care is charged to Visa ••4242 on the issue date, Dana's choice. Dana Whitlock turned it " +
        "on and agreed to the authorization in the portal. Staff can turn it off. Turning it back on takes Dana, in the " +
        "portal.",
    );
    expect(autopayCard().get("button").text()).toBe("Turn autopay off");
  });

  it("removes the bank account autopay charges, says autopay waits, and reads autopay again", async () => {
    await open(METHODS, charger, { [`GET ${AUTOPAY}`]: staffAutopay({ method: bankKept }) });
    answer(fetchMock, {
      ...answers(),
      "GET /admin/payments/methods/harbor-pine-dental": kept({ saved: [visaKept] }),
      [`GET ${AUTOPAY}`]: staffAutopay({ status: "paused", method: null }),
      "DELETE /admin/payments/methods/harbor-pine-dental/9": () => new Response(null, { status: 204 }),
    });
    fetchMock.mockClear();
    await rows()[1]!.get("button").trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toEqual([
      "DELETE /admin/payments/methods/harbor-pine-dental/9",
      "GET /admin/payments/methods/harbor-pine-dental",
      `GET ${AUTOPAY}`,
      SUBSCRIPTIONS,
      ACTIVITY,
    ]);
    expect(useToastsStore().items.map((t) => t.message)).toEqual([
      "Ledyard Bank ••3307 is removed. Autopay waits until Dana chooses another card or bank account.",
    ]);
    expect(autopayCard().get(".fw-semibold").text()).toBe("Autopay is paused");
  });

  it("says autopay waits for a PayPal account too while the customer may save one", async () => {
    await open(METHODS, charger, {
      "GET /admin/payments/methods/harbor-pine-dental": kept({ saved: [palKept, visaKept], paypal: true }),
      [`GET ${AUTOPAY}`]: staffAutopay({ method: palKept }),
    });
    answer(fetchMock, {
      ...answers(),
      "GET /admin/payments/methods/harbor-pine-dental": kept({ saved: [visaKept], paypal: true }),
      [`GET ${AUTOPAY}`]: staffAutopay({ status: "paused", method: null }),
      "DELETE /admin/payments/methods/harbor-pine-dental/11": () => new Response(null, { status: 204 }),
    });
    await rows()[0]!.get("button").trigger("click");
    await flushPromises();
    expect(useToastsStore().items.map((t) => t.message)).toEqual([
      "PayPal is removed. Autopay waits until Dana chooses another card, bank account or PayPal account.",
    ]);
  });

  it("says what it charges and how it was agreed to, that it is paused, or how each invoice is paid while it is off", async () => {
    const two = [autopaid(1), autopaid(2, { name: "Backups" })];
    const cases: [string, Partial<StaffAutopay>, string, string, boolean][] = [
      [
        "two, by a support code, on a day fixed",
        {
          subscriptions: two,
          charge_on: "due",
          fixed: true,
          agreement: { how: "support_code", agreed_by: "Sam Ortiz", agreed_at: "2026-12-01T15:05:00Z" },
          codes: true,
        },
        "Autopay is on",
        "Managed IT & website care and Backups are charged to Visa ••4242 on the due date, as Settings › Autopay " +
          "fixes it. Sam Ortiz turned it on with the support code Dana Whitfield read back. Staff can turn it off. " +
          "Turning it back on takes Dana, in the portal, or a support code Dana reads back to staff.",
        true,
      ],
      [
        "none of theirs",
        { subscriptions: [autopaid(1, { charges: false })], charge_on: "due", agreement: null },
        "Autopay is on",
        "It charges Visa ••4242 on the due date, Dana's choice, and none of their subscriptions is set to charge " +
          "itself. Staff can turn it off. Turning it back on takes Dana, in the portal.",
        true,
      ],
      [
        "paused",
        { status: "paused", method: null },
        "Autopay is paused",
        "The method it charged is gone, so it waits for Dana to choose another in the portal. Until " +
          "then, each invoice is emailed to pay.",
        true,
      ],
      [
        "paused by a decline",
        { status: "paused", method: null, gave_up: "INV-2026-0434" },
        "Autopay is paused",
        "The last try at INV-2026-0434 was declined, so it waits for Dana to choose another method in the portal. " +
          "Until then, each invoice is emailed to pay.",
        true,
      ],
      [
        "paused by Settings",
        { status: "paused", method: null, left_out: "bank_account" },
        "Autopay is paused",
        "Settings › Autopay & retries doesn't let autopay charge bank accounts, so it waits for Dana to choose " +
          "another method in the portal. Until then, each invoice is emailed to pay.",
        true,
      ],
      [
        "off, with one",
        { status: "off", method: null, agreement: null, subscriptions: [autopaid(1, { charges: false })] },
        "Autopay is off",
        "Managed IT & website care, $950.00 a month, is emailed to billing@harborpine.example to pay. Dana can turn " +
          "autopay on in the portal.",
        false,
      ],
      [
        "off, with two",
        { status: "off", method: null, agreement: null, subscriptions: two },
        "Autopay is off",
        "Their 2 subscriptions are emailed to billing@harborpine.example to pay. Dana can turn autopay on in the " +
          "portal.",
        false,
      ],
      ["off, with none", {}, "Autopay is off", "Dana can turn autopay on in the portal.", false],
    ];
    for (const [name, more, title, body, button] of cases) {
      const a = name === "off, with none" ? autopayOff() : staffAutopay(more);
      await open(METHODS, charger, { [`GET ${AUTOPAY}`]: a });
      expect(autopayCard().get(".fw-semibold").text(), name).toBe(title);
      expect(autopayCard().get("p").text(), name).toBe(body);
      expect(autopayCard().find("button").exists(), name).toBe(button);
      // Only autopay that is on charges the Visa; staff may remove it all the same.
      const on = a.status === "on";
      expect(
        rows().map((r) => r.get(".badge").text()),
        name,
      ).toEqual([on ? "Pays by autopay" : "Saved, not on autopay", "Saved, not on autopay"]);
      expect(
        rows().map((r) => r.get("button").element.disabled),
        name,
      ).toEqual([false, false]);
      wrapper!.unmount();
      wrapper = null;
    }
  });

  it("calls a customer who names no contact by their name, and emails the one address they have", async () => {
    await open(METHODS, charger, {
      [`GET ${HARBOR}`]: { ...harbor, contact: "", send_to: [] },
      [`GET ${AUTOPAY}`]: autopayOff({ subscriptions: [autopaid(1, { charges: false })] }),
    });
    expect(autopayCard().get("p").text()).toBe(
      "Managed IT & website care, $950.00 a month, is emailed to billing@harborpine.example to pay. Harbor & Pine " +
        "Dental can turn autopay on in the portal.",
    );
  });

  it("has no Turn autopay off for a role that may not charge saved methods", async () => {
    await open(METHODS, viewer);
    expect(autopayCard().find("button").exists()).toBe(false);
    expect(rows()[0]!.find("button").exists()).toBe(false);
    expect(rows()[0]!.get(".badge").text()).toBe("Pays by autopay");
  });
});

describe("turning a customer's autopay off", () => {
  const rows = () => wrapper!.findAll(".card li");
  const autopayCard = () => wrapper!.get("[data-test=autopay]");
  const TITLE = "Turn autopay off for Harbor & Pine Dental?";
  const toasts = () => useToastsStore().items.map((t) => t.message);
  const left = autopayOff({ subscriptions: [autopaid(1, { charges: false })] });

  // The window by its title, and when it next says it has opened or closed: Bootstrap takes a moment over each.
  const dialog = () =>
    new DOMWrapper(
      [...document.body.querySelectorAll<HTMLElement>(".modal")].find(
        (m) => m.querySelector(".modal-title")?.textContent === TITLE,
      )!,
    );
  async function once(event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
    await new Promise<void>((resolve) => dialog().element.addEventListener(event, () => resolve(), { once: true }));
    await flushPromises();
  }
  async function opens(): Promise<void> {
    const shown = once("shown.bs.modal");
    await autopayCard().get("button").trigger("click");
    await shown;
  }
  async function cancels(): Promise<void> {
    const hidden = once("hidden.bs.modal");
    await dialog()
      .findAll(".modal-footer button")
      .find((b) => b.text() === "Cancel")!
      .trigger("click");
    await hidden;
  }

  it("asks first, turns it off, says so, and reads their subscriptions and what happened again", async () => {
    await open(METHODS);
    answer(fetchMock, answers({ [`DELETE ${AUTOPAY}`]: left }));
    fetchMock.mockClear();
    await opens();
    expect(dialog().get(".modal-body p").text()).toBe(
      "Nothing is charged by itself from now on: each invoice is emailed to pay. Nobody is emailed that it is off, " +
        "and the saved Visa ••4242 stays. Turning it back on takes Dana, in the portal.",
    );
    expect(
      dialog()
        .findAll(".modal-footer button")
        .map((b) => b.text()),
    ).toEqual(["Cancel", "Turn autopay off"]);
    expect(asked(fetchMock)).toEqual([]);
    const hidden = once("hidden.bs.modal");
    await dialog().get("form").trigger("submit");
    await flushPromises();
    await hidden;
    expect(asked(fetchMock)).toEqual([`DELETE ${AUTOPAY}`, SUBSCRIPTIONS, ACTIVITY]);
    expect(toasts()).toEqual(["Autopay is off for Harbor & Pine Dental."]);
    expect(autopayCard().get(".fw-semibold").text()).toBe("Autopay is off");
    expect(autopayCard().find("button").exists()).toBe(false);
    expect(rows().map((r) => r.get(".badge").text())).toEqual(["Saved, not on autopay", "Saved, not on autopay"]);
    expect(rows().map((r) => r.get("button").element.disabled)).toEqual([false, false]);
  });

  it("says it of a paused autopay without a method, and leaves it on when the server refuses", async () => {
    await open(METHODS, charger, {
      [`GET ${AUTOPAY}`]: staffAutopay({ status: "paused", method: null }),
      [`DELETE ${AUTOPAY}`]: () => json({ error: "You may not do that.", code: "forbidden" }, 403),
    });
    await opens();
    expect(dialog().get(".modal-body p").text()).toBe(
      "Nothing is charged by itself from now on: each invoice is emailed to pay. Nobody is emailed that it is off. " +
        "Turning it back on takes Dana, in the portal.",
    );
    await dialog().get("form").trigger("submit");
    await flushPromises();
    expect(dialog().get(".alert-danger").text()).toBe("You may not do that.");
    await cancels();
    expect(toasts()).toEqual([]);
    expect(autopayCard().get(".fw-semibold").text()).toBe("Autopay is paused");
    // It opens again afresh.
    await opens();
    expect(dialog().find(".alert-danger").exists()).toBe(false);
  });

  it("tells of autopay turned off after the window was closed while it was being turned off", async () => {
    let give: (r: Response) => void = () => {};
    const waiting = new Promise<Response>((resolve) => (give = resolve));
    await open(METHODS, charger, { [`DELETE ${AUTOPAY}`]: () => waiting as unknown as Response });
    await opens();
    await dialog().get("form").trigger("submit");
    await flushPromises();
    expect(dialog().get<HTMLButtonElement>(".modal-footer .btn-danger").element.disabled).toBe(true);
    await cancels();
    expect(toasts()).toEqual([]);
    give(json(left));
    await flushPromises();
    expect(toasts()).toEqual(["Autopay is off for Harbor & Pine Dental."]);
    expect(autopayCard().get(".fw-semibold").text()).toBe("Autopay is off");
  });
});

describe("turning a customer's autopay on with a support code", () => {
  const autopayCard = () => wrapper!.get("[data-test=autopay]");
  const toasts = () => useToastsStore().items.map((t) => t.message);
  // A member of Billing, who may turn autopay on with a code.
  const turner: Staff = { ...charger, permissions: [...charger.permissions, "autopay.turn_on"] };
  const CODE = `POST ${AUTOPAY}/code`;
  const sentCode = {
    sent_to: "office@harborpine.example",
    sent_at: "2026-12-08T15:38:00Z",
    until: "2026-12-08T16:08:00Z",
    tries: 0,
  };
  const waiting = autopayByCode({ code: sentCode });
  const on = staffAutopay({
    agreement: { how: "support_code", agreed_by: "Sam Ortiz", agreed_at: "2026-12-08T15:42:00Z" },
    codes: true,
  });

  const dialog = () =>
    new DOMWrapper([...document.body.querySelectorAll<HTMLElement>(".modal")].find((m) => m.querySelector("form"))!);
  async function once(event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
    await new Promise<void>((resolve) => dialog().element.addEventListener(event, () => resolve(), { once: true }));
    await flushPromises();
  }
  const title = () => dialog().get(".modal-title").text();
  const facts = () =>
    dialog()
      .findAll(".bc-row-line")
      .map((r) =>
        r
          .findAll("span")
          .map((s) => s.text())
          .join(" … "),
      );

  it("tells a role that may how, and offers it while autopay is off and Settings let staff", async () => {
    await open(METHODS, turner, { [`GET ${AUTOPAY}`]: autopayByCode() });
    expect(
      autopayCard()
        .findAll("p")
        .map((p) => p.text()),
    ).toEqual([
      "Managed IT & website care, $950.00 a month, is emailed to billing@harborpine.example to pay. Dana can turn " +
        "autopay on in the portal.",
      "When they ask you to, by phone or in person, turn it on with a support code: BillCycle emails the account " +
        "owner a 6-digit code, they read it back to you, and you enter it.",
    ]);
    expect(autopayCard().get("button.btn-primary").text()).toBe("Turn on with a support code");
    wrapper!.unmount();

    // Nothing saved autopay can charge: it says one is needed first, a PayPal account among them while the customer
    // may save one.
    await open(METHODS, turner, { [`GET ${AUTOPAY}`]: autopayByCode({ by_code: null }) });
    expect(autopayCard().findAll("p")[1]!.text()).toBe(
      "To turn it on with a support code, they first save a card or bank account in the portal that autopay can charge.",
    );
    expect(autopayCard().find("button").exists()).toBe(false);
    wrapper!.unmount();
    await open(METHODS, turner, {
      [`GET ${AUTOPAY}`]: autopayByCode({ by_code: null }),
      "GET /admin/payments/methods/harbor-pine-dental": kept({ paypal: true }),
    });
    expect(autopayCard().findAll("p")[1]!.text()).toBe(
      "To turn it on with a support code, they first save a card, bank account or PayPal account in the portal that " +
        "autopay can charge.",
    );
    wrapper!.unmount();

    // A role that may not, or Settings not letting staff, has neither.
    for (const [me, autopay] of [
      [charger, autopayByCode()],
      [turner, autopayByCode({ codes: false })],
    ] as const) {
      await open(METHODS, me, { [`GET ${AUTOPAY}`]: autopay });
      expect(autopayCard().findAll("p")).toHaveLength(1);
      expect(autopayCard().find("button").exists()).toBe(false);
      wrapper!.unmount();
    }
    wrapper = null;
  });

  it("says PayPal's fee on the first charge to a PayPal account", async () => {
    const pal = byCode({ method: palKept, next: { ...byCode().next!, fee: 3325, amount: 98325 } });
    await open(METHODS, turner, { [`GET ${AUTOPAY}`]: autopayByCode({ by_code: pal }) });
    const shown = once("shown.bs.modal");
    await autopayCard().get("button.btn-primary").trigger("click");
    await shown;
    expect(facts()).toContain("Charged … $983.25, with the PayPal fee");
  });

  it("sends the code, says a wrong one, and turns autopay on with the right one", async () => {
    await open(METHODS, turner, { [`GET ${AUTOPAY}`]: autopayByCode() });
    const shown = once("shown.bs.modal");
    await autopayCard().get("button.btn-primary").trigger("click");
    await shown;
    expect(title()).toBe("Turn on autopay with a support code");
    expect(dialog().get(".modal-body p").text()).toBe(
      "For when Dana Whitfield asks you to turn autopay on. The code BillCycle emails, read back to you, is Dana's " +
        "agreement; without it, autopay stays off.",
    );
    expect(
      dialog()
        .findAll(".modal-body li")
        .map((li) => li.text()),
    ).toEqual([
      "BillCycle emails a 6-digit code to office@harborpine.example, the account owner's address. It works for 30 " +
        "minutes. It goes only to that address, never to one typed here.",
      "Dana reads the code back to you from the email “Your support code”.",
      "You enter it, and autopay is on. Dana is emailed that it is on, and can turn it off in the portal at any time.",
    ]);
    expect(facts()).toEqual([
      "Pays … Managed IT & website care, $950.00 a month",
      "With … Visa ••4242, saved in the portal",
      "Charged … $978.50, with the card fee",
      "When … On the issue date, their choice",
      "First charge … January 1, 2027",
    ]);

    answer(
      fetchMock,
      answers({
        [CODE]: waiting,
        [`PUT ${AUTOPAY}`]: () =>
          json(
            {
              error: "That is not the code. It can be tried 4 more times.",
              code: "support_code_wrong",
              details: { field: "code", tries_left: 4 },
            },
            422,
          ),
      }),
    );
    fetchMock.mockClear();
    await dialog().get("form").trigger("submit");
    await flushPromises();
    expect(asked(fetchMock)).toEqual([CODE, SUBSCRIPTIONS, ACTIVITY]);
    expect(title()).toBe("Enter the support code");
    expect(dialog().get(".alert-info span").text()).toMatch(
      /^Sent to office@harborpine\.example at .+\. It works until .+\.$/,
    );
    expect(dialog().get(".form-text").text()).toBe("The 6 digits Dana reads back to you.");
    expect(
      dialog()
        .findAll(".modal-body li")
        .map((li) => li.text()),
    ).toEqual([
      "A wrong code says so, and can be tried again, 5 times in all.",
      "After 5 wrong tries, or after 30 minutes, the code stops working: send a new one, and the old one never works again.",
      "Nothing changes until the right code is entered.",
    ]);

    await dialog().get("input").setValue("000 000");
    await dialog().get("form").trigger("submit");
    await flushPromises();
    expect(dialog().get(".invalid-feedback").text()).toBe("That is not the code. It can be tried 4 more times.");
    expect(dialog().get("input").classes()).toContain("is-invalid");

    // A new code: the old one ends, and the window says it is on its way.
    await dialog().get(".alert-info button").trigger("click");
    await flushPromises();
    expect(toasts()).toEqual(["A new code is on its way to office@harborpine.example."]);
    expect(dialog().find(".invalid-feedback").exists()).toBe(false);

    answer(fetchMock, answers({ [`PUT ${AUTOPAY}`]: on }));
    fetchMock.mockClear();
    // Typed in the wide digits a Japanese keyboard gives, and sent as any other types them.
    await dialog().get("input").setValue("４８１\u3000２０７");
    const hidden = once("hidden.bs.modal");
    await dialog().get("form").trigger("submit");
    await flushPromises();
    await hidden;
    expect(asked(fetchMock)).toEqual([`PUT ${AUTOPAY}`, SUBSCRIPTIONS, ACTIVITY]);
    expect(sent(fetchMock, `PUT ${AUTOPAY}`)).toEqual({ code: "481 207" });
    // The toast leads in bold with autopay on, then says who was emailed.
    const toast = useToastsStore().items.at(-1);
    expect([toast?.message, toast?.detail]).toEqual([
      "Autopay is on for Harbor & Pine Dental.",
      "Dana Whitfield was emailed “Autopay is on for your subscription”.",
    ]);
    expect(autopayCard().get(".fw-semibold").text()).toBe("Autopay is on");
  });

  it("says autopay is on after the window was closed while the code was being checked", async () => {
    let release: (r: Response) => void = () => {};
    const shown = new Promise<void>((resolve) =>
      document.body.addEventListener("shown.bs.modal", () => resolve(), { once: true }),
    );
    await open(`${METHODS}?code`, turner, {
      [`GET ${AUTOPAY}`]: waiting,
      [`PUT ${AUTOPAY}`]: () => new Promise<Response>((resolve) => (release = resolve)) as unknown as Response,
    });
    await shown;
    await dialog().get("input").setValue("481 207");
    await dialog().get("form").trigger("submit");
    await flushPromises();
    const hidden = once("hidden.bs.modal");
    await dialog().get('[data-bs-dismiss="modal"]').trigger("click");
    await hidden;
    expect(toasts()).toEqual([]);
    release(json(on));
    await flushPromises();
    expect(toasts()).toEqual(["Autopay is on for Harbor & Pine Dental."]);
    expect(autopayCard().get(".fw-semibold").text()).toBe("Autopay is on");
  });

  it("opens with the code waiting while one works, and says one that no longer does", async () => {
    await open(`${METHODS}?code`, turner, {
      [`GET ${AUTOPAY}`]: waiting,
      [`PUT ${AUTOPAY}`]: () =>
        json({ error: "The code no longer works. Send a new one.", code: "support_code_expired" }, 410),
    });
    await flushPromises();
    expect(title()).toBe("Enter the support code");
    await dialog().get("input").setValue("481 207");
    await dialog().get("form").trigger("submit");
    await flushPromises();
    expect(dialog().get(".alert-danger").text()).toBe("The code no longer works. Send a new one.");
  });
});
