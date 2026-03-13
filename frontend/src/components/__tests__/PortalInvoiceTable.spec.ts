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

async function open(props: { invoices: OpenInvoice[]; today: string; empty?: string }): Promise<Router> {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", component: Page },
      { path: "/invoices/:number", name: "portal-invoice", component: Page },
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
});
