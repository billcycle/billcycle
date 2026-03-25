// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { owing } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import { openedInvoice } from "@/features/invoices/__tests__/invoices";
import InvoiceSheet from "@/features/invoices/components/InvoiceSheet.vue";
import type { PaidToward, PortalInvoice } from "@/features/portal-invoices/api";
import PortalInvoiceView from "@/features/portal-invoices/PortalInvoiceView.vue";
import { usePortalAccountStore } from "@/stores/portalAccount";
import { useTitleStore } from "@/stores/title";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.setSystemTime(new Date(2026, 11, 8, 9, 2));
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
  ...more,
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
};

async function open(
  answers: Answers,
  at = "/invoices/INV-2026-0004",
  others = [open2, owing.open[1]!],
): Promise<Router> {
  answer(fetchMock, answers);
  usePortalAccountStore().overview = { ...owing, open: others };
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/invoices", name: "portal-invoices", component: Page },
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
    expect(wrapper!.getComponent(InvoiceSheet).props()).toMatchObject({
      invoice: website(),
      business: website().sent_as.business,
      customer: website().sent_as.customer,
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
  });

  it("says each way one payment can have paid it, and the day alone for a way it does not name", async () => {
    for (const [method, reference, line, how] of [
      ["transfer", "", "December 6, 2026, by bank transfer", "Bank transfer"],
      ["cash", "", "December 6, 2026, in cash", "Cash"],
      ["other", "Venmo", "December 6, 2026", "Venmo"],
    ] as const) {
      await open({ [`GET ${INVOICE}`]: paidInFull(paidBy(412, "2026-12-06", method, reference, 103869)) });
      expect(box().get("p").text()).toBe(line);
      expect(facts()[0]).toEqual(["Paid with", how]);
      wrapper!.unmount();
    }
    wrapper = null;
  });

  it("says the card a payment made online paid it with", async () => {
    await open({
      [`GET ${INVOICE}`]: paidInFull({ ...paidBy(412, "2026-12-06", "card", "", 103869), card: "visa", last4: "4242" }),
    });
    expect(facts()[0]).toEqual(["Paid with", "Visa ••4242"]);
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

  it("reads the other invoice when Also open opens it", async () => {
    const router = await open({
      [`GET ${INVOICE}`]: website(),
      "GET /portal/invoices/INV-2026-0435": website({ number: "INV-2026-0435", title: "Patient portal integration" }),
    });
    await router.push("/invoices/INV-2026-0435");
    await flushPromises();
    expect(asked(fetchMock)).toEqual([`GET ${INVOICE}`, "GET /portal/invoices/INV-2026-0435"]);
    expect(wrapper!.get("h1 .text-nowrap").text()).toBe("INV-2026-0435");
    expect(wrapper!.get("li a").text()).toBe("INV-2026-0004");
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
      [`GET ${INVOICE}`]: () => json({ error: "Something went wrong on the server.", code: "internal" }, 500),
    });
    expect(wrapper!.get('[role="alert"]').text()).toBe("Something went wrong on the server.");
    expect(wrapper!.find("h1").exists()).toBe(false);
    expect(wrapper!.get(".mb-2 a").text()).toBe("Invoices");
  });
});
