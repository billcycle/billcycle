// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import { autopayOff, autopayOn, said as agreeTo, visa } from "@/features/portal-autopay/__tests__/autopay";
import type { Autopay } from "@/features/portal-autopay/api";
import AutopayCard from "@/features/portal-autopay/components/AutopayCard.vue";
import type { PayPalBack } from "@/features/portal-methods/composables/useSavePayPal";
import type { SavedMethod } from "@/features/portal-pay/api";
import { care, today } from "@/features/portal-subscriptions/__tests__/subscriptions";
import type { SubscriptionPage } from "@/features/portal-subscriptions/api";
import { firstStart, useBusinessStore } from "@/stores/business";
import { useToastsStore } from "@/stores/toasts";

const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  document.body.innerHTML = "";
});

const carePage: SubscriptionPage = { ...care, invoices: [], this_year: 12, today };

async function open(
  autopay: Autopay,
  more: Answers = {},
  sub = carePage,
  viewing = false,
  payPalBack: PayPalBack | null = null,
  manage = true,
  turnOn = false,
): Promise<VueWrapper> {
  answer(fetchMock, more);
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", name: "portal-subscription", component: { template: "<p>page</p>" } },
      { path: "/payment-methods", name: "portal-methods", component: { template: "<p>page</p>" } },
    ],
  });
  await router.push("/");
  wrapper = mount(AutopayCard, {
    props: { autopay, sub, viewing, business: "Fjord Works", payPalBack, manage, turnOn },
    global: { plugins: [router] },
  });
  await flushPromises();
  return wrapper;
}

// said is what an element reads as: its pieces of text a space apart, as a screen shows them.
function said(w: { element: Node }): string {
  const walker = document.createTreeWalker(w.element, NodeFilter.SHOW_TEXT);
  const pieces: string[] = [];
  for (let n = walker.nextNode(); n; n = walker.nextNode()) {
    const piece = (n.textContent ?? "").replace(/\s+/g, " ").trim();
    if (piece) {
      pieces.push(piece);
    }
  }
  return pieces.join(" ");
}
const card = () => wrapper!.get('[data-test="autopay"]');
const choices = () =>
  card()
    .findAll(".form-check")
    .map((c) => said(c));
// button is the button named name in w: the card, or a window over it.
const button = (w: { findAll(selector: string): DOMWrapper<Element>[] }, name: string) =>
  w.findAll("button").find((b) => said(b) === name)!;
// The window titled title, which the card puts over the page.
const modal = (title: string) =>
  new DOMWrapper(
    [...document.body.querySelectorAll<HTMLElement>(".modal")].find(
      (m) => m.querySelector(".modal-title")?.textContent === title,
    )!,
  );
