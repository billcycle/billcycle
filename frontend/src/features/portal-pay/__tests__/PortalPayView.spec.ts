// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { anyWay, dana, jamie, viewed } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import { fakeStripe } from "@/__tests__/stripe";
import PageView from "@/components/PageView.vue";
import type { Owing, SavedMethod, ToPay } from "@/features/portal-pay/api";
import PortalPayView from "@/features/portal-pay/PortalPayView.vue";
import { stripeFor } from "@/features/portal-pay/stripe";
import { firstStart, useBusinessStore, type Portal } from "@/stores/business";
import { usePortalSessionStore } from "@/stores/portalSession";
import { useToastsStore } from "@/stores/toasts";
import { leaveFor } from "@/utils/leave";

vi.mock("@/features/portal-pay/stripe", () => ({ stripeFor: vi.fn() }));
vi.mock("@/utils/leave", () => ({ leaveFor: vi.fn() }));

const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  // Stripe.js is loading until a test says it has loaded.
  vi.mocked(stripeFor).mockReturnValue(new Promise(() => {}));
  usePortalSessionStore().me = dana;
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.mocked(stripeFor).mockReset();
  vi.mocked(leaveFor).mockClear();
  vi.unstubAllGlobals();
});

// What Harbor & Pine Dental can pay, as the drawing has it: two open invoices, a 3% card fee, part payments of $50.00
// at least, and Stripe taking payments.
const harbor: ToPay = {
  ready: true,
  provider: "stripe",
  publishable_key: "pk_test_51Pharbor",
  currency: "USD",
  owed: 429480,
  invoices: [
    { number: "INV-2026-0406", title: "Workstation replacements", due_on: "2026-12-18", owed: 233730, ...anyWay },
    {
      number: "INV-2026-0435",
      title: "Patient portal integration, November",
      due_on: "2027-01-02",
      owed: 195750,
      ...anyWay,
    },
  ],
  not_online: [],
  methods: ["card", "bank_account"],
  card_fee: { percent: 3, fixed: 0, wording: "" },
  paypal_fee: { percent: 3.5, fixed: 0, wording: "" },
  least: 5000,
  saved: [],
  paypal_saving: false,
  fees_off: false,
};

const Page = { template: "<p>page</p>" };
let router: Router;
async function open(
  toPay: ToPay | (() => Response) = harbor,
  more: Answers = {},
  at = "/pay",
  portal: Portal = firstStart,
): Promise<VueWrapper> {
  useBusinessStore().facts = {
    name: "Fjord Works",
    email: "billing@fjord.example",
    phone: "",
    version: "1.0.0",
    site: "billing.fjord.example",
    time_zone: "",
    brand: null,
    portal,
    notice: "",
    can_pay: false,
  };
  answer(fetchMock, { "GET /portal/pay": toPay, ...more });
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/pay", name: "portal-pay", component: PortalPayView },
      { path: "/invoices", name: "portal-invoices", component: Page },
      { path: "/invoices/:number", name: "portal-invoice", component: Page },
      { path: "/payment-methods", name: "portal-methods", component: Page },
      { path: "/paid/:number", name: "portal-paid", component: Page },
    ],
  });
  await router.push(at);
  wrapper = mount(PortalPayView, { global: { plugins: [router] } });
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
// summary is the summary's lines, as they read.
const summary = (w: VueWrapper) => w.findAll(".bc-row-line").map((l) => said(l));
const figure = (w: VueWrapper) => w.get(".bc-figure-plain").text();
const payButton = (w: VueWrapper) => w.get("button.btn-primary");
const tab = (w: VueWrapper, name: string) => w.findAll(".bc-paytab").find((l) => l.text().startsWith(name))!;

describe("paying invoices", () => {
  it("starts with every open invoice ticked, all of it, by card, with the fee shown before anything is charged", async () => {
    const w = await open();
    expect(w.get("h1").text()).toBe("Pay invoices");
    expect(said(w.get(".bc-head"))).toContain("2 invoices · $4,294.80 due");
    expect(w.findAll('input[type="checkbox"]').map((c) => (c.element as HTMLInputElement).checked)).toEqual([
      true,
      true,
    ]);
    expect(said(w.findAll(".list-group-item")[0]!)).toBe(
      "INV-2026-0406 Workstation replacements · due Dec 18 $2,337.30",
    );
    expect(said(tab(w, "Card"))).toBe("Card +3% fee");
    expect(tab(w, "Card").classes()).toContain("on");
    expect(said(tab(w, "US bank account"))).toBe("US bank account No fee");
    expect(figure(w)).toBe("$4,423.64");
    expect(summary(w)).toEqual([
      "INV-2026-0406 $2,337.30",
      "INV-2026-0435 $1,957.50",
      "Card processing fee, 3% $128.84",
      "Total $4,423.64",
    ]);
    expect(said(payButton(w))).toBe("Pay $4,423.64");
    expect(said(w.get(".col-lg-5 p.small"))).toBe("A bank account has no fee: it would save you $128.84 here.");
    expect(said(w.get(".bc-secure"))).toBe("Card and bank details go straight to Stripe. Fjord Works never sees them.");
  });

  it("says whom to write to while paying is turned off, and asks the server nothing", async () => {
    const w = await open(harbor, {}, "/pay", { ...firstStart, pay: false });
    expect(w.get('[data-test="turned-off"]').text()).toBe(
      "To pay, write to billing@fjord.example: Fjord Works takes payment for you.",
    );
    expect(w.find('input[type="checkbox"]').exists()).toBe(false);
    expect(asked(fetchMock)).not.toContain("GET /portal/pay");
  });

  it("drops the fee by bank account, and says it takes days to clear", async () => {
    const w = await open();
    await tab(w, "US bank account").get("input").setValue();
    expect(tab(w, "US bank account").classes()).toContain("on");
    expect(figure(w)).toBe("$4,294.80");
    expect(summary(w)).toEqual([
      "INV-2026-0406 $2,337.30",
      "INV-2026-0435 $1,957.50",
      "Bank account No fee",
      "Total $4,294.80",
    ]);
    expect(said(w.get(".col-lg-5 p.small"))).toBe(
      "A bank payment takes about four business days to clear. Your invoices show it as clearing until then.",
    );
    expect(said(w.get(".col-lg-7"))).toContain("Paying doesn't save this bank account.");
  });

  it("pays only the invoices ticked", async () => {
    const w = await open();
    await w.findAll('input[type="checkbox"]')[0]!.setValue(false);
    expect(summary(w)).toEqual(["INV-2026-0435 $1,957.50", "Card processing fee, 3% $58.73", "Total $2,016.23"]);
    expect(w.get("label.form-check-label").text()).toBe("All of it, $1,957.50");
  });

  it("starts with only the invoice it was opened for ticked, or every one when that one is not owed", async () => {
    let w = await open(harbor, {}, "/pay?invoice=INV-2026-0435");
    expect(w.findAll('input[type="checkbox"]').map((c) => (c.element as HTMLInputElement).checked)).toEqual([
      false,
      true,
    ]);
    expect(summary(w)).toEqual(["INV-2026-0435 $1,957.50", "Card processing fee, 3% $58.73", "Total $2,016.23"]);
    w.unmount();
    w = await open(harbor, {}, "/pay?invoice=INV-2026-0401");
    expect(w.findAll('input[type="checkbox"]').map((c) => (c.element as HTMLInputElement).checked)).toEqual([
      true,
      true,
    ]);
  });

  it("shares a part payment from the invoice due first, and says what it cannot take", async () => {
    const w = await open();
    const box = w.get('input[inputmode="decimal"]');
    expect(box.attributes("disabled")).toBeDefined();
    expect(said(w.get(".ps-4.form-text"))).toBe("At least $50.00. A part payment goes to the invoice due first.");
    await w.findAll('input[type="radio"]')[1]!.setValue();
    expect(box.attributes("disabled")).toBeUndefined();
    await box.setValue("3,000.00");
    expect(summary(w)).toEqual([
      "INV-2026-0406 $2,337.30",
      "INV-2026-0435 $662.70",
      "Card processing fee, 3% $90.00",
      "Total $3,090.00",
    ]);
    for (const [typed, why] of [
      ["ten", "Type an amount, such as 250.00."],
      ["20", "Pay at least $50.00."],
      ["5000", "That is more than the invoices ticked come to, $4,294.80."],
    ]) {
      await box.setValue(typed);
      expect(box.classes()).toContain("is-invalid");
      expect(said(w.get(".ps-4.form-text"))).toBe(why);
    }
    await box.setValue("");
    expect(box.classes()).not.toContain("is-invalid");
  });

  it("goes back to all of it from a part typed", async () => {
    const w = await open();
    const [all, part] = w.findAll('input[type="radio"]');
    const box = w.get('input[inputmode="decimal"]');
    await part!.setValue();
    await box.setValue("20");
    expect(payButton(w).attributes("disabled")).toBeDefined();
    await all!.setValue();
    expect(figure(w)).toBe("$4,423.64");
    // The part typed is kept, for a change of mind, but asks for nothing while it is not what is paid.
    expect((box.element as HTMLInputElement).value).toBe("20");
    expect(box.attributes("disabled")).toBeDefined();
    expect(box.classes()).not.toContain("is-invalid");
  });

  it("names an invoice with no title by its number and the day it is due", async () => {
    const w = await open({ ...harbor, invoices: [{ ...harbor.invoices[0]!, title: "" }] });
    expect(said(w.get(".list-group-item"))).toBe("INV-2026-0406 due Dec 18 $2,337.30");
  });

  it("says a fee with a fixed part, or none, and no part payments when they are off", async () => {
    const w = await open({
      ...harbor,
      methods: ["card"],
      card_fee: { percent: 2.9, fixed: 30, wording: "" },
      least: 0,
    });
    expect(said(tab(w, "Card"))).toBe("Card +2.9% + $0.30 fee");
    expect(summary(w)[2]).toBe("Card processing fee, 2.9% + $0.30 $124.85");
    expect(w.findAll('input[type="radio"]').map((r) => (r.element as HTMLInputElement).value)).not.toContain("false");
    expect(w.find(".col-lg-5 p.small").exists()).toBe(false);
    wrapper!.unmount();

    const fixed = await open({ ...harbor, card_fee: { percent: 0, fixed: 50, wording: "" } });
    expect(said(tab(fixed, "Card"))).toBe("Card +$0.50 fee");
    fixed.unmount();

    const free = await open({ ...harbor, card_fee: { percent: 0, fixed: 0, wording: "" } });
    expect(said(tab(free, "Card"))).toBe("Card No fee");
    expect(summary(free)[2]).toBe("Card No fee");
  });

  it("says when nothing can be paid online, or nothing is owed", async () => {
    let w = await open({ ...harbor, ready: false });
    expect(said(w.get(".alert-info"))).toBe(
      "Fjord Works doesn't take payments online yet. Your invoices say how else to pay.",
    );
    w.unmount();
    w = await open({ ...harbor, methods: [] });
    expect(w.find(".alert-info").exists()).toBe(true);
    w.unmount();
    w = await open({ ...harbor, owed: 0, invoices: [] });
    expect(said(w.get(".bc-empty"))).toBe("Nothing to pay Every invoice is paid. Thank you.");
    expect(said(w.get(".bc-head"))).toContain("No invoices · $0.00 due");
  });

  it("says why when what is owed cannot be read, and tries again", async () => {
    const w = await open(() => json({ error: "The database did not answer.", code: "unavailable" }, 503));
    expect(said(w.get(".alert-danger"))).toBe("The database did not answer. Try again");
    answer(fetchMock, { "GET /portal/pay": harbor });
    await w.get(".alert-danger button").trigger("click");
    await flushPromises();
    expect(figure(w)).toBe("$4,423.64");
  });
});

