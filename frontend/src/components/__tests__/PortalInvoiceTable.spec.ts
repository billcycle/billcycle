// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { late, owing } from "@/__tests__/portal";
import PortalInvoiceTable from "@/components/PortalInvoiceTable.vue";
import type { OpenInvoice } from "@/stores/portalAccount";

let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
});

const Page = { template: "<p>page</p>" };

async function open(props: {
  invoices: OpenInvoice[];
  today: string;
  empty?: string;
  payable?: (number: string) => boolean;
}): Promise<Router> {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", component: Page },
      { path: "/invoices/:number", name: "portal-invoice", component: Page },
      { path: "/pay", name: "portal-pay", component: Page },
    ],
  });
  await router.push("/");
  wrapper = mount(PortalInvoiceTable, { props, global: { plugins: [router] }, attachTo: document.body });
  return router;
}

// rows are the table's cells, each part of a cell (the due day, and how far off it is, on the line under it) apart.
const rows = (): string[][] =>
  wrapper!.findAll("tbody tr").map((tr) =>
    tr.findAll("td").map((td) => {
      const parts = td.findAll("span");
      return parts.length > 0 ? parts.map((p) => p.text()).join(" / ") : td.text();
    }),
  );

describe("the invoices to pay", () => {
  it("lists each invoice's number, what it is for, when it is due, and what it comes to", async () => {
    await open({ invoices: owing.open, today: owing.today });
    expect(wrapper!.findAll("thead th").map((th) => th.text())).toEqual(["Invoice", "For", "Due", "Amount"]);
    expect(rows()).toEqual([
      ["INV-2026-0406", "Workstation replacements", "Dec 18 / in 12 days", "$2,337.30"],
      ["INV-2026-0435", "Patient portal integration, November", "Jan 2, 2027 / in 4 weeks", "$1,957.50"],
    ]);
    // The number is the link to the invoice, for the keyboard; what it is for is left out on a phone.
    expect(wrapper!.findAll("tbody a").map((a) => a.attributes("href"))).toEqual([
      "/invoices/INV-2026-0406",
      "/invoices/INV-2026-0435",
    ]);
    expect(wrapper!.findAll("tbody tr td")[1]!.classes()).toEqual(["d-none", "d-md-table-cell"]);
    expect(wrapper!.find(".text-danger").exists()).toBe(false);
  });

  it("says what is left to pay of an invoice payments have paid some of, not what it came to", async () => {
    await open({ invoices: [{ ...owing.open[0]!, balance: 133730 }, owing.open[1]!], today: owing.today });
    expect(rows().map((r) => r[3])).toEqual(["$1,337.30", "$1,957.50"]);
  });

  it("says in blue under its due day that a bank payment is clearing towards an invoice, keeping its whole balance", async () => {
    const [first, second] = owing.open;
    await open({
      invoices: [
        { ...first!, clearing: 233730 },
        { ...second!, clearing: 50000 },
      ],
      today: owing.today,
    });
    expect(rows()).toEqual([
      ["INV-2026-0406", "Workstation replacements", "Dec 18 / Payment clearing", "$2,337.30"],
      ["INV-2026-0435", "Patient portal integration, November", "Jan 2, 2027 / Payment clearing", "$1,957.50"],
    ]);
    expect(wrapper!.findAll(".bc-cell-sub").map((s) => s.classes().includes("text-primary"))).toEqual([true, true]);
  });

  it("says how late a late invoice is, though a bank payment is clearing towards it", async () => {
    await open({ invoices: [{ ...late.open[0]!, clearing: 17000 }], today: late.today });
    expect(wrapper!.get(".bc-cell-sub").classes()).toContain("text-danger");
    expect(wrapper!.get(".bc-cell-sub").text()).not.toBe("Payment clearing");
  });

  it("marks in red how long ago a late invoice was due", async () => {
    await open({ invoices: late.open, today: late.today });
    expect(rows().map((r) => r[2])).toEqual(["Nov 14 / 3 weeks ago", "Nov 20 / 2 weeks ago"]);
    expect(wrapper!.findAll(".bc-cell-sub.text-danger")).toHaveLength(2);
  });

  it("opens an invoice from anywhere on its row, and leaves a click on its number to the link", async () => {
    const router = await open({ invoices: owing.open, today: owing.today });
    const push = vi.spyOn(router, "push");
    await wrapper!.findAll("tbody tr")[1]!.findAll("td")[1]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices/INV-2026-0435");
    expect(push).toHaveBeenCalledTimes(1);
    await wrapper!.get("tbody a").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices/INV-2026-0406");
    // The link went there itself, and the row did not go a second time.
    expect(push).toHaveBeenCalledTimes(2);
  });

  it("says why a list a search has left empty is empty, and says nothing of one with no words for it", async () => {
    await open({ invoices: [], today: owing.today, empty: "No invoice to pay matches “xyz”." });
    expect(rows()).toEqual([["No invoice to pay matches “xyz”."]]);
    expect(wrapper!.get("tbody td").attributes("colspan")).toBe("4");
    wrapper!.unmount();
    await open({ invoices: [], today: owing.today });
    expect(wrapper!.findAll("tbody tr")).toHaveLength(0);
  });

  it("offers Pay on each invoice that can be paid online, which opens Pay with that one alone, and not on a phone", async () => {
    const router = await open({
      invoices: owing.open,
      today: owing.today,
      payable: (number) => number === "INV-2026-0406",
    });
    const heads = wrapper!.findAll("thead th");
    expect(heads).toHaveLength(5);
    expect(heads.at(-1)!.classes()).toEqual(expect.arrayContaining(["d-none", "d-md-table-cell"]));
    expect(heads.at(-1)!.get(".visually-hidden").text()).toBe("Pay");
    const [first, second] = wrapper!.findAll("tbody tr");
    const pay = first!.findAll("td").at(-1)!;
    expect(pay.classes()).toEqual(expect.arrayContaining(["d-none", "d-md-table-cell"]));
    const link = pay.get("a");
    expect(link.text()).toBe("Pay INV-2026-0406");
    expect(link.get(".visually-hidden").text()).toBe("INV-2026-0406");
    expect(link.attributes("href")).toBe("/pay?invoice=INV-2026-0406");
    expect(link.classes()).toEqual(expect.arrayContaining(["btn", "btn-sm", "btn-outline-primary"]));
    // One that cannot be paid online keeps its cell, empty.
    expect(second!.findAll("td")).toHaveLength(5);
    expect(second!.findAll("td").at(-1)!.find("a").exists()).toBe(false);
    // Pay is its own link, not a click that opens the invoice.
    await link.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/pay?invoice=INV-2026-0406");
  });

  it("has no Pay column while none of the invoices can be paid online", async () => {
    await open({ invoices: owing.open, today: owing.today, payable: () => false, empty: "Nothing" });
    expect(wrapper!.findAll("thead th")).toHaveLength(4);
    expect(wrapper!.findAll("tbody tr").map((tr) => tr.findAll("td").length)).toEqual([4, 4]);
  });
});