async function once(m: DOMWrapper<HTMLElement>, event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => m.element.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
// opened waits for the next window to open, the one the card opens as it is shown; turning is Turning autopay on.
const opened = () =>
  new Promise<void>((resolve) => document.body.addEventListener("shown.bs.modal", () => resolve(), { once: true }));
const turning = () => modal("Pay Website care automatically");
const toasts = () => useToastsStore().items.map((t) => [t.kind, t.message]);
const PUT = "PUT /portal/autopay";
const DELETE = "DELETE /portal/autopay";

describe("the Autopay card", () => {
  it("says what pays each invoice, when it charges, what was agreed, and the ways to change it", async () => {
    await open(autopayOn);
    expect(card().get(".card-header h2").text()).toBe("Autopay");
    expect(said(card().get(".card-body > .d-flex"))).toBe(
      "Autopay is on Visa ••4242 pays each invoice of this subscription.",
    );
    expect(said(card().get("legend"))).toBe("When it charges");
    expect(choices()).toEqual([
      "The day each invoice is issued · next Jan 1, 2027",
      "Its due date, 15 days later · next Jan 16, 2027",
    ]);
    expect(
      card()
        .findAll<HTMLInputElement>("input[type=radio]")
        .map((r) => r.element.checked),
    ).toEqual([true, false]);
    expect(said(card().get('[data-test="agreed"]'))).toBe(
      "What you agreed to You let Fjord Works charge Visa ••4242 for each of your subscription invoices on the day " +
        "it is issued. You can turn this off at any time in the portal. A 3% card fee is added to each card " +
        "payment. A bank account has none.",
    );
    expect(card().get("a").text()).toBe("Use another method");
    expect(card().get("a").attributes("href")).toBe("/payment-methods");
    expect(button(card(), "Turn off autopay").exists()).toBe(true);
  });

  it("agrees to the other day as it is chosen, in the words that follow it", async () => {
    const now: Autopay = {
      ...autopayOn,
      charge_on: "due",
      agreement: { ...autopayOn.agreement!, words: agreeTo("Visa ••4242", "on its due date"), charge_on: "due" },
    };
    await open(autopayOn, { [PUT]: now });
    await card().findAll("input[type=radio]")[1]!.setValue(true);
    await flushPromises();
    expect(sent(fetchMock, PUT)).toEqual({
      method_id: 3,
      charge_on: "due",
      words: agreeTo("Visa ••4242", "on its due date"),
    });
    expect(wrapper!.emitted("changed")).toEqual([[now]]);
    expect(toasts()).toEqual([["success", "Autopay now charges each invoice on its due date."]]);
  });

  it("says why a day was not agreed to, and keeps the one it had", async () => {
    await open(autopayOn, {
      [PUT]: () =>
        json(
          {
            error: "What you agree to has changed. Read it again before you turn autopay on.",
            code: "words_changed",
            details: { words: "I agree." },
          },
          409,
        ),
    });
    await card().findAll("input[type=radio]")[1]!.setValue(true);
    await flushPromises();
    expect(said(card().get(".alert-danger"))).toBe(
      "What you agree to has changed. Read it again before you turn autopay on.",
    );
    expect(
      card()
        .findAll<HTMLInputElement>("input[type=radio]")
        .map((r) => r.element.checked),
    ).toEqual([true, false]);
    expect(wrapper!.emitted("changed")).toBeUndefined();
  });

  it("offers neither day for a method autopay may charge no longer, which has no words to agree to", async () => {
    await open({ ...autopayOn, charge_on: "due", methods: [], words: autopayOff.words });
    const days = card().findAll<HTMLInputElement>("input[type=radio]");
    expect(days.map((r) => r.element.disabled)).toEqual([true, true]);
    expect(days.map((r) => r.element.checked)).toEqual([false, true]);
    // The rest can still be put right.
    expect(card().get("a").text()).toBe("Use another method");
    expect(button(card(), "Turn off autopay").attributes("disabled")).toBeUndefined();
  });

  it("follows the day agreed to elsewhere", async () => {
    await open(autopayOn);
    await wrapper!.setProps({ autopay: { ...autopayOn, charge_on: "due" } });
    expect(
      card()
        .findAll<HTMLInputElement>("input[type=radio]")
        .map((r) => r.element.checked),
    ).toEqual([false, true]);
    expect(asked(fetchMock)).toEqual([]);
  });

  it("says the day an Admin fixed for everyone in place of the choice", async () => {
    await open({ ...autopayOn, fixed: true, charge_on: "due" });
    expect(card().findAll("input[type=radio]")).toHaveLength(0);
    expect(said(card().get("fieldset"))).toBe("When it charges Fjord Works charges every invoice on its due date.");
    await wrapper!.setProps({ business: "" });
    expect(said(card().get("fieldset"))).toBe("When it charges Every invoice is charged on its due date.");
  });

  it("leaves out when the next charge comes while no invoice is", async () => {
    await open(autopayOn, {}, { ...carePage, next: null });
    expect(choices()).toEqual(["The day each invoice is issued", "Its due date"]);
  });

  it("says an invoice due on receipt is charged the same day either way", async () => {
    await open(autopayOn, {}, { ...carePage, next: { ...care.next!, due_on: care.next!.on } });
    expect(choices()).toEqual([
      "The day each invoice is issued · next Jan 1, 2027",
      "Its due date, the day it is issued · next Jan 1, 2027",
    ]);
  });

  it("turns autopay off once asked, which emails nobody, and says so", async () => {
    await open(autopayOn, { [DELETE]: autopayOff });
    const off = modal("Turn off autopay?");
    const shown = once(off, "shown.bs.modal");
    await button(card(), "Turn off autopay").trigger("click");
    await shown;
    expect(said(off.get(".modal-body"))).toBe(
      "Visa ••4242 stops paying your subscription invoices. Each invoice then waits for you to pay it. Visa ••4242 " +
        "stays saved in Payment methods.",
    );
    expect(off.findAll(".modal-footer button").map((b) => said(b))).toEqual(["Keep autopay", "Turn off autopay"]);
    await off.get("form").trigger("submit");
    await flushPromises();
    expect(asked(fetchMock)).toEqual([DELETE]);
    expect(wrapper!.emitted("changed")).toEqual([[autopayOff]]);
    expect(toasts()).toEqual([["success", "Autopay is off. Each invoice waits for you to pay it."]]);
  });

  it("is turned off once, however quickly it is pressed again, and stays on when its window is closed", async () => {
    await open(autopayOn, { [DELETE]: autopayOff });
    const off = modal("Turn off autopay?");
    const shown = once(off, "shown.bs.modal");
    await button(card(), "Turn off autopay").trigger("click");
    await shown;
    const hidden = once(off, "hidden.bs.modal");
    await button(off, "Keep autopay").trigger("click");
    await hidden;
    expect(asked(fetchMock)).toEqual([]);

    const again = once(off, "shown.bs.modal");
    await button(card(), "Turn off autopay").trigger("click");
    await again;
    void off.get("form").trigger("submit");
    await off.get("form").trigger("submit");
    expect(said(off.get("button[type=submit]"))).toBe("Turning off…");
    await flushPromises();
    expect(asked(fetchMock)).toEqual([DELETE]);
  });

  it("says why it was not turned off", async () => {
    await open(autopayOn, { [DELETE]: () => json({ error: "The server could not answer.", code: "internal" }, 500) });
    await button(card(), "Turn off autopay").trigger("click");
    await modal("Turn off autopay?").get("form").trigger("submit");
    await flushPromises();
    expect(toasts()).toEqual([["danger", "The server could not answer."]]);
    expect(wrapper!.emitted("changed")).toBeUndefined();
  });

  it("offers to turn autopay on while it is off", async () => {
    await open(autopayOff);
    expect(said(card().get(".card-body"))).toBe("Autopay is off Each invoice waits for you to pay it. Turn on autopay");
    const turning = modal("Pay Website care automatically");
    const shown = once(turning, "shown.bs.modal");
    await button(card(), "Turn on autopay").trigger("click");
    await shown;
    expect(turning.element.classList.contains("show")).toBe(true);
  });

  it("is changed by nobody here while autopay is turned off in the portal, which says whom to write to", async () => {
    useBusinessStore().facts = {
      name: "Fjord Works",
      email: "billing@fjord.example",
      phone: "",
      version: "1.0.0",
      site: "billing.fjord.example",
      time_zone: "",
      brand: null,
      portal: { ...firstStart, autopay: false },
      notice: "",
      can_pay: false,
    };
    await open(autopayOff);
    expect(card().findAll("button")).toHaveLength(0);
    expect(card().get('[data-test="turned-off"]').text()).toBe(
      "To turn autopay on or off, write to billing@fjord.example: Fjord Works does it for you.",
    );
    wrapper!.unmount();
    await open(autopayOn);
    expect(card().findAll("button")).toHaveLength(0);
    expect(card().find('input[type="radio"]').exists()).toBe(false);
    expect(card().find('[data-test="turned-off"]').exists()).toBe(true);
    // One whose role does not manage autopay is told nothing of whom to write to: it is not theirs to ask.
    wrapper!.unmount();
    await open(autopayOff, {}, carePage, false, null, false);
    expect(card().find('[data-test="turned-off"]').exists()).toBe(false);
  });

  it("cannot be turned on with a new method while saving is turned off, only with one saved", async () => {
    useBusinessStore().facts = {
      name: "Fjord Works",
      email: "billing@fjord.example",
      phone: "",
      version: "1.0.0",
      site: "billing.fjord.example",
      time_zone: "",
      brand: null,
      portal: { ...firstStart, save_methods: false },
      notice: "",
      can_pay: false,
    };
    await open({ ...autopayOff, methods: [] });
    expect(button(card(), "Turn on autopay").attributes("disabled")).toBeDefined();
  });

  it("cannot be turned on with no way to save a method and none saved", async () => {
    await open({ ...autopayOff, ready: false, kinds: [] });
    expect(button(card(), "Turn on autopay").attributes("disabled")).toBeDefined();
    wrapper!.unmount();
    // A PayPal account can still be saved for it while Stripe can't save a card.
    await open({ ...autopayOff, ready: false, kinds: ["paypal"] });
    expect(button(card(), "Turn on autopay").attributes("disabled")).toBeUndefined();
    wrapper!.unmount();
    // Nor can a card that has run out be charged, while another saved one can.
    const gone: SavedMethod = { ...visa, id: 5, last4: "0005", exp_year: 2020 };
    await open({ ...autopayOff, ready: false, kinds: [], methods: [gone] });
    expect(button(card(), "Turn on autopay").attributes("disabled")).toBeDefined();
    wrapper!.unmount();
    await open({ ...autopayOff, ready: false, kinds: [], methods: [gone, visa] });
    expect(button(card(), "Turn on autopay").attributes("disabled")).toBeUndefined();
  });

  it.each([
    ["opens for an address that asks for it", autopayOff, carePage, true],
    ["stays closed while autopay is on already", autopayOn, carePage, false],
    ["stays closed while there is nothing to charge", { ...autopayOff, ready: false }, carePage, false],
  ] as const)("Turning autopay on %s", async (_, autopay, sub, opens) => {
    const shown = opened();
    await open(autopay, {}, sub, false, null, true, true);
    if (opens) {
      await shown;
    }
    expect(turning().classes().includes("show")).toBe(opens);
  });

  it("asks nothing of Turning autopay on for a subscription that has ended", async () => {
    await open(autopayOff, {}, { ...carePage, status: "ended", next: null }, false, null, true, true);
    expect(document.body.textContent).not.toContain("Pay Website care automatically");
  });

  it("says autopay waits for a method once the one it charged went, and offers to choose one or turn it off", async () => {
    await open({ ...autopayOn, status: "paused", method: null, agreement: null });
    expect(said(card().get(".card-body"))).toBe(
      "Autopay is waiting for a method The card or bank account it charged is gone. Choose another, and autopay " +
        "goes on paying each invoice. Choose a method Turn off autopay",
    );
    const turning = modal("Pay Website care automatically");
    const shown = once(turning, "shown.bs.modal");
    await button(card(), "Choose a method").trigger("click");
    await shown;
    const hidden = once(turning, "hidden.bs.modal");
    await button(turning, "Cancel").trigger("click");
    await hidden;
    const off = modal("Turn off autopay?");
    const asks = once(off, "shown.bs.modal");
    await button(card(), "Turn off autopay").trigger("click");
    await asks;
    expect(said(off.get(".modal-body"))).toBe("Each invoice then waits for you to pay it.");
  });

  // A decline pauses it too, and the card names the invoice, in the same words whether or not autopay may charge a
  // PayPal account.
  it.each([
    ["a card or bank account", ["card", "bank_account"]],
    ["a PayPal account too", ["card", "paypal", "bank_account"]],
  ] as const)(
    "says autopay waits for a method once its last try at an invoice was declined, naming it, with %s to choose",
    async (_, kinds) => {
      await open({
        ...autopayOn,
        status: "paused",
        method: null,
        agreement: null,
        kinds: [...kinds],
        gave_up: "INV-2026-0434",
      });
      expect(said(card().get(".card-body"))).toBe(
        "Autopay is waiting for a method The last try at INV-2026-0434 was declined. Choose another method, and " +
          "autopay goes on paying each invoice. Choose a method Turn off autopay",
      );
    },
  );

  // Settings pauses it too, though the method it charged stays saved: the card says what it is kept from, by the
  // business's name once it has one, and offers the same way on.
  it.each([
    ["bank accounts", "bank_account", "Fjord Works", "Fjord Works no longer charges bank accounts by autopay."],
    ["PayPal accounts", "paypal", "Fjord Works", "Fjord Works no longer charges PayPal accounts by autopay."],
    ["bank accounts, for a business with no name", "bank_account", "", "Autopay no longer charges bank accounts."],
    ["PayPal accounts, for a business with no name", "paypal", "", "Autopay no longer charges PayPal accounts."],
    ["a currency", "currency", "Fjord Works", "The method it charged can't pay invoices in your currency."],
  ] as const)("says autopay waits for another method while it is kept from %s", async (_, by, business, why) => {
    await open({ ...autopayOn, status: "paused", method: null, agreement: null, left_out: by });
    await wrapper!.setProps({ business });
    const choose = by === "currency" ? "Choose another" : "Choose another method";
    expect(said(card().get(".card-body"))).toBe(
      `Autopay is waiting for a method ${why} ${choose}, and autopay goes on paying each invoice. ` +
        "Choose a method Turn off autopay",
    );
  });

  it("has nothing more to pay for a subscription that has ended, or that the customer cancelled", async () => {
    await open(autopayOn, {}, { ...carePage, status: "ended", next: null });
    expect(said(card().get(".card-body .fw-semibold"))).toBe("Autopay has nothing more to pay");
    // The line runs on into its link, so it is read whole: said would part the link from its full stop.
    expect(card().get(".card-body .small").text()).toBe(
      "Visa ••4242 is not charged for this subscription again. It stays saved in Payment methods.",
    );
    // Payment methods is the way to it, as drawn.
    expect(card().get(".card-body a").attributes("href")).toBe("/payment-methods");
    expect(document.body.textContent).not.toContain("Pay Website care automatically");
    wrapper!.unmount();
    await open(
      autopayOn,
      {},
      {
        ...carePage,
        next: null,
        cancelled: { at: "2026-12-13T13:40:00Z", ends_on: "2026-12-31" },
      },
    );
    expect(said(card().get(".card-body"))).toContain("Autopay has nothing more to pay");
  });

  it("says the charge still to come for what an ended or cancelled one sent, which stays owed", async () => {
    const cancelled = {
      ...carePage,
      next: null,
      cancelled: { at: "2026-12-13T13:40:00Z", ends_on: "2026-12-31" },
      pending: { invoice: "INV-2026-0412", amount: 95000, on: "2026-12-16" },
    };
    await open(autopayOn, {}, cancelled);
    expect(said(card().get('[data-test="owed"]'))).toBe(
      "Autopay still pays what is owed It will charge $978.50 to Visa ••4242 on Dec 16, for INV-2026-0412, with the " +
        "3% card fee. This subscription sends no more invoices.",
    );
    expect(card().find(".bi-check-circle-fill.text-success").exists()).toBe(true);
    expect(card().find("button").exists()).toBe(false);
    wrapper!.unmount();
    // A bank account has no fee, and an ended one's tried again in the new year is said with its year.
    const bank = { ...autopayOn.method!, id: 5, method: "bank_account" as const, brand: "", bank: "Ledyard Bank" };
    await open(
      { ...autopayOn, method: bank },
      {},
      { ...cancelled, status: "ended", cancelled: null, pending: { ...cancelled.pending, on: "2027-01-04" } },
    );
    expect(said(card().get('[data-test="owed"] .small'))).toBe(
      "It will charge $950.00 to Ledyard Bank ••4242 on Jan 4, 2027, for INV-2026-0412. This subscription sends no " +
        "more invoices.",
    );
    wrapper!.unmount();
    // With autopay off, or the subscription taken off it, the invoice is paid by hand: autopay has nothing to pay.
    for (const [a, sub] of [
      [autopayOff, cancelled],
      [autopayOn, { ...cancelled, charge_itself: false }],
    ] as const) {
      await open(a, {}, sub);
      expect(card().find('[data-test="owed"]').exists()).toBe(false);
      expect(said(card().get(".card-body"))).toContain("Autopay has nothing more to pay");
      wrapper!.unmount();
    }
    wrapper = null;
  });

  it("says a subscription staff took off autopay is emailed to pay, with nothing to press", async () => {
    await open(autopayOn, {}, { ...carePage, charge_itself: false });
    expect(said(card().get(".card-body"))).toBe(
      "Autopay is off for this subscription Fjord Works emails each invoice of this subscription for you to pay. " +
        "Autopay pays your other subscriptions with Visa ••4242.",
    );
    expect(card().find(".bi-dash-circle").exists()).toBe(true);
    expect(card().find("button").exists()).toBe(false);
    wrapper!.unmount();
    // While autopay waits for a method, there is none to name.
    await open(
      { ...autopayOn, status: "paused", method: null, agreement: null },
      {},
      { ...carePage, charge_itself: false },
    );
    expect(said(card().get(".card-body"))).toBe(
      "Autopay is off for this subscription Fjord Works emails each invoice of this subscription for you to pay.",
    );
    // Before the business has a name, the invoices are emailed all the same.
    await wrapper!.setProps({ business: "" });
    expect(said(card().get(".card-body"))).toBe(
      "Autopay is off for this subscription Each invoice of this subscription is emailed for you to pay.",
    );
    wrapper!.unmount();
    await open(autopayOn, {}, { ...carePage, charge_itself: false });
    await wrapper!.setProps({ business: "" });
    expect(said(card().get(".card-body"))).toBe(
      "Autopay is off for this subscription Each invoice of this subscription is emailed for you to pay. " +
        "Autopay pays your other subscriptions with Visa ••4242.",
    );
  });

  it("tells a person whose role does not manage autopay where it stands, with nothing to press or choose", async () => {
    await open(autopayOn, {}, carePage, false, null, false);
    expect(said(card().get("fieldset"))).toBe(
      "When it charges Fjord Works charges every invoice on the day it is issued.",
    );
    expect(card().findAll("input")).toHaveLength(0);
    expect(card().findAll("a, button")).toHaveLength(0);
    expect(card().find('[data-test="agreed"]').exists()).toBe(true);
    wrapper!.unmount();

    for (const a of [autopayOff, { ...autopayOn, status: "paused" as const, method: null, agreement: null }]) {
      await open(a, {}, carePage, false, null, false);
      expect(card().findAll("a, button")).toHaveLength(0);
      wrapper!.unmount();
    }
    expect(document.body.textContent).not.toContain("Pay Website care automatically");

    // Payment methods is named, not linked, once the subscription has ended.
    await open(autopayOn, {}, { ...carePage, status: "ended", next: null }, false, null, false);
    expect(card().get(".card-body .small").text()).toBe(
      "Visa ••4242 is not charged for this subscription again. It stays saved in Payment methods.",
    );
    expect(card().find("a").exists()).toBe(false);
  });

  it("shows staff viewing the portal everything, with every button and choice off", async () => {
    await open(autopayOn, {}, carePage, true);
    expect(
      card()
        .findAll("input[type=radio]")
        .every((r) => r.attributes("disabled") !== undefined),
    ).toBe(true);
    expect(card().find("a").exists()).toBe(false);
    expect(button(card(), "Use another method").attributes("disabled")).toBeDefined();
    expect(button(card(), "Turn off autopay").attributes("disabled")).toBeDefined();
    wrapper!.unmount();
    await open(autopayOff, {}, carePage, true);
    expect(button(card(), "Turn on autopay").attributes("disabled")).toBeDefined();
  });
});

// Back from PayPal's page, where the customer went from Turning autopay on to save their PayPal account for it.
const SETUP = "POST /portal/payment-methods/setups/ref-care";
const stay: SavedMethod = {
  id: 12,
  method: "paypal",
  brand: "",
  bank: "",
  last4: "",
  exp_month: 0,
  exp_year: 0,
  email: "stay@blueheroninn.example",
  saved_at: "2026-12-16T15:21:00Z",
};
const palOff: Autopay = { ...autopayOff, kinds: ["card", "paypal", "bank_account"] };
const palOn: Autopay = { ...palOff, status: "on", method: stay, methods: [stay] };

describe("back from PayPal's page", () => {
  it("says autopay is on with the PayPal account PayPal saved", async () => {
    await open(palOff, { [SETUP]: stay, "GET /portal/autopay": palOn }, carePage, false, {
      saving: "ref-care",
      left: false,
    });
    expect(asked(fetchMock)).toEqual([SETUP, "GET /portal/autopay"]);
    expect(sent(fetchMock, SETUP)).toEqual({ replaces: 0 });
    expect(toasts()).toEqual([["success", "Autopay is on. PayPal pays each invoice of this subscription."]]);
    expect(wrapper!.emitted("changed")).toEqual([[palOn]]);
    expect(turning().classes()).not.toContain("show");
  });

  it("opens Turning autopay on again with PayPal chosen, saying PayPal didn't save it", async () => {
    const shown = opened();
    await open(
      palOff,
      {
        [SETUP]: () =>
          json(
            {
              error: "PayPal didn't save your PayPal account. Nothing was saved.",
              code: "payment_failed",
              details: { code: "instrument_declined" },
            },
            402,
          ),
      },
      carePage,
      false,
      { saving: "ref-care", left: false },
    );
    await shown;
    expect(turning().classes()).toContain("show");
    expect(turning().get<HTMLInputElement>(".bc-method input:checked").element.value).toBe("-1");
    expect(said(turning().get(".alert-danger"))).toBe(
      "PayPal didn't save your PayPal account. Nothing was saved. Try again with PayPal, or add a card or bank account.",
    );
    expect(toasts()).toEqual([]);
  });

  it("opens Turning autopay on again with PayPal chosen, saying the customer left PayPal, asking after nothing", async () => {
    const shown = opened();
    await open(palOff, {}, carePage, false, { saving: "ref-care", left: true });
    await shown;
    expect(asked(fetchMock)).toEqual([]);
    expect(turning().get<HTMLInputElement>(".bc-method input:checked").element.value).toBe("-1");
    expect(said(turning().get(".alert-info"))).toBe("You left PayPal before saving. Nothing was saved.");
    // Opened again from the card, it starts afresh.
    const hidden = once(turning(), "hidden.bs.modal");
    await button(turning(), "Cancel").trigger("click");
    await hidden;
    const again = once(turning(), "shown.bs.modal");
    await button(card(), "Turn on autopay").trigger("click");
    await again;
    expect(turning().find(".alert-info").exists()).toBe(false);
    expect(turning().get<HTMLInputElement>(".bc-method input:checked").element.value).toBe("0");
  });
});

describe("a PayPal account on autopay", () => {
  it("says PayPal's fee on what autopay still charges it, and names one among what may have gone", async () => {
    const onPal: Autopay = { ...palOn, paypal_fee: { percent: 3.5, fixed: 0 } };
    await open(
      onPal,
      {},
      {
        ...carePage,
        next: null,
        cancelled: { at: "2026-12-13T13:40:00Z", ends_on: "2026-12-31" },
        pending: { invoice: "INV-2026-0412", amount: 95000, on: "2026-12-16" },
      },
    );
    expect(said(card().get('[data-test="owed"] .small'))).toBe(
      "It will charge $983.25 to PayPal on Dec 16, for INV-2026-0412, with the 3.5% PayPal fee. This subscription " +
        "sends no more invoices.",
    );
    wrapper!.unmount();
    await open({ ...palOff, status: "paused" });
    expect(said(card().get(".card-body .small"))).toBe(
      "The card, bank account or PayPal account it charged is gone. Choose another, and autopay goes on paying each " +
        "invoice.",
    );
  });
});
