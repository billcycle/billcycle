// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked } from "@/__tests__/answer";
import { dana, fresh, late, offered, owing, paid } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import type { Paying, TheirPayment } from "@/features/portal-payments/api";
import EmptyState from "@/components/EmptyState.vue";
import PortalInvoiceTable from "@/components/PortalInvoiceTable.vue";
import StepsChart from "@/components/StepsChart.vue";
import PortalHomeView from "@/features/portal-home/PortalHomeView.vue";
import { useBusinessStore } from "@/stores/business";
import { usePortalAccountStore, type PortalOverview } from "@/stores/portalAccount";
import { usePortalSessionStore, type PortalSession } from "@/stores/portalSession";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.setSystemTime(new Date(2026, 11, 6, 9, 2));
});
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const business = { name: "Fjord Works", email: "billing@fjord.example", phone: "(802) 555-0142", version: "1.0.0" };

const Blank = { template: "<p>page</p>" };

// open shows the overview to who is signed in, where their customer stands as the frame was told.
function open(overview: PortalOverview | null, me: PortalSession = dana) {
  usePortalSessionStore().me = me;
  usePortalAccountStore().overview = overview;
  useBusinessStore().facts = business;
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", name: "portal-home", component: PortalHomeView },
      { path: "/invoices", name: "portal-invoices", component: Blank },
      { path: "/invoices/:number", name: "portal-invoice", component: Blank },
      { path: "/payments", name: "portal-payments", component: Blank },
      { path: "/pay", name: "portal-pay", component: Blank },
    ],
  });
  return mount(PortalHomeView, { global: { plugins: [router] } });
}

// rows are the table's cells, each part of a cell (the due day, and how far off it is, on the line under it) apart.
const rows = (w: ReturnType<typeof open>): string[][] =>
  w.findAll("tbody tr").map((tr) =>
    tr.findAll("td").map((td) => {
      const parts = td.findAll("span");
      return parts.length > 0 ? parts.map((p) => p.text()).join(" / ") : td.text();
    }),
  );

