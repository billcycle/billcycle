// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import type { Paid } from "@/features/portal-paid/api";
import PaymentDoneView from "@/features/portal-paid/PaymentDoneView.vue";
import { useTitleStore } from "@/stores/title";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const PAID = "/portal/payments/PAY-2026-0415";

// harbor is the drawing's payment: Harbor & Pine's two invoices paid by Visa ••4242, with the 3% card fee, on December
// 6 at 10:21 AM where the browser is.
const harbor = (more: Partial<Paid> = {}): Paid => ({
  number: "PAY-2026-0415",
  receipt: "RCT-2026-0415",
  status: "succeeded",
  paid_at: new Date(2026, 11, 6, 10, 21).toISOString(),
  method: "card",
  card: "visa",
  last4: "4242",
  bank: "",
  clears_on: "",
  amount: 429480,
  fee: 12884,
  fee_percent: 3,
  fee_fixed: 0,
  fees_off: false,
  currency: "USD",
  invoices: [
    { number: "INV-2026-0406", title: "Workstation replacements", amount: 233730, balance: 0 },
    { number: "INV-2026-0435", title: "Patient portal integration, November", amount: 195750, balance: 0 },
  ],
  receipt_to: ["office@harborpine.example"],
  payer_email: "",
  ...more,
});

// byBank is the drawing's payment from a bank account, started at the same time, with no fee, and clearing: its
// invoices still owe all of it, it should clear on Thursday, December 10, and no receipt has gone.
const byBank = (more: Partial<Paid> = {}): Paid =>
  harbor({
    status: "pending",
    method: "bank_account",
    card: "",
    last4: "3412",
    bank: "Bar Harbor Bank",
    clears_on: "2026-12-10",
    fee: 0,
    fee_percent: 0,
    invoices: [
      { number: "INV-2026-0406", title: "Workstation replacements", amount: 233730, balance: 233730 },
      { number: "INV-2026-0435", title: "Patient portal integration, November", amount: 195750, balance: 195750 },
    ],
    receipt_to: [],
    ...more,
  });

async function open(answers: Answers, at = "/paid/PAY-2026-0415"): Promise<Router> {
  answer(fetchMock, answers);
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", name: "portal-home", component: { template: "<p>home</p>" } },
      { path: "/paid/:number", name: "portal-paid", component: PaymentDoneView },
      { path: "/:pathMatch(.*)*", name: "not-found", component: { template: "<p>Page not found</p>" } },
    ],
  });
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] } });
  await flushPromises();
  return router;
}

// lines are the card's lines under the figure, each a label and a value.
const lines = () => wrapper!.findAll(".bc-row-line").map((l) => l.findAll(":scope > span").map((s) => s.text()));
const buttons = () =>
  wrapper!.findAll(".d-grid .btn").map((b) => [b.text(), b.attributes("href"), b.classes().includes("btn-primary")]);

