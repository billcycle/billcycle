// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { anyWay, dana, jamie, nora, offered, owing } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import { openedInvoice } from "@/features/invoices/__tests__/invoices";
import InvoiceSheet from "@/features/invoices/components/InvoiceSheet.vue";
import type { LateFee } from "@/features/invoices/api";
import type { PaidToward, PortalInvoice } from "@/features/portal-invoices/api";
import PortalInvoiceView from "@/features/portal-invoices/PortalInvoiceView.vue";
import { firstStart, useBusinessStore } from "@/stores/business";
import { usePortalAccountStore, type AutopayGlance, type PayOffer } from "@/stores/portalAccount";
import { usePortalSessionStore } from "@/stores/portalSession";
import { useTitleStore } from "@/stores/title";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.setSystemTime(new Date(2026, 11, 8, 9, 2));
  usePortalSessionStore().me = dana;
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const INVOICE = "/portal/invoices/INV-2026-0004";
const Page = { template: "<p>page</p>" };

// website is the invoice as the portal shows it, sent the day it is dated.
const website = (more: Partial<PortalInvoice> = {}): PortalInvoice => ({
  ...openedInvoice(),
  sent_on: "2026-12-07",
  payments: [],
  subscription: null,
  run_on: "",
  for_autopay: false,
  next_fee: null,
  ...more,
});

// lateFee is a late fee of $25.00 standing on the invoice, numbered n and added on day.
const lateFee = (n: number, day: string): LateFee => ({ fee_no: n, added_on: day, amount: 2500, tax: 0, total: 2500 });
// feeing is the invoice overdue since Nov 14 with the fees given standing on it, and the next to come on Dec 28.
const feeing = (...fees: LateFee[]) =>
  website({
    status: "overdue",
    due_on: "2026-11-14",
    total: 103869 + 2500 * fees.length,
    balance: 103869 + 2500 * fees.length,
    late_fees: fees,
    next_fee: { on: "2026-12-28", amount: 2500 },
  });

// paidBy is a payment towards the invoice, numbered n, received on day, by method, of which amount went to it.
const paidBy = (n: number, day: string, method: string, reference: string, amount: number): PaidToward => ({
  number: `PAY-2026-0${n}`,
  receipt: `RCT-2026-0${n}`,
  received_on: day,
  method,
  reference,
  card: "",
  last4: "",
  amount,
  credit: false,
  applied_on: "",
  fee: 0,
  fee_percent: 0,
  fee_fixed: 0,
  autopay: false,
  receipt_to: [],
});

// byAutopay is the payment autopay made with Dana's Visa on day that paid the invoice alone, with its fee, its receipt
// emailed to each of to.
const byAutopay = (day: string, to: string[]): PaidToward => ({
  ...paidBy(412, day, "card", "", 103869),
  card: "visa",
  last4: "4242",
  fee: 3116,
  fee_percent: 3,
  fee_fixed: 0,
  autopay: true,
  receipt_to: to,
});

// fromCredit is what of the customer's account credit, left over from a card payment numbered n, went to the invoice
// on the day applied: the card is no part of how this invoice was paid.
const fromCredit = (n: number, applied: string, amount: number): PaidToward => ({
  ...paidBy(n, "2026-11-15", "card", "", amount),
  card: "visa",
  last4: "4242",
  credit: true,
  applied_on: applied,
});

// paidInFull is the invoice paid in full on Dec 6 by the payments given.
const paidInFull = (...payments: PaidToward[]) =>
  website({ status: "paid", amount_paid: 103869, balance: 0, paid_on: "2026-12-06", payments });

// facts are the lines the box lists beside its figure, each a label and a value.
const facts = () =>
  box()
    .findAll(".bc-row-line")
    .map((l) => l.findAll("span").map((s) => s.text()));
const buttons = () =>
  box()
    .findAll(".d-grid a")
    .map((a) => [a.text(), a.attributes("href"), a.classes().includes("btn-primary")]);

// The customer owes it and the overview's second invoice, as the frame was told.
const open2 = {
  number: "INV-2026-0004",
  title: "Website care, December",
  issued_on: "2026-12-07",
  due_on: "2026-12-22",
  currency: "USD",
  total: 103869,
  balance: 103869,
  clearing: 0,
};

async function open(
  answers: Answers,
  at = "/invoices/INV-2026-0004",
  others = [open2, owing.open[1]!],
  offer: PayOffer | null = null,
): Promise<Router> {
  answer(fetchMock, answers);
  usePortalAccountStore().overview = { ...owing, open: others };
  usePortalAccountStore().offer = offer;
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/invoices", name: "portal-invoices", component: Page },
      { path: "/pay", name: "portal-pay", component: Page },
      { path: "/subscriptions", name: "portal-subscriptions", component: Page },
      { path: "/subscriptions/:id", name: "portal-subscription", component: Page },
      { path: "/invoices/:number", name: "portal-invoice", component: PortalInvoiceView },
      { path: "/:pathMatch(.*)*", name: "not-found", component: { template: "<p>Page not found</p>" } },
    ],
  });
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] } });
  await flushPromises();
  return router;
}

const box = () => wrapper!.get(".vstack > .card");