// Harbor & Pine on a development server: the stand-in takes the payments, by cards alone.
const onStandIn: ToPay = { ...harbor, provider: "dev", publishable_key: "", methods: ["card"] };
// And taking bank accounts too.
const byBankToo: ToPay = { ...onStandIn, methods: ["card", "bank_account"] };
const PAY = "POST /portal/payments";
const RETURNS = "POST /portal/payments/ref-harbor-0415/returns";
const BANK = "POST /dev/authentications";
const paid = { reference: "ref-harbor-0415", status: "succeeded", number: "PAY-2026-0415" };
// refusal is the server refusing with code, saying error, with details.
const refusal =
  (status: number, code: string, error: string, details: Record<string, unknown> = {}) =>
  () =>
    json({ error, code, details }, status);
const declinedWith = (code: string) =>
  refusal(402, "payment_failed", "Your card was declined. Nothing was charged.", {
    code,
    reference: "ref-harbor-0415",
  });
const approval = refusal(402, "payment_requires_action", "Your bank wants you to approve this payment.", {
  client_secret: "pi_dev_7_secret_q2",
  reference: "ref-harbor-0415",
});

// typeCard types a card into the stand-in's field: number, good until December 2030.
async function typeCard(w: VueWrapper, number = "4242 4242 4242 4242"): Promise<void> {
  await w.get('input[autocomplete="cc-number"]').setValue(number);
  await w.get('input[autocomplete="cc-exp"]').setValue("12 / 30");
  await w.get('input[autocomplete="cc-csc"]').setValue("123");
  await w.get('input[autocomplete="postal-code"]').setValue("04101");
}
// typeAccount types a bank account into the stand-in's field: Stripe's test bank's, an account that clears.
async function typeAccount(w: VueWrapper, routing = "110000000", account = "000123456789"): Promise<void> {
  const [r, a] = w.findAll(".bc-payel input.form-control");
  await r!.setValue(routing);
  await a!.setValue(account);
}
async function payNow(w: VueWrapper): Promise<void> {
  await payButton(w).trigger("click");
  await flushPromises();
}
const declinedAlert = (w: VueWrapper) => said(w.get(".col-lg-7 .alert-danger"));
const bankWindow = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
// once is when the bank's window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => bankWindow().element.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}