describe("the page after paying", () => {
  it("says the payment was received, what was charged to which card and when, what it paid, and where the receipt went", async () => {
    await open({ [`GET ${PAID}`]: harbor() });
    expect(asked(fetchMock)).toEqual([`GET ${PAID}`]);
    expect(useTitleStore().own).toBe("Payment received");
    expect(wrapper!.get("h1").text()).toBe("Payment received");
    expect(wrapper!.get(".bc-entry-icon + h1 + p").text()).toBe("Thank you. Your invoices are paid.");
    expect(wrapper!.get(".bc-figure").text()).toBe("$4,423.64");
    expect(wrapper!.get(".bc-figure-box + p").text()).toBe("Charged to Visa ••4242 · December 6, 2026, 10:21 AM");
    expect(lines()).toEqual([
      ["INV-2026-0406 · Workstation replacements", "$2,337.30"],
      ["INV-2026-0435 · Patient portal integration, November", "$1,957.50"],
      ["Card processing fee, 3%", "$128.84"],
      ["Total", "$4,423.64"],
    ]);
    expect(wrapper!.get("p.d-flex").text()).toBe("Receipt RCT-2026-0415 is on its way to office@harborpine.example.");
    expect(buttons()).toEqual([
      ["Download receipt", "/api/v1/portal/payments/PAY-2026-0415/receipt?download=1", true],
      ["Back to your account", "/", false],
    ]);
    // The receipt's button keeps its icon and words at the left of the box it fills, as the drawing has it.
    const receipt = wrapper!.get(".d-grid a.btn-primary");
    expect(receipt.find(".bi-download").exists()).toBe(true);
    expect(receipt.classes()).toContain("d-inline-flex");
    expect(receipt.classes()).not.toContain("justify-content-center");
  });

  it.each<[string, Partial<Paid>, string, string[], string]>([
    [
      "a part payment went towards the invoice it paid some of",
      {
        amount: 50000,
        fee: 1480,
        fee_percent: 2.9,
        fee_fixed: 30,
        invoices: [{ number: "INV-2026-0406", title: "", amount: 50000, balance: 183730 }],
        receipt_to: ["office@harborpine.example", "billing@harborpine.example", "front@harborpine.example"],
      },
      "Thank you. It went towards your invoice.",
      ["Card processing fee, 2.9% + $0.30", "$14.80"],
      "Receipt RCT-2026-0415 is on its way to office@harborpine.example and 2 others.",
    ],
    [
      "one invoice paid in full, with no fee, by a card of another brand",
      {
        amount: 233730,
        fee: 0,
        fee_percent: 0,
        card: "amex",
        last4: "0005",
        invoices: [{ number: "INV-2026-0406", title: "Workstation replacements", amount: 233730, balance: 0 }],
      },
      "Thank you. Your invoice is paid.",
      ["Card", "No fee"],
      "Receipt RCT-2026-0415 is on its way to office@harborpine.example.",
    ],
  ])("%s", async (_, more, sub, fee, receipt) => {
    await open({ [`GET ${PAID}`]: harbor(more) });
    expect(wrapper!.get(".bc-entry-icon + h1 + p").text()).toBe(sub);
    expect(lines().at(-2)).toEqual(fee);
    expect(wrapper!.get("p.d-flex").text()).toBe(receipt);
  });

  it("says a bank payment is on its way, from which bank, with no fee, and when it should clear", async () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date(2026, 11, 6, 10, 22));
    await open({ [`GET ${PAID}`]: byBank() });
    expect(useTitleStore().own).toBe("Payment on its way");
    expect(wrapper!.get("h1").text()).toBe("Payment on its way");
    expect(wrapper!.get(".bc-entry-icon").classes()).toContain("bg-primary-subtle");
    expect(wrapper!.find(".bc-entry-icon .bi-hourglass-split").exists()).toBe(true);
    expect(wrapper!.get(".bc-entry-icon + h1 + p").text()).toBe("Your bank payment has started.");
    expect(wrapper!.get(".bc-figure").text()).toBe("$4,294.80");
    expect(wrapper!.get(".bc-figure-box + p").text()).toBe("From Bar Harbor Bank ••3412 · December 6, 2026, 10:21 AM");
    expect(lines()).toEqual([
      ["INV-2026-0406 · Workstation replacements", "$2,337.30"],
      ["INV-2026-0435 · Patient portal integration, November", "$1,957.50"],
      ["Bank payment", "No fee"],
      ["Total", "$4,294.80"],
    ]);
    const alert = wrapper!.get(".alert-info");
    expect(alert.attributes("role")).toBe("note");
    expect(alert.text()).toBe(
      "A bank payment takes about four business days. This one should clear by Thursday, December 10. Until then " +
        "your invoices show it as clearing, and nothing more is due. The receipt comes when it clears; if the bank " +
        "turns it down, we email you.",
    );
    // No receipt has gone, so there is none to name or download.
    expect(wrapper!.find("p.d-flex").exists()).toBe(false);
    expect(buttons()).toEqual([["Back to your account", "/", true]]);
  });

  it("says a bank payment towards one invoice shows on it as clearing", async () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date(2026, 11, 6, 10, 22));
    await open({
      [`GET ${PAID}`]: byBank({
        amount: 233730,
        invoices: [{ number: "INV-2026-0406", title: "Workstation replacements", amount: 233730, balance: 233730 }],
      }),
    });
    expect(wrapper!.get(".alert-info").text()).toContain("Until then your invoice shows it as clearing");
  });

  it("says a bank payment that cleared was received from its bank, and offers its receipt", async () => {
    await open({
      [`GET ${PAID}`]: byBank({
        status: "succeeded",
        clears_on: "",
        invoices: [
          { number: "INV-2026-0406", title: "Workstation replacements", amount: 233730, balance: 0 },
          { number: "INV-2026-0435", title: "Patient portal integration, November", amount: 195750, balance: 0 },
        ],
        receipt_to: ["office@harborpine.example"],
      }),
    });
    expect(wrapper!.get("h1").text()).toBe("Payment received");
    expect(wrapper!.get(".bc-entry-icon + h1 + p").text()).toBe("Thank you. Your invoices are paid.");
    expect(wrapper!.get(".bc-figure-box + p").text()).toBe("From Bar Harbor Bank ••3412 · December 6, 2026, 10:21 AM");
    expect(lines().at(-2)).toEqual(["Bank payment", "No fee"]);
    expect(wrapper!.find(".alert-info").exists()).toBe(false);
    expect(wrapper!.get("p.d-flex").text()).toBe("Receipt RCT-2026-0415 is on its way to office@harborpine.example.");
    expect(buttons().map(([text]) => text)).toEqual(["Download receipt", "Back to your account"]);
  });

  it("says a payment with PayPal was received from the PayPal account PayPal named, with PayPal's fee", async () => {
    await open({
      [`GET ${PAID}`]: harbor({
        method: "paypal",
        card: "",
        last4: "",
        fee: 15032,
        fee_percent: 3.5,
        payer_email: "office@harborpine.example",
      }),
    });
    expect(wrapper!.get("h1").text()).toBe("Payment received");
    expect(wrapper!.get(".bc-figure").text()).toBe("$4,445.12");
    const how = wrapper!.get(".bc-figure-box + p");
    expect(how.text()).toBe("Paid with PayPal, office@harborpine.example · December 6, 2026, 10:21 AM");
    expect(how.classes()).toContain("text-break");
    expect(lines()).toEqual([
      ["INV-2026-0406 · Workstation replacements", "$2,337.30"],
      ["INV-2026-0435 · Patient portal integration, November", "$1,957.50"],
      ["PayPal processing fee, 3.5%", "$150.32"],
      ["Total", "$4,445.12"],
    ]);
    expect(wrapper!.get("p.d-flex").text()).toBe("Receipt RCT-2026-0415 is on its way to office@harborpine.example.");
  });

  it("says a payment with PayPal at no fee, from an account PayPal did not name, as PayPal's", async () => {
    await open({
      [`GET ${PAID}`]: harbor({ method: "paypal", card: "", last4: "", fee: 0, fee_percent: 0, payer_email: "" }),
    });
    expect(wrapper!.get(".bc-figure-box + p").text()).toBe("Paid with PayPal · December 6, 2026, 10:21 AM");
    expect(lines()).toContainEqual(["PayPal", "No fee"]);
  });

  it.each([
    ["with PayPal", harbor({ method: "paypal", card: "", last4: "", fee: 0, fee_percent: 0, fees_off: true })],
    ["from a bank account", byBank({ fees_off: true })],
  ])("has no fee's line for a payment %s by a customer whose processing fees are waived", async (_, paid) => {
    await open({ [`GET ${PAID}`]: paid });
    expect(lines()).toEqual([
      ["INV-2026-0406 · Workstation replacements", "$2,337.30"],
      ["INV-2026-0435 · Patient portal integration, November", "$1,957.50"],
      ["Total", "$4,294.80"],
    ]);
    expect(wrapper!.text()).not.toMatch(/fee/i);
  });

  it("names a card of a brand it does not know as the provider gives it", async () => {
    await open({ [`GET ${PAID}`]: harbor({ card: "cartes_bancaires", last4: "1001" }) });
    expect(wrapper!.get(".bc-figure-box + p").text()).toBe(
      "Charged to cartes_bancaires ••1001 · December 6, 2026, 10:21 AM",
    );
  });

  it("says nothing of a receipt for a payment that went to no invoice, and leads back to the account", async () => {
    await open({ [`GET ${PAID}`]: harbor({ invoices: [], receipt_to: [], amount: 5000, fee: 150 }) });
    expect(wrapper!.find("p.d-flex").exists()).toBe(false);
    expect(lines()).toEqual([
      ["Card processing fee, 3%", "$1.50"],
      ["Total", "$51.50"],
    ]);
    expect(buttons()).toEqual([["Back to your account", "/", true]]);
  });

  it("is the not-found page, at the address asked for, for a payment that is not the customer's", async () => {
    const router = await open(
      {
        [`GET /portal/payments/PAY-2026-0001`]: () =>
          json({ error: "There is no payment PAY-2026-0001.", code: "not_found" }, 404),
      },
      "/paid/PAY-2026-0001",
    );
    expect(router.currentRoute.value.name).toBe("not-found");
    expect(router.currentRoute.value.fullPath).toBe("/paid/PAY-2026-0001");
    expect(wrapper!.text()).toBe("Page not found");
  });

  it("says why it could not be read, and reads it again", async () => {
    let fail = true;
    await open({
      [`GET ${PAID}`]: () => (fail ? json({ error: "internal error", code: "internal_error" }, 500) : json(harbor())),
    });
    expect(wrapper!.get(".alert-danger").text()).toContain(
      "Something went wrong on the server. Try again in a moment.",
    );
    fail = false;
    await wrapper!.get(".alert-danger button").trigger("click");
    await flushPromises();
    expect(wrapper!.find(".alert-danger").exists()).toBe(false);
    expect(wrapper!.get("h1").text()).toBe("Payment received");
  });
});
