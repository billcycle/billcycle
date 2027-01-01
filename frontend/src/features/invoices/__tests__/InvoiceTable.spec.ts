// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { sam } from "@/__tests__/staff";
import type { Listed } from "@/features/invoices/api";
import InvoiceTable from "@/features/invoices/components/InvoiceTable.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";

import { listedDraft, listedOverdue, listedSent, listedVoid, schedule } from "./invoices";

// The days are said as this year's, which leaves the year out, on the day the list's today is.
beforeEach(() => vi.setSystemTime(new Date(2026, 11, 8, 12, 0)));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  vi.useRealTimers();
});

const biller: Staff = { ...sam, role: "billing", permissions: ["customers.read", "documents.write"] };
const viewer: Staff = { ...sam, role: "viewer", permissions: ["customers.read"] };

const Blank = { template: "<p>page</p>" };
async function open(invoices: Listed[], me: Staff = biller, withCustomer?: boolean, today?: string): Promise<Router> {
  useAdminSessionStore().me = me;
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", name: "admin-invoices", component: Blank },
      { path: "/invoices/drafts/:id", name: "admin-invoice-draft", component: Blank },
      { path: "/invoices/:number", name: "admin-invoice", component: Blank },
      { path: "/quotes/:number", name: "admin-quote", component: Blank },
    ],
  });
  await router.push("/");
  wrapper = mount(InvoiceTable, {
    props: {
      invoices,
      empty: "Nothing here matches.",
      ...(withCustomer === undefined ? {} : { withCustomer }),
      ...(today === undefined ? {} : { today }),
    },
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
    await open([listedDraft, listedSent, listedOverdue, listedVoid], biller, undefined, "2026-12-08");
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
    // One sent owes its total too, until payments are taken.
    expect(cells(1)).toEqual([
      "INV-2026-0001Kestrel Law",
      "KLKestrel Law",
      "Nov 30",
      "Dec 30",
      "$620.00",
      "$620.00",
      "Due",
    ]);
    // An overdue one says under its due day how late it is, counted to the business's today.
    expect(cells(2)).toEqual([
      "INV-2026-0002Website care, OctoberHarbor & Pine Dental",
      "HPHarbor & Pine Dental",
      "Oct 20",
      "Nov 1919 days late",
      "$500.00",
      "$500.00",
      "Overdue",
    ]);
    expect(wrapper!.findAll("tbody tr")[2]!.get(".text-danger").text()).toBe("19 days late");
    // A void one owes nothing.
    expect(cells(3)).toEqual([
      "INV-2026-0003Network surveyKestrel Law",
      "KLKestrel Law",
      "Dec 1",
      "Dec 31",
      "$450.00",
      "—",
      "Void",
    ]);
    // Each is badged as it stands: due and overdue in their colours, the rest plainly.
    expect(wrapper!.findAll("tbody .bc-badge").map((b) => b.attributes("data-status") ?? "")).toEqual([
      "",
      "due",
      "overdue",
      "",
    ]);
  });

  it("says what payments have left of each invoice sent, muted once nothing is, and badges one part paid until it is late", async () => {
    await open([
      listedDraft,
      { ...listedSent, balance: 12000 },
      { ...listedOverdue, balance: 20000 },
      { ...listedSent, id: 5, number: "INV-2026-0005", status: "paid", balance: 0 },
      listedVoid,
    ]);
    const balance = (row: number) => wrapper!.findAll("tbody tr")[row]!.findAll("td")[5]!;
    // A draft has had nothing paid on it, so it owes its total, which the server sends as no balance at all.
    expect(balance(0).text()).toBe("$1,038.69");
    expect(balance(0).get("span").classes()).toEqual([]);
    // One sent owes what payments have left of it, and its total stays beside it.
    expect(cells(1).slice(4, 6)).toEqual(["$620.00", "$120.00"]);
    expect(balance(1).get("span").classes()).toEqual([]);
    expect(cells(2).slice(4, 6)).toEqual(["$500.00", "$200.00"]);
    // A balance of nothing is muted, as the drawing's paid rows are, and a void invoice's is a dash.
    expect(balance(3).text()).toBe("$0.00");
    expect(balance(3).get("span").classes()).toEqual(["text-body-secondary"]);
    expect(balance(4).text()).toBe("—");
    // A part-paid invoice is badged so in due's colours, but one late stays Overdue; a paid one has the kit's own.
    expect(wrapper!.findAll("tbody .bc-badge").map((b) => [b.text(), b.attributes("data-status") ?? ""])).toEqual([
      ["Draft", ""],
      ["Part paid", "due"],
      ["Overdue", "overdue"],
      ["Paid", "paid"],
      ["Void", ""],
    ]);
  });

  it("marks one autopay charges, has charged or is trying beside its badge, muted, wider than a phone, as drawn", async () => {
    await open([
      { ...listedSent, autopay: "waiting" },
      { ...listedOverdue, autopay: "retrying" },
      { ...listedSent, id: 5, number: "INV-2026-0005", status: "paid", balance: 0, autopay: "charged" },
      { ...listedSent, id: 6, number: "INV-2026-0006", autopay: "stopped" },
      listedSent,
    ]);
    const marks = wrapper!.findAll("tbody tr").map((tr) => tr.find("[data-test=by-autopay]"));
    expect(marks.map((m) => m.exists())).toEqual([true, true, true, false, false]);
    expect(marks[0]!.attributes("title")).toBe("Autopay");
    expect(marks[0]!.classes()).toEqual(["text-body-secondary", "d-none", "d-md-inline", "ms-1"]);
    expect(marks[0]!.find("i").classes()).toEqual(["bi", "bi-arrow-repeat"]);
    expect(marks[0]!.text()).toBe("Autopay");
    expect(cells(0)[6]).toBe("DueAutopay");
  });

  it("badges a draft scheduled to be sent so, with when it goes, and says of one that could not be sent", async () => {
    const problem = "Harbor & Pine Dental is archived: bring them back to send them an invoice.";
    await open([
      { ...listedDraft, schedule: schedule() },
      { ...listedDraft, id: 5, schedule: schedule({ failed_at: "2026-12-09T13:00:00Z", problem }) },
    ]);
    expect(cells(0)[6]).toBe("ScheduledSends Wed, Dec 9, 8:00 AM");
    expect(cells(1)[6]).toBe("DraftNot sent as scheduled");
    const [scheduled, failed] = wrapper!.findAll("tbody tr");
    expect(scheduled!.get(".bc-badge").attributes("data-tone")).toBe("accent");
    expect(failed!.get(".bc-badge").attributes("data-tone")).toBeUndefined();
    expect(failed!.get(".bc-cell-sub.text-danger").text()).toBe("Not sent as scheduled");
  });

  it("says no days late without the business's today, and one day late on the day after the due day", async () => {
    await open([listedOverdue]);
    expect(cells(0)[3]).toBe("Nov 19");
    wrapper!.unmount();
    await open([{ ...listedOverdue, due_on: "2026-12-08" }], biller, undefined, "2026-12-08");
    expect(cells(0)[3]).toBe("Dec 81 day late");
  });

  it("opens a draft in the editor from its number or anywhere on its row, for a role that writes invoices", async () => {
    const router = await open([listedDraft, listedSent]);
    const link = wrapper!.get("tbody tr a");
    expect(link.attributes("href")).toBe("/invoices/drafts/4");
    await wrapper!.findAll("tbody tr")[0]!.find("td:nth-child(3)").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices/drafts/4");
    // An invoice sent opens on its own page, by its number.
    await router.push("/");
    expect(wrapper!.findAll("tbody tr")[1]!.get("a").attributes("href")).toBe("/invoices/INV-2026-0001");
    await wrapper!.findAll("tbody tr")[1]!.find("td:nth-child(3)").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices/INV-2026-0001");
  });

  it("leaves a click on the number to the link", async () => {
    const router = await open([listedDraft]);
    await wrapper!.get("tbody tr a").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices/drafts/4");
  });

  it("opens no draft for a role that writes no invoices, but does open one sent", async () => {
    const router = await open([listedDraft, listedSent], viewer);
    expect(wrapper!.findAll("tbody tr")[0]!.find("a").exists()).toBe(false);
    expect(wrapper!.get("tbody tr td span.fw-semibold").text()).toBe("No number yet");
    await wrapper!.get("tbody tr").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/");
    await wrapper!.findAll("tbody tr")[1]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices/INV-2026-0001");
  });

  it("opens the quote holding a draft, its deposit, in the draft's place, for every role that sees the list", async () => {
    const deposit: Listed = { ...listedDraft, title: "Wholesale portal, deposit", held_by: "QUO-2026-0093" };
    for (const me of [biller, viewer]) {
      const router = await open([deposit], me);
      expect(wrapper!.get("tbody tr a").attributes("href")).toBe("/quotes/QUO-2026-0093");
      await wrapper!.get("tbody tr").find("td:nth-child(3)").trigger("click");
      await flushPromises();
      expect(router.currentRoute.value.fullPath).toBe("/quotes/QUO-2026-0093");
      wrapper!.unmount();
    }
    wrapper = null;
  });

  it("leaves out who it is to on a customer's own list, and says what each is for under its number", async () => {
    await open([listedDraft, listedSent], biller, false);
    expect(wrapper!.findAll("th").map((th) => th.text())).not.toContain("Customer");
    expect(cells(0)[0]).toBe("No number yetWebsite care, December");
    expect(cells(1)[0]).toBe("INV-2026-0001");
  });

  it("says on a customer's own list how soon an invoice still to fall due is due, as the list of every one does not", async () => {
    await open([listedSent, listedOverdue, listedVoid], biller, false, "2026-12-08");
    expect(cells(0)[2]).toBe("Dec 30in 3 weeks");
    expect(wrapper!.findAll("tbody tr")[0]!.get(".bc-cell-sub").classes()).not.toContain("text-danger");
    expect(cells(1)[2]).toBe("Nov 1919 days late");
    expect(cells(2)[2]).toBe("Dec 31");
    // Without the business's today, it says nothing.
    wrapper!.unmount();
    await open([listedSent], biller, false);
    expect(cells(0)[2]).toBe("Dec 30");
  });

  it("says under the due day that a payment is clearing towards it, in blue, unless it is late, its balance kept whole", async () => {
    await open(
      [
        { ...listedSent, clearing: 20000 },
        { ...listedOverdue, clearing: 50000 },
      ],
      biller,
      undefined,
      "2026-12-08",
    );
    expect(cells(0)[3]).toBe("Dec 30Payment clearing");
    expect(wrapper!.findAll("tbody tr")[0]!.findAll("td")[3]!.get(".bc-cell-sub").classes()).toContain("text-primary");
    expect(cells(0)[5]).toBe("$620.00");
    expect(cells(0)[6]).toBe("Due");
    expect(cells(1)[3]).toBe("Nov 1919 days late");
    // On a customer's own list, it says so rather than how soon it is due.
    wrapper!.unmount();
    await open([{ ...listedSent, clearing: 20000 }], biller, false, "2026-12-08");
    expect(cells(0)[2]).toBe("Dec 30Payment clearing");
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

describe("choosing several", () => {
  // picked is what the boxes have chosen, kept as the page holding the list keeps it.
  let picked: number[] = [];
  // choose mounts the list of every invoice with its boxes, chosen as given, keeping what the boxes choose.
  async function choose(invoices: Listed[], chosen: number[] = []): Promise<Router> {
    picked = chosen;
    const router = await open(invoices);
    await wrapper!.setProps({
      choosing: true,
      chosen,
      "onUpdate:chosen": (ids: number[]) => {
        picked = ids;
        return wrapper!.setProps({ chosen: ids });
      },
    });
    return router;
  }
  const boxes = () => wrapper!.findAll<HTMLInputElement>('tbody input[type="checkbox"]');
  const head = () => wrapper!.get<HTMLInputElement>('thead input[type="checkbox"]');

  it("has no boxes on a list that chooses nothing", async () => {
    await open([listedDraft, listedSent]);
    expect(wrapper!.find('input[type="checkbox"]').exists()).toBe(false);
  });

  it("chooses a row by its box, which opens nothing, and shades it", async () => {
    const router = await choose([listedDraft, listedSent]);
    expect(boxes().map((b) => b.attributes("aria-label"))).toEqual(["Select draft", "Select INV-2026-0001"]);
    expect(head().attributes("aria-label")).toBe("Select all");
    // Folded away on a phone, as the drawing has them.
    expect(head().element.closest("th")!.classList).toContain("d-md-table-cell");
    await boxes()[1]!.setValue(true);
    expect(picked).toEqual([listedSent.id]);
    expect(router.currentRoute.value.path).toBe("/");
    expect(wrapper!.findAll("tbody tr").map((r) => r.classes().includes("bc-picked"))).toEqual([false, true]);
    // Some, not all, are chosen.
    expect(head().element.checked).toBe(false);
    expect(head().element.indeterminate).toBe(true);
  });

  it("chooses every row from the head, and none once all are", async () => {
    await choose([listedDraft, listedSent, listedOverdue]);
    await head().trigger("change");
    expect(picked).toEqual([listedDraft.id, listedSent.id, listedOverdue.id]);
    expect(head().element.checked).toBe(true);
    expect(head().element.indeterminate).toBe(false);
    await head().trigger("change");
    expect(picked).toEqual([]);
  });

  it("spans the box's column too when there is nothing to list", async () => {
    await choose([]);
    expect(wrapper!.get("tbody td").attributes("colspan")).toBe("8");
    expect(head().element.checked).toBe(false);
  });
});