describe("paying", () => {
  it("pays what the summary says by the card typed, saying so while it does, and opens the page after paying", async () => {
    const w = await open(onStandIn, { [PAY]: paid });
    await typeCard(w);
    await payButton(w).trigger("click");
    expect(said(payButton(w))).toBe("Paying…");
    expect(payButton(w).attributes("disabled")).toBeDefined();
    await flushPromises();
    expect(sent(fetchMock, PAY)).toEqual({
      invoices: ["INV-2026-0406", "INV-2026-0435"],
      amount: 429480,
      method: "card",
      token: "ctok_dev_4242424242424242_12_2030",
    });
    expect(router.currentRoute.value.fullPath).toBe("/paid/PAY-2026-0415");
  });

  // The page after paying says what came of it, by its number; a bank payment has only started.
  it.each([
    ["received", "succeeded", ["Payment received", "RCT-2026-0415"]],
    ["on its way", "processing", ["Payment on its way", "RCT-2026-0415"]],
  ])("tells a customer who has gone on meanwhile that it is %s, where they are", async (_, status, told) => {
    let release: (r: Response) => void = () => {};
    const held = () => new Promise<Response>((resolve) => (release = resolve)) as unknown as Response;
    await open(onStandIn, { [PAY]: held });
    wrapper!.unmount();
    wrapper = mount(PageView, { global: { plugins: [router] } });
    await flushPromises();
    await typeCard(wrapper);
    await payNow(wrapper);
    await router.push("/invoices");
    release(json({ reference: "ref-harbor-0415", status, number: "PAY-2026-0415" }, 201));
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices");
    expect(useToastsStore().items.map((t) => [t.message, t.detail])).toEqual([told]);
  });

  it("pays a part as typed, of the invoices ticked", async () => {
    const w = await open(onStandIn, { [PAY]: paid });
    await w.findAll('input[type="radio"]')[1]!.setValue();
    await w.get('input[inputmode="decimal"]').setValue("500.00");
    await typeCard(w);
    await payNow(w);
    expect(sent(fetchMock, PAY)).toMatchObject({ invoices: ["INV-2026-0406", "INV-2026-0435"], amount: 50000 });
  });

  it("sends nothing until the card is typed right, nor while there is nothing to pay, nor while Stripe's field opens", async () => {
    let w = await open(onStandIn);
    await payNow(w);
    expect(w.findAll(".invalid-feedback").length).toBe(4);
    for (const c of w.findAll('input[type="checkbox"]')) {
      await c.setValue(false);
    }
    expect(payButton(w).attributes("disabled")).toBeDefined();
    await payNow(w);
    w.unmount();
    // Under Stripe, Pay waits for Stripe's own card field to have drawn itself.
    w = await open();
    expect(w.get('.bc-payel [role="status"]').text()).toBe("Opening the card field…");
    expect(payButton(w).attributes("disabled")).toBeDefined();
    expect(asked(fetchMock)).toEqual(["GET /portal/pay", "GET /portal/pay"]);
  });

  it("pays under Stripe with the token Stripe's card field makes, the field told the total as it changes", async () => {
    const fake = fakeStripe();
    vi.mocked(stripeFor).mockResolvedValue(fake.stripe);
    const w = await open(harbor, { [PAY]: paid });
    expect(stripeFor).toHaveBeenCalledWith("pk_test_51Pharbor");
    expect(vi.mocked(fake.stripe.elements).mock.lastCall![0]).toMatchObject({ amount: 442364, currency: "usd" });
    expect(payButton(w).attributes("disabled")).toBeDefined();
    fake.ready();
    await flushPromises();
    expect(payButton(w).attributes("disabled")).toBeUndefined();
    await w.findAll('input[type="checkbox"]')[1]!.setValue(false);
    expect(fake.elements.update).toHaveBeenLastCalledWith({ amount: 240742, currency: "usd" });
    // The bank account's tab keeps the card typed, and Pay waits for the bank account's own field to draw itself.
    await tab(w, "US bank account").get("input").setValue();
    expect(fake.elements.update).toHaveBeenLastCalledWith({ amount: 233730, currency: "usd" });
    expect(payButton(w).attributes("disabled")).toBeDefined();
    await tab(w, "Card").get("input").setValue();
    expect(fake.element.destroy).not.toHaveBeenCalled();
    await payNow(w);
    expect(fake.elements.submit).toHaveBeenCalledTimes(1);
    expect(sent(fetchMock, PAY)).toEqual({
      invoices: ["INV-2026-0406"],
      amount: 233730,
      method: "card",
      token: "ctok_1Harbor",
    });
    expect(router.currentRoute.value.fullPath).toBe("/paid/PAY-2026-0415");
  });

  it("sends nothing under Stripe when its field makes no token of the card", async () => {
    const fake = fakeStripe();
    vi.mocked(fake.elements.submit).mockResolvedValue({ error: { type: "validation_error" } });
    vi.mocked(stripeFor).mockResolvedValue(fake.stripe);
    const w = await open();
    fake.ready();
    await flushPromises();
    await payNow(w);
    expect(asked(fetchMock)).toEqual(["GET /portal/pay"]);
    expect(said(payButton(w))).toBe("Pay $4,423.64");
  });

  it("opens the bank's window with Stripe.js under Stripe, and pays once the server says it went through", async () => {
    const fake = fakeStripe();
    vi.mocked(stripeFor).mockResolvedValue(fake.stripe);
    const w = await open(harbor, { [PAY]: approval, [RETURNS]: paid });
    fake.ready();
    await flushPromises();
    await payNow(w);
    expect(fake.stripe.handleNextAction).toHaveBeenCalledWith({ clientSecret: "pi_dev_7_secret_q2" });
    expect(asked(fetchMock)).toEqual(["GET /portal/pay", PAY, RETURNS]);
    expect(document.body.querySelector(".modal")).toBeNull();
    expect(router.currentRoute.value.fullPath).toBe("/paid/PAY-2026-0415");
  });

  it("keeps Pay off for staff viewing the portal as the customer, who see the page as the customer would", async () => {
    usePortalSessionStore().me = viewed;
    const w = await open(onStandIn);
    await typeCard(w);
    expect(said(payButton(w))).toBe("Pay $4,423.64");
    expect(payButton(w).attributes("disabled")).toBeDefined();
    await payNow(w);
    expect(asked(fetchMock)).toEqual(["GET /portal/pay"]);
  });

  it.each([
    [
      "for want of money, as the drawing has it",
      "insufficient_funds",
      { ...onStandIn, methods: ["card", "bank_account"] } as ToPay,
      "Your card was declined. Your bank said there isn't enough money on it, and nothing was charged. Try another card, or a bank account, which has no fee.",
    ],
    [
      "with no bank account offered",
      "insufficient_funds",
      onStandIn,
      "Your card was declined. Your bank said there isn't enough money on it, and nothing was charged. Try another card.",
    ],
    [
      "with a bank account offered and no fee",
      "expired_card",
      { ...onStandIn, methods: ["card", "bank_account"], card_fee: { percent: 0, fixed: 0, wording: "" } } as ToPay,
      "Your card was declined. Your bank said it has expired, and nothing was charged. Try another card, or a bank account.",
    ],
    [
      "for a reason the bank keeps to itself",
      "stolen_card",
      onStandIn,
      "Your card was declined. Nothing was charged. Try another card.",
    ],
    ["with no reason given", "", onStandIn, "Your card was declined. Nothing was charged. Try another card."],
  ])("says a declined card plainly, %s, and marks its number until it is changed", async (_, code, toPay, words) => {
    const w = await open(toPay, { [PAY]: declinedWith(code) });
    await typeCard(w, "4000 0000 0000 9995");
    await payNow(w);
    expect(declinedAlert(w)).toBe(words);
    expect(router.currentRoute.value.name).toBe("portal-pay");
    const number = w.get('input[autocomplete="cc-number"]');
    expect(number.classes()).toContain("is-invalid");
    await number.setValue("4242 4242 4242 4242");
    expect(number.classes()).not.toContain("is-invalid");
    // The alert stays until the next try, which forgets it.
    expect(declinedAlert(w)).toBe(words);
    answer(fetchMock, { [PAY]: paid });
    await payNow(w);
    expect(router.currentRoute.value.fullPath).toBe("/paid/PAY-2026-0415");
  });

  it("says card details the provider could not use, to be typed again", async () => {
    const w = await open(onStandIn, {
      [PAY]: refusal(422, "card_details", "Those card details can't be used. Type them in again."),
    });
    await typeCard(w);
    await payNow(w);
    expect(declinedAlert(w)).toBe(
      "Those card details can't be used. Nothing was charged. Type them in again, or try another card.",
    );
  });

  it("pays from a bank account, with no fee, and opens the page after paying, where it is on its way", async () => {
    const clearing = { reference: "ref-harbor-0415", status: "processing", number: "PAY-2026-0415" };
    const w = await open(byBankToo, { [PAY]: () => json(clearing, 201) });
    await tab(w, "US bank account").get("input").setValue();
    expect(said(w.get(".bc-payel"))).toContain(
      "Type your routing and account numbers. Routing number Account number A bank payment takes about four business " +
        "days to clear. The invoice shows it as clearing until then.",
    );
    expect(said(payButton(w))).toBe("Pay $4,294.80");
    await typeAccount(w);
    await payNow(w);
    expect(sent(fetchMock, PAY)).toEqual({
      invoices: ["INV-2026-0406", "INV-2026-0435"],
      amount: 429480,
      method: "bank_account",
      token: "ctok_dev_bank_110000000_000123456789",
    });
    expect(router.currentRoute.value.fullPath).toBe("/paid/PAY-2026-0415");
  });

  it("sends nothing until the bank account's numbers are typed right", async () => {
    const w = await open(byBankToo);
    await tab(w, "US bank account").get("input").setValue();
    await payNow(w);
    expect(w.findAll(".invalid-feedback").map((f) => f.text())).toEqual([
      "Your routing number is incomplete or not right.",
      "Your account number is incomplete or not right.",
    ]);
    // Nine digits that are no routing number, and an account number too short to be one.
    await typeAccount(w, "110000001", "123");
    await payNow(w);
    expect(w.findAll(".invalid-feedback").length).toBe(2);
    await typeAccount(w, "110000000", "0001");
    await payNow(w);
    expect(w.findAll(".invalid-feedback").length).toBe(0);
    expect(asked(fetchMock)).toEqual(["GET /portal/pay", PAY]);
  });

  it.each([
    [
      "details the provider could not use",
      refusal(422, "card_details", "Those card details can't be used. Type them in again."),
      byBankToo,
      "Those bank details can't be used. Nothing was charged. Try your bank account again, or pay by card.",
    ],
    [
      "details the provider could not use, with no card offered",
      refusal(422, "card_details", "Those card details can't be used. Type them in again."),
      { ...byBankToo, methods: ["bank_account"] } as ToPay,
      "Those bank details can't be used. Nothing was charged. Try your bank account again.",
    ],
    [
      "a payment the bank turned down",
      declinedWith("insufficient_funds"),
      byBankToo,
      "The payment from your bank account wasn't made. Nothing was charged. Try another bank account, or pay by card.",
    ],
    [
      "a payment the bank turned down, with no card offered",
      declinedWith(""),
      { ...byBankToo, methods: ["bank_account"] } as ToPay,
      "The payment from your bank account wasn't made. Nothing was charged. Try another bank account.",
    ],
  ])(
    "says plainly of a bank account %s, and marks its numbers until they change",
    async (_, answered, toPay, words) => {
      const w = await open(toPay, { [PAY]: answered });
      await tab(w, "US bank account").get("input").setValue();
      await typeAccount(w);
      await payNow(w);
      expect(declinedAlert(w)).toBe(words);
      const numbers = w.findAll(".bc-payel input.form-control");
      expect(numbers.map((n) => n.classes().includes("is-invalid"))).toEqual([true, true]);
      await numbers[1]!.setValue("000123456780");
      expect(numbers.map((n) => n.classes().includes("is-invalid"))).toEqual([false, false]);
    },
  );

  it("says what came of the way the payment was made, not of a tab chosen since", async () => {
    const w = await open(byBankToo, { [PAY]: declinedWith("insufficient_funds") });
    await tab(w, "US bank account").get("input").setValue();
    await typeAccount(w);
    await payNow(w);
    await tab(w, "Card").get("input").setValue();
    expect(declinedAlert(w)).toBe(
      "The payment from your bank account wasn't made. Nothing was charged. Try another bank account, or pay by card.",
    );
  });

  it("pays from a bank account under Stripe with the token Stripe's bank account field makes", async () => {
    const fake = fakeStripe();
    vi.mocked(stripeFor).mockResolvedValue(fake.stripe);
    const clearing = { reference: "ref-harbor-0415", status: "processing", number: "PAY-2026-0415" };
    const w = await open(harbor, { [PAY]: () => json(clearing, 201) });
    expect(fake.stripe.elements).toHaveBeenCalledTimes(1);
    fake.ready();
    await tab(w, "US bank account").get("input").setValue();
    await flushPromises();
    expect(said(w.get(".bc-payel"))).toContain("Sign in to your bank through Stripe.");
    expect(vi.mocked(fake.stripe.elements).mock.lastCall![0]).toMatchObject({
      amount: 429480,
      currency: "usd",
      allowedPaymentMethodTypes: ["us_bank_account"],
      paymentMethodOptions: { us_bank_account: { verification_method: "instant" } },
    });
    // Pay waits for the bank account's field, though the card's is ready.
    expect(payButton(w).attributes("disabled")).toBeDefined();
    fake.bank.ready();
    await flushPromises();
    await payNow(w);
    expect(sent(fetchMock, PAY)).toEqual({
      invoices: ["INV-2026-0406", "INV-2026-0435"],
      amount: 429480,
      method: "bank_account",
      token: "ctok_1HarborBank",
    });
    expect(router.currentRoute.value.fullPath).toBe("/paid/PAY-2026-0415");
    // The card's field is kept, and the bank account's opened once.
    expect(fake.element.destroy).not.toHaveBeenCalled();
    expect(fake.stripe.elements).toHaveBeenCalledTimes(2);
  });

  it("opens the bank's window for a payment the bank wants approved, and pays once it is approved", async () => {
    const w = await open(onStandIn, {
      [PAY]: approval,
      [BANK]: () => new Response(null, { status: 204 }),
      [RETURNS]: paid,
    });
    await typeCard(w, "4000 0025 0000 3155");
    const shown = once("shown.bs.modal");
    await payNow(w);
    await shown;
    expect(bankWindow().get(".modal-title").text()).toBe("Approve this payment");
    expect(said(bankWindow().get(".modal-body"))).toBe(
      "Fjord Works asks for $4,423.64. This stands in for your bank's own window on a development server. No real money moves.",
    );
    const hidden = once("hidden.bs.modal");
    await bankWindow().get("form").trigger("submit");
    await hidden;
    await flushPromises();
    expect(sent(fetchMock, BANK)).toEqual({ client_secret: "pi_dev_7_secret_q2", approve: true });
    expect(asked(fetchMock).slice(-2)).toEqual([BANK, RETURNS]);
    expect(router.currentRoute.value.fullPath).toBe("/paid/PAY-2026-0415");
  });

  it("names nobody in the bank's window while the business is not known", async () => {
    const w = await open(onStandIn, { [PAY]: approval });
    useBusinessStore().facts = null;
    await typeCard(w, "4000 0025 0000 3155");
    const shown = once("shown.bs.modal");
    await payNow(w);
    await shown;
    expect(said(bankWindow().get(".modal-body p"))).toBe("You are asked for $4,423.64.");
  });

  it("says a payment the bank's window refused wasn't approved", async () => {
    const w = await open(onStandIn, {
      [PAY]: approval,
      [BANK]: () => new Response(null, { status: 204 }),
      [RETURNS]: declinedWith("payment_intent_authentication_failure"),
    });
    await typeCard(w, "4000 0025 0000 3155");
    const shown = once("shown.bs.modal");
    await payNow(w);
    await shown;
    const hidden = once("hidden.bs.modal");
    await bankWindow().findAll(".modal-footer button")[0]!.trigger("click");
    await hidden;
    await flushPromises();
    expect(sent(fetchMock, BANK)).toEqual({ client_secret: "pi_dev_7_secret_q2", approve: false });
    expect(declinedAlert(w)).toBe(
      "The payment wasn't approved. Your bank didn't approve it, and nothing was charged. Try another card.",
    );
  });

  it("says a payment whose bank's window was closed unanswered wasn't approved, and asks nothing", async () => {
    const w = await open(onStandIn, { [PAY]: approval });
    await typeCard(w, "4000 0025 0000 3155");
    const shown = once("shown.bs.modal");
    await payNow(w);
    await shown;
    const hidden = once("hidden.bs.modal");
    await bankWindow().get(".btn-close").trigger("click");
    await hidden;
    await flushPromises();
    expect(declinedAlert(w)).toBe(
      "The payment wasn't approved. Nothing was charged. Pay again to approve it, or try another card.",
    );
    expect(w.get('input[autocomplete="cc-number"]').classes()).not.toContain("is-invalid");
    expect(asked(fetchMock)).toEqual(["GET /portal/pay", PAY]);
  });

  it("says a payment the provider is still working on needs nothing more", async () => {
    const w = await open(onStandIn, { [PAY]: { reference: "ref-harbor-0415", status: "processing", number: "" } });
    await typeCard(w);
    await payNow(w);
    expect(said(w.get(".col-lg-5 .alert-info"))).toBe(
      "Your bank is still working on this payment. Nothing more is needed: the receipt comes by email once it goes through.",
    );
    expect(router.currentRoute.value.name).toBe("portal-pay");
  });

  it("says in the server's words what else went wrong, and reads what is owed again when it has changed", async () => {
    const w = await open(onStandIn, {
      [PAY]: refusal(503, "unavailable", "The payment provider can't be reached just now. Try again in a minute."),
    });
    await typeCard(w);
    await payNow(w);
    expect(said(w.get(".col-lg-5 .alert-danger"))).toBe(
      "The payment provider can't be reached just now. Try again in a minute.",
    );
    expect(asked(fetchMock)).toEqual(["GET /portal/pay", PAY]);

    answer(fetchMock, {
      "GET /portal/pay": onStandIn,
      [PAY]: refusal(422, "validation_failed", "INV-2026-0406 is not one of your open invoices."),
    });
    await payNow(w);
    expect(said(w.get(".col-lg-5 .alert-danger"))).toBe("INV-2026-0406 is not one of your open invoices.");
    expect(asked(fetchMock).slice(-2)).toEqual([PAY, "GET /portal/pay"]);
  });

  it("asks after a payment the customer is back from approving on their bank's own page", async () => {
    await open(onStandIn, { [RETURNS]: paid }, "/pay?paying=ref-harbor-0415");
    expect(asked(fetchMock)).toContain(RETURNS);
    expect(router.currentRoute.value.fullPath).toBe("/paid/PAY-2026-0415");
  });
});