describe("the customer's overview", () => {
  it("greets the contact, draws the year, and lists what is to pay, the soonest due first", () => {
    const w = open(owing);
    expect(w.get("h1").text()).toBe("Hello, Dana");
    expect(w.get(".bc-sub").text()).toBe("Harbor & Pine Dental");
    expect(w.findAll(".card-header h2").map((h) => h.text())).toEqual([
      "Your balance over the last twelve months",
      "To pay",
    ]);
    const chart = w.getComponent(StepsChart);
    expect(chart.props()).toMatchObject({ history: owing.history, currency: "USD", bare: false });
    expect(w.text()).toContain("Up when an invoice is sent, down when it is paid. The next is due December 18, 2026.");
    expect(w.findAll("thead th").map((th) => th.text())).toEqual(["Invoice", "For", "Due", "Amount"]);
    expect(rows(w)).toEqual([
      ["INV-2026-0406", "Workstation replacements", "Dec 18 / in 12 days", "$2,337.30"],
      ["INV-2026-0435", "Patient portal integration, November", "Jan 2, 2027 / in 4 weeks", "$1,957.50"],
    ]);
    // What it is for is left out on a phone.
    expect(w.findAll("tbody tr td")[1]!.classes()).toEqual(["d-none", "d-md-table-cell"]);
    expect(w.find(".text-danger").exists()).toBe(false);
    // The table is the invoices page's, and every invoice is one click away.
    expect(w.getComponent(PortalInvoiceTable).props()).toMatchObject({ invoices: owing.open, today: owing.today });
    const all = w.get(".card-header .bc-acts a");
    expect(all.text()).toBe("All invoices");
    expect(all.attributes("href")).toBe("/invoices");
  });

  it("says since when invoices are late, and marks how long ago each was due", () => {
    const w = open(late);
    expect(w.text()).toContain("Up when an invoice is sent, down when it is paid. Overdue since November 14, 2026.");
    expect(rows(w).map((r) => r[2])).toEqual(["Nov 14 / 3 weeks ago", "Nov 20 / 2 weeks ago"]);
    expect(w.findAll(".bc-cell-sub.text-danger")).toHaveLength(2);
  });

  it("says since when invoices are late before when the next is due", () => {
    const w = open({ ...late, next_due: "2026-12-31" });
    expect(w.text()).toContain("Up when an invoice is sent, down when it is paid. Overdue since November 14, 2026.");
    expect(w.text()).not.toContain("The next is due");
  });

  it("thanks a customer who owes nothing", () => {
    const w = open(paid);
    expect(w.text()).toContain("Up when an invoice is sent, down when it is paid. All paid up: thank you.");
    expect(w.find("table").exists()).toBe(false);
    expect(w.text()).toContain("No invoices to pay.");
  });

  it("welcomes a customer who has not been sent an invoice, and says their invoices will show here", () => {
    const w = open(fresh);
    expect(w.get("h1").text()).toBe("Welcome, Dana");
    expect(w.get(".bc-sub").text()).toBe("Harbor & Pine Dental · Fjord Works bills you here");
    expect(w.findComponent(StepsChart).exists()).toBe(false);
    expect(w.get(".card-header h2").text()).toBe("Invoices");
    const empty = w.getComponent(EmptyState);
    expect(empty.props()).toMatchObject({ title: "No invoices yet", level: 3 });
    expect(empty.text()).toContain("They show here as Fjord Works sends them, and arrive by email too.");
  });

  it("welcomes them without the business's name before setup gives it one", () => {
    usePortalSessionStore().me = dana;
    usePortalAccountStore().overview = fresh;
    useBusinessStore().facts = { ...business, name: "" };
    const w = mount(PortalHomeView);
    expect(w.get(".bc-sub").text()).toBe("Harbor & Pine Dental");
    expect(w.text()).toContain("They show here as they are sent, and arrive by email too.");
  });

  it("greets a contact with no name named", () => {
    const nameless = { ...dana, person: { name: "", first_name: "", email: "office@harborpine.example" } };
    expect(open(owing, nameless).get("h1").text()).toBe("Hello");
    expect(open(fresh, nameless).get("h1").text()).toBe("Welcome");
  });

  it("greets them while where they stand is still being asked, and shows nothing of it yet", () => {
    const w = open(null);
    expect(w.get("h1").text()).toBe("Hello, Dana");
    expect(w.find(".card").exists()).toBe(false);
    expect(w.find('[role="alert"]').exists()).toBe(false);
  });

  it("says why it cannot show where they stand, and asks again", async () => {
    const w = open(null);
    usePortalAccountStore().problem = "Something went wrong.";
    await flushPromises();
    expect(w.get('[role="alert"]').text()).toContain("Something went wrong.");
    answer(fetchMock, { "GET /portal/overview": owing });
    await w.get('[role="alert"] button').trigger("click");
    await flushPromises();
    // The payments were asked for as the page opened, and are not asked for again; what can be paid online is asked
    // for with where they stand.
    expect(asked(fetchMock)).toEqual(["GET /portal/payments", "GET /portal/overview", "GET /portal/pay"]);
    expect(w.find('[role="alert"]').exists()).toBe(false);
    expect(w.get("tbody tr td").text()).toBe("INV-2026-0406");
  });

  it("offers Pay beside each invoice to pay that can be paid online", () => {
    usePortalAccountStore().offer = offered;
    const w = open(owing);
    expect(w.findAll("tbody .btn").map((a) => [a.text(), a.attributes("href")])).toEqual([
      ["Pay INV-2026-0406", "/pay?invoice=INV-2026-0406"],
      ["Pay INV-2026-0435", "/pay?invoice=INV-2026-0435"],
    ]);
  });

  it("keeps showing what it was told when asking again fails", async () => {
    answer(fetchMock, {
      "GET /portal/overview": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    const w = open(owing);
    await usePortalAccountStore().load();
    await flushPromises();
    expect(w.find('[role="alert"]').exists()).toBe(false);
    expect(rows(w)).toHaveLength(2);
  });
});

// What Harbor & Pine Dental paid, the newest first: four payments, so that the card shows the last three.
const paidBy = (number: string, received_on: string, method: string, reference: string, fee = 0): TheirPayment => ({
  number,
  receipt: number.replace(/^PAY/, "RCT"),
  received_on,
  method,
  reference,
  card: "",
  last4: "",
  amount: 95000,
  fee,
  currency: "USD",
  by_hand: fee === 0,
  autopay: false,
  invoices: ["INV-2026-0407"],
});
const paying: Paying = {
  paid_this_year: [{ currency: "USD", amount: 382850 }],
  this_year: 4,
  autopay_this_year: 0,
  fees_this_year: [{ currency: "USD", amount: 2850 }],
  payments: [
    paidBy("PAY-2026-0412", "2026-12-03", "check", "2901"),
    paidBy("PAY-2026-0398", "2026-11-14", "transfer", ""),
    { ...paidBy("PAY-2026-0357", "2026-11-01", "card", "", 2850), card: "visa", last4: "4242" },
    paidBy("PAY-2026-0316", "2026-10-01", "cash", ""),
  ],
  credit: null,
};

describe("the overview's Recent payments", () => {
  it("lists the last three payments, each with what was paid in all, the day and how, and its receipt", async () => {
    answer(fetchMock, { "GET /portal/payments": paying });
    const w = open(owing);
    await flushPromises();
    expect(w.findAll(".card-header h2").map((h) => h.text())).toEqual([
      "Your balance over the last twelve months",
      "To pay",
      "Recent payments",
    ]);
    const card = w.findAll(".card").at(-1)!;
    expect(card.element.parentElement!.className).toBe("col-md-6");
    const all = card.get(".card-header .bc-acts a");
    expect(all.text()).toBe("All payments");
    expect(all.attributes("href")).toBe("/payments");
    expect(
      card
        .findAll(".list-group-item")
        .map((li) => [
          li.find(".bc-brand .bi").exists() ? li.get(".bc-brand .bi").classes().at(-1) : li.get(".bc-brand").text(),
          li.get(".fw-semibold").text(),
          li.get(".small.text-body-secondary").text(),
          li.get("a").text(),
          li.get("a").attributes("href"),
        ]),
    ).toEqual([
      [
        "bi-envelope-paper",
        "$950.00",
        "Dec 3, 2026 · Check 2901",
        "Receipt RCT-2026-0412",
        "/api/v1/portal/payments/PAY-2026-0412/receipt?download=1",
      ],
      [
        "bi-arrow-left-right",
        "$950.00",
        "Nov 14, 2026 · Bank transfer",
        "Receipt RCT-2026-0398",
        "/api/v1/portal/payments/PAY-2026-0398/receipt?download=1",
      ],
      [
        // Paid online, it is marked and named by its card.
        "VISA",
        "$978.50",
        "Nov 1, 2026 · Visa ••4242",
        "Receipt RCT-2026-0357",
        "/api/v1/portal/payments/PAY-2026-0357/receipt?download=1",
      ],
    ]);
  });

  it("is left out while nothing has been paid", async () => {
    answer(fetchMock, { "GET /portal/payments": { ...paying, payments: [] } });
    const w = open(owing);
    await flushPromises();
    expect(w.findAll(".card-header h2").map((h) => h.text())).not.toContain("Recent payments");
  });

  it("is left out when the payments cannot be read, the overview still saying what is owed", async () => {
    answer(fetchMock, {
      "GET /portal/payments": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    const w = open(owing);
    await flushPromises();
    expect(w.findAll(".card-header h2").map((h) => h.text())).toEqual([
      "Your balance over the last twelve months",
      "To pay",
    ]);
    expect(w.find('[role="alert"]').exists()).toBe(false);
  });
});