describe("an invoice in the portal", () => {
  it("is what is owed and by when, the invoice as it was sent, and the others open", async () => {
    await open({ [`GET ${INVOICE}`]: website() });
    expect(asked(fetchMock)).toEqual([`GET ${INVOICE}`]);
    expect(useTitleStore().own).toBe("Invoice INV-2026-0004");
    const back = wrapper!.get(".mb-2 a");
    expect(back.text()).toBe("Invoices");
    expect(back.attributes("href")).toBe("/invoices");
    expect(wrapper!.get("h1 .text-nowrap").text()).toBe("INV-2026-0004");
    expect(wrapper!.get("h1 .bc-badge").text()).toBe("Due");
    expect(wrapper!.get("h1 .bc-badge").attributes("data-status")).toBe("due");
    expect(wrapper!.get(".bc-head .bc-sub").text()).toBe("Website care, December · sent Dec 7, 2026");
    expect(box().get(".bc-label").text()).toBe("Amount due");
    expect(box().get(".bc-figure-plain").text()).toBe("$1,038.69");
    expect(box().get("p").text()).toBe("Due December 22, 2026, in 2 weeks");
    expect(box().get("p").classes()).toContain("text-body-secondary");
    const pdf = box().get("a.btn");
    expect(pdf.text()).toBe("Download PDF");
    expect(pdf.attributes("href")).toBe("/api/v1/portal/invoices/INV-2026-0004/pdf?download=1");
    // Its icon and words start at its left, as drawn, under a Pay button whose words are centred.
    expect(pdf.classes()).toEqual(expect.arrayContaining(["d-inline-flex", "align-items-center", "gap-2"]));
    expect(pdf.classes()).not.toContain("justify-content-center");
    expect(wrapper!.getComponent(InvoiceSheet).props()).toMatchObject({
      invoice: website(),
      business: website().sent_as.business,
      customer: website().sent_as.customer,
      paying: null,
    });
    // The other invoice open, which opens its own page; this one is not listed again.
    const also = wrapper!.findAll(".card").at(-1)!;
    expect(also.get(".card-header h2").text()).toBe("Also open");
    expect(also.findAll("li")).toHaveLength(1);
    expect(also.get("li a").text()).toBe("INV-2026-0435");
    expect(also.get("li a").attributes("href")).toBe("/invoices/INV-2026-0435");
    expect(also.get("li .small").text()).toBe("Patient portal integration, November · due Jan 2, 2027");
    expect(also.get("li > span").text()).toBe("$1,957.50");
  });

  it("says on its sheet how it could be paid online when it was sent", async () => {
    const paying = {
      site: "billing.fjordworks.example",
      methods: ["card"],
      fee_percent: 3,
      fee_fixed: 0,
      paypal_fee_percent: 0,
      paypal_fee_fixed: 0,
      online_only: false,
    };
    const sent = website();
    await open({ [`GET ${INVOICE}`]: website({ sent_as: { ...sent.sent_as, paying, tax_heading: true } }) });
    expect(wrapper!.get(".bc-sheet-word").text()).toBe("Tax invoice");
    expect(wrapper!.getComponent(InvoiceSheet).props("paying")).toEqual(paying);
    expect(wrapper!.get(".bc-sheet-notes > div").text()).toBe(
      "PayingPay online at billing.fjordworks.example: card (a 3% processing fee is added). " +
        "Checks to Fjord Works LLC, at the address above.",
    );
  });

  it("counts the days an overdue invoice is late, in red", async () => {
    await open({ [`GET ${INVOICE}`]: website({ status: "overdue", due_on: "2026-11-19" }) });
    expect(wrapper!.get("h1 .bc-badge").text()).toBe("Overdue");
    expect(box().get(".bc-label").text()).toBe("Overdue");
    expect(box().get(".bc-label").classes()).toContain("text-danger");
    expect(box().get("p").text()).toBe("Was due November 19, 2026, 19 days ago");
    expect(box().get("p").classes()).toEqual(expect.arrayContaining(["text-danger", "fw-semibold"]));
  });

  it("says a day late in the singular", async () => {
    await open({ [`GET ${INVOICE}`]: website({ status: "overdue", due_on: "2026-12-07" }) });
    expect(box().get("p").text()).toBe("Was due December 7, 2026, 1 day ago");
  });

  it("says each late fee standing and the balance due beside the figure, and when the next comes, as drawn", async () => {
    useBusinessStore().facts = {
      name: "Fjord Works",
      email: "billing@fjord.example",
      phone: "(802) 555-0142",
      version: "",
      site: "billing.fjord.example",
      time_zone: "",
      brand: null,
      portal: firstStart,
      notice: "",
      can_pay: false,
    };
    await open({ [`GET ${INVOICE}`]: feeing(lateFee(1, "2026-11-28")) }, undefined, undefined, payable());
    expect(box().get(".bc-figure-plain").text()).toBe("$1,063.69");
    expect(facts()).toEqual([
      ["Invoice", "$1,038.69"],
      ["Late fee, added Nov 28", "$25.00"],
      ["Balance due", "$1,063.69"],
    ]);
    expect(
      box()
        .findAll(".bc-row-line")
        .map((l) => l.findAll("b").length),
    ).toEqual([0, 0, 2]);
    expect(box().get("[data-test=next-fee]").text()).toBe(
      "If it is still unpaid on December 28, 2026, another late fee of $25.00 is added. Questions about it? Call " +
        "(802) 555-0142.",
    );
    expect(box().get("[data-test=next-fee] i").classes()).toContain("bi-exclamation-circle");
  });

  it("lists each fee of several, and warns of the first while none stands, without a phone the business has not given", async () => {
    await open({ [`GET ${INVOICE}`]: feeing(lateFee(1, "2026-10-29"), lateFee(2, "2026-11-28")) });
    expect(facts()).toEqual([
      ["Invoice", "$1,038.69"],
      ["Late fee, added Oct 29", "$25.00"],
      ["Late fee, added Nov 28", "$25.00"],
      ["Balance due", "$1,088.69"],
    ]);
    wrapper!.unmount();
    await open({ [`GET ${INVOICE}`]: feeing() });
    expect(box().find(".col-md-5").exists()).toBe(false);
    expect(box().get("[data-test=next-fee]").text()).toBe(
      "If it is still unpaid on December 28, 2026, a late fee of $25.00 is added.",
    );
  });

  it("says nothing of a late fee to come before the invoice is overdue, or when none is", async () => {
    await open({ [`GET ${INVOICE}`]: website({ next_fee: { on: "2027-01-05", amount: 2500 } }) });
    expect(box().find("[data-test=next-fee]").exists()).toBe(false);
    wrapper!.unmount();
    await open({ [`GET ${INVOICE}`]: website({ status: "overdue", due_on: "2026-11-19" }) });
    expect(box().find("[data-test=next-fee]").exists()).toBe(false);
    expect(box().find("hr").exists()).toBe(false);
  });

  it("says what is left of a part-paid invoice, with a bar of what is paid, badged Part paid beside where it stands", async () => {
    await open({ [`GET ${INVOICE}`]: website({ amount_paid: 50000, balance: 53869 }) });
    expect(wrapper!.findAll("h1 .bc-badge").map((b) => [b.text(), b.attributes("data-status")])).toEqual([
      ["Due", "due"],
      ["Part paid", "due"],
    ]);
    expect(box().get(".bc-label").text()).toBe("Balance due");
    expect(box().get(".bc-figure-plain").text()).toBe("$538.69");
    const bar = box().get(".progress");
    expect(bar.attributes()).toMatchObject({
      role: "progressbar",
      "aria-label": "Paid so far",
      "aria-valuenow": "50000",
      "aria-valuemin": "0",
      "aria-valuemax": "103869",
    });
    expect(parseFloat(bar.get<HTMLElement>(".progress-bar").element.style.width)).toBeCloseTo(48.14, 2);
    expect(box().get("p").text()).toBe("$500.00 of $1,038.69 paid · due December 22, 2026");
    expect(box().get("p").classes()).toEqual(expect.arrayContaining(["mt-2", "text-body-secondary"]));
  });

  it("calls what is left of a late part-paid invoice its balance due, and says how late under it without alarm", async () => {
    await open({
      [`GET ${INVOICE}`]: website({ status: "overdue", due_on: "2026-11-19", amount_paid: 50000, balance: 53869 }),
    });
    expect(wrapper!.findAll("h1 .bc-badge").map((b) => [b.text(), b.attributes("data-status")])).toEqual([
      ["Overdue", "overdue"],
      ["Part paid", "due"],
    ]);
    expect(box().get(".bc-label").text()).toBe("Balance due");
    expect(box().get(".bc-label").classes()).not.toContain("text-danger");
    expect(box().get(".bc-figure-plain").text()).toBe("$538.69");
    expect(box().find(".progress").exists()).toBe(true);
    expect(box().get("p").text()).toBe("$500.00 of $1,038.69 paid · was due November 19, 2026");
    expect(box().get("p").classes()).not.toContain("text-danger");
    expect(box().get("p").classes()).toContain("text-body-secondary");
  });

  it("says what a paid invoice came to and the day it was paid", async () => {
    await open({
      [`GET ${INVOICE}`]: website({ status: "paid", amount_paid: 103869, balance: 0, paid_on: "2026-12-06" }),
    });
    expect(wrapper!.findAll("h1 .bc-badge").map((b) => [b.text(), b.attributes("data-status")])).toEqual([
      ["Paid", "paid"],
    ]);
    expect(box().get(".bc-label").text()).toBe("Paid");
    expect(box().get(".bc-label").classes()).not.toContain("text-danger");
    expect(box().get(".bc-figure-plain").text()).toBe("$1,038.69");
    expect(box().find(".progress").exists()).toBe(false);
    expect(box().get("p").text()).toBe("December 6, 2026");
    expect(box().get("p").classes()).toEqual(expect.arrayContaining(["mt-1", "text-body-secondary"]));
    // Without the day it was paid, the line under it says nothing.
    wrapper!.unmount();
    await open({ [`GET ${INVOICE}`]: website({ status: "paid", amount_paid: 103869, balance: 0, paid_on: "" }) });
    expect(box().get("p").text()).toBe("");
  });

  it("lists nothing beside the figure while nothing has paid it, and offers its PDF alone", async () => {
    await open({ [`GET ${INVOICE}`]: website() });
    expect(box().find(".col-md-5").exists()).toBe(false);
    expect(buttons()).toEqual([["Download PDF", "/api/v1/portal/invoices/INV-2026-0004/pdf?download=1", false]]);
  });

  it("says how one payment paid it in full, with its receipt, which Download receipt saves first", async () => {
    await open({ [`GET ${INVOICE}`]: paidInFull(paidBy(412, "2026-12-06", "check", "2901", 103869)) });
    expect(box().get("p").text()).toBe("December 6, 2026, by check");
    expect(facts()).toEqual([
      ["Paid with", "Check 2901"],
      ["Receipt", "RCT-2026-0412"],
    ]);
    expect(box().get(".col-md-5").classes()).toEqual(expect.arrayContaining(["order-2", "order-md-1"]));
    expect(buttons()).toEqual([
      ["Download receipt", "/api/v1/portal/payments/PAY-2026-0412/receipt?download=1", true],
      ["Download PDF", "/api/v1/portal/invoices/INV-2026-0004/pdf?download=1", false],
    ]);
    // Both start at their left, as drawn.
    for (const a of box().findAll(".d-grid a")) {
      expect(a.classes()).not.toContain("justify-content-center");
    }
  });

  it("says each way one payment can have paid it, and the day alone for a way it does not name", async () => {
    for (const [method, reference, line, how] of [
      ["transfer", "", "December 6, 2026, by bank transfer", "Bank transfer"],
      ["cash", "", "December 6, 2026, in cash", "Cash"],
      ["paypal", "", "December 6, 2026, with PayPal", "PayPal"],
      ["other", "Venmo", "December 6, 2026", "Venmo"],
    ] as const) {
      await open({ [`GET ${INVOICE}`]: paidInFull(paidBy(412, "2026-12-06", method, reference, 103869)) });
      expect(box().get("p").text()).toBe(line);
      expect(facts()[0]).toEqual(["Paid with", how]);
      wrapper!.unmount();
    }
    wrapper = null;
  });

  it("says the card a payment made online was charged to, and the day it was paid by card", async () => {
    await open({
      [`GET ${INVOICE}`]: paidInFull({ ...paidBy(412, "2026-12-06", "card", "", 103869), card: "visa", last4: "4242" }),
    });
    expect(box().get("p").text()).toBe("December 6, 2026, by card");
    // It paid others too, so its fee was for them all, and none of it is this invoice's to say.
    expect(facts()).toEqual([
      ["Charged to", "Visa ••4242"],
      ["Receipt", "RCT-2026-0412"],
    ]);
  });

  it("says autopay paid it, as drawn: by autopay, when, where the receipt went, and Manage autopay", async () => {
    const paid = paidInFull(byAutopay("2026-12-07", ["office@harborpine.example"]));
    await open({ [`GET ${INVOICE}`]: { ...paid, paid_on: "2026-12-07", subscription: 7 } });
    expect(box().get("p").text()).toBe("December 7, 2026, by autopay");
    expect(facts()).toEqual([
      ["Charged to", "Visa ••4242"],
      ["Card fee, 3%", "$31.16"],
      ["Charged in all", "$1,069.85"],
      ["Receipt", "RCT-2026-0412"],
    ]);
    expect(buttons().map(([text]) => text)).toEqual(["Download receipt", "Download PDF"]);
    const foot = box().get('[data-test="autopaid"]');
    expect(foot.text()).toBe(
      "Autopay paid it the day it was sent, and the receipt went to office@harborpine.example. Manage autopay",
    );
    expect(foot.get("i").classes()).toContain("bi-arrow-repeat");
    expect(foot.get("a").attributes("href")).toBe("/subscriptions/7");
  });

  it("leaves the receipt to a role that sees payments, and Manage autopay to one that manages it", async () => {
    usePortalSessionStore().me = nora;
    await open({ [`GET ${INVOICE}`]: paidInFull(paidBy(412, "2026-12-06", "check", "2901", 103869)) });
    expect(buttons().map(([text]) => text)).toEqual(["Download PDF"]);
    wrapper!.unmount();

    usePortalSessionStore().me = jamie;
    const paid = paidInFull(byAutopay("2026-12-07", ["office@harborpine.example"]));
    await open({ [`GET ${INVOICE}`]: { ...paid, paid_on: "2026-12-07", subscription: 7 } });
    expect(buttons().map(([text]) => text)).toEqual(["Download receipt", "Download PDF"]);
    const foot = box().get('[data-test="autopaid"]');
    expect(foot.text()).toBe("Autopay paid it the day it was sent, and the receipt went to office@harborpine.example.");
    expect(foot.find("a").exists()).toBe(false);
  });

  it("says when autopay paid it, and nothing of a receipt that went nowhere, managed from the subscriptions for one made by hand", async () => {
    for (const [day, to, made, said, href] of [
      [
        "2026-12-22",
        ["office@harborpine.example", "dana@harborpine.example"],
        7,
        "Autopay paid it on its due date, and the receipt went to office@harborpine.example and dana@harborpine.example.",
        "/subscriptions/7",
      ],
      [
        "2026-12-10",
        ["office@harborpine.example"],
        null,
        "Autopay paid it, and the receipt went to office@harborpine.example.",
        "/subscriptions",
      ],
      ["2026-12-07", [], 7, "Autopay paid it the day it was sent.", "/subscriptions/7"],
      ["2026-12-22", [], 7, "Autopay paid it on its due date.", "/subscriptions/7"],
      ["2026-12-10", [], null, "Autopay paid it.", "/subscriptions"],
    ] as const) {
      await open({ [`GET ${INVOICE}`]: { ...paidInFull(byAutopay(day, [...to])), paid_on: day, subscription: made } });
      const foot = box().get('[data-test="autopaid"]');
      expect([foot.text(), foot.get("a").attributes("href")]).toEqual([`${said} Manage autopay`, href]);
      wrapper!.unmount();
    }
    wrapper = null;
  });

  it("lists each payment that paid it, when several did, with how much of each went here", async () => {
    await open({
      [`GET ${INVOICE}`]: paidInFull(
        paidBy(398, "2026-12-03", "check", "2901", 50000),
        paidBy(412, "2026-12-06", "transfer", "", 53869),
      ),
    });
    expect(box().get("p").text()).toBe("December 6, 2026");
    expect(facts()).toEqual([
      ["Paid Dec 3, Check 2901", "$500.00"],
      ["Paid Dec 6, Bank transfer", "$538.69"],
    ]);
    expect(buttons().map(([text]) => text)).toEqual(["Download PDF"]);
  });

  it("says account credit paid it in full, on the day it was applied, with no receipt of its own", async () => {
    await open({ [`GET ${INVOICE}`]: paidInFull(fromCredit(412, "2026-12-06", 103869)) });
    expect(box().get("p").text()).toBe("December 6, 2026, from account credit");
    expect(facts()).toEqual([["Paid with", "Account credit"]]);
    expect(buttons().map(([text]) => text)).toEqual(["Download PDF"]);
  });

  it("lists what account credit paid among the payments, by the day it was applied", async () => {
    await open({
      [`GET ${INVOICE}`]: paidInFull(
        paidBy(398, "2026-12-03", "check", "2901", 50000),
        fromCredit(412, "2026-12-06", 53869),
      ),
    });
    expect(facts()).toEqual([
      ["Paid Dec 3, Check 2901", "$500.00"],
      ["Paid Dec 6, from account credit", "$538.69"],
    ]);
  });

  it("lists each payment so far of one part paid", async () => {
    await open({
      [`GET ${INVOICE}`]: website({
        amount_paid: 50000,
        balance: 53869,
        payments: [paidBy(398, "2026-12-03", "check", "2901", 50000)],
      }),
    });
    expect(facts()).toEqual([["Paid Dec 3, Check 2901", "$500.00"]]);
    expect(buttons().map(([text]) => text)).toEqual(["Download PDF"]);
  });

  it("says what is left to pay of each other invoice open", async () => {
    await open({ [`GET ${INVOICE}`]: website() }, undefined, [open2, { ...owing.open[1]!, balance: 95750 }]);
    expect(wrapper!.get("li > span").text()).toBe("$957.50");
  });

  it("says when an invoice with no title was sent, and has no Also open when it is the only one open", async () => {
    await open({ [`GET ${INVOICE}`]: website({ title: "" }) }, undefined, [open2]);
    expect(wrapper!.get(".bc-head .bc-sub").text()).toBe("Sent Dec 7, 2026");
    expect(wrapper!.text()).not.toContain("Also open");
  });

  it("names another invoice open by when it is due when it has no title", async () => {
    await open({ [`GET ${INVOICE}`]: website() }, undefined, [open2, { ...owing.open[1]!, title: "" }]);
    expect(wrapper!.get("li .small").text()).toBe("Due Jan 2, 2027");
  });

  it("is the not-found page, at the address asked for, for an invoice the customer does not have", async () => {
    const router = await open(
      {
        "GET /portal/invoices/INV-2026-9999": () =>
          json({ error: "There is no such invoice.", code: "not_found" }, 404),
      },
      "/invoices/INV-2026-9999",
    );
    expect(router.currentRoute.value.name).toBe("not-found");
    expect(router.currentRoute.value.fullPath).toBe("/invoices/INV-2026-9999");
    expect(wrapper!.text()).toBe("Page not found");
  });

  it("says what went wrong when the invoice cannot be read", async () => {
    await open({
      [`GET ${INVOICE}`]: () => json({ error: "Something went wrong on the server.", code: "unavailable" }, 503),
    });
    expect(wrapper!.get('[role="alert"]').text()).toBe("Something went wrong on the server.");
    expect(wrapper!.find("h1").exists()).toBe(false);
    expect(wrapper!.get(".mb-2 a").text()).toBe("Invoices");
  });
});

