// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import type { PaidInvoice } from "@/features/portal-invoices/api";
import PaidInvoiceTable from "@/features/portal-invoices/components/PaidInvoiceTable.vue";

beforeEach(() => vi.setSystemTime(new Date(2026, 11, 6, 9, 2)));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  vi.useRealTimers();
});

const Page = { template: "<p>page</p>" };

// paid are Harbor & Pine Dental's paid invoices: one paid online by card, one by check, one in two payments, one paid
// last year by a bank transfer, and one no payment is listed for.
const paid: PaidInvoice[] = [
  {
    number: "INV-2026-0407",
    title: "Managed IT & website care",
    run_on: "",
    paid_on: "2026-12-01",
    total: 95000,
    currency: "USD",
    payments: 1,
    method: "card",
    reference: "",
    card: "visa",
    last4: "4242",
    credit: false,
    autopay: false,
  },
  {
    number: "INV-2026-0368",
    title: "Managed IT & website care",
    run_on: "",
    paid_on: "2026-11-01",
    total: 95000,
    currency: "USD",
    payments: 1,
    method: "check",
    reference: "3134",
    card: "",
    last4: "",
    credit: false,
    autopay: false,
  },
  {
    number: "INV-2026-0323",
    title: "Network upgrade",
    run_on: "",
    paid_on: "2026-10-01",
    total: 120000,
    currency: "USD",
    payments: 2,
    method: "check",
    reference: "3101",
    card: "",
    last4: "",
    credit: false,
    autopay: false,
  },
  {
    number: "INV-2025-0391",
    title: "Server move",
    run_on: "",
    paid_on: "2025-12-01",
    total: 80000,
    currency: "EUR",
    payments: 1,
    method: "transfer",
    reference: "",
    card: "",
    last4: "",
    credit: false,
    autopay: false,
  },
  {
    number: "INV-2025-0300",
    title: "Backups",
    run_on: "",
    paid_on: "2025-09-01",
    total: 5000,
    currency: "USD",
    payments: 0,
    method: "",
    reference: "",
    card: "",
    last4: "",
    credit: false,
    autopay: false,
  },
];

async function open(invoices: PaidInvoice[], empty = "No invoices paid this year."): Promise<Router> {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", component: Page },
      { path: "/invoices/:number", name: "portal-invoice", component: Page },
    ],
  });
  await router.push("/");
  wrapper = mount(PaidInvoiceTable, {
    props: { invoices, empty },
    global: { plugins: [router] },
    attachTo: document.body,
  });
  return router;
}

// rows are the table's cells, each part of a cell (the day paid, and how, on the line under it) apart.
const rows = (): string[][] =>
  wrapper!.findAll("tbody tr").map((tr) =>
    tr.findAll("td").map((td) => {
      const parts = td.findAll("td > span");
      return parts.length > 0 ? parts.map((p) => p.text()).join(" / ") : td.text();
    }),
  );

describe("the paid invoices", () => {
  it("lists each invoice's number, what it is for, when and how it was paid, what it came to, and its PDF", async () => {
    await open(paid);
    expect(wrapper!.findAll("thead th").map((th) => th.text())).toEqual(["Invoice", "For", "Paid", "Amount", "PDF"]);
    expect(rows()).toEqual([
      ["INV-2026-0407", "Managed IT & website care", "Dec 1 / Visa ••4242", "$950.00", "PDF INV-2026-0407"],
      ["INV-2026-0368", "Managed IT & website care", "Nov 1 / Check 3134", "$950.00", "PDF INV-2026-0368"],
      ["INV-2026-0323", "Network upgrade", "Oct 1 / 2 payments", "$1,200.00", "PDF INV-2026-0323"],
      ["INV-2025-0391", "Server move", "Dec 1, 2025 / Bank transfer", "€800.00", "PDF INV-2025-0391"],
      ["INV-2025-0300", "Backups", "Sep 1, 2025", "$50.00", "PDF INV-2025-0300"],
    ]);
    // The number is the link to the invoice, for the keyboard, and the last link saves its PDF.
    const links = wrapper!.findAll("tbody tr")[0]!.findAll("a");
    expect(links.map((a) => a.attributes("href"))).toEqual([
      "/invoices/INV-2026-0407",
      "/api/v1/portal/invoices/INV-2026-0407/pdf?download=1",
    ]);
    expect(links[1]!.find(".bi-file-earmark-pdf").exists()).toBe(true);
    expect(links[1]!.get(".visually-hidden").text()).toBe("INV-2026-0407");
    expect(wrapper!.get("thead th:last-child .visually-hidden").text()).toBe("PDF");
  });

  it("says account credit paid one that credit alone paid, not the payment it was left over from", async () => {
    await open([{ ...paid[1]!, credit: true }]);
    expect(rows()).toEqual([
      ["INV-2026-0368", "Managed IT & website care", "Nov 1 / Account credit", "$950.00", "PDF INV-2026-0368"],
    ]);
  });

  it("names the month of the run that made one a subscription issued under what it is for, as drawn", async () => {
    await open([{ ...paid[0]!, run_on: "2026-12-01", autopay: true }, paid[2]!]);
    const [run, byHand] = wrapper!.findAll("tbody tr").map((tr) => tr.findAll("td")[1]!);
    expect(run!.text()).toBe("Managed IT & website care December 2026");
    expect(run!.get(".bc-cell-sub").text()).toBe("December 2026");
    expect(byHand!.find(".bc-cell-sub").exists()).toBe(false);
  });

  it("says by autopay of one autopay paid, as drawn, rather than the card it charged", async () => {
    await open([{ ...paid[0]!, autopay: true }]);
    expect(rows()).toEqual([
      ["INV-2026-0407", "Managed IT & website care", "Dec 1 / By autopay", "$950.00", "PDF INV-2026-0407"],
    ]);
  });

  it("leaves out what an invoice is for and its PDF on a phone, as the drawing folds it", async () => {
    await open(paid);
    const hidden = ["d-none", "d-md-table-cell"];
    const heads = wrapper!.findAll("thead th");
    expect([heads[1]!.classes(), heads[4]!.classes()]).toEqual([hidden, hidden]);
    const cells = wrapper!.findAll("tbody tr")[0]!.findAll("td");
    expect(cells[1]!.classes()).toEqual(hidden);
    expect(cells[4]!.classes()).toEqual(expect.arrayContaining(hidden));
  });

  it("opens an invoice from anywhere on its row, and leaves a click on a link to the link", async () => {
    const router = await open(paid);
    const push = vi.spyOn(router, "push");
    await wrapper!.findAll("tbody tr")[1]!.findAll("td")[2]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices/INV-2026-0368");
    expect(push).toHaveBeenCalledTimes(1);
    // The PDF is saved by its own link, and the row does not open the invoice as well.
    const pdf = wrapper!.findAll("tbody tr")[0]!.findAll("a")[1]!;
    pdf.element.addEventListener("click", (e) => e.preventDefault());
    await pdf.trigger("click");
    await flushPromises();
    expect(push).toHaveBeenCalledTimes(1);
    expect(router.currentRoute.value.fullPath).toBe("/invoices/INV-2026-0368");
  });

  it("says why a list with nothing in it is empty", async () => {
    await open([], "No paid invoice matches “xyz”.");
    expect(rows()).toEqual([["No paid invoice matches “xyz”."]]);
    expect(wrapper!.get("tbody td").attributes("colspan")).toBe("5");
  });
});