// What Harbor & Pine saved: a Visa, the newest, a bank account, and an American Express that ran out in October.
const visa: SavedMethod = {
  id: 9,
  method: "card",
  brand: "visa",
  bank: "",
  last4: "4242",
  exp_month: 4,
  exp_year: 2028,
  email: "",
  saved_at: "2026-12-03T15:04:00Z",
};
const ledyard: SavedMethod = {
  id: 8,
  method: "bank_account",
  brand: "",
  bank: "Ledyard Bank",
  last4: "3307",
  exp_month: 0,
  exp_year: 0,
  email: "",
  saved_at: "2026-11-20T15:04:00Z",
};
const amex: SavedMethod = { ...visa, id: 4, brand: "amex", last4: "0005", exp_month: 10, exp_year: 2026 };
const saving: ToPay = { ...byBankToo, saved: [visa, ledyard, amex] };
const ways = (w: VueWrapper) => w.findAll(".bc-method").map((r) => said(r));
const way = (w: VueWrapper, name: string) => w.findAll(".bc-method").find((r) => said(r).startsWith(name))!;

describe("paying with a card or bank account saved", () => {
  it("says staff never see the details while the business has no name, and that it takes nothing online", async () => {
    let w = await open({ ...saving, provider: "stripe", publishable_key: "pk_test_51Pharbor" });
    useBusinessStore().facts!.name = "";
    await flushPromises();
    expect(said(w.get(".col-lg-5 .bc-secure"))).toBe("Paid through Stripe. Staff never see your card number.");
    await way(w, "Ledyard").get("input").setValue();
    expect(said(w.get(".col-lg-5 .bc-secure"))).toBe("Paid through Stripe. Staff never see your account number.");
    await way(w, "Another").get("input").setValue();
    expect(said(w.get(".bc-secure"))).toBe("Card and bank details go straight to Stripe. Staff never see them.");
    w.unmount();

    w = await open({ ...harbor, ready: false });
    useBusinessStore().facts!.name = "";
    await flushPromises();
    expect(said(w.get(".alert-info"))).toBe("Payments aren't taken online yet. Your invoices say how else to pay.");
    w.unmount();
  });

  it("says of the one autopay charges that autopay uses it, whichever way it pays", async () => {
    const w = await open({
      ...saving,
      saved: [
        { ...visa, autopay: true },
        { ...ledyard, autopay: true },
      ],
    });
    expect(ways(w).slice(0, 2)).toEqual([
      "VISA Visa ••4242 Expires 04/28 · saved, and autopay uses it +3% fee",
      "Ledyard Bank ••3307 US bank account · saved, and autopay uses it No fee",
    ]);
  });

  it("offers those saved first, the newest chosen, and then another, typed into the field", async () => {
    const w = await open({ ...saving, provider: "stripe", publishable_key: "pk_test_51Pharbor" });
    // The American Express ran out in October, and is not offered.
    expect(ways(w)).toEqual([
      "VISA Visa ••4242 Expires 04/28 · saved +3% fee",
      "Ledyard Bank ••3307 US bank account · saved No fee",
      "Another card or bank account A card adds the 3% fee; a bank account has none",
    ]);
    expect(way(w, "VISA").classes()).toContain("on");
    expect(w.get<HTMLElement>(".bc-payel").element.style.display).toBe("none");
    expect(w.text()).not.toContain("Paying doesn't save");
    expect(summary(w)).toEqual([
      "INV-2026-0406 $2,337.30",
      "INV-2026-0435 $1,957.50",
      "Card processing fee, 3% $128.84",
      "Total $4,423.64",
    ]);
    expect(said(w.get(".col-lg-5 p.small"))).toBe(
      "Charged to Visa ••4242 now. A bank account has no fee: it would save you $128.84 here.",
    );
    expect(said(w.get(".col-lg-5 .bc-secure"))).toBe("Paid through Stripe. Fjord Works never sees your card number.");
    // Pay needs no field to be ready for one saved.
    expect(payButton(w).attributes("disabled")).toBeUndefined();

    await way(w, "Ledyard").get("input").setValue();
    expect(figure(w)).toBe("$4,294.80");
    expect(said(w.get(".col-lg-5 p.small"))).toBe(
      "Charged to Ledyard Bank ••3307 now. A bank payment takes about four business days to clear. Your invoices show it as clearing until then.",
    );
    expect(said(w.get(".col-lg-5 .bc-secure"))).toBe(
      "Paid through Stripe. Fjord Works never sees your account number.",
    );

    await way(w, "Another").get("input").setValue();
    expect(w.get<HTMLElement>(".bc-payel").element.style.display).toBe("");
    expect(w.find(".col-lg-5 .bc-secure").exists()).toBe(false);
    expect(payButton(w).attributes("disabled")).toBeDefined();
    const line = w.findAll(".col-lg-7 p.small").at(-1)!;
    expect(said(line)).toBe(
      "Paying doesn't save this card. To keep one for next time, add it in Payment methods , or when you turn on autopay.",
    );
    expect(line.get("a").attributes("href")).toBe("/payment-methods");
  });

  it("pays with the one saved chosen, and no token", async () => {
    const w = await open({ ...saving, saved: [ledyard] }, { [PAY]: paid });
    await payNow(w);
    expect(sent(fetchMock, PAY)).toEqual({
      invoices: ["INV-2026-0406", "INV-2026-0435"],
      amount: 429480,
      method: "bank_account",
      token: "",
      saved: 8,
    });
    expect(router.currentRoute.value.fullPath).toBe("/paid/PAY-2026-0415");
  });

  it("pays once, however often Pay is pressed", async () => {
    const w = await open(saving, { [PAY]: paid });
    void payButton(w).trigger("click");
    await payNow(w);
    expect(asked(fetchMock).filter((a) => a === PAY)).toHaveLength(1);
  });

  it("says a saved card the bank declined, leaving what is typed into the field unmarked", async () => {
    const w = await open(saving, { [PAY]: declinedWith("insufficient_funds") });
    await way(w, "Another").get("input").setValue();
    await typeCard(w);
    await way(w, "VISA").get("input").setValue();
    await payNow(w);
    expect(sent(fetchMock, PAY)).toMatchObject({ method: "card", token: "", saved: 9 });
    expect(declinedAlert(w)).toBe(
      "Your card was declined. Your bank said there isn't enough money on it, and nothing was charged. Try another card, or a bank account, which has no fee.",
    );
    expect(w.get('input[autocomplete="cc-number"]').classes()).not.toContain("is-invalid");
  });

  it("names the field's row by the ways offered, and the fee a card costs", async () => {
    for (const [toPay, row] of [
      [{ ...saving, methods: ["card"] }, "Another card A card adds the 3% fee"],
      [{ ...saving, methods: ["bank_account"] }, "Another bank account No fee"],
      [{ ...saving, card_fee: { percent: 0, fixed: 0, wording: "" } }, "Another card or bank account No fee"],
    ] as [ToPay, string][]) {
      const w = await open(toPay);
      expect(ways(w).at(-1)).toBe(row);
      w.unmount();
    }
    wrapper = null;
  });
});

