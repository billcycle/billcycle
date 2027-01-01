// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { catchDownloads, type Saved } from "@/__tests__/download";
import { json, sam } from "@/__tests__/staff";
import type { Listed } from "@/features/invoices/api";
import RecordPaymentsModal from "@/features/invoices/components/RecordPaymentsModal.vue";
import InvoicesView from "@/features/invoices/InvoicesView.vue";
import { useAdminSessionStore, type Permission, type Staff } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

import { harborRef, invoicePage, kestrelRef, listedDraft, listedOverdue, listedSent, listedVoid } from "./invoices";

const fetchMock = vi.fn<typeof fetch>();
// The days are said as this year's, which leaves the year out, on the day the list's today is.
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
  vi.restoreAllMocks();
});

const biller: Staff = { ...sam, role: "billing", permissions: ["customers.read", "documents.write"] };
const viewer: Staff = { ...sam, role: "viewer", permissions: ["customers.read"] };

const LIST = "/admin/invoices?limit=50&offset=0";
const both = invoicePage([listedDraft, listedSent], {
  counts: { all: 2, draft: 1, due: 1, overdue: 0, paid: 0, void: 0, this_year: 14 },
});

const Blank = { template: "<p>page</p>" };
async function open(at = "/invoices", me: Staff = biller, answers: Answers = {}): Promise<Router> {
  useAdminSessionStore().me = me;
  answer(fetchMock, { "GET /admin/invoices": both, ...answers });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/invoices", name: "admin-invoices", component: InvoicesView },
      { path: "/invoices/new", name: "admin-invoice-new", component: Blank },
      { path: "/invoices/drafts/:id", name: "admin-invoice-draft", component: Blank },
      { path: "/invoices/:number", name: "admin-invoice", component: Blank },
      { path: "/subscriptions/new", name: "admin-subscription-new", component: Blank },
      { path: "/settings/data/import", name: "admin-settings-data-import", component: Blank },
      { path: "/settings/payments", name: "admin-settings-payments", component: Blank },
      { path: "/settings/late-fees", name: "admin-settings-late-fees", component: Blank },
      { path: "/settings/custom-fields", name: "admin-settings-custom-fields", component: Blank },
      { path: "/settings/portal", name: "admin-settings-portal", component: Blank },
      { path: "/payments/new", name: "admin-payment-new", component: Blank },
    ],
  });
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] } });
  await flushPromises();
  return router;
}

const tabs = () => wrapper!.findAll(".bc-tabs a");
const selects = () => wrapper!.findAll(".bc-filters select");

