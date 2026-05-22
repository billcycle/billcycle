// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import type { Listed } from "@/features/credit-notes/api";
import CreditNotesView from "@/features/credit-notes/CreditNotesView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";

import { brightwater, check, holding, kept, noteList, refunded, summit, used } from "./creditNotes";

const fetchMock = vi.fn<typeof fetch>();
// The days are said as this year's, which leaves the year out, on the tests' today.
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.setSystemTime(new Date(2026, 11, 8, 12, 0));
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

// The roles, by what they may do with credit notes: Billing issues them and applies credit, and a viewer reads them.
const biller: Staff = {
  ...sam,
  role: "billing",
  permissions: ["customers.read", "invoices.void", "invoices.send", "payments.record"],
};
const viewer: Staff = { ...sam, role: "viewer", permissions: ["customers.read"] };

const Blank = { template: "<p>page</p>" };
async function open(at = "/credit-notes", me: Staff = biller, answers: Answers = {}): Promise<Router> {
  useAdminSessionStore().me = me;
  answer(fetchMock, {
    "GET /admin/credit-notes": noteList([kept, refunded, used]),
    "GET /admin/credit-notes/credit": { items: [holding] },
    ...answers,
  });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/credit-notes", name: "admin-credit-notes", component: CreditNotesView },
      { path: "/credit-notes/new", name: "admin-credit-note-new", component: Blank },
      { path: "/credit-notes/:number", name: "admin-credit-note", component: Blank },
      { path: "/customers/:slug/credit", name: "admin-customer-credit", component: Blank },
      { path: "/invoices/:number", name: "admin-invoice", component: Blank },
    ],
  });
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] } });
  await flushPromises();
  return router;
}

const tabs = () => wrapper!.findAll(".bc-tabs a");
const tiles = () =>
  wrapper!
    .findAll(".bc-kpi")
    .map((k) => [k.get(".lbl").text(), k.get(".val").text(), ...k.findAll(".sub").map((s) => s.text())]);
const rows = () => wrapper!.findAll("tbody tr");
const cells = (i: number) =>
  rows()
    [i]!.findAll("td")
    .map((td) => td.text());