// Harbor & Pine on a development server with PayPal taking payments too, at PayPal's 3.5%, as the drawing's
// portal-pay:paypal has it: PayPal between the field's card and bank account, as the server lists them.
const withPayPal: ToPay = { ...onStandIn, methods: ["card", "paypal", "bank_account"] };
const palButton = (w: VueWrapper) => w.get("button.bc-portal-paypal");
const PAYPAL_PAGE = "https://www.paypal.com/checkoutnow?token=5O190127TN364715T";
const opensPayPal = refusal(402, "payment_requires_action", "PayPal opens, to approve this payment.", {
  approve_url: PAYPAL_PAGE,
  reference: "ref-harbor-0415",
});
const BACK_FROM_PAYPAL = "/pay?paying=ref-harbor-0415&token=5O190127TN364715T";

describe("paying with PayPal", () => {
  it("offers PayPal with its fee, and shows PayPal's fee, button and words once it is chosen", async () => {
    const w = await open(withPayPal);
    expect(ways(w)).toEqual([
      "PayPal Pay from your PayPal account +3.5% fee",
      "Card or bank account A card adds the 3% fee; a bank account has none",
    ]);
    expect(way(w, "PayPal").find(".bi-paypal").exists()).toBe(true);
    // The field is chosen to start, as nothing says otherwise.
    expect(way(w, "Card or bank account").classes()).toContain("on");
    expect(w.find(".bc-portal-paypal").exists()).toBe(false);

    await way(w, "PayPal").get("input").setValue();
    expect(way(w, "PayPal").classes()).toContain("on");
    expect(w.get<HTMLElement>(".bc-payel").element.style.display).toBe("none");
    expect(said(w.findAll(".col-lg-7 p.small").at(-1)!)).toBe(
      "PayPal's button opens PayPal, where you sign in and confirm. Then you come back here. Paying doesn't save your PayPal account.",
    );
    expect(w.find(".col-lg-7 p.small .bi-box-arrow-up-right").exists()).toBe(true);
    expect(figure(w)).toBe("$4,445.12");
    expect(summary(w)).toEqual([
      "INV-2026-0406 $2,337.30",
      "INV-2026-0435 $1,957.50",
      "PayPal processing fee, 3.5% $150.32",
      "Total $4,445.12",
    ]);
    // PayPal's own button stands in place of Pay.
    expect(w.find("button.btn-primary").exists()).toBe(false);
    expect(palButton(w).attributes("aria-label")).toBe("Pay with PayPal");
    expect(palButton(w).attributes("disabled")).toBeUndefined();
    expect(said(w.get(".col-lg-5 p.small"))).toBe(
      "PayPal charges $4,445.12. A bank account has no fee: it would save you $150.32 here.",
    );
    expect(said(w.get(".col-lg-5 .bc-secure"))).toBe(
      "Paid through PayPal. Fjord Works never sees your PayPal password.",
    );

    useBusinessStore().facts!.name = "";
    await flushPromises();
    expect(said(w.get(".col-lg-5 .bc-secure"))).toBe("Paid through PayPal. Staff never see your PayPal password.");
  });

  it("says autopay can use a PayPal account added in Payment methods, while one can be and none is", async () => {
    const w = await open({ ...withPayPal, paypal_saving: true });
    await way(w, "PayPal").get("input").setValue();
    const line = w.findAll(".col-lg-7 p.small").at(-1)!;
    expect(line.text()).toBe(
      "PayPal's button opens PayPal, where you sign in and confirm. Then you come back here. Paying doesn't save your PayPal account: to have autopay use it, add it in Payment methods.",
    );
    expect(line.get("a").attributes("href")).toBe("/payment-methods");
  });

  it("tells a person whose role does not keep payment methods only that paying saves nothing", async () => {
    usePortalSessionStore().me = jamie;
    const w = await open({ ...withPayPal, paypal_saving: true });
    await way(w, "PayPal").get("input").setValue();
    let line = w.findAll(".col-lg-7 p.small").at(-1)!;
    expect(line.text()).toBe(
      "PayPal's button opens PayPal, where you sign in and confirm. Then you come back here. Paying doesn't save your PayPal account.",
    );
    expect(line.find("a").exists()).toBe(false);
    await way(w, "Card").get("input").setValue();
    line = w.findAll(".col-lg-7 p.small").at(-1)!;
    expect(said(line)).toBe("Paying doesn't save this card.");
    expect(line.find("a").exists()).toBe(false);
    await tab(w, "US bank account").get("input").setValue();
    line = w.findAll(".col-lg-7 p.small").at(-1)!;
    expect(said(line)).toBe("Paying doesn't save this bank account.");
    expect(line.find("a").exists()).toBe(false);
  });

  it("pays with PayPal by no token, then leaves for PayPal's page, waiting until the browser has gone", async () => {
    const w = await open(withPayPal, { [PAY]: opensPayPal });
    await way(w, "PayPal").get("input").setValue();
    await palButton(w).trigger("click");
    await flushPromises();
    expect(sent(fetchMock, PAY)).toEqual({
      invoices: ["INV-2026-0406", "INV-2026-0435"],
      amount: 429480,
      method: "paypal",
      token: "",
    });
    expect(leaveFor).toHaveBeenCalledWith(PAYPAL_PAGE);
    expect(palButton(w).attributes("aria-busy")).toBe("true");
    expect(palButton(w).find(".spinner-border").exists()).toBe(true);
    expect(router.currentRoute.value.name).toBe("portal-pay");
    expect(w.find(".alert-danger").exists()).toBe(false);
  });

  it("asks after the payment back from PayPal's page, which takes it, and opens the page after paying", async () => {
    await open(withPayPal, { [RETURNS]: paid }, `${BACK_FROM_PAYPAL}&PayerID=QYR5Z8XDVJNXQ`);
    expect(asked(fetchMock)).toContain(RETURNS);
    expect(router.currentRoute.value.fullPath).toBe("/paid/PAY-2026-0415");
  });

  it.each([
    [
      "and a card or bank account besides",
      withPayPal,
      "PayPal declined the payment. Nothing was charged. Pay with PayPal again to choose another way to pay in PayPal, or pay by card or bank account.",
    ],
    [
      "and a card besides",
      { ...withPayPal, methods: ["card", "paypal"] },
      "PayPal declined the payment. Nothing was charged. Pay with PayPal again to choose another way to pay in PayPal, or pay by card.",
    ],
    [
      "and a bank account besides",
      { ...withPayPal, methods: ["paypal", "bank_account"] },
      "PayPal declined the payment. Nothing was charged. Pay with PayPal again to choose another way to pay in PayPal, or pay from a bank account.",
    ],
    [
      "alone",
      { ...withPayPal, methods: ["paypal"] },
      "PayPal declined the payment. Nothing was charged. Pay with PayPal again to choose another way to pay in PayPal.",
    ],
  ] as [string, ToPay, string][])(
    "says PayPal declined a payment back from its page, with PayPal chosen again, offering PayPal %s",
    async (_, toPay, words) => {
      const w = await open(
        toPay,
        {
          [RETURNS]: refusal(402, "payment_failed", "PayPal declined the payment. Nothing was charged.", {
            code: "instrument_declined",
            reference: "ref-harbor-0415",
          }),
        },
        BACK_FROM_PAYPAL,
      );
      expect(declinedAlert(w)).toBe(words);
      expect(router.currentRoute.value.fullPath).toBe("/pay");
      expect(way(w, "PayPal").classes()).toContain("on");
      expect(w.find(".is-invalid").exists()).toBe(false);
    },
  );

  it("says PayPal is still finishing a payment it holds back", async () => {
    const w = await open(
      withPayPal,
      { [RETURNS]: { reference: "ref-harbor-0415", status: "processing", number: "" } },
      BACK_FROM_PAYPAL,
    );
    expect(said(w.get(".col-lg-5 .alert-info"))).toBe(
      "PayPal is still finishing this payment. Nothing more is needed: the receipt comes by email once it goes through.",
    );
    expect(router.currentRoute.value.name).toBe("portal-pay");
  });

  it("says nothing was charged when the customer left PayPal before paying, and offers PayPal again", async () => {
    const w = await open(withPayPal, { [PAY]: opensPayPal }, `${BACK_FROM_PAYPAL}&cancelled=1`);
    expect(asked(fetchMock)).toEqual(["GET /portal/pay"]);
    expect(router.currentRoute.value.fullPath).toBe("/pay");
    expect(said(w.get(".col-lg-7 .alert-info"))).toBe("You left PayPal before paying. Nothing was charged.");
    expect(way(w, "PayPal").classes()).toContain("on");
    await palButton(w).trigger("click");
    await flushPromises();
    expect(w.find(".col-lg-7 .alert-info").exists()).toBe(false);
    expect(leaveFor).toHaveBeenCalledWith(PAYPAL_PAGE);
  });

  it("offers PayPal alone while the card provider takes no payments, chosen to start, and none saved", async () => {
    const w = await open({ ...withPayPal, ready: false, saved: [visa] });
    expect(w.find(".alert-info").exists()).toBe(false);
    expect(ways(w)).toEqual(["PayPal Pay from your PayPal account +3.5% fee"]);
    expect(way(w, "PayPal").classes()).toContain("on");
    expect(w.find(".bc-payel").exists()).toBe(false);
    expect(palButton(w).attributes("disabled")).toBeUndefined();
    // No bank account can be paid by now, so nothing says what one would save.
    expect(said(w.get(".col-lg-5 p.small"))).toBe("PayPal charges $4,445.12.");
  });

  it("says PayPal is free while it costs nothing more", async () => {
    const w = await open({ ...withPayPal, paypal_fee: { percent: 0, fixed: 0, wording: "" } });
    expect(ways(w)[0]).toBe("PayPal Pay from your PayPal account");
    await way(w, "PayPal").get("input").setValue();
    expect(summary(w)).toContain("PayPal No fee");
    expect(said(w.get(".col-lg-5 p.small"))).toBe("PayPal charges $4,294.80.");
  });

  it("keeps PayPal's button off for staff viewing the portal as the customer", async () => {
    usePortalSessionStore().me = viewed;
    const w = await open({ ...withPayPal, methods: ["paypal"] });
    expect(palButton(w).attributes("disabled")).toBeDefined();
    await palButton(w).trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toEqual(["GET /portal/pay"]);
  });
});

