// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked } from "@/__tests__/answer";
import { dana, fresh, jamie, late, nora, offered, owing, paid } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import type { Paying, TheirPayment } from "@/features/portal-payments/api";
import type { PortalQuote, PortalQuotes } from "@/features/portal-quotes/api";
import EmptyState from "@/components/EmptyState.vue";
import PortalInvoiceTable from "@/components/PortalInvoiceTable.vue";
import StepsChart from "@/components/StepsChart.vue";
import PortalHomeView from "@/features/portal-home/PortalHomeView.vue";
import { firstStart, useBusinessStore } from "@/stores/business";
import { usePortalAccountStore, type Billing, type PortalOverview } from "@/stores/portalAccount";
import { usePortalQuotesStore } from "@/stores/portalQuotes";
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

const business = {
  name: "Fjord Works",
  email: "billing@fjord.example",
  phone: "(802) 555-0142",
  version: "1.0.0",
  site: "billing.fjord.example",
  time_zone: "",
  brand: null,
  portal: firstStart,
  notice: "",
  can_pay: false,
};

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
      { path: "/subscriptions", name: "portal-subscriptions", component: Blank },
      { path: "/subscriptions/:id", name: "portal-subscription", component: Blank },
      { path: "/quotes/:number", name: "portal-quote", component: Blank },
      { path: "/payment-methods", name: "portal-methods", component: Blank },
      { path: "/account", name: "portal-account", component: Blank },
      { path: "/people", name: "portal-people", component: Blank },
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
    const nameless = { ...dana, person: { name: "", first_name: "", email: "office@harborpine.example", firm: "" } };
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
    // The payments and the quotes were asked for as the page opened, and are not asked for again; what can be paid
    // online is asked for with where they stand.
    expect(asked(fetchMock)).toEqual([
      "GET /portal/payments",
      "GET /portal/quotes",
      "GET /portal/overview",
      "GET /portal/pay",
    ]);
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

  it("says autopay of a payment autopay made, as drawn, rather than the card it charged", async () => {
    const [first, ...rest] = paying.payments;
    answer(fetchMock, {
      "GET /portal/payments": {
        ...paying,
        payments: [{ ...first!, method: "card", card: "visa", last4: "4242", by_hand: false, autopay: true }, ...rest],
      },
    });
    const w = open(owing);
    await flushPromises();
    expect(w.findAll(".card").at(-1)!.get(".list-group-item .small.text-body-secondary").text()).toBe(
      "Dec 3, 2026 · autopay",
    );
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

// Harbor & Pine Dental's subscription, as the frame was told it for the account card: Managed IT & website care, $950.00
// every month on the 1st, its next invoice on January 1.
type Sub = Billing["subscriptions"][number];
const care: Sub = {
  id: 7,
  name: "Managed IT & website care",
  status: "active",
  charge_itself: true,
  currency: "USD",
  amount: 95000,
  every_count: 1,
  every_unit: "months",
  next: { on: "2027-01-01", due_on: "2027-01-16", total: 100225 },
};
const billing = (...subscriptions: Sub[]): Billing => ({ subscriptions, today: "2026-12-06" });
const subCard = (w: ReturnType<typeof open>) => w.get('[data-test="subscription"]');

describe("the overview's Subscription", () => {
  it("shows the subscription beside Recent payments, as drawn, with Manage opening its page", async () => {
    answer(fetchMock, { "GET /portal/payments": paying });
    usePortalAccountStore().billing = billing(care, { ...care, id: 3, name: "Old plan", status: "ended", next: null });
    const w = open(owing);
    await flushPromises();
    expect(w.findAll(".card-header h2").map((h) => h.text())).toEqual([
      "Your balance over the last twelve months",
      "To pay",
      "Subscription",
      "Recent payments",
    ]);
    const card = subCard(w);
    expect(card.element.parentElement!.className).toBe("col-md-6");
    const manage = card.get(".card-header .bc-acts a");
    expect([manage.text(), manage.attributes("href")]).toEqual(["Manage", "/subscriptions/7"]);
    expect(card.get(".bc-org .bi").classes()).toContain("bi-arrow-repeat");
    expect(card.get(".fw-semibold").text()).toBe("Managed IT & website care");
    expect(card.get(".small").text()).toBe("$950.00 every month · next Jan 1, 2027");
    const badge = card.get(".bc-badge");
    expect([badge.text(), badge.attributes("data-tone")]).toEqual(["Active", "ok"]);
  });

  it("says when one starts, ends or runs again, and nothing of a next invoice one has none of", async () => {
    answer(fetchMock, { "GET /portal/payments": { ...paying, payments: [] } });
    const cases: [Sub, string, string][] = [
      [
        { ...care, status: "scheduled", next: { on: "2026-12-15", due_on: "2026-12-30", total: 100225 } },
        "$950.00 every month · first Dec 15",
        "Scheduled",
      ],
      [{ ...care, next: null, cancelled: { ends_on: "2026-12-31" } }, "$950.00 every month · ends Dec 31", "Cancelled"],
      [{ ...care, status: "paused", next: null }, "$950.00 every month", "Paused"],
      [
        { ...care, every_count: 3, next: { on: "2027-03-01", due_on: "2027-03-16", total: 100225 } },
        "$950.00 every quarter · next Mar 1, 2027",
        "Active",
      ],
    ];
    for (const [sub, line, status] of cases) {
      usePortalAccountStore().billing = billing(sub);
      const w = open(owing);
      await flushPromises();
      expect([subCard(w).get(".small").text(), subCard(w).get(".bc-badge").text()]).toEqual([line, status]);
      w.unmount();
    }
  });

  it("lists several in one card, each opening its own page, with Manage opening them all", async () => {
    answer(fetchMock, { "GET /portal/payments": paying });
    usePortalAccountStore().billing = billing(care, {
      ...care,
      id: 9,
      name: "Backups",
      amount: 5000,
      next: { on: "2026-12-15", due_on: "2026-12-30", total: 5275 },
    });
    const w = open(owing);
    await flushPromises();
    const card = subCard(w);
    expect(card.get("h2").text()).toBe("Subscriptions");
    expect(card.get(".card-header .bc-acts a").attributes("href")).toBe("/subscriptions");
    expect(
      card
        .findAll(".list-group-item")
        .map((li) => [li.get("a").text(), li.get("a").attributes("href"), li.get(".small").text()]),
    ).toEqual([
      ["Managed IT & website care", "/subscriptions/7", "$950.00 every month · next Jan 1, 2027"],
      ["Backups", "/subscriptions/9", "$50.00 every month · next Dec 15"],
    ]);
  });

  it("is left out with none but those that ended, or until the frame is told, Recent payments keeping its place", async () => {
    answer(fetchMock, { "GET /portal/payments": paying });
    for (const b of [billing({ ...care, status: "ended", next: null }), billing(), null]) {
      usePortalAccountStore().billing = b;
      const w = open(owing);
      await flushPromises();
      expect(w.find('[data-test="subscription"]').exists()).toBe(false);
      expect(w.findAll(".card-header h2").map((h) => h.text())).toContain("Recent payments");
      w.unmount();
    }
  });

  it("shows the subscription when nothing has been paid yet", async () => {
    answer(fetchMock, { "GET /portal/payments": { ...paying, payments: [] } });
    usePortalAccountStore().billing = billing(care);
    const w = open(owing);
    await flushPromises();
    expect(w.findAll(".card-header h2").map((h) => h.text())).toEqual([
      "Your balance over the last twelve months",
      "To pay",
      "Subscription",
    ]);
  });
});

// The quote the drawing has waiting for Harbor & Pine Dental: its second office, $9,138.95 once and then $390.00 a
// month, valid until December 30.
const office: PortalQuote = {
  number: "QUO-2026-0090",
  status: "pending",
  title: "Second office: network, phones and website",
  sent_on: "2026-11-30",
  valid_until: "2026-12-30",
  currency: "USD",
  total: 913_895,
  monthly_total: 39_000,
  deposit_percent: 0,
  deposit: 0,
};
const quotes = (...waiting: PortalQuote[]): PortalQuotes => ({
  waiting,
  earlier: [],
  today: "2026-12-06",
  approvers: ["Dana Whitlock"],
});
const waitingCard = (w: ReturnType<typeof open>) => w.get('[data-test="waiting"]');

describe("the overview's Waiting for you", () => {
  it("lists the quotes waiting for an answer over To pay, as drawn, each with Review opening it", async () => {
    answer(fetchMock, { "GET /portal/quotes": quotes(office) });
    const w = open(owing);
    await flushPromises();
    expect(w.findAll(".card-header h2").map((h) => h.text())).toEqual([
      "Your balance over the last twelve months",
      "Waiting for you 1",
      "To pay",
    ]);
    expect(waitingCard(w).get(".fw-semibold").text()).toBe("Second office: network, phones and website");
    expect(waitingCard(w).get(".small").text()).toBe(
      "QUO-2026-0090 · $9,138.95 once, then $390.00 a month · valid until Dec 30",
    );
    const review = waitingCard(w).get("a");
    expect(review.text()).toBe("Review QUO-2026-0090");
    expect(review.attributes("href")).toBe("/quotes/QUO-2026-0090");
    // The side nav's count is the one the page was just given.
    expect(usePortalQuotesStore().count).toBe(1);
  });

  it("says a quote with nothing monthly once, and parts several with a rule", async () => {
    const site = { ...office, number: "QUO-2026-0091", title: "", total: 120_000, monthly_total: 0 };
    answer(fetchMock, { "GET /portal/quotes": quotes(office, site) });
    const w = open(owing);
    await flushPromises();
    expect(waitingCard(w).get("h2").text()).toBe("Waiting for you 2");
    const second = waitingCard(w).findAll(".d-flex")[1]!;
    expect(second.classes()).toContain("border-top");
    // A quote with no title is named by its number, as Quotes names it.
    expect(second.get(".fw-semibold").text()).toBe("QUO-2026-0091");
    expect(second.get(".small").text()).toBe("QUO-2026-0091 · $1,200.00 once · valid until Dec 30");
  });

  it("is shown over the welcome of a customer who has not been sent an invoice yet", async () => {
    answer(fetchMock, { "GET /portal/quotes": quotes(office) });
    const w = open(fresh);
    await flushPromises();
    expect(w.findAll(".card-header h2").map((h) => h.text())).toEqual(["Waiting for you 1", "Invoices"]);
    expect(w.text()).toContain("Second office: network, phones and website");
  });

  it("is left out while no quote waits, or when they cannot be read", async () => {
    answer(fetchMock, { "GET /portal/quotes": quotes() });
    let w = open(owing);
    await flushPromises();
    expect(w.find('[data-test="waiting"]').exists()).toBe(false);
    expect(usePortalQuotesStore().count).toBe(0);

    answer(fetchMock, { "GET /portal/quotes": () => json({ error: "internal error", code: "internal_error" }, 500) });
    w = open(owing);
    await flushPromises();
    expect(w.find('[data-test="waiting"]').exists()).toBe(false);
    expect(w.find('[role="alert"]').exists()).toBe(false);
  });
});

// Maple Street Yoga, new: Website care, $79.00 a month from January 1, with the $600.00 setup from QUO-2026-0091,
// which Hannah Lee approved on December 3.
const maple: Sub = {
  ...care,
  id: 8,
  name: "Website care",
  status: "scheduled",
  amount: 7900,
  next: {
    on: "2027-01-01",
    due_on: "2027-01-01",
    total: 67900,
    lines: [
      { amount: 7900, once: false },
      { amount: 60000, once: true },
    ],
  },
  quote: {
    number: "QUO-2026-0091",
    title: "Website care and setup",
    approved_by: "Hannah Lee",
    approved_on: "2026-12-03",
  },
};
const glance = (status: string, methods: { id: number }[] = []) => ({
  status,
  methods,
  method: null,
  charge_on: "issued",
  card_fee: { percent: 3, fixed: 0 },
  paypal_fee: { percent: 0, fixed: 0 },
});
const details = (address_line1: string) => ({ name: "Maple Street Yoga", address_line1, city: "Burlington" });
// people are Maple Street Yoga's people as People lists them: Hannah Lee, its account owner, and whoever else.
const person = (id: number, name: string) => ({
  id,
  name,
  email: `${name.split(" ")[0]!.toLowerCase()}@maple.example`,
});
const people = (...others: string[]) => ({
  items: [person(1, "Hannah Lee"), ...others.map((name, i) => person(i + 2, name))],
});
const firstCard = (w: ReturnType<typeof open>) => w.get('[data-test="first-invoice"]');
// steps are each step's title, what it says, and its way to it, or Done.
const steps = (w: ReturnType<typeof open>): string[][] =>
  firstCard(w)
    .findAll(".list-group-item")
    .map((li) => {
      const go = li.find("a");
      return [
        li.get(".fw-semibold").text(),
        li.get(".small").text(),
        go.exists() ? `${go.text()} ${go.attributes("href")}` : li.get("span.text-success").text(),
      ];
    });

describe("a new customer's first invoice", () => {
  it("says when it comes and what it bills, with the setup from the quote, and the steps that make it easy", async () => {
    answer(fetchMock, {
      "GET /portal/payments": { ...paying, payments: [] },
      "GET /portal/quotes": quotes(),
      "GET /portal/account": details("12 Maple Street"),
      "GET /portal/people": people(),
    });
    const account = usePortalAccountStore();
    account.billing = billing(maple);
    account.autopay = glance("off");
    const w = open(fresh);
    await flushPromises();
    const card = firstCard(w);
    expect(card.get("h2").text()).toBe("Your first invoice comes on January 1, 2027");
    expect(card.get("p.text-body-secondary").text()).toBe(
      "Website care, $79.00 a month, and the $600.00 setup from the quote you approved on Dec 3. Four things make it easy:",
    );
    const bar = card.get('[role="progressbar"]');
    expect([bar.attributes("aria-label"), bar.attributes("aria-valuenow")]).toEqual(["Getting set up", "25"]);
    expect(card.get("p.small").text()).toBe("1 of 4 done");
    expect(steps(w)).toEqual([
      [
        "Add a payment method",
        "A card or bank account, kept by Stripe. Nothing is charged now.",
        "Add /payment-methods?add=card",
      ],
      [
        "Pay your subscription automatically",
        "Website care, $79.00 a month from January 1, 2027.",
        "Turn on /subscriptions/8?autopay=on",
      ],
      ["Check your company details", "The name and address on your invoices.", "Done"],
      ["Add people", "Anyone else who should get invoices, or approve quotes.", "Add /people"],
    ]);
    expect(firstCard(w).get('[data-test="step-people"] i').classes()).toEqual([
      "bi",
      "flex-none",
      "bi-people",
      "text-body-secondary",
    ]);
    expect(w.findAll(".card-header h2").map((h) => h.text())).toEqual(["Invoices", "Quotes"]);
    const quotesCard = w.get('[data-test="quotes"]');
    expect(quotesCard.element.parentElement!.className).toBe("col-lg-6");
    const named = quotesCard.get("a");
    expect([named.text(), named.attributes("href")]).toEqual(["Website care and setup", "/quotes/QUO-2026-0091"]);
    expect(quotesCard.get(".small").text()).toBe("QUO-2026-0091 · approved Dec 3 by Hannah Lee");
  });

  it("leaves out the steps whose pages Settings has turned off", async () => {
    answer(fetchMock, {
      "GET /portal/payments": { ...paying, payments: [] },
      "GET /portal/quotes": quotes(),
      "GET /portal/account": details("12 Maple Street"),
      "GET /portal/people": people("Sam Patel"),
    });
    const account = usePortalAccountStore();
    account.autopay = glance("off", []);
    account.billing = billing({ ...maple, quote: null });
    const w = open(fresh);
    useBusinessStore().facts = { ...business, portal: { ...firstStart, save_methods: false, autopay: false } };
    await flushPromises();
    expect(firstCard(w).get("p.text-body-secondary").text()).toBe(
      "Website care, $79.00 a month, and the $600.00 setup from your quote. Two things make it easy:",
    );
    expect(firstCard(w).get("p.small").text()).toBe("2 of 2 done");
    useBusinessStore().facts = {
      ...business,
      portal: { ...firstStart, save_methods: false, autopay: false, company_details: false, people: false },
      notice: "",
    };
    await flushPromises();
    expect(firstCard(w).get("p.text-body-secondary").text()).toBe(
      "Website care, $79.00 a month, and the $600.00 setup from your quote.",
    );
    expect(firstCard(w).find(".progress").exists()).toBe(false);
    expect(firstCard(w).find(".list-group").exists()).toBe(false);
  });

  it("marks each step done as it is, and says what it bills without a setup, or the quote's day", async () => {
    answer(fetchMock, {
      "GET /portal/payments": { ...paying, payments: [] },
      "GET /portal/quotes": quotes(),
      "GET /portal/account": details("12 Maple Street"),
      "GET /portal/people": people("Sam Patel"),
    });
    const account = usePortalAccountStore();
    account.autopay = glance("on", [{ id: 4 }]);
    const cases: [Sub, string][] = [
      [
        { ...maple, next: { ...maple.next!, lines: [{ amount: 7900, once: false }] }, quote: null },
        "Website care, $79.00 a month.",
      ],
      [{ ...maple, quote: null }, "Website care, $79.00 a month, and the $600.00 setup from your quote."],
    ];
    for (const [sub, said] of cases) {
      account.billing = billing(sub);
      const w = open(fresh);
      await flushPromises();
      expect(firstCard(w).get("p.text-body-secondary").text()).toBe(`${said} Four things make it easy:`);
      expect(firstCard(w).get("p.small").text()).toBe("4 of 4 done");
      expect(steps(w).map((s) => s[2])).toEqual(["Done", "Done", "Done", "Done"]);
      expect(w.find('[data-test="quotes"]').exists()).toBe(false);
      const invoices = w.findAll(".card-header h2").find((h) => h.text() === "Invoices")!;
      expect(invoices.element.closest(".card")!.parentElement!.className).toBe("col-12");
      w.unmount();
    }
  });

  it("names a PayPal account among the methods while one can be saved", async () => {
    answer(fetchMock, {
      "GET /portal/payments": { ...paying, payments: [] },
      "GET /portal/quotes": quotes(),
      "GET /portal/account": details("12 Maple Street"),
    });
    const account = usePortalAccountStore();
    account.billing = billing(maple);
    for (const [kinds, said] of [
      [
        ["card", "bank_account", "paypal"],
        "A card or bank account, kept by Stripe, or a PayPal account. Nothing is charged now.",
      ],
      [["card", "bank_account"], "A card or bank account, kept by Stripe. Nothing is charged now."],
    ] as const) {
      account.autopay = { ...glance("off"), kinds: [...kinds] };
      const w = open(fresh);
      await flushPromises();
      expect(steps(w)[0]).toEqual(["Add a payment method", said, "Add /payment-methods?add=card"]);
      w.unmount();
    }
  });

  it("leaves the company details to check without an address, or when they cannot be read", async () => {
    const account = usePortalAccountStore();
    account.billing = billing({ ...maple, charge_itself: false });
    account.autopay = glance("on");
    for (const read of [details(""), () => json({ error: { code: "internal", message: "No." } }, 500)]) {
      answer(fetchMock, {
        "GET /portal/payments": { ...paying, payments: [] },
        "GET /portal/quotes": quotes(),
        "GET /portal/account": read,
        "GET /portal/people": people("Sam Patel"),
      });
      const w = open(fresh);
      await flushPromises();
      expect(steps(w).map((s) => s[2])).toEqual([
        "Add /payment-methods?add=card",
        "Turn on /subscriptions/8?autopay=on",
        "Check /account",
        "Done",
      ]);
      w.unmount();
    }
  });

  it("leaves people to add while the owner is the only one, or when they cannot be read", async () => {
    const account = usePortalAccountStore();
    account.billing = billing(maple);
    account.autopay = glance("off");
    for (const read of [people(), () => json({ error: { code: "internal", message: "No." } }, 500)]) {
      answer(fetchMock, {
        "GET /portal/payments": { ...paying, payments: [] },
        "GET /portal/quotes": quotes(),
        "GET /portal/account": details("12 Maple Street"),
        "GET /portal/people": read,
      });
      const w = open(fresh);
      await flushPromises();
      expect(steps(w)[3]).toEqual([
        "Add people",
        "Anyone else who should get invoices, or approve quotes.",
        "Add /people",
      ]);
      w.unmount();
    }
  });

  it("is left out once an invoice was sent, and for a customer with nothing coming", async () => {
    answer(fetchMock, { "GET /portal/payments": { ...paying, payments: [] }, "GET /portal/quotes": quotes() });
    const account = usePortalAccountStore();
    account.autopay = glance("off");
    for (const [overview, b] of [
      [owing, billing(maple)],
      [fresh, billing({ ...maple, next: null })],
      [fresh, billing({ ...maple, cancelled: { ends_on: "2026-12-31" } })],
      [fresh, null],
    ] as const) {
      account.billing = b;
      const w = open(overview);
      await flushPromises();
      expect(w.find('[data-test="first-invoice"]').exists()).toBe(false);
      w.unmount();
    }
    expect(asked(fetchMock)).not.toContain("GET /portal/account");
    expect(asked(fetchMock)).not.toContain("GET /portal/people");
  });

  it("is an account owner's, whose steps those are", async () => {
    answer(fetchMock, { "GET /portal/quotes": quotes() });
    const account = usePortalAccountStore();
    account.billing = billing(maple);
    account.autopay = glance("off");
    const w = open(fresh, nora);
    await flushPromises();
    expect(w.find('[data-test="first-invoice"]').exists()).toBe(false);
    expect(asked(fetchMock)).not.toContain("GET /portal/account");
    expect(asked(fetchMock)).not.toContain("GET /portal/people");
  });
});

describe("the overview for each role", () => {
  it("asks only for what the person's role sees: quotes for one who approves them, and no payments", async () => {
    answer(fetchMock, { "GET /portal/quotes": quotes(office) });
    const w = open(owing, nora);
    await flushPromises();
    expect(asked(fetchMock)).toEqual(["GET /portal/quotes"]);
    expect(w.find('[data-test="waiting"]').exists()).toBe(true);
    expect(w.text()).not.toContain("Recent payments");
  });
});

describe("the overview of a person who pays the invoices", () => {
  it("says for whom they pay, that one sign-in pays for several, and what is to pay with Pay all, as drawn", async () => {
    answer(fetchMock, { "GET /portal/payments": paying });
    const account = usePortalAccountStore();
    account.offer = offered;
    account.billing = billing(care);
    const w = open(owing, jamie);
    await flushPromises();
    expect(w.get("h1").text()).toBe("Hello, Jamie");
    expect(w.text()).toContain("Paying for Harbor & Pine Dental · Cole Bookkeeping");
    const line = w.get('[data-test="one-sign-in"]');
    expect(line.classes()).toEqual(["small", "text-body-secondary", "d-flex", "gap-2", "mb-4"]);
    expect(line.find(".bi-people").exists()).toBe(true);
    expect(line.text()).toBe(
      "You pay for 3 customers of Fjord Works with this one sign-in, and each sees only its own account. " +
        "Switch between them from the account card.",
    );
    // No balance chart and no Subscription card, as drawn; the payments under what is to pay, the page's width.
    expect(w.findComponent(StepsChart).exists()).toBe(false);
    expect(w.findAll(".card-header h2").map((h) => h.text())).toEqual(["To pay", "Recent payments"]);
    const pay = w.findAll(".card").at(0)!.get(".bc-acts a");
    expect([pay.text(), pay.attributes("href"), pay.classes()]).toEqual([
      "Pay all, $4,294.80",
      "/pay",
      ["btn", "btn-sm", "btn-primary"],
    ]);
    expect(w.findComponent(PortalInvoiceTable).props("invoices")).toEqual(owing.open);
    expect(w.get('[data-test="recent-payments"]').classes()).toEqual(["col-12"]);
    // Quotes are not theirs, so none are asked for.
    expect(asked(fetchMock)).toEqual(["GET /portal/payments"]);
  });

  it("says whom to write to under To pay while paying is turned off, with nothing to pay online", async () => {
    answer(fetchMock, { "GET /portal/payments": paying });
    usePortalAccountStore().offer = null;
    const w = open(owing, jamie);
    useBusinessStore().facts = { ...business, portal: { ...firstStart, pay: false } };
    await flushPromises();
    const pay = w.findAll(".card").at(0)!;
    expect(pay.get(".bc-acts a").text()).toBe("All invoices");
    expect(pay.get('[data-test="turned-off"]').text()).toBe(
      "To pay, write to billing@fjord.example: Fjord Works takes payment for you.",
    );
  });

  it("leaves the firm out without one, and the line about several customers with one, or while staff view", () => {
    const one = { ...jamie, person: { ...jamie.person, firm: "" }, accounts: 1 };
    let w = open(owing, one);
    expect(w.text()).toContain("Paying for Harbor & Pine Dental");
    expect(w.text()).not.toContain("·");
    expect(w.find('[data-test="one-sign-in"]').exists()).toBe(false);
    w = open(owing, { ...jamie, viewing: { back: "/admin/customers/harbor-pine-dental", ends_at: "" } });
    expect(w.find('[data-test="one-sign-in"]').exists()).toBe(false);
  });

  it("says the line without the business's name before setup gives it one", () => {
    usePortalSessionStore().me = jamie;
    const w = mount(PortalHomeView, {
      global: {
        plugins: [createRouter({ history: createMemoryHistory(), routes: [{ path: "/:p(.*)", component: Blank }] })],
      },
    });
    expect(w.get('[data-test="one-sign-in"]').text()).toBe(
      "You pay for 3 customers with this one sign-in, and each sees only its own account. " +
        "Switch between them from the account card.",
    );
  });

  it("offers All invoices while nothing can be paid online", () => {
    const w = open(owing, jamie);
    const all = w.findAll(".card").at(0)!.get(".bc-acts a");
    expect([all.text(), all.attributes("href")]).toEqual(["All invoices", "/invoices"]);
  });

  it("welcomes them to a customer not yet invoiced without the owner's steps, or the quotes that are not theirs", async () => {
    const account = usePortalAccountStore();
    account.billing = billing(maple);
    account.autopay = glance("off");
    const w = open(fresh, jamie);
    await flushPromises();
    expect(w.get("h1").text()).toBe("Welcome, Jamie");
    expect(w.text()).toContain("Paying for Harbor & Pine Dental · Cole Bookkeeping");
    expect(w.findComponent(EmptyState).exists()).toBe(true);
    expect(w.find('[data-test="first-invoice"]').exists()).toBe(false);
    expect(w.find('[data-test="quotes"]').exists()).toBe(false);
    expect(asked(fetchMock)).toEqual(["GET /portal/payments"]);
  });
});