describe("Invoices", () => {
  it("lists this year's invoices, the latest first, under the year's count, with each tab's count", async () => {
    await open();
    expect(asked(fetchMock)).toEqual([`GET ${LIST}`]);
    expect(wrapper!.get("h1").text()).toBe("Invoices");
    expect(wrapper!.get(".bc-sub").text()).toBe("14 invoices this year · $620.00 outstanding");
    expect(tabs().map((a) => a.text())).toEqual(["All 2", "Drafts 1", "Due 1", "Overdue 0", "Paid 0", "Void 0"]);
    expect(tabs()[0]!.attributes("aria-current")).toBe("page");
    expect(tabs().map((a) => a.attributes("href"))).toEqual([
      "/invoices",
      "/invoices?status=draft",
      "/invoices?status=due",
      "/invoices?status=overdue",
      "/invoices?status=paid",
      "/invoices?status=void",
    ]);
    expect(wrapper!.findAll("tbody tr")).toHaveLength(2);
    const action = wrapper!.get(".bc-head .bc-acts a");
    expect(action.text()).toBe("New invoice");
    expect(action.attributes("href")).toBe("/invoices/new");
    // The filters: a search, the customers with invoices, and the periods, this year chosen.
    expect(wrapper!.get(".bc-filters input").attributes("placeholder")).toBe("Find an invoice or a customer");
    expect(
      selects()[0]!
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["All customers", "Harbor & Pine Dental", "Kestrel Law"]);
    expect(
      selects()[1]!
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["This year", "Last 30 days", "Last quarter", "Last year", "Any time"]);
    expect((selects()[1]!.element as HTMLSelectElement).value).toBe("this-year");
    expect(wrapper!.find(".pagination").exists()).toBe(false);
  });

  it("has no New invoice for a role that writes none, and says one invoice in the singular", async () => {
    await open("/invoices", viewer, {
      "GET /admin/invoices": invoicePage([listedSent], {
        counts: { all: 1, draft: 0, due: 1, overdue: 0, paid: 0, void: 0, this_year: 1 },
      }),
    });
    expect(wrapper!.findAll(".bc-head .bc-acts > *").map((e) => e.text())).toEqual(["Export"]);
    expect(wrapper!.get(".bc-sub").text()).toBe("1 invoice this year · $620.00 outstanding");
  });

  it("says what every open invoice comes to in each currency, the business's first, or that nothing is", async () => {
    await open("/invoices", viewer, {
      "GET /admin/invoices": invoicePage([listedSent], {
        outstanding: [
          { currency: "USD", total: 611250 },
          { currency: "CAD", total: 2000 },
        ],
      }),
    });
    expect(wrapper!.get(".bc-sub").text()).toBe("1 invoice this year · $6,112.50 + CA$20.00 outstanding");
    wrapper!.unmount();
    await open("/invoices", viewer, { "GET /admin/invoices": invoicePage([listedDraft]) });
    expect(wrapper!.get(".bc-sub").text()).toBe("1 invoice this year · nothing outstanding");
  });

  it("says how to begin before any customer has an invoice, rather than an empty list", async () => {
    await open("/invoices", biller, { "GET /admin/invoices": invoicePage([]) });
    expect(wrapper!.find(".bc-sub").exists()).toBe(false);
    expect(wrapper!.find(".bc-head .bc-acts").exists()).toBe(false);
    expect(wrapper!.find(".bc-tabs").exists()).toBe(false);
    expect(wrapper!.get(".bc-empty-title").text()).toBe("No invoices yet");
    expect(wrapper!.get(".bc-empty p").text()).toBe("Create one, or let a subscription make them for you.");
    expect(wrapper!.findAll(".bc-empty a").map((a) => a.attributes("href"))).toEqual(["/invoices/new"]);
    wrapper!.unmount();
    await open("/invoices", viewer, { "GET /admin/invoices": invoicePage([]) });
    expect(wrapper!.find(".bc-empty a").exists()).toBe(false);
  });

  it.each<[string, Permission[], string[]]>([
    ["a role that sends invoices", ["invoices.send"], ["New invoice", "New subscription"]],
    [
      "an Admin, who may import too",
      ["invoices.send", "settings.server"],
      ["New invoice", "New subscription", "Import from another system"],
    ],
  ])("offers what makes invoices before the first to %s", async (_, more, offered) => {
    await open(
      "/invoices",
      { ...biller, permissions: [...biller.permissions, ...more] },
      {
        "GET /admin/invoices": invoicePage([]),
      },
    );
    const buttons = wrapper!.findAll(".bc-empty a");
    expect(buttons.map((a) => a.text())).toEqual(offered);
    expect(buttons.map((a) => a.attributes("href"))).toEqual(
      ["/invoices/new", "/subscriptions/new", "/settings/data/import"].slice(0, offered.length),
    );
    // Only those who may import are told what an import brings.
    expect(wrapper!.get(".bc-empty p").text()).toBe(
      more.includes("settings.server")
        ? "Create one, or let a subscription make them for you. Invoices from another system come across with their numbers when you import."
        : "Create one, or let a subscription make them for you.",
    );
  });

  it("lists the drafts on their tab, keeping the filters, and goes back to them all", async () => {
    const router = await open("/invoices?customer=kestrel-law&status=draft");
    expect(asked(fetchMock)).toEqual(["GET /admin/invoices?status=draft&customer=kestrel-law&limit=50&offset=0"]);
    expect(tabs()[1]!.attributes("aria-current")).toBe("page");
    expect(tabs()[0]!.attributes("href")).toBe("/invoices?customer=kestrel-law");
    await router.push(tabs()[0]!.attributes("href")!);
    await flushPromises();
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/invoices?customer=kestrel-law&limit=50&offset=0");
  });

  it("lists the overdue ones on their tab, each saying how late it is on the business's today", async () => {
    await open("/invoices?status=overdue", biller, {
      "GET /admin/invoices": invoicePage([listedOverdue], { today: "2026-12-08" }),
      "GET /admin/invoices/overdue": { count: 0, totals: [], remind_after: [3, 7, 14], fees_after: null },
    });
    // What is overdue is asked afresh for the tab's notice, which says nothing while nothing is.
    expect(asked(fetchMock)).toEqual([
      "GET /admin/invoices/overdue",
      "GET /admin/invoices?status=overdue&limit=50&offset=0",
    ]);
    expect(wrapper!.find(".alert-warning").exists()).toBe(false);
    expect(tabs()[3]!.attributes("aria-current")).toBe("page");
    expect(wrapper!.get("tbody .text-danger").text()).toBe("19 days late");
  });

  it("treats a status it does not offer as all of them", async () => {
    await open("/invoices?status=quoted");
    expect(asked(fetchMock)).toEqual([`GET ${LIST}`]);
    expect(tabs()[0]!.attributes("aria-current")).toBe("page");
  });

  it("narrows the list to a customer's, and keeps one in the address the filter does not offer", async () => {
    const router = await open();
    await selects()[0]!.setValue("kestrel-law");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ customer: "kestrel-law" });
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/invoices?customer=kestrel-law&limit=50&offset=0");
    await selects()[0]!.setValue("");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({});
    await router.push("/invoices?customer=gone-co");
    await flushPromises();
    expect(selects()[0]!.findAll("option").at(-1)!.text()).toBe("gone-co");
    expect((selects()[0]!.element as HTMLSelectElement).value).toBe("gone-co");
  });

  it("lists another period's, and this year's again without it in the address", async () => {
    const router = await open();
    await selects()[1]!.setValue("last-year");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ when: "last-year" });
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/invoices?when=last-year&limit=50&offset=0");
    await selects()[1]!.setValue("this-year");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({});
    expect(asked(fetchMock).at(-1)).toBe(`GET ${LIST}`);
    // A period it does not know is this year.
    await router.push("/invoices?when=fortnight");
    await flushPromises();
    expect((selects()[1]!.element as HTMLSelectElement).value).toBe("this-year");
  });

  it("puts the words typed in the address a moment after typing stops, and says how many matched", async () => {
    const router = await open();
    vi.useFakeTimers();
    await wrapper!.get(".bc-filters input").setValue(" hosting ");
    await vi.advanceTimersByTimeAsync(249);
    expect(router.currentRoute.value.query.q).toBeUndefined();
    await vi.advanceTimersByTimeAsync(1);
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ q: "hosting" });
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/invoices?q=hosting&limit=50&offset=0");
    expect(wrapper!.get(".card .border-top").text()).toBe(
      "2 invoices match “hosting”, by number, title, customer or total",
    );
    await wrapper!.get(".bc-filters input").setValue("");
    await vi.advanceTimersByTimeAsync(250);
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({});
    // Unsearched, the list says how many it shows, of how many, as every list does.
    expect(wrapper!.get(".card .border-top").text()).toBe("2 of 2 invoices");
  });

  it("puts the words of an address it is sent back to in the box, and says when nothing matches", async () => {
    const router = await open("/invoices?q=hosting");
    expect((wrapper!.get(".bc-filters input").element as HTMLInputElement).value).toBe("hosting");
    answer(fetchMock, {
      "GET /admin/invoices": invoicePage([], { customers: [listedDraft.customer] }),
    });
    await router.push("/invoices?q=zebra");
    await flushPromises();
    expect((wrapper!.get(".bc-filters input").element as HTMLInputElement).value).toBe("zebra");
    expect(wrapper!.get("tbody").text()).toBe("Nothing here matches. Try other filters.");
    expect(wrapper!.get(".card .border-top").text()).toBe(
      "0 invoices match “zebra”, by number, title, customer or total",
    );
  });

  it("pages through a long list, and starts a new filter at its first page, read once", async () => {
    const router = await open("/invoices", biller, {
      "GET /admin/invoices": invoicePage([listedDraft], { total: 120, customers: [listedDraft.customer] }),
    });
    expect(wrapper!.find(".pagination").exists()).toBe(true);
    await wrapper!.get('button[aria-label="Next page"]').trigger("click");
    await flushPromises();
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/invoices?limit=50&offset=50");
    const before = asked(fetchMock).length;
    await router.push("/invoices?status=draft");
    await flushPromises();
    expect(asked(fetchMock).slice(before)).toEqual(["GET /admin/invoices?status=draft&limit=50&offset=0"]);
    // On the first page, a new filter reads it again.
    await router.push("/invoices");
    await flushPromises();
    expect(asked(fetchMock).at(-1)).toBe(`GET ${LIST}`);
  });

  it("says when the list could not be read", async () => {
    await open("/invoices", biller, {
      "GET /admin/invoices": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find(".bc-sub").exists()).toBe(false);
  });
});