// Blue Heron Inn's PayPal account, saved Dec 3, which pays without PayPal's page.
const stay: SavedMethod = {
  id: 12,
  method: "paypal",
  brand: "",
  bank: "",
  last4: "",
  exp_month: 0,
  exp_year: 0,
  email: "stay@blueheroninn.example",
  saved_at: "2026-12-03T15:21:00Z",
};

describe("paying with a PayPal account saved", () => {
  it("offers it among those saved, by its address and with PayPal's fee, and PayPal's own row as another", async () => {
    const w = await open({ ...withPayPal, saved: [stay, visa] });
    expect(ways(w)).toEqual([
      "PayPal stay@blueheroninn.example · saved +3.5% fee",
      "VISA Visa ••4242 Expires 04/28 · saved +3% fee",
      "Another PayPal account Pay from it on PayPal's own page +3.5% fee",
      "Another card or bank account A card adds the 3% fee; a bank account has none",
    ]);
    expect(way(w, "PayPal stay").find(".bi-paypal").exists()).toBe(true);
    expect(way(w, "PayPal stay").get("input").attributes("aria-label")).toBe("PayPal");
    expect(way(w, "Another PayPal").get("input").attributes("aria-label")).toBe("Another PayPal account");
    // The newest saved is chosen, and Pay charges it at once, with PayPal's fee and no PayPal button.
    expect(way(w, "PayPal stay").classes()).toContain("on");
    expect(summary(w)).toContain("PayPal processing fee, 3.5% $150.32");
    expect(w.find(".bc-portal-paypal").exists()).toBe(false);
    expect(payButton(w).text()).toBe("Pay $4,445.12");
    expect(said(w.get(".col-lg-5 p.small"))).toBe(
      "Charged to your PayPal account now. A bank account has no fee: it would save you $150.32 here.",
    );
    expect(said(w.get(".col-lg-5 .bc-secure"))).toBe(
      "Paid through PayPal. Fjord Works never sees your PayPal password.",
    );
    expect(w.find(".col-lg-7 p.small .bi-box-arrow-up-right").exists()).toBe(false);

    await way(w, "Another PayPal").get("input").setValue();
    expect(palButton(w).attributes("aria-label")).toBe("Pay with PayPal");
    expect(said(w.get(".col-lg-5 p.small"))).toBe(
      "PayPal charges $4,445.12. A bank account has no fee: it would save you $150.32 here.",
    );
  });

  it("says of it, when autopay charges it, that autopay uses it", async () => {
    const w = await open({ ...withPayPal, saved: [{ ...stay, autopay: true }, visa] });
    expect(ways(w).slice(0, 2)).toEqual([
      "PayPal stay@blueheroninn.example · saved, and autopay uses it +3.5% fee",
      "VISA Visa ••4242 Expires 04/28 · saved +3% fee",
    ]);
  });

  it("pays with it at once, by its ID and no token, and opens the page after paying", async () => {
    const w = await open({ ...withPayPal, saved: [stay] }, { [PAY]: paid });
    await payNow(w);
    expect(sent(fetchMock, PAY)).toEqual({
      invoices: ["INV-2026-0406", "INV-2026-0435"],
      amount: 429480,
      method: "paypal",
      token: "",
      saved: 12,
    });
    expect(leaveFor).not.toHaveBeenCalled();
    expect(router.currentRoute.value.fullPath).toBe("/paid/PAY-2026-0415");
  });

  it("leaves for PayPal's page when PayPal wants the payment approved again", async () => {
    const w = await open({ ...withPayPal, saved: [stay] }, { [PAY]: opensPayPal });
    await payNow(w);
    expect(leaveFor).toHaveBeenCalledWith(PAYPAL_PAGE);
  });

  it("says PayPal declined a payment from it, leaving the field unmarked", async () => {
    const w = await open(
      { ...withPayPal, saved: [stay] },
      {
        [PAY]: refusal(402, "payment_failed", "PayPal declined the payment. Nothing was charged.", {
          code: "instrument_declined",
          reference: "ref-harbor-0415",
        }),
      },
    );
    await payNow(w);
    expect(declinedAlert(w)).toBe(
      "PayPal declined the payment. Nothing was charged. Pay with PayPal again to choose another way to pay in PayPal, or pay by card or bank account.",
    );
    expect(w.find(".is-invalid").exists()).toBe(false);
  });

  it("offers it while PayPal takes payments, whatever the card provider does, and leaves it out otherwise", async () => {
    let w = await open({
      ...withPayPal,
      ready: false,
      saved: [stay, visa],
      paypal_fee: { percent: 0, fixed: 0, wording: "" },
    });
    expect(ways(w)).toEqual([
      "PayPal stay@blueheroninn.example · saved",
      "Another PayPal account Pay from it on PayPal's own page",
    ]);
    expect(way(w, "PayPal stay").classes()).toContain("on");
    w.unmount();

    w = await open({ ...byBankToo, saved: [stay, visa] });
    expect(ways(w)).toEqual([
      "VISA Visa ••4242 Expires 04/28 · saved +3% fee",
      "Another card or bank account A card adds the 3% fee; a bank account has none",
    ]);
  });
});