// What the customer can pay online while they owe this invoice and the overview's second: all of it, by card with the
// 3% fee, or by bank account.
const payable = (more: Partial<PayOffer> = {}): PayOffer => ({
  ...offered,
  invoices: [
    { number: "INV-2026-0004", owed: 103869, ...anyWay },
    { number: "INV-2026-0435", owed: 195750, ...anyWay },
  ],
  methods: ["card", "bank_account"],
  ...more,
});
// also is the card under the sheet, of the other invoices open.
const also = () => wrapper!.findAll(".card").at(-1)!;

describe("paying an invoice in the portal online", () => {
  it("offers Pay for what is owed, says what it comes to by card and by bank account, and pays both together", async () => {
    await open({ [`GET ${INVOICE}`]: website() }, undefined, undefined, payable());
    expect(buttons()).toEqual([
      ["Pay $1,038.69", "/pay?invoice=INV-2026-0004", true],
      ["Download PDF", "/api/v1/portal/invoices/INV-2026-0004/pdf?download=1", false],
    ]);
    expect(facts()).toEqual([
      ["By card, with the 3% fee", "$1,069.85"],
      ["By bank account, no fee", "$1,038.69"],
    ]);
    // Nothing is paid of it yet, so the least part says nothing.
    expect(box().find("hr").exists()).toBe(false);
    expect(also().get(".card-header h2").text()).toBe("Also open");
    const both = also().get(".card-header .bc-acts a");
    expect(both.text()).toBe("Pay both, $2,996.19");
    expect(both.attributes("href")).toBe("/pay");
    expect(both.classes()).toEqual(expect.arrayContaining(["btn-sm", "btn-outline-secondary"]));
  });

  it("says a card's fee with its fixed part, and by card alone when no bank account is offered", async () => {
    await open(
      { [`GET ${INVOICE}`]: website() },
      undefined,
      undefined,
      payable({ methods: ["card"], card_fee: { percent: 2.9, fixed: 30 } }),
    );
    expect(facts()).toEqual([["By card, with the 2.9% + $0.30 fee", "$1,069.11"]]);
  });

  it("says whom to write to where Pay would be while paying is turned off", async () => {
    useBusinessStore().facts = {
      name: "Fjord Works",
      email: "billing@fjord.example",
      phone: "",
      version: "1.0.0",
      site: "billing.fjord.example",
      time_zone: "",
      brand: null,
      portal: { ...firstStart, pay: false },
      notice: "",
      can_pay: false,
    };
    await open({ [`GET ${INVOICE}`]: website() });
    expect(buttons().map(([text]) => text)).toEqual(["Download PDF"]);
    expect(box().get('[data-test="turned-off"]').text()).toBe(
      "To pay, write to billing@fjord.example: Fjord Works takes payment for you.",
    );
  });

  it("lists no ways to pay when a card costs nothing more, or only a bank account is offered", async () => {
    for (const offer of [payable({ card_fee: { percent: 0, fixed: 0 } }), payable({ methods: ["bank_account"] })]) {
      await open({ [`GET ${INVOICE}`]: website() }, undefined, undefined, offer);
      expect(buttons().map(([text]) => text)).toEqual(["Pay $1,038.69", "Download PDF"]);
      expect(box().find(".col-md-5").exists()).toBe(false);
      wrapper!.unmount();
    }
    wrapper = null;
  });

  it("lists only the ways this invoice takes, and offers no Pay for one that takes none", async () => {
    const [this1, other] = payable().invoices;
    const taking = (methods: string[]) => payable({ invoices: [{ ...this1!, methods }, other!] });
    await open({ [`GET ${INVOICE}`]: website() }, undefined, undefined, taking(["card"]));
    expect(facts()).toEqual([["By card, with the 3% fee", "$1,069.85"]]);
    wrapper!.unmount();
    await open({ [`GET ${INVOICE}`]: website() }, undefined, undefined, payable({ invoices: [other!] }));
    expect(buttons().map(([text]) => text)).toEqual(["Download PDF"]);
    expect(box().find(".col-md-5").exists()).toBe(false);
  });

  it("says what a bank payment is clearing of it, and that nothing more is due, offering no Pay", async () => {
    const offer = payable({ invoices: [{ number: "INV-2026-0435", owed: 195750, ...anyWay }] });
    await open({ [`GET ${INVOICE}`]: website({ clearing: 103869 }) }, undefined, undefined, offer);
    // It keeps where it stands and its whole balance until the bank answers.
    expect(box().get(".bc-label").text()).toBe("Amount due");
    expect(box().get(".bc-figure-plain").text()).toBe("$1,038.69");
    expect(buttons().map(([text]) => text)).toEqual(["Download PDF"]);
    expect(box().find(".col-md-5").exists()).toBe(false);
    expect(box().get("hr + p").text()).toBe(
      "A bank payment of $1,038.69 is clearing. Until the bank answers, nothing more is due.",
    );
    expect(box().get("hr + p i").classes()).toContain("bi-hourglass-split");
  });

  it("offers Pay for what a bank payment clearing leaves of it, and says both", async () => {
    const offer = payable({
      least: 5000,
      invoices: [
        { number: "INV-2026-0004", owed: 53869, ...anyWay },
        { number: "INV-2026-0435", owed: 195750, ...anyWay },
      ],
    });
    const part = website({
      amount_paid: 20000,
      balance: 83869,
      clearing: 30000,
      payments: [paidBy(398, "2026-12-03", "check", "2901", 20000)],
    });
    await open({ [`GET ${INVOICE}`]: part }, undefined, undefined, offer);
    expect(buttons()[0]).toEqual(["Pay $538.69", "/pay?invoice=INV-2026-0004", true]);
    expect(
      box()
        .findAll("hr ~ p")
        .map((p) => p.text()),
    ).toEqual([
      "A bank payment of $300.00 is clearing. The rest, $538.69, is still due.",
      "Pay the rest at once, or in parts of at least $50.00.",
    ]);
  });

  it("says what paying comes to by each way of what a bank payment clearing leaves", async () => {
    const offer = payable({ invoices: [{ number: "INV-2026-0004", owed: 53869, ...anyWay }] });
    await open({ [`GET ${INVOICE}`]: website({ clearing: 50000 }) }, undefined, undefined, offer);
    expect(facts()).toEqual([
      ["By card, with the 3% fee", "$554.85"],
      ["By bank account, no fee", "$538.69"],
    ]);
  });

  it("says nothing of a bank payment once the invoice is paid", async () => {
    await open({ [`GET ${INVOICE}`]: paidInFull(paidBy(415, "2026-12-06", "bank_account", "", 103869)) });
    expect(box().find("hr").exists()).toBe(false);
  });

  it("offers Pay for what is left of one part paid, and says the least part that may be paid", async () => {
    const part = website({
      amount_paid: 50000,
      balance: 53869,
      payments: [paidBy(398, "2026-12-03", "check", "2901", 50000)],
    });
    await open({ [`GET ${INVOICE}`]: part }, undefined, undefined, payable({ least: 5000 }));
    expect(buttons()[0]).toEqual(["Pay $538.69", "/pay?invoice=INV-2026-0004", true]);
    expect(facts()).toEqual([["Paid Dec 3, Check 2901", "$500.00"]]);
    expect(box().find("hr").exists()).toBe(true);
    expect(box().get("hr + p").text()).toBe("Pay the rest at once, or in parts of at least $50.00.");
    expect(box().get("hr + p i").classes()).toContain("bi-info-circle");
    // While parts may not be paid, or none of this one, it says nothing of them.
    const whole = { ...payable().invoices[0]!, parts: false };
    for (const offer of [payable(), payable({ least: 5000, invoices: [whole] })]) {
      wrapper!.unmount();
      await open({ [`GET ${INVOICE}`]: part }, undefined, undefined, offer);
      expect(buttons()[0]![0]).toBe("Pay $538.69");
      expect(box().find("hr").exists()).toBe(false);
    }
  });

  it("says the card fee one card payment charged for it alone and what was charged in all, and offers the rest still to pay", async () => {
    const card = {
      ...paidBy(412, "2026-12-06", "card", "", 103869),
      card: "visa",
      last4: "4242",
      fee: 3116,
      fee_percent: 3,
      fee_fixed: 0,
    };
    await open(
      { [`GET ${INVOICE}`]: paidInFull(card) },
      undefined,
      [owing.open[1]!],
      payable({ invoices: [{ number: "INV-2026-0435", owed: 195750, ...anyWay }] }),
    );
    expect(box().get("p").text()).toBe("December 6, 2026, by card");
    expect(facts()).toEqual([
      ["Charged to", "Visa ••4242"],
      ["Card fee, 3%", "$31.16"],
      ["Charged in all", "$1,069.85"],
      ["Receipt", "RCT-2026-0412"],
    ]);
    expect(buttons().map(([text]) => text)).toEqual(["Download receipt", "Download PDF"]);
    expect(also().get(".card-header h2").text()).toBe("Still to pay");
    expect(also().get(".card-header .bc-acts a").text()).toBe("Pay $1,957.50");
  });

  it("says PayPal's fee one PayPal payment charged for it alone, and what was paid in all", async () => {
    const paypal = { ...paidBy(412, "2026-12-06", "paypal", "", 103869), fee: 3635, fee_percent: 3.5, fee_fixed: 0 };
    await open({ [`GET ${INVOICE}`]: paidInFull(paypal) });
    expect(box().get("p").text()).toBe("December 6, 2026, with PayPal");
    expect(facts()).toEqual([
      ["Paid with", "PayPal"],
      ["PayPal fee, 3.5%", "$36.35"],
      ["Paid in all", "$1,075.04"],
      ["Receipt", "RCT-2026-0412"],
    ]);
  });

  // A fee kept with neither a percent nor a fixed part, as an import may have brought one with its amount alone, is named
  // alone rather than "0%".
  it.each([
    ["a card's", "card", "Card fee"],
    ["PayPal's", "paypal", "PayPal fee"],
  ])("names %s fee kept without its terms by its name alone", async (_, method, said) => {
    const paid = { ...paidBy(412, "2026-12-06", method, "", 103869), fee: 3116, fee_percent: 0, fee_fixed: 0 };
    await open({ [`GET ${INVOICE}`]: paidInFull(paid) });
    expect(facts()[1]).toEqual([said, "$31.16"]);
  });

  it("says what it comes to by card, by PayPal and by bank account, each with its fee, as drawn", async () => {
    const cases: [string, Partial<PayOffer>, [string, string][]][] = [
      [
        "every way",
        { methods: ["card", "paypal", "bank_account"], paypal_fee: { percent: 3.5, fixed: 0 } },
        [
          ["By card, with the 3% fee", "$1,069.85"],
          ["By PayPal, with the 3.5% fee", "$1,075.04"],
          ["By bank account, no fee", "$1,038.69"],
        ],
      ],
      [
        "PayPal alone costs more",
        { methods: ["card", "paypal"], card_fee: { percent: 0, fixed: 0 }, paypal_fee: { percent: 3.5, fixed: 0 } },
        [
          ["By card, no fee", "$1,038.69"],
          ["By PayPal, with the 3.5% fee", "$1,075.04"],
        ],
      ],
      [
        "PayPal costs nothing more",
        { methods: ["card", "paypal", "bank_account"] },
        [
          ["By card, with the 3% fee", "$1,069.85"],
          ["By PayPal, no fee", "$1,038.69"],
          ["By bank account, no fee", "$1,038.69"],
        ],
      ],
      // While the card provider takes no payments, PayPal is the one way to pay, and Pay still offers it.
      [
        "PayPal alone takes payments",
        { ready: false, methods: ["card", "paypal", "bank_account"], paypal_fee: { percent: 3.5, fixed: 0 } },
        [["By PayPal, with the 3.5% fee", "$1,075.04"]],
      ],
    ];
    for (const [name, more, lines] of cases) {
      await open({ [`GET ${INVOICE}`]: website() }, undefined, undefined, payable(more));
      expect(buttons()[0]![0], name).toBe("Pay $1,038.69");
      expect(facts(), name).toEqual(lines);
      wrapper!.unmount();
    }
    wrapper = null;
  });

  it("pays all of them, saying how many, when more than two are open", async () => {
    const third = { ...owing.open[0]! };
    await open(
      { [`GET ${INVOICE}`]: website() },
      undefined,
      [open2, owing.open[1]!, third],
      payable({
        invoices: [...payable().invoices, { number: third.number, owed: 233730, ...anyWay }],
      }),
    );
    expect(also().get(".card-header .bc-acts a").text()).toBe("Pay all 3, $5,333.49");
  });

  it("offers no Pay for an invoice that cannot be paid online, and none over the others unless one of them can", async () => {
    // Owed in another currency than the customer's, it is not among those that can be paid online.
    await open(
      { [`GET ${INVOICE}`]: website() },
      undefined,
      undefined,
      payable({ invoices: [{ number: "INV-2026-0435", owed: 195750, ...anyWay }] }),
    );
    expect(buttons().map(([text]) => text)).toEqual(["Download PDF"]);
    expect(box().find(".col-md-5").exists()).toBe(false);
    expect(also().get(".card-header .bc-acts a").text()).toBe("Pay $1,957.50");
    wrapper!.unmount();
    await open(
      { [`GET ${INVOICE}`]: website() },
      undefined,
      undefined,
      payable({ invoices: [{ number: "INV-2026-0004", owed: 103869, ...anyWay }] }),
    );
    expect(buttons()[0]![0]).toBe("Pay $1,038.69");
    expect(also().find(".card-header .bc-acts").exists()).toBe(false);
  });

  it("offers no Pay anywhere until the payment provider takes payments", async () => {
    await open({ [`GET ${INVOICE}`]: website() }, undefined, undefined, payable({ ready: false }));
    expect(buttons().map(([text]) => text)).toEqual(["Download PDF"]);
    expect(box().find(".col-md-5").exists()).toBe(false);
    expect(also().find(".card-header .bc-acts").exists()).toBe(false);
  });
});