describe("Credit notes", () => {
  it("lists the credit notes, the newest first, with the drawing's figures and where each one's credit went", async () => {
    await open();
    expect(asked(fetchMock)).toEqual(["GET /admin/credit-notes?limit=50&offset=0"]);
    expect(wrapper!.get("h1").text()).toBe("Credit notes");
    expect(wrapper!.get(".bc-sub").text()).toBe("7 credit notes this year · $150.00 held as account credit");
    expect(wrapper!.get(".bc-head .btn-primary").text()).toBe("New credit note");
    expect(wrapper!.get(".bc-head .btn-primary").attributes("href")).toBe("/credit-notes/new");

    expect(tabs().map((a) => a.text())).toEqual(["Credit notes 3", "Account credit 1"]);
    expect(tabs()[0]!.attributes("aria-current")).toBe("page");
    expect(tabs()[1]!.attributes("href")).toBe("/credit-notes?show=credit");

    expect(tiles()).toEqual([
      ["Issued this year", "$1,671.00", "7 credit notes"],
      ["Applied to invoices", "$1,311.00", "5 credit notes"],
      ["Refunded", "$210.00", "1 credit note"],
      ["Held as credit", "$150.00", "1 customer"],
    ]);
    expect(wrapper!.findAll(".bc-kpi .lbl i").map((i) => i.classes().at(-1))).toEqual([
      "bi-file-earmark-minus",
      "bi-receipt",
      "bi-arrow-counterclockwise",
      "bi-wallet2",
    ]);
    // Held as credit opens Account credit.
    expect(wrapper!.findAll(".bc-kpis > a").map((a) => a.attributes("href"))).toEqual(["/credit-notes?show=credit"]);

    expect(wrapper!.findAll("thead th").map((th) => th.text())).toEqual([
      "Credit note",
      "Customer",
      "Issued",
      "Where it went",
      "Amount",
      "Status",
    ]);
    expect(cells(0)).toEqual([
      "CN-2026-0007Community website down Nov 12–14Summit Peak HOA",
      "SPSummit Peak HOA",
      "Dec 2",
      "Kept as account creditComes off their next invoice",
      "$150.00",
      "Open",
    ]);
    expect(cells(1)).toEqual([
      "CN-2026-0006Wine club page late for the fall releaseWillow Creek Vineyard",
      "WCWillow Creek Vineyard",
      "Oct 12",
      "Refunded to Mastercard ••8812Nov 27",
      "$210.00",
      "Refunded",
    ]);
    expect(cells(2)).toEqual([
      "CN-2026-0001Duplicate seat billed in JanuaryBrightwater Orthodontics",
      "BOBrightwater Orthodontics",
      "Feb 10",
      "Applied to INV-2026-0068Mar 1",
      "$221.00",
      "Applied",
    ]);
    expect(rows()[0]!.get(".bc-badge").attributes("data-tone")).toBe("accent");
    expect(rows()[1]!.get(".bc-badge").attributes("data-tone")).toBeUndefined();
    expect(rows()[2]!.get(".bc-badge").attributes("data-tone")).toBeUndefined();
    expect(rows()[0]!.get("a").attributes("href")).toBe("/credit-notes/CN-2026-0007");
    expect(wrapper!.find(".pagination").exists()).toBe(false);
  });

  it("opens a credit note from anywhere on its row", async () => {
    const router = await open();
    await rows()[2]!.findAll("td")[3]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/credit-notes/CN-2026-0001");
  });

  it("says what is left of one partly applied, and how many invoices took from one applied to several", async () => {
    const part: Listed = {
      ...kept,
      number: "CN-2026-0009",
      unused: 5_000,
      applied: [{ invoice: "INV-2026-0432", on: "2026-12-05", at: "", amount: 10_000, by: "Sam Ortiz", how: "staff" }],
    };
    const several: Listed = {
      ...used,
      number: "CN-2026-0010",
      applied: [
        { invoice: "INV-2026-0068", on: "2026-03-01", at: "", amount: 2_100, by: "", how: "sent" },
        { invoice: "INV-2026-0099", on: "2026-04-01", at: "", amount: 20_000, by: "", how: "sent" },
      ],
    };
    await open("/credit-notes", biller, { "GET /admin/credit-notes": noteList([part, several]) });
    expect(cells(0)[3]).toBe("Applied to INV-2026-0432$50.00 still kept as credit");
    expect(cells(0)[5]).toBe("Open");
    expect(cells(1)[3]).toBe("Applied to 2 invoicesApr 1");
  });

  it("says where refunded and void ones went: to the card or by hand, what is left of one partly refunded, or voided", async () => {
    const back = refunded.refunds[0]!;
    const byHand: Listed = { ...refunded, number: "CN-2026-0010", refunds: [{ ...back, payment: check }] };
    const part: Listed = { ...kept, number: "CN-2026-0011", unused: 5_000, refunds: [{ ...back, amount: 10_000 }] };
    const voided: Listed = {
      ...kept,
      number: "CN-2026-0012",
      status: "void",
      unused: 0,
      voided_on: "2026-12-04",
      taken_back: 15_000,
    };
    await open("/credit-notes", biller, { "GET /admin/credit-notes": noteList([byHand, part, voided]) });
    expect(cells(0)[3]).toBe("Refunded by handNov 27");
    expect(cells(1)[3]).toBe("Refunded to Mastercard ••8812$50.00 still kept as credit");
    expect(cells(1)[5]).toBe("Open");
    expect(cells(2)[3]).toBe("VoidedDec 4");
    expect(cells(2)[5]).toBe("Void");
    expect(rows()[2]!.get(".bc-badge").attributes("data-tone")).toBeUndefined();
  });

  it("gives each figure in the business's currency first, with any other under it, never converted", async () => {
    await open("/credit-notes", biller, {
      "GET /admin/credit-notes": noteList([kept], {
        figures: {
          issued: {
            count: 3,
            amounts: [
              { currency: "USD", amount: 15_000 },
              { currency: "EUR", amount: 9_000 },
            ],
          },
          applied: { count: 0, amounts: [{ currency: "USD", amount: 0 }] },
          refunded: { count: 0, amounts: [{ currency: "USD", amount: 0 }] },
          held: {
            count: 2,
            amounts: [
              { currency: "USD", amount: 15_000 },
              { currency: "EUR", amount: 7_000 },
            ],
          },
        },
      }),
    });
    expect(tiles()).toEqual([
      ["Issued this year", "$150.00", "3 credit notes", "+ €90.00"],
      ["Applied to invoices", "$0.00", "0 credit notes"],
      ["Refunded", "$0.00", "0 credit notes"],
      ["Held as credit", "$150.00", "2 customers", "+ €70.00"],
    ]);
    expect(wrapper!.get(".bc-sub").text()).toBe("3 credit notes this year · $150.00 + €70.00 held as account credit");
  });

  it("leaves the credit out of the line under the title while nobody holds any, and pages a long list", async () => {
    const router = await open("/credit-notes", biller, {
      "GET /admin/credit-notes": noteList([used], {
        total: 120,
        figures: {
          issued: { count: 1, amounts: [{ currency: "USD", amount: 22_100 }] },
          applied: { count: 1, amounts: [{ currency: "USD", amount: 22_100 }] },
          refunded: { count: 0, amounts: [{ currency: "USD", amount: 0 }] },
          held: { count: 0, amounts: [{ currency: "USD", amount: 0 }] },
        },
      }),
    });
    expect(wrapper!.get(".bc-sub").text()).toBe("1 credit note this year");
    expect(tabs().map((a) => a.text())).toEqual(["Credit notes 120", "Account credit 0"]);
    expect(wrapper!.find(".pagination").exists()).toBe(true);
    await wrapper!.findAll(".pagination .page-link").at(-1)!.trigger("click");
    await flushPromises();
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/credit-notes?limit=50&offset=50");
    expect(router.currentRoute.value.fullPath).toBe("/credit-notes");
  });

  it("says what a credit note is when there is none and nobody holds credit, with New credit note for Billing", async () => {
    const none = noteList([], {
      figures: {
        issued: { count: 0, amounts: [{ currency: "USD", amount: 0 }] },
        applied: { count: 0, amounts: [{ currency: "USD", amount: 0 }] },
        refunded: { count: 0, amounts: [{ currency: "USD", amount: 0 }] },
        held: { count: 0, amounts: [{ currency: "USD", amount: 0 }] },
      },
    });
    await open("/credit-notes", biller, { "GET /admin/credit-notes": none });
    expect(wrapper!.find(".bc-sub").exists()).toBe(false);
    expect(wrapper!.find(".bc-tabs").exists()).toBe(false);
    expect(wrapper!.find(".bc-head .btn-primary").exists()).toBe(false);
    expect(wrapper!.get(".bc-empty-title").text()).toBe("No credit notes yet");
    expect(wrapper!.get(".bc-empty p").text()).toBe(
      "A credit note gives money back against an invoice: applied to an invoice, refunded to the card, or kept as credit for the next one.",
    );
    expect(wrapper!.get(".bc-empty a").attributes("href")).toBe("/credit-notes/new");
    wrapper!.unmount();

    await open("/credit-notes", viewer, { "GET /admin/credit-notes": none });
    expect(wrapper!.get(".bc-empty-title").text()).toBe("No credit notes yet");
    expect(wrapper!.find(".bc-empty a").exists()).toBe(false);
  });

  it("gives a viewer the list without New credit note, and lists nothing while nobody has a credit note", async () => {
    await open("/credit-notes", viewer, {
      "GET /admin/credit-notes": noteList([]),
    });
    expect(wrapper!.find(".bc-head .btn-primary").exists()).toBe(false);
    expect(rows().map((r) => r.text())).toEqual(["No credit notes yet"]);
  });

  it("says when the list cannot be read", async () => {
    await open("/credit-notes", biller, {
      "GET /admin/credit-notes": () => json({ error: "The database is down.", code: "internal" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("The database is down.");
    expect(wrapper!.find(".bc-tabs").exists()).toBe(false);
  });
});

describe("Account credit", () => {
  const overpaid = {
    customer: brightwater,
    note: null,
    amount: 4_000,
    currency: "USD",
    next: null,
    use_on: null,
  };

  it("lists each customer holding credit, without the figures, with Apply to the invoice it can go to now", async () => {
    await open("/credit-notes?show=credit", biller, {
      "GET /admin/credit-notes/credit": { items: [holding, overpaid] },
    });
    expect(asked(fetchMock).sort()).toEqual([
      "GET /admin/credit-notes/credit",
      "GET /admin/credit-notes?limit=50&offset=0",
    ]);
    expect(tabs()[1]!.attributes("aria-current")).toBe("page");
    expect(wrapper!.find(".bc-kpis").exists()).toBe(false);
    expect(wrapper!.get(".card-header h2").text()).toBe("Customers holding credit");
    expect(wrapper!.get(".card-header .bc-sub").text()).toBe(
      "Credit comes off the customer's next invoice on its own, or can be applied to an open one now.",
    );
    expect(wrapper!.findAll("thead th").map((th) => th.text())).toEqual([
      "Customer",
      "From",
      "Their next invoice",
      "Credit",
      "Apply",
    ]);
    expect(cells(0)).toEqual([
      "SPSummit Peak HOAGerald Fitch",
      "CN-2026-0007Community website down Nov 12–14",
      "Jan 1, 2027, $120.00It comes off on its own",
      "$150.00",
      "ApplyApply to INV-2026-0432",
    ]);
    expect(cells(1)).toEqual(["BOBrightwater OrthodonticsDr. Kim Tran", "An overpayment", "—", "$40.00", ""]);
    // Apply opens the invoice with its window for applying credit; a phone says Apply alone.
    const apply = rows()[0]!.get(".btn");
    expect(apply.attributes("href")).toBe("/invoices/INV-2026-0432?apply=credit");
    expect(apply.get(".d-md-none").text()).toBe("Apply");
    expect(apply.get(".d-none.d-md-inline").text()).toBe("Apply to INV-2026-0432");
  });

  it("opens where a row's credit came from: the credit note, or the customer's Credit tab for an overpayment", async () => {
    const router = await open("/credit-notes?show=credit", biller, {
      "GET /admin/credit-notes/credit": { items: [holding, overpaid] },
    });
    expect(rows()[0]!.get("a").attributes("href")).toBe("/credit-notes/CN-2026-0007");
    expect(rows()[1]!.get("a").attributes("href")).toBe("/customers/brightwater-orthodontics/credit");
    await rows()[1]!.findAll("td")[3]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/customers/brightwater-orthodontics/credit");
    await router.push("/credit-notes?show=credit");
    await flushPromises();
    // Apply is Apply's, not the row's.
    await rows()[0]!.get(".btn").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices/INV-2026-0432?apply=credit");
  });

  it("reads Account credit each time its tab is shown, and gives a viewer no Apply", async () => {
    const router = await open("/credit-notes", viewer);
    expect(asked(fetchMock)).toEqual(["GET /admin/credit-notes?limit=50&offset=0"]);
    await tabs()[1]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/credit-notes?show=credit");
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/credit-notes/credit");
    expect(cells(0)[4]).toBe("");
    await tabs()[0]!.trigger("click");
    await flushPromises();
    expect(wrapper!.find(".bc-kpis").exists()).toBe(true);
    await tabs()[1]!.trigger("click");
    await flushPromises();
    expect(asked(fetchMock).filter((a) => a === "GET /admin/credit-notes/credit")).toHaveLength(2);
  });

  it("says when nobody holds credit, and when Account credit cannot be read", async () => {
    await open("/credit-notes?show=credit", biller, { "GET /admin/credit-notes/credit": { items: [] } });
    expect(rows().map((r) => r.text())).toEqual(["Nobody holds account credit."]);
    wrapper!.unmount();

    await open("/credit-notes?show=credit", biller, {
      "GET /admin/credit-notes/credit": () => json({ error: "The database is down.", code: "internal" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("The database is down.");
    expect(wrapper!.find("table").exists()).toBe(false);
  });

  it("names the customer by their name alone when they have no contact", async () => {
    await open("/credit-notes?show=credit", biller, {
      "GET /admin/credit-notes/credit": { items: [{ ...holding, customer: { ...summit, contact: "" } }] },
    });
    expect(cells(0)[0]).toBe("SPSummit Peak HOA");
  });
});