describe("paying invoices with ways of their own", () => {
  const [workstations, portalWork] = harbor.invoices;
  // Every way on offer, but for what an invoice turns off.
  const every: ToPay = { ...harbor, methods: ["card", "paypal", "bank_account"] };
  const taking = (first: Partial<Owing>, second: Partial<Owing> = {}, more: Partial<ToPay> = {}): ToPay => ({
    ...every,
    invoices: [
      { ...workstations!, ...first },
      { ...portalWork!, ...second },
    ],
    ...more,
  });
  const rows = (w: VueWrapper) => w.findAll(".bc-method").map((m) => m.get(".fw-semibold").text());
  const on = (w: VueWrapper) => w.findAll(".bc-method.on").map((m) => m.get(".fw-semibold").text());
  const tick = (w: VueWrapper, i: number) => w.findAll('.list-group input[type="checkbox"]')[i]!;
  const how = (w: VueWrapper) => w.findAll(".col-lg-7 .card")[1]!;

  it("offers the ways every invoice ticked takes, and says which of them takes less", async () => {
    const w = await open(taking({ methods: ["paypal", "bank_account"] }, {}, { saved: [visa, ledyard] }));
    expect(rows(w)).toEqual(["Ledyard Bank ••3307", "PayPal", "Another bank account"]);
    expect(on(w)).toEqual(["Ledyard Bank ••3307"]);
    expect(said(how(w))).toContain("INV-2026-0406 can't be paid by card.");
    expect(summary(w).at(-2)).toBe("Bank account No fee");
    // With only the other ticked, a card pays it too, and what is chosen stays chosen.
    await tick(w, 0).setValue(false);
    expect(rows(w)).toEqual(["Visa ••4242", "Ledyard Bank ••3307", "PayPal", "Another card or bank account"]);
    expect(on(w)).toEqual(["Ledyard Bank ••3307"]);
    expect(said(how(w))).not.toContain("can't be paid");
  });

  it("comes back to the way chosen, and the field's tab, once the invoices ticked take it again", async () => {
    const w = await open(taking({ methods: ["bank_account"] }, {}, { provider: "dev", publishable_key: "" }), {});
    await tick(w, 0).setValue(false);
    await w.findAll(".bc-method input")[0]!.setValue();
    expect(on(w)).toEqual(["PayPal"]);
    await tick(w, 0).setValue(true);
    // A bank account is all both take, so its field is all there is.
    expect(rows(w)).toEqual([]);
    expect(w.findAll(".bc-paytab").map((l) => said(l))).toEqual(["US bank account No fee"]);
    expect(tab(w, "US bank account").classes()).toContain("on");
    expect(summary(w).at(-1)).toBe("Total $4,294.80");
    await tick(w, 0).setValue(false);
    expect(on(w)).toEqual(["PayPal"]);
    await w.findAll(".bc-method input")[1]!.setValue();
    // The tab shown stays so until another is chosen, which comes back the same way.
    expect(tab(w, "US bank account").classes()).toContain("on");
    await tab(w, "Card").get("input").setValue();
    await tick(w, 0).setValue(true);
    expect(tab(w, "US bank account").classes()).toContain("on");
    await tick(w, 0).setValue(false);
    expect(tab(w, "Card").classes()).toContain("on");
  });

  it("asks for invoices with no way in common to be paid one at a time", async () => {
    const w = await open(
      taking({ methods: ["paypal"] }, { methods: ["card", "bank_account"] }, { provider: "dev", publishable_key: "" }),
    );
    expect(said(how(w).get(".alert"))).toBe(
      "These invoices can't be paid together. INV-2026-0406 can't be paid by card or bank account. " +
        "INV-2026-0435 can't be paid by PayPal. Tick one at a time to pay it.",
    );
    expect(rows(w)).toEqual([]);
    expect(how(w).get(".bc-payel").attributes("style")).toContain("display: none");
    expect(said(how(w))).not.toContain("Paying doesn't save");
    expect(summary(w)).toEqual(["INV-2026-0406 $2,337.30", "INV-2026-0435 $1,957.50", "Total $4,294.80"]);
    expect(payButton(w).attributes("disabled")).toBeDefined();
    await tick(w, 0).setValue(false);
    expect(how(w).find(".alert").exists()).toBe(false);
    expect(payButton(w).attributes("disabled")).toBeUndefined();
    await tick(w, 0).setValue(true);
    await tick(w, 1).setValue(false);
    expect(on(w)).toEqual(["PayPal"]);
  });

  it("offers a part only while each invoice ticked may be paid in part, naming the one that may not", async () => {
    const w = await open(taking({ parts: false }, {}, { provider: "dev", publishable_key: "" }));
    const parts = () => w.find('input[inputmode="decimal"]');
    expect(parts().exists()).toBe(false);
    expect(said(w.findAll(".col-lg-7 .card")[0]!)).toContain("INV-2026-0406 can't be paid in part.");
    await tick(w, 0).setValue(false);
    await w.findAll('.form-check input[type="radio"]')[1]!.setValue();
    await parts().setValue("250.00");
    expect(figure(w)).toBe("$257.50");
    // Ticked with it again, both are paid in full, and the part typed comes back with the one it was typed for.
    await tick(w, 0).setValue(true);
    expect(parts().exists()).toBe(false);
    expect(figure(w)).toBe("$4,423.64");
    await tick(w, 0).setValue(false);
    expect(figure(w)).toBe("$257.50");
    // Alone, an invoice paid in full says nothing of parts.
    await tick(w, 0).setValue(true);
    await tick(w, 1).setValue(false);
    expect(parts().exists()).toBe(false);
    expect(said(w.findAll(".col-lg-7 .card")[0]!)).not.toContain("in part");
  });

  it("names the invoices that cannot be paid online, leading to each, and leaves them out of the sum", async () => {
    let w = await open({ ...harbor, not_online: ["INV-2026-0440"] });
    const left = w.findAll(".col-lg-7 .card")[0]!.get("p.small");
    expect(left.text()).toBe("INV-2026-0440 is paid by check or bank transfer, not online.");
    expect(left.get("a").attributes("href")).toBe("/invoices/INV-2026-0440");
    w.unmount();
    // One paid by card alone is left out too, while the card provider takes no payments.
    w = await open(taking({ methods: ["card"] }, {}, { ready: false, not_online: ["INV-2026-0440"] }));
    expect(said(w.get(".bc-head"))).toContain("1 invoice · $1,957.50 due");
    expect(w.findAll(".list-group-item")).toHaveLength(1);
    expect(w.findAll(".col-lg-7 .card")[0]!.get("p.small").text()).toBe(
      "INV-2026-0406, INV-2026-0440 are paid by check or bank transfer, not online.",
    );
  });

  it("says there is nothing to pay online when every invoice open is paid another way", async () => {
    const w = await open({ ...harbor, invoices: [], owed: 0, not_online: ["INV-2026-0440"] });
    expect(w.get(".bc-empty-title").text()).toBe("Nothing to pay online");
    expect(w.get(".bc-empty p").text()).toBe("INV-2026-0440 is paid by check or bank transfer, not online.");
    expect(w.find("button.btn-primary").exists()).toBe(false);
  });
});