// Dana's autopay, on with the Visa: it pays the subscription's invoices, and leaves those made by hand.
const autopayOn: AutopayGlance = {
  status: "on",
  method: { method: "card", brand: "visa", bank: "", last4: "4242" },
  charge_on: "issued",
  card_fee: { percent: 3, fixed: 0 },
  paypal_fee: { percent: 0, fixed: 0 },
};
const ONLY = "Autopay pays your subscription invoices only, so this one waits for you to pay it.";
const foot = () =>
  box()
    .findAll(".card-body > p")
    .map((p) => [p.text(), p.get("i").classes().at(-2)]);

describe("an invoice in the portal and autopay", () => {
  it("names one a subscription's run made by the run's month, as drawn", async () => {
    await open({
      [`GET ${INVOICE}`]: website({ title: "Managed IT & website care", run_on: "2027-01-01", subscription: 7 }),
    });
    expect(wrapper!.get(".bc-head .bc-sub").text()).toBe("Managed IT & website care, January 2027 · sent Dec 7, 2026");
    wrapper!.unmount();
    await open({ [`GET ${INVOICE}`]: website({ title: "", run_on: "2027-01-01", subscription: 7 }) });
    expect(wrapper!.get(".bc-head .bc-sub").text()).toBe("January 2027 · sent Dec 7, 2026");
  });

  it("says autopay leaves one made by hand for the customer to pay, while it is owed and autopay is on", async () => {
    usePortalAccountStore().autopay = autopayOn;
    await open({ [`GET ${INVOICE}`]: website() });
    expect(box().find("hr").exists()).toBe(true);
    expect(foot()).toEqual([[ONLY, "bi-info-circle"]]);
    wrapper!.unmount();
    // Part paid, it says so after the least part that may be paid.
    await open({ [`GET ${INVOICE}`]: website({ amount_paid: 50000, balance: 53869 }) }, undefined, undefined, {
      ...offered,
      least: 5000,
      invoices: [{ number: "INV-2026-0004", owed: 53869, ...anyWay }],
    });
    expect(foot()).toEqual([
      ["Pay the rest at once, or in parts of at least $50.00.", "bi-info-circle"],
      [ONLY, "bi-info-circle"],
    ]);
    expect(box().findAll(".card-body > p").at(-1)!.classes()).toContain("mt-1");
  });

  it("says nothing of it for one autopay is for, one paid, or while autopay is not on with a method", async () => {
    const cases: [Partial<PortalInvoice>, AutopayGlance | null][] = [
      [{ for_autopay: true, subscription: 7, run_on: "2026-12-01" }, autopayOn],
      [{ for_autopay: true }, autopayOn],
      [{ status: "paid", balance: 0, amount_paid: 103869, paid_on: "2026-12-07" }, autopayOn],
      [{}, { ...autopayOn, status: "off", method: null }],
      [{}, { ...autopayOn, status: "paused", method: null }],
      [{}, null],
    ];
    for (const [more, autopay] of cases) {
      usePortalAccountStore().autopay = autopay;
      await open({ [`GET ${INVOICE}`]: website(more) });
      expect(box().text()).not.toContain(ONLY);
      wrapper!.unmount();
    }
    wrapper = null;
  });
});
