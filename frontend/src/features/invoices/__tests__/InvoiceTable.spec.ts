// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { sam } from "@/__tests__/staff";
import type { Listed } from "@/features/invoices/api";
import InvoiceTable from "@/features/invoices/components/InvoiceTable.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";

import { listedDraft, listedSent } from "./invoices";

let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
});

const biller: Staff = { ...sam, role: "billing", permissions: ["customers.read", "documents.write"] };
const viewer: Staff = { ...sam, role: "viewer", permissions: ["customers.read"] };

const Blank = { template: "<p>page</p>" };
async function open(invoices: Listed[], me: Staff = biller, withCustomer?: boolean): Promise<Router> {
  useAdminSessionStore().me = me;
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", name: "admin-invoices", component: Blank },
      { path: "/invoices/drafts/:id", name: "admin-invoice-draft", component: Blank },
    ],
  });
  await router.push("/");
  wrapper = mount(InvoiceTable, {
    props: { invoices, empty: "Nothing here matches.", ...(withCustomer === undefined ? {} : { withCustomer }) },
    global: { plugins: [router] },
  });
  await flushPromises();
  return router;
}

const cells = (row: number) =>
  wrapper!
    .findAll("tbody tr")
    [row]!.findAll("td")
    .map((td) => td.text());

describe("a list of invoices", () => {
  it("says each invoice's number, who it is to, its days, its total, what it owes and where it stands", async () => {
    await open([listedDraft, listedSent]);
    expect(wrapper!.findAll("th").map((th) => th.text())).toEqual([
      "Invoice",
      "Customer",
      "Issued",
      "Due",
      "Total",
      "Balance",
      "Status",
    ]);
    // A draft has no number and is due nothing yet; its balance is its total, as the drawing has it.
    expect(cells(0)).toEqual([
      "No number yetWebsite care, DecemberHarbor & Pine Dental",
      "HPHarbor & Pine Dental",
      "Dec 7",
      "—",
      "$1,038.69",
      "$1,038.69",
      "Draft",
    ]);
    // One sent owes its total too, and a status these words have no word for yet is said by its name.
    expect(cells(1)).toEqual([
      "INV-2026-0001Kestrel Law",
      "KLKestrel Law",
      "Nov 30",
      "Dec 30",
      "$620.00",
      "$620.00",
      "sent",
    ]);
  });

  it("opens a draft in the editor from its number or anywhere on its row, for a role that writes invoices", async () => {
    const router = await open([listedDraft, listedSent]);
    const link = wrapper!.get("tbody tr a");
    expect(link.attributes("href")).toBe("/invoices/drafts/4");
    await wrapper!.findAll("tbody tr")[0]!.find("td:nth-child(3)").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices/drafts/4");
    // An invoice sent opens nowhere yet.
    await router.push("/");
    expect(wrapper!.findAll("tbody tr")[1]!.find("a").exists()).toBe(false);
    await wrapper!.findAll("tbody tr")[1]!.find("td:nth-child(3)").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/");
  });

  it("leaves a click on the number to the link", async () => {
    const router = await open([listedDraft]);
    await wrapper!.get("tbody tr a").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices/drafts/4");
  });

  it("opens nothing for a role that writes no invoices", async () => {
    const router = await open([listedDraft], viewer);
    expect(wrapper!.find("tbody tr a").exists()).toBe(false);
    expect(wrapper!.get("tbody tr td span.fw-semibold").text()).toBe("No number yet");
    await wrapper!.get("tbody tr").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/");
  });

  it("leaves out who it is to on a customer's own list, and says what each is for under its number", async () => {
    await open([listedDraft, listedSent], biller, false);
    expect(wrapper!.findAll("th").map((th) => th.text())).not.toContain("Customer");
    expect(cells(0)[0]).toBe("No number yetWebsite care, December");
    expect(cells(1)[0]).toBe("INV-2026-0001");
  });

  it("says when there is nothing to list, across every column", async () => {
    await open([]);
    expect(wrapper!.get("tbody td").text()).toBe("Nothing here matches.");
    expect(wrapper!.get("tbody td").attributes("colspan")).toBe("7");
    wrapper!.unmount();
    await open([], biller, false);
    expect(wrapper!.get("tbody td").attributes("colspan")).toBe("6");
  });
});