describe("paying with the processing fees waived", () => {
  it("says nothing of fees to a customer whose fees are waived, whichever way they choose", async () => {
    const w = await open({
      ...withPayPal,
      saved: [visa, ledyard],
      card_fee: { percent: 0, fixed: 0, wording: "" },
      paypal_fee: { percent: 0, fixed: 0, wording: "" },
      fees_off: true,
    });
    expect(ways(w)).toEqual([
      "VISA Visa ••4242 Expires 04/28 · saved",
      "Ledyard Bank ••3307 US bank account · saved",
      "PayPal Pay from your PayPal account",
      "Another card or bank account",
    ]);
    const lines = ["INV-2026-0406 $2,337.30", "INV-2026-0435 $1,957.50", "Total $4,294.80"];
    expect(summary(w)).toEqual(lines);
    expect(said(w.get(".col-lg-5 p.small"))).toBe("Charged to Visa ••4242 now.");

    await way(w, "Ledyard").get("input").setValue();
    expect(summary(w)).toEqual(lines);
    await way(w, "PayPal").get("input").setValue();
    expect(summary(w)).toEqual(lines);
    expect(said(w.get(".col-lg-5 p.small"))).toBe("PayPal charges $4,294.80.");
    await way(w, "Another").get("input").setValue();
    expect(w.findAll(".bc-paytab").map((l) => said(l))).toEqual(["Card", "US bank account"]);
    expect(summary(w)).toEqual(lines);
    await tab(w, "US bank account").get("input").setValue();
    expect(summary(w)).toEqual(lines);
    expect(w.text()).not.toMatch(/fee/i);
  });
});