describe("choosing several", () => {
  const three = invoicePage([listedDraft, listedSent, listedOverdue]);
  const bar = () => wrapper!.find('.card > [role="region"]');
  const boxes = () => wrapper!.findAll<HTMLInputElement>('tbody input[type="checkbox"]');

  it("offers the bar once rows are chosen: how many, Download PDFs of those chosen in one zip, and Clear", async () => {
    await open("/invoices", biller, { "GET /admin/invoices": three });
    expect(bar().exists()).toBe(false);
    await boxes()[1]!.setValue(true);
    expect(bar().attributes("aria-label")).toBe("1 chosen");
    expect(bar().get("b").text()).toBe("1 chosen");
    const download = () => bar().get("a");
    expect(download().text()).toBe("Download PDFs");
    expect(download().attributes("href")).toBe("/api/v1/admin/invoices/pdfs?number=INV-2026-0001");
    expect(download().classes()).not.toContain("disabled");
    // A draft chosen beside them has no PDF, so it adds nothing to the zip.
    await boxes()[2]!.setValue(true);
    await boxes()[0]!.setValue(true);
    expect(bar().get("b").text()).toBe("3 chosen");
    expect(download().attributes("href")).toBe("/api/v1/admin/invoices/pdfs?number=INV-2026-0001&number=INV-2026-0002");
    await bar().get("button").trigger("click");
    expect(bar().exists()).toBe(false);
    expect(boxes().map((b) => b.element.checked)).toEqual([false, false, false]);
  });

  it("downloads nothing while only drafts are chosen, as a draft has no PDF", async () => {
    await open("/invoices", biller, { "GET /admin/invoices": three });
    await boxes()[0]!.setValue(true);
    const download = bar().get("a");
    expect(download.attributes("href")).toBeUndefined();
    expect(download.classes()).toContain("disabled");
    expect(download.attributes("aria-disabled")).toBe("true");
  });

  it("chooses every row listed from the head", async () => {
    await open("/invoices", biller, { "GET /admin/invoices": three });
    await wrapper!.get('thead input[type="checkbox"]').trigger("change");
    expect(bar().get("b").text()).toBe("3 chosen");
  });

  // A role that may send invoices, and so remind them.
  const sender: Staff = { ...biller, permissions: [...biller.permissions, "invoices.send"] };
  const remindButton = () => bar().get("button.btn-outline-secondary");
  const told = () => useToastsStore().items.map((t) => [t.kind, t.message, t.detail]);

  it("sends those chosen that are owed a reminder, first in the bar, and says what was passed over", async () => {
    await open("/invoices", sender, {
      "GET /admin/invoices": three,
      "POST /admin/invoices/reminders": { sent: 1, left_out: 1, today: 0, not_open: 0 },
    });
    // A draft alone is owed nothing, so there is nothing to remind.
    await boxes()[0]!.setValue(true);
    expect(
      bar()
        .findAll(".btn")
        .map((b) => b.text()),
    ).toEqual(["Send reminders", "Download PDFs", "Clear"]);
    expect(remindButton().classes()).toEqual(expect.arrayContaining(["btn-sm", "d-inline-flex"]));
    expect(remindButton().find(".bi-envelope").exists()).toBe(true);
    expect(remindButton().attributes("disabled")).toBeDefined();
    await boxes()[1]!.setValue(true);
    await boxes()[2]!.setValue(true);
    expect(remindButton().attributes("disabled")).toBeUndefined();
    await remindButton().trigger("click");
    expect(remindButton().attributes("disabled")).toBeDefined();
    await flushPromises();
    // The draft beside them is not sent, rather than said to be passed over.
    expect(sent(fetchMock, "POST /admin/invoices/reminders")).toEqual({ ids: [listedSent.id, listedOverdue.id] });
    expect(told()).toEqual([["success", "Sent a reminder for 1 invoice.", "Passed over: 1 left out of reminders."]]);
    expect(remindButton().attributes("disabled")).toBeUndefined();
    expect(bar().get("b").text()).toBe("3 chosen");
  });

  it("says why reminders could not be sent, and offers none to a role that may not send", async () => {
    await open("/invoices", sender, {
      "GET /admin/invoices": three,
      "POST /admin/invoices/reminders": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    await boxes()[1]!.setValue(true);
    await remindButton().trigger("click");
    await flushPromises();
    expect(told()).toEqual([["danger", "Something went wrong on the server. Try again in a moment.", undefined]]);
    expect(remindButton().attributes("disabled")).toBeUndefined();
    wrapper!.unmount();
    await open("/invoices", biller, { "GET /admin/invoices": three });
    await boxes()[1]!.setValue(true);
    expect(
      bar()
        .findAll(".btn")
        .map((b) => b.text()),
    ).toEqual(["Download PDFs", "Clear"]);
  });

  it("lets go of what was chosen when another list is read", async () => {
    const router = await open("/invoices", biller, { "GET /admin/invoices": three });
    await boxes()[1]!.setValue(true);
    await router.push("/invoices?status=due");
    await flushPromises();
    expect(bar().exists()).toBe(false);
    expect(boxes().map((b) => b.element.checked)).toEqual([false, false, false]);
  });
});

describe("Record payments", () => {
  // A role that may send invoices and record payments.
  const recorder: Staff = { ...biller, permissions: [...biller.permissions, "invoices.send", "payments.record"] };
  // Beside those owed: one of Harbor & Pine Dental's paid, and one a bank payment clearing brings all it owes; and
  // another of theirs due, a bank payment clearing part of it.
  const listedPaid: Listed = { ...listedOverdue, id: 5, number: "INV-2026-0004", status: "paid", balance: 0 };
  const listedClearing: Listed = { ...listedOverdue, id: 6, number: "INV-2026-0006", status: "due", clearing: 50000 };
  const listedPart: Listed = { ...listedOverdue, id: 7, number: "INV-2026-0007", status: "due", clearing: 20000 };
  const bar = () => wrapper!.find('.card > [role="region"]');
  const boxes = () => wrapper!.findAll<HTMLInputElement>('tbody input[type="checkbox"]');
  const recordButton = () =>
    bar()
      .findAll("button")
      .find((b) => b.text() === "Record payments")!;
  const told = () => useToastsStore().items.map((t) => [t.kind, t.message, t.detail]);
  const several = () => wrapper!.findComponent(RecordPaymentsModal);

  it("offers Record payments after Download PDFs to a role that may record them, once one chosen can be paid", async () => {
    await open("/invoices", recorder, {
      "GET /admin/invoices": invoicePage([listedDraft, listedVoid, listedPaid, listedClearing, listedOverdue]),
    });
    await boxes()[0]!.setValue(true);
    expect(
      bar()
        .findAll(".btn")
        .map((b) => b.text()),
    ).toEqual(["Send reminders", "Download PDFs", "Record payments", "Clear"]);
    expect(recordButton().classes()).toEqual(
      expect.arrayContaining(["btn-sm", "btn-outline-secondary", "d-inline-flex"]),
    );
    expect(recordButton().find(".bi-cash-coin").exists()).toBe(true);
    // A draft, a void or a paid one can be paid nothing, nor one a bank payment clearing brings all it owes.
    for (const at of [0, 1, 2, 3]) {
      await boxes()[at]!.setValue(true);
      expect(recordButton().attributes("disabled"), `with ${at}`).toBeDefined();
    }
    await boxes()[4]!.setValue(true);
    expect(recordButton().attributes("disabled")).toBeUndefined();
    expect(several().props("open")).toBe(false);
  });

  it("opens Record a payment with one customer's invoices chosen, and says what it passed over", async () => {
    const router = await open("/invoices", recorder, {
      "GET /admin/invoices": invoicePage([
        listedDraft,
        listedVoid,
        listedPaid,
        listedClearing,
        listedOverdue,
        listedPart,
      ]),
    });
    await wrapper!.get('thead input[type="checkbox"]').trigger("change");
    await recordButton().trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe(
      "/payments/new?customer=harbor-pine-dental&invoice=INV-2026-0002&invoice=INV-2026-0007",
    );
    expect(told()).toEqual([["success", "Passed over: 1 draft, 1 void, 1 paid, and 1 clearing.", undefined]]);
    expect(several().exists()).toBe(false);
  });

  it("says nothing passed over when nothing was, with one invoice or several drafts beside it", async () => {
    const drafts = [listedDraft, { ...listedDraft, id: 8 }];
    const router = await open("/invoices", recorder, { "GET /admin/invoices": invoicePage([listedOverdue]) });
    await boxes()[0]!.setValue(true);
    await recordButton().trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/payments/new?customer=harbor-pine-dental&invoice=INV-2026-0002");
    expect(told()).toEqual([]);
    wrapper!.unmount();
    const again = await open("/invoices", recorder, { "GET /admin/invoices": invoicePage([...drafts, listedOverdue]) });
    await wrapper!.get('thead input[type="checkbox"]').trigger("change");
    await recordButton().trigger("click");
    await flushPromises();
    expect(again.currentRoute.value.fullPath).toBe("/payments/new?customer=harbor-pine-dental&invoice=INV-2026-0002");
    expect(told()).toEqual([["success", "Passed over: 2 drafts.", undefined]]);
  });

  it("is given up from the window's own Cancel, with what was chosen still chosen", async () => {
    await open("/invoices", recorder, { "GET /admin/invoices": invoicePage([listedSent, listedOverdue]) });
    await wrapper!.get('thead input[type="checkbox"]').trigger("change");
    const el = document.body.querySelector<HTMLElement>(".modal")!;
    const event = (name: string) => new Promise((resolve) => el.addEventListener(name, resolve, { once: true }));
    const shown = event("shown.bs.modal");
    await recordButton().trigger("click");
    await shown;
    const before = asked(fetchMock).length;
    const hidden = event("hidden.bs.modal");
    el.querySelector<HTMLElement>(".modal-footer [data-bs-dismiss=modal]")!.click();
    await hidden;
    await flushPromises();
    expect(several().props("open")).toBe(false);
    expect(asked(fetchMock)).toHaveLength(before);
    expect(boxes().map((b) => b.element.checked)).toEqual([true, true]);
  });

  it("opens the window for several customers', or one's in two currencies, and reads the list again once it has recorded", async () => {
    const router = await open("/invoices", recorder, {
      "GET /admin/invoices": invoicePage([listedSent, listedOverdue, listedDraft]),
    });
    await wrapper!.get('thead input[type="checkbox"]').trigger("change");
    await recordButton().trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.name).toBe("admin-invoices");
    expect(several().props()).toMatchObject({
      open: true,
      payments: [
        { customer: kestrelRef, currency: "USD", numbers: ["INV-2026-0001"] },
        { customer: harborRef, currency: "USD", numbers: ["INV-2026-0002"] },
      ],
      passedOver: ["1 draft"],
    });
    expect(told()).toEqual([]);
    // The window reads what is open of each customer it was given.
    expect(asked(fetchMock)).toEqual(
      expect.arrayContaining([
        "GET /admin/payments/choices",
        "GET /admin/payments/open/kestrel-law",
        "GET /admin/payments/open/harbor-pine-dental",
      ]),
    );
    const before = asked(fetchMock).length;
    several().vm.$emit("done");
    await flushPromises();
    expect(asked(fetchMock).slice(before)).toEqual(
      expect.arrayContaining([`GET ${LIST}`, "GET /admin/invoices/overdue"]),
    );
    // What it records stays as it was opened, while the list read again lets go of what was chosen.
    expect(bar().exists()).toBe(false);
    expect(several().props("payments")).toHaveLength(2);

    wrapper!.unmount();
    const cad: Listed = { ...listedPart, id: 9, number: "INV-2026-0009", currency: "CAD" };
    await open("/invoices", recorder, { "GET /admin/invoices": invoicePage([listedOverdue, listedPart, cad]) });
    await wrapper!.get('thead input[type="checkbox"]').trigger("change");
    await recordButton().trigger("click");
    await flushPromises();
    expect(several().props("payments")).toEqual([
      { customer: harborRef, currency: "USD", numbers: ["INV-2026-0002", "INV-2026-0007"] },
      { customer: harborRef, currency: "CAD", numbers: ["INV-2026-0009"] },
    ]);
    expect(several().props("passedOver")).toEqual([]);
  });

  it("is not offered to a role that may not record payments", async () => {
    await open("/invoices", biller, { "GET /admin/invoices": invoicePage([listedOverdue]) });
    await boxes()[0]!.setValue(true);
    expect(
      bar()
        .findAll(".btn")
        .map((b) => b.text()),
    ).toEqual(["Download PDFs", "Clear"]);
    expect(several().exists()).toBe(false);
  });
});

describe("the Overdue tab's notice", () => {
  const OVERDUE = "/invoices?status=overdue";
  const page = invoicePage([listedOverdue], { today: "2026-12-08" });
  const sixOwed = {
    count: 6,
    totals: [{ currency: "USD", total: 611250 }],
    remind_after: [3, 7, 14],
    fees_after: null,
  };
  // A role that may send invoices and read Settings.
  const admin: Staff = { ...biller, permissions: [...biller.permissions, "invoices.send", "settings.read"] };
  const notice = () => wrapper!.find(".alert-warning");
  const told = () => useToastsStore().items.map((t) => [t.kind, t.message, t.detail]);

  it("says what is overdue and when reminders go, as the drawing has it, with Remind all now", async () => {
    await open(OVERDUE, admin, {
      "GET /admin/invoices": page,
      "GET /admin/invoices/overdue": sixOwed,
      "POST /admin/invoices/overdue/reminders": { sent: 4, left_out: 1, today: 1, not_open: 0 },
    });
    expect(notice().classes()).toEqual(expect.arrayContaining(["bc-alert-acts", "mb-3"]));
    expect(notice().attributes("role")).toBe("status");
    expect(notice().get("b").text()).toBe("$6,112.50 is overdue across 6 invoices.");
    expect(notice().get(".flex-grow-1").text()).toBe(
      "$6,112.50 is overdue across 6 invoices. Reminders go out on their own, 3, 7 and 14 days after the due date. " +
        "Change the rules.",
    );
    expect(notice().get("a").attributes("href")).toBe("/settings/late-fees");
    // It comes between the tabs and the filters.
    expect(notice().element.nextElementSibling!.classList.contains("bc-filters")).toBe(true);
    const button = notice().get(".bc-alert-act button");
    expect(button.text()).toBe("Remind all now");
    expect(button.classes()).toEqual(expect.arrayContaining(["btn-sm", "btn-outline-secondary"]));
    await button.trigger("click");
    expect(button.attributes("disabled")).toBeDefined();
    await flushPromises();
    expect(asked(fetchMock)).toContain("POST /admin/invoices/overdue/reminders");
    expect(told()).toEqual([
      [
        "success",
        "Sent reminders for 4 invoices.",
        "Passed over: 1 left out of reminders and 1 reminded today already.",
      ],
    ]);
    expect(button.attributes("disabled")).toBeUndefined();
  });

  it("says each currency owed in, a day after as a day, and when no reminders go after the due date", async () => {
    await open(OVERDUE, admin, {
      "GET /admin/invoices": page,
      "GET /admin/invoices/overdue": {
        count: 1,
        totals: [
          { currency: "EUR", total: 20000 },
          { currency: "USD", total: 611250 },
        ],
        remind_after: [1],
        fees_after: null,
      },
    });
    expect(notice().get(".flex-grow-1").text()).toBe(
      "€200.00 and $6,112.50 are overdue across 1 invoice. Reminders go out on their own, 1 day after the due date. " +
        "Change the rules.",
    );
    wrapper!.unmount();
    await open(OVERDUE, admin, {
      "GET /admin/invoices": page,
      "GET /admin/invoices/overdue": { ...sixOwed, remind_after: [] },
    });
    expect(notice().get(".flex-grow-1").text()).toBe(
      "$6,112.50 is overdue across 6 invoices. No reminders go out on their own after the due date. Change the rules.",
    );
  });

  it("says when the first late fee comes while fees are added, as the drawing has it", async () => {
    const said = async (owed: object): Promise<string> => {
      wrapper?.unmount();
      await open(OVERDUE, admin, {
        "GET /admin/invoices": page,
        "GET /admin/invoices/overdue": { ...sixOwed, ...owed },
      });
      return notice().get(".flex-grow-1").text();
    };
    expect(await said({ fees_after: 14 })).toBe(
      "$6,112.50 is overdue across 6 invoices. Reminders go out on their own, 3, 7 and 14 days after the due date; " +
        "late fees are added after 14 days. Change the rules.",
    );
    expect(await said({ remind_after: [1], fees_after: 1 })).toBe(
      "$6,112.50 is overdue across 6 invoices. Reminders go out on their own, 1 day after the due date; " +
        "late fees are added after 1 day. Change the rules.",
    );
    expect(await said({ remind_after: [], fees_after: 30 })).toBe(
      "$6,112.50 is overdue across 6 invoices. No reminders go out on their own after the due date; " +
        "late fees are added after 30 days. Change the rules.",
    );
  });

  it("offers Remind all now only to a role that may send, and Change the rules only to one that may read Settings", async () => {
    await open(OVERDUE, biller, { "GET /admin/invoices": page, "GET /admin/invoices/overdue": sixOwed });
    expect(notice().get(".flex-grow-1").text()).toBe(
      "$6,112.50 is overdue across 6 invoices. Reminders go out on their own, 3, 7 and 14 days after the due date.",
    );
    expect(notice().find("a").exists()).toBe(false);
    expect(notice().find("button").exists()).toBe(false);
  });

  it("says why reminders could not be sent, and is not on another tab", async () => {
    const router = await open(OVERDUE, admin, {
      "GET /admin/invoices": page,
      "GET /admin/invoices/overdue": sixOwed,
      "POST /admin/invoices/overdue/reminders": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    await notice().get("button").trigger("click");
    await flushPromises();
    expect(told()).toEqual([["danger", "Something went wrong on the server. Try again in a moment.", undefined]]);
    await router.push("/invoices?status=due");
    await flushPromises();
    expect(notice().exists()).toBe(false);
  });
});

describe("Invoices' export", () => {
  let saved: () => Saved | null;
  beforeEach(() => {
    saved = catchDownloads();
  });

  const HEAD = '\uFEFF"Invoice","Title","Customer","Issued","Due","Currency","Total","Balance","Status"';
  const EXPORT = "GET /admin/invoices?status=due&customer=kestrel-law&q=care&when=last-year&limit=500&offset=0";

  it("gives the list as it stands, its tab, search, customer and period, in the list's columns", async () => {
    const partly: Listed = { ...listedSent, id: 5, number: "INV-2026-0004", title: "=1+1", balance: 12000 };
    const scheduled: Listed = {
      ...listedDraft,
      id: 6,
      schedule: {
        send_at: "2026-12-09T14:00:00Z",
        local: "2026-12-09T09:00",
        scheduled_by: "Sam Ortiz",
        to: [],
        failed_at: null,
        problem: "",
      },
    };
    await open("/invoices?status=due&customer=kestrel-law&q=care&when=last-year", biller, {
      [EXPORT]: invoicePage([listedDraft, scheduled, listedSent, partly, listedOverdue, listedVoid], { limit: 500 }),
    });
    await wrapper!.get(".bc-head .bc-acts button").trigger("click");
    await flushPromises();
    expect(asked(fetchMock).at(-1)).toBe(EXPORT);
    expect(saved()!.name).toBe("invoices-2026-12-08.csv");
    expect(await saved()!.lines()).toEqual([
      HEAD,
      '"","Website care, December","Harbor & Pine Dental","2026-12-07","","USD","1038.69","1038.69","Draft"',
      '"","Website care, December","Harbor & Pine Dental","2026-12-07","","USD","1038.69","1038.69","Scheduled"',
      '"INV-2026-0001","","Kestrel Law","2026-11-30","2026-12-30","USD","620.00","620.00","Due"',
      `"INV-2026-0004","'=1+1","Kestrel Law","2026-11-30","2026-12-30","USD","620.00","120.00","Part paid"`,
      '"INV-2026-0002","Website care, October","Harbor & Pine Dental","2026-10-20","2026-11-19","USD","500.00","500.00",' +
        '"Overdue"',
      '"INV-2026-0003","Network survey","Kestrel Law","2026-12-01","2026-12-31","USD","450.00","","Void"',
      "",
    ]);
    expect(wrapper!.find(".alert").exists()).toBe(false);
  });

  it("says when the list could not be read for it, and gives nothing", async () => {
    await open("/invoices", biller, {
      "GET /admin/invoices?limit=500&offset=0": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    await wrapper!.get(".bc-head .bc-acts button").trigger("click");
    await flushPromises();
    expect(saved()).toBeNull();
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
  });
});
