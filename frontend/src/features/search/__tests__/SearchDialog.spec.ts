// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import { app } from "@/content/app";
import {
  bankKept,
  charged,
  declinedTry,
  palKept,
  paymentPage,
  retryingAutopay,
} from "@/features/payments/__tests__/payments";
import type {
  CustomerHit,
  Found,
  InvoiceHit,
  Opened,
  PaymentHit,
  QuoteHit,
  SubscriptionHit,
  TryHit,
} from "@/features/search/api";
import SearchDialog from "@/features/search/SearchDialog.vue";
import { subscriptionList } from "@/features/subscriptions/__tests__/subscriptions";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";
import { leaveFor } from "@/utils/leave";

vi.mock("@/utils/leave", () => ({ leaveFor: vi.fn() }));

// The box is drawn over the page, as it is in the browser, where Bootstrap opens and closes it; it has no fade, so it
// opens and closes at once. Time is the test's, so that a search goes when the test says typing has stopped.
const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.useFakeTimers({ now: new Date(2026, 11, 9, 12) });
  vi.stubGlobal("fetch", fetchMock);
  localStorage.clear();
  vi.mocked(leaveFor).mockClear();
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
  document.body.innerHTML = "";
});

// Who searches: a member of Billing, who writes invoices, adds customers and views the portal; and a Viewer.
const biller: Staff = {
  ...sam,
  role: "billing",
  permissions: ["customers.read", "customers.edit", "customers.view_as", "documents.write"],
};
const viewer: Staff = { ...sam, role: "viewer", permissions: ["customers.read", "records.read"] };
// A member of Billing who records payments too.
const recorder: Staff = { ...biller, permissions: [...biller.permissions, "payments.record"] };
// A member of Billing who charges saved cards and asks customers for new ones, and one who only asks.
const charger: Staff = { ...biller, permissions: [...biller.permissions, "payments.charge", "autopay.turn_on"] };
const asker: Staff = { ...biller, permissions: [...biller.permissions, "autopay.turn_on"] };

const harbor: CustomerHit = {
  slug: "harbor-pine-dental",
  name: "Harbor & Pine Dental",
  contact: "Dana Whitfield",
  email: "billing@harborpine.example",
  archived: false,
  owed: [{ currency: "USD", total: 284500 }],
};
const harborview: CustomerHit = {
  slug: "harborview-vets",
  name: "Harborview Vets",
  contact: "",
  email: "desk@harborview.example",
  archived: false,
  owed: [],
};
const kestrel: CustomerHit = {
  slug: "kestrel-law",
  name: "Kestrel Law",
  contact: "Ines Duarte",
  email: "accounts@kestrel.example",
  archived: true,
  owed: [
    { currency: "CAD", total: 90000 },
    { currency: "USD", total: 45000 },
  ],
};
const ref = { slug: harbor.slug, name: harbor.name };
// An invoice owes all of itself unless a test says otherwise, and any but one owing owes nothing.
const invoice = (more: Partial<InvoiceHit>): InvoiceHit => {
  const inv: InvoiceHit = {
    id: 34,
    number: "INV-2026-0434",
    status: "due",
    scheduled: false,
    title: "Website retainer",
    customer: ref,
    currency: "USD",
    total: 125000,
    balance: 0,
    due_on: "2026-12-23",
    paid_on: "",
    autopay: "",
    next_try: "",
    ...more,
  };
  return { ...inv, balance: more.balance ?? (inv.status === "due" || inv.status === "overdue" ? inv.total : 0) };
};
const due = invoice({});
const overdue = invoice({ id: 31, number: "INV-2026-0431", status: "overdue", title: "", due_on: "2026-11-30" });
const draft = invoice({ id: 40, number: "", status: "draft", title: "Hosting", total: 6050 });
const scheduled = invoice({ id: 41, number: "", status: "draft", scheduled: true, title: "" });
const voided = invoice({ id: 29, number: "INV-2026-0429", status: "void", title: "Logo" });
const check: PaymentHit = {
  number: "PAY-2026-0414",
  status: "succeeded",
  customer: ref,
  currency: "USD",
  amount: 115625,
  method: "check",
  reference: "3134",
  card: "",
  bank: "",
  last4: "",
  received_on: "2026-12-06",
  invoices: ["INV-2026-0406"],
  provider_payment: "",
  provider_charge: "",
};
const transfer: PaymentHit = {
  ...check,
  number: "PAY-2026-0398",
  customer: { slug: kestrel.slug, name: kestrel.name },
  currency: "CAD",
  amount: 30000,
  method: "transfer",
  reference: "From Newport Bank",
  received_on: "2026-11-20",
  invoices: ["INV-2026-0371", "INV-2026-0380"],
};
const wise: PaymentHit = {
  ...check,
  number: "PAY-2026-0377",
  method: "other",
  reference: "Wise",
  amount: 4500,
  invoices: [],
};
// Paid with PayPal, which names it by its order and its capture.
const paypal: PaymentHit = {
  ...check,
  number: "PAY-2026-0413",
  method: "paypal",
  reference: "",
  amount: 26910,
  received_on: "2026-12-03",
  invoices: ["INV-2026-0419"],
  provider_payment: "5O190127TN364715T",
  provider_charge: "7KX40912TB3385519",
};

// Harbor & Pine's website care, monthly; Harborview's store hosting, which they cancelled, ending Dec 31; and Harbor &
// Pine's domain, yearly, ended.
const care: SubscriptionHit = {
  id: 3,
  name: "Website care",
  status: "active",
  cancelled: null,
  customer: ref,
  currency: "USD",
  amount: 95000,
  every_count: 1,
  every_unit: "months",
  on_day: 1,
  next_run_on: "2027-01-01",
};
const hosting: SubscriptionHit = {
  ...care,
  id: 4,
  name: "Online store hosting",
  cancelled: { ends_on: "2026-12-31" },
  customer: { slug: harborview.slug, name: harborview.name },
  amount: 12500,
  next_run_on: null,
};
const domain: SubscriptionHit = {
  ...care,
  id: 5,
  name: "Harbor domain",
  status: "ended",
  amount: 4500,
  every_unit: "years",
  on_day: 15,
  next_run_on: null,
};

// Harbor & Pine Dental's quote for their second office, waiting on them; Northwind Cycles' draft; and Maple Street
// Yoga's, approved, which bills nothing monthly.
const office: QuoteHit = {
  number: "QUO-2026-0090",
  status: "pending",
  title: "Second office: network, phones and website",
  customer: { slug: "harbor-pine-dental", name: "Harbor & Pine Dental" },
  currency: "USD",
  total: 913_895,
  monthly_total: 39_000,
};
const store: QuoteHit = {
  ...office,
  number: "QUO-2026-0093",
  status: "draft",
  title: "Online store, wholesale portal",
  customer: { slug: "northwind-cycles", name: "Northwind Cycles" },
  total: 405_000,
  monthly_total: 15_000,
};
const setup: QuoteHit = {
  ...office,
  number: "QUO-2026-0091",
  status: "approved",
  title: "",
  customer: { slug: "maple-street-yoga", name: "Maple Street Yoga" },
  total: 60_000,
  monthly_total: 0,
};

const found = (more: Partial<Found> = {}): Found => ({
  customers: { total: 0, items: [] },
  invoices: { total: 0, items: [], of: null },
  quotes: { total: 0, items: [] },
  payments: { total: 0, items: [] },
  subscriptions: { total: 0, items: [] },
  tries: { total: 0, items: [] },
  suggestion: null,
  ...more,
});
// retrying is the invoice autopay was declined at twice, which it tries again on December 9; and its two tries, the
// latest first: Visa ••5100 on December 5, and a bank account on December 2, whose bank said nothing.
const retrying = invoice({ autopay: "retrying", next_try: "2026-12-09" });
const secondTry: TryHit = {
  invoice: "INV-2026-0434",
  attempt: 2,
  customer: ref,
  at: "2026-12-05T12:01:00Z",
  currency: "USD",
  amount: 128750,
  method: "card",
  card: "visa",
  bank: "",
  last4: "5100",
  code: "insufficient_funds",
  reason: "Your card has insufficient funds.",
};
const firstTry: TryHit = {
  ...secondTry,
  attempt: 1,
  at: "2026-12-02T12:01:00Z",
  amount: 125000,
  method: "bank_account",
  card: "",
  bank: "Ledyard Bank",
  last4: "3307",
  code: "",
  reason: "",
};
const noneOverdue = { count: 0, totals: [], remind_after: [] };
// Payments' list as the box asks it for what is clearing, with nothing clearing.
const noneClearing = paymentPage([]);

const Page = { template: "<p>page</p>" };
const routes = [
  "/",
  "/customers",
  "/customers/new",
  "/customers/:slug",
  "/customers/:slug/invoices",
  "/invoices",
  "/invoices/new",
  "/invoices/drafts/:id",
  "/invoices/:number",
  "/payments",
  "/payments/new",
  "/payments/:number",
  "/payments/tries/:invoice/:attempt",
  "/quotes",
  "/quotes/new",
  "/quotes/:number",
  "/quotes/:number/edit",
  "/subscriptions",
  "/subscriptions/:id",
].map((path) => ({ path, component: Page }));
const names: Record<string, string> = {
  "/": "admin-home",
  "/customers": "admin-customers",
  "/customers/new": "admin-customer-new",
  "/customers/:slug": "admin-customer",
  "/customers/:slug/invoices": "admin-customer-invoices",
  "/invoices": "admin-invoices",
  "/invoices/new": "admin-invoice-new",
  "/invoices/drafts/:id": "admin-invoice-draft",
  "/invoices/:number": "admin-invoice",
  "/payments": "admin-payments",
  "/payments/new": "admin-payment-new",
  "/payments/:number": "admin-payment",
  "/payments/tries/:invoice/:attempt": "admin-payment-try",
  "/quotes": "admin-quotes",
  "/quotes/new": "admin-quote-new",
  "/quotes/:number": "admin-quote",
  "/quotes/:number/edit": "admin-quote-edit",
  "/subscriptions": "admin-subscriptions",
  "/subscriptions/:id": "admin-subscription",
};

let router: Router;
async function open(me: Staff, answers: Answers = {}): Promise<void> {
  useAdminSessionStore().me = me;
  answer(fetchMock, {
    "GET /admin/invoices/overdue": noneOverdue,
    "GET /admin/payments": noneClearing,
    "GET /admin/subscriptions": subscriptionList([]),
    ...answers,
  });
  router = createRouter({
    history: createMemoryHistory(),
    routes: routes.map((r) => ({ ...r, name: names[r.path] })),
  });
  await router.push("/");
  wrapper = mount(SearchDialog, {
    props: { open: false, "onUpdate:open": (v: boolean) => wrapper!.setProps({ open: v }) },
    global: { plugins: [router] },
    attachTo: document.body,
  });
  await wrapper.setProps({ open: true });
  await flushPromises();
}

// type types into the field and waits until typing has stopped long enough for the search to go, and its answer.
async function type(words: string): Promise<void> {
  await field().setValue(words);
  await vi.advanceTimersByTimeAsync(120);
  await flushPromises();
}

const box = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".bc-cmdk-modal")!);
const field = () => box().get<HTMLInputElement>("input");
const isOpen = () => box().classes("show");
const headings = () =>
  box()
    .findAll("h6")
    .map((h) => h.text());
const rows = () => box().findAll("[role=option]");
const row = (i: number) => rows()[i]!;
const main = (i: number) => row(i).find(".grow > span").text();
const sub = (i: number) => row(i).find(".grow > span + span").text();
const side = (i: number) => row(i).find(".grow + .flex-none");
const marked = (i: number) =>
  row(i)
    .findAll("mark")
    .map((m) => m.text());
const chosen = () => rows().findIndex((r) => r.attributes("aria-selected") === "true");
const key = (k: string) => field().trigger("keydown", { key: k });
const keep = (refs: string[], id = sam.id) => localStorage.setItem(`${app.openedKey}-${id}`, JSON.stringify(refs));

describe("the search box, with nothing typed", () => {
  it("lists a quote opened lately by what it comes to once, as drawn, and opens a draft in the editor", async () => {
    keep(["quote:QUO-2026-0093", "quote:QUO-2026-0090"]);
    await open(biller, {
      "GET /admin/search/opened": {
        items: [
          { kind: "quote", customer: null, invoice: null, quote: store, payment: null },
          { kind: "quote", customer: null, invoice: null, quote: office, payment: null },
        ],
      },
    });
    expect(headings()[0]).toBe("Opened lately");
    expect([main(0), sub(0), side(0).text()]).toEqual([
      "QUO-2026-0093 · Online store, wholesale portal",
      "Northwind Cycles · $4,050.00 once",
      "Draft",
    ]);
    expect(row(0).attributes("href")).toBe("/quotes/QUO-2026-0093/edit");
    expect(sub(1)).toBe("Harbor & Pine Dental · $9,138.95 once");
  });

  it("lists the last four opened, as each is now, what can be made, and the overdue invoices", async () => {
    keep(["invoice:34", "customer:harbor-pine-dental", "invoice:40", "customer:gone", "customer:kestrel-law"]);
    const lately: Opened[] = [
      { kind: "invoice", customer: null, invoice: due, quote: null, payment: null },
      { kind: "customer", customer: harbor, invoice: null, quote: null, payment: null },
      { kind: "invoice", customer: null, invoice: draft, quote: null, payment: null },
      { kind: "customer", customer: kestrel, invoice: null, quote: null, payment: null },
      { kind: "customer", customer: harborview, invoice: null, quote: null, payment: null },
    ];
    await open(biller, {
      "GET /admin/search/opened": { items: lately },
      "GET /admin/invoices/overdue": {
        count: 6,
        totals: [
          { currency: "USD", total: 611250 },
          { currency: "CAD", total: 9000 },
        ],
        remind_after: [],
      },
    });
    expect(isOpen()).toBe(true);
    expect(box().attributes("aria-label")).toBe("Search");
    expect(document.activeElement).toBe(field().element);
    expect(field().attributes()).toMatchObject({
      role: "combobox",
      "aria-label": "Search",
      placeholder: "Search customers, invoices, quotes, payments…",
      maxlength: "100",
    });
    expect(asked(fetchMock)).toEqual([
      "GET /admin/search/opened?r=invoice%3A34&r=customer%3Aharbor-pine-dental&r=invoice%3A40&r=customer%3Agone&r=customer%3Akestrel-law",
      "GET /admin/invoices/overdue",
      "GET /admin/payments?show=pending&limit=1",
      "GET /admin/subscriptions?failing=1&limit=1",
    ]);

    expect(headings()).toEqual(["Opened lately", "Create", "Go to"]);
    expect(rows()).toHaveLength(8);
    expect([main(0), sub(0), side(0).text()]).toEqual([
      "INV-2026-0434 · Website retainer",
      "Harbor & Pine Dental · $1,250.00 · due Dec 23",
      "Due",
    ]);
    expect(row(0).attributes("href")).toBe("/invoices/INV-2026-0434");
    expect(marked(0)).toEqual([]);
    expect([main(1), sub(1), side(1).exists()]).toEqual([
      "Harbor & Pine Dental",
      "Dana Whitfield · $2,845.00 owed",
      false,
    ]);
    expect(row(1).find(".bc-org").text()).toBe("HP");
    expect(row(1).attributes("href")).toBe("/customers/harbor-pine-dental");
    expect([main(2), sub(2), side(2).text()]).toEqual(["Hosting", "Harbor & Pine Dental · $60.50", "Draft"]);
    expect(row(2).attributes("href")).toBe("/invoices/drafts/40");
    expect([main(3), sub(3), side(3).text()]).toEqual([
      "Kestrel Law",
      "Ines Duarte · CA$900.00 and $450.00 owed",
      "Archived",
    ]);

    expect([main(4), row(4).find(".bi-receipt").exists(), side(4).text()]).toEqual(["New invoice", true, "I"]);
    expect(row(4).attributes("href")).toBe("/invoices/new");
    expect(side(4).find(".bc-kbd").attributes("aria-hidden")).toBe("true");
    expect([main(5), row(5).find(".bi-file-earmark-text").exists(), side(5).text()]).toEqual(["New quote", true, "Q"]);
    expect(row(5).attributes("href")).toBe("/quotes/new");
    expect([main(6), row(6).find(".bi-person-plus").exists(), side(6).text()]).toEqual(["New customer", true, "C"]);
    expect(row(6).attributes("href")).toBe("/customers/new");
    expect([main(7), sub(7), row(7).find(".bi-exclamation-octagon").exists()]).toEqual([
      "Overdue invoices",
      "6 invoices · $6,112.50 and CA$90.00",
      true,
    ]);
    expect(row(7).attributes("href")).toBe("/invoices?status=overdue&when=any-time");

    expect(chosen()).toBe(0);
    expect(field().attributes("aria-activedescendant")).toBe(row(0).attributes("id"));
    expect(box().get("[role=listbox]").attributes("id")).toBe(field().attributes("aria-controls"));
    expect(box().get(".bc-cmdk-foot").text()).toBe(
      "↑ ↓ to move↵ to openNames, emails, numbers, amounts and payment references",
    );
  });

  it("lists a payment opened lately by its number and what it came to, who from, how and when, badged", async () => {
    keep(["payment:PAY-2026-0414", "payment:PAY-2026-0398"]);
    await open(biller, {
      "GET /admin/search/opened": {
        items: [
          { kind: "payment", customer: null, invoice: null, quote: null, payment: check },
          { kind: "payment", customer: null, invoice: null, quote: null, payment: transfer },
        ],
      },
    });
    expect(asked(fetchMock)).toContain("GET /admin/search/opened?r=payment%3APAY-2026-0414&r=payment%3APAY-2026-0398");
    expect(headings()).toEqual(["Opened lately", "Create"]);
    expect([main(0), sub(0), side(0).text()]).toEqual([
      "PAY-2026-0414 · $1,156.25 for INV-2026-0406",
      "Harbor & Pine Dental · Check 3134 · Dec 6",
      "Succeeded",
    ]);
    expect(row(0).find(".bi-envelope-paper").exists()).toBe(true);
    expect(side(0).get(".bc-badge").attributes("data-tone")).toBe("ok");
    expect(row(0).attributes("href")).toBe("/payments/PAY-2026-0414");
    expect([main(1), sub(1)]).toEqual([
      "PAY-2026-0398 · CA$300.00 for INV-2026-0371 and INV-2026-0380",
      "Kestrel Law · Bank transfer · From Newport Bank · Nov 20",
    ]);
    expect(row(1).find(".bi-arrow-left-right").exists()).toBe(true);
  });

  it("says a payment made online came by its card", async () => {
    keep(["payment:PAY-2026-0415"]);
    const online: PaymentHit = {
      ...check,
      number: "PAY-2026-0415",
      method: "card",
      reference: "",
      card: "visa",
      last4: "4242",
      received_on: "2026-12-01",
    };
    await open(biller, {
      "GET /admin/search/opened": {
        items: [{ kind: "payment", customer: null, invoice: null, quote: null, payment: online }],
      },
    });
    expect(sub(0)).toBe("Harbor & Pine Dental · Visa ••4242 · Dec 1");
    expect(row(0).find(".bi-credit-card").exists()).toBe(true);
  });

  it("says a bank payment came from its bank account, and one still clearing since when, as the drawing does", async () => {
    keep(["payment:PAY-2026-0412", "payment:PAY-2026-0409"]);
    const clearing: PaymentHit = {
      ...check,
      number: "PAY-2026-0412",
      status: "pending",
      customer: { slug: "bluebird-bakery", name: "Bluebird Bakery" },
      amount: 65000,
      method: "bank_account",
      reference: "",
      bank: "Ledyard Bank",
      last4: "3307",
      received_on: "2026-12-04",
      invoices: [],
    };
    const cleared: PaymentHit = {
      ...clearing,
      number: "PAY-2026-0409",
      status: "succeeded",
      received_on: "2026-11-30",
    };
    await open(biller, {
      "GET /admin/search/opened": {
        items: [
          { kind: "payment", customer: null, invoice: null, quote: null, payment: clearing },
          { kind: "payment", customer: null, invoice: null, quote: null, payment: cleared },
        ],
      },
    });
    expect([main(0), sub(0), side(0).text()]).toEqual([
      "PAY-2026-0412 · $650.00",
      "Bluebird Bakery · clearing since Dec 4",
      "Pending",
    ]);
    expect(row(0).find(".bi-bank").exists()).toBe(true);
    expect(row(0).attributes("href")).toBe("/payments/PAY-2026-0412");
    expect([main(1), sub(1), side(1).text()]).toEqual([
      "PAY-2026-0409 · $650.00",
      "Bluebird Bakery · Ledyard Bank ••3307 · Nov 30",
      "Succeeded",
    ]);
  });

  it("goes to the bank payments clearing while any are, after the overdue invoices, as Payments counts them", async () => {
    await open(biller, {
      "GET /admin/invoices/overdue": { count: 1, totals: [{ currency: "USD", total: 440000 }], remind_after: [] },
      "GET /admin/payments?show=pending&limit=1": paymentPage([], {
        clearing: [
          { currency: "USD", amount: 185000 },
          { currency: "CAD", amount: 30000 },
        ],
        clearing_count: 3,
      }),
    });
    expect(headings()).toEqual(["Create", "Go to"]);
    const go = rows().length - 2;
    expect([main(go), sub(go)]).toEqual(["Overdue invoices", "1 invoice · $4,400.00"]);
    expect([
      main(go + 1),
      sub(go + 1),
      row(go + 1)
        .find(".bi-bank")
        .exists(),
    ]).toEqual(["Bank payments clearing", "3 payments · $1,850.00 and CA$300.00", true]);
    expect(row(go + 1).attributes("href")).toBe("/payments?show=pending");
    wrapper!.unmount();
    wrapper = null;
    document.body.innerHTML = "";

    // One payment, in another currency than the business's, which is among the sums at nothing and is not said.
    await open(biller, {
      "GET /admin/payments": paymentPage([], {
        clearing: [
          { currency: "USD", amount: 0 },
          { currency: "CAD", amount: 65000 },
        ],
        clearing_count: 1,
      }),
    });
    expect(headings()).toEqual(["Create", "Go to"]);
    expect([main(rows().length - 1), sub(rows().length - 1)]).toEqual([
      "Bank payments clearing",
      "1 payment · CA$650.00",
    ]);
    wrapper!.unmount();
    wrapper = null;
    document.body.innerHTML = "";

    // What is clearing cannot be read, and the box does without it.
    await open(biller, { "GET /admin/payments": () => json({ error: "No.", code: "internal" }, 500) });
    expect(headings()).toEqual(["Create"]);
  });

  it("goes to the subscriptions autopay is failing for while any are, last, by whose is tried next", async () => {
    const failing = (n: number) =>
      subscriptionList([], {
        figures: {
          ...subscriptionList([]).figures,
          failing: n,
          soonest: {
            invoice: "INV-2026-0434",
            issued_on: "2026-12-02",
            tries: 2,
            next: "2026-12-09",
            then: "2026-12-16",
            customer: "Atlas Fabrication",
          },
        },
      });
    await open(biller, {
      "GET /admin/invoices/overdue": { count: 1, totals: [{ currency: "USD", total: 440000 }], remind_after: [] },
      "GET /admin/subscriptions?failing=1&limit=1": failing(1),
    });
    expect(headings()).toEqual(["Create", "Go to"]);
    const last = rows().length - 1;
    expect([main(last - 1), main(last), sub(last), row(last).find(".bi-arrow-repeat").exists()]).toEqual([
      "Overdue invoices",
      "Autopay failing",
      "Atlas Fabrication · next try Dec 9",
      true,
    ]);
    expect(row(last).attributes("href")).toBe("/subscriptions?failing=1");
    wrapper!.unmount();
    wrapper = null;
    document.body.innerHTML = "";

    // Several are counted, by the next try of any.
    await open(biller, { "GET /admin/subscriptions": failing(3) });
    expect([main(rows().length - 1), sub(rows().length - 1)]).toEqual([
      "Autopay failing",
      "3 subscriptions · next try Dec 9",
    ]);
    wrapper!.unmount();
    wrapper = null;
    document.body.innerHTML = "";

    // What is failing cannot be read, and the box does without it.
    await open(biller, { "GET /admin/subscriptions": () => json({ error: "No.", code: "internal" }, 500) });
    expect(headings()).toEqual(["Create"]);
  });

  it("lists recording a payment last of what can be made, with the New menu's key, for a role that records them", async () => {
    await open(recorder);
    expect(headings()).toEqual(["Create"]);
    expect(rows().map((_, i) => main(i))).toEqual(["New invoice", "New quote", "New customer", "Record a payment"]);
    expect([row(3).find(".bi-cash-coin").exists(), side(3).text()]).toEqual([true, "P"]);
    expect(row(3).attributes("href")).toBe("/payments/new");
  });

  it("leaves a credit note out of what can be made, as only the New menu has it", async () => {
    await open({ ...recorder, permissions: [...recorder.permissions, "invoices.void"] });
    expect(rows().map((_, i) => main(i))).toEqual(["New invoice", "New quote", "New customer", "Record a payment"]);
  });

  it("gives a Viewer nothing to make, no Go to while nothing is overdue, and passes over a draft they cannot open", async () => {
    keep(["invoice:40", "customer:harbor-pine-dental"]);
    await open(viewer, {
      "GET /admin/search/opened": {
        items: [
          { kind: "invoice", customer: null, invoice: draft, quote: null, payment: null },
          { kind: "customer", customer: harbor, invoice: null, quote: null, payment: null },
        ],
      },
    });
    expect(headings()).toEqual(["Opened lately"]);
    expect(row(0).element.tagName).toBe("DIV");
    expect(row(0).attributes("aria-disabled")).toBe("true");
    expect(row(1).attributes("aria-disabled")).toBeUndefined();
    expect(chosen()).toBe(1);
    await key("ArrowDown");
    expect(chosen()).toBe(1);
    await row(0).trigger("click");
    expect(isOpen()).toBe(true);
  });

  it("asks for nothing opened lately when nothing was kept, and does without what it cannot read", async () => {
    await open(sam);
    expect(asked(fetchMock)).toEqual(["GET /admin/invoices/overdue"]);
    expect(headings()).toEqual([]);
    await key("ArrowDown");
    await key("Enter");
    expect(isOpen()).toBe(true);
    wrapper!.unmount();
    wrapper = null;
    document.body.innerHTML = "";

    keep(["customer:harbor-pine-dental"]);
    await open(biller, { "GET /admin/search/opened": () => json({ error: "No.", code: "internal" }, 500) });
    expect(headings()).toEqual(["Create"]);
  });
});

describe("searching", () => {
  const harborFound = found({
    customers: { total: 5, items: [harbor, harborview, { ...harborview, slug: "harbor-hall", name: "Harbor Hall" }] },
    invoices: { total: 7, items: [due, overdue, voided], of: ref },
  });

  it("goes a moment after typing stops, customers first and then invoices, with lines to the rest", async () => {
    await open(biller, { "GET /admin/search": harborFound });
    await field().setValue(" Harbor ");
    await vi.advanceTimersByTimeAsync(119);
    expect(asked(fetchMock)).not.toContain("GET /admin/search?q=Harbor");
    await vi.advanceTimersByTimeAsync(1);
    await flushPromises();
    expect(asked(fetchMock)).toContain("GET /admin/search?q=Harbor");

    expect(headings()).toEqual(["Customers · 5", "Invoices · 7", "Do something"]);
    expect([main(0), sub(0), side(0).text()]).toEqual([
      "Harbor & Pine Dental",
      "Dana Whitfield · billing@harborpine.example",
      "$2,845.00 owed",
    ]);
    expect(marked(0)).toEqual(["Harbor"]);
    expect([main(1), sub(1), side(1).exists()]).toEqual(["Harborview Vets", "desk@harborview.example", false]);
    expect([main(3), row(3).find(".bi-three-dots").exists()]).toEqual(["All 5 customers matching “Harbor”", true]);
    expect(row(3).attributes("href")).toBe("/customers?q=Harbor");

    expect([main(4), sub(4), side(4).text()]).toEqual([
      "INV-2026-0434 · Website retainer",
      "Harbor & Pine Dental · $1,250.00 · due Dec 23",
      "Due",
    ]);
    expect(marked(4)).toEqual(["Harbor"]);
    expect(side(4).get(".bc-badge").attributes("data-status")).toBe("due");
    expect([main(5), sub(5), side(5).text()]).toEqual([
      "INV-2026-0431",
      "Harbor & Pine Dental · $1,250.00 · due Nov 30",
      "Overdue",
    ]);
    expect([main(6), sub(6), side(6).text()]).toEqual([
      "INV-2026-0429 · Logo",
      "Harbor & Pine Dental · $1,250.00",
      "Void",
    ]);
    expect(side(6).get(".bc-badge").attributes("data-status")).toBeUndefined();
    expect(main(7)).toBe("All 7 invoices for Harbor & Pine Dental");
    expect(marked(7)).toEqual(["Harbor"]);
    expect(row(7).attributes("href")).toBe("/customers/harbor-pine-dental/invoices");

    expect([main(8), row(8).find(".bi-plus-lg").exists()]).toEqual(["New invoice for Harbor & Pine Dental", true]);
    expect(row(8).attributes("href")).toBe("/invoices/new?customer=harbor-pine-dental");
    expect([main(9), row(9).find(".bi-eye").exists(), row(9).element.tagName]).toEqual([
      "View the portal as Harbor & Pine Dental",
      true,
      "DIV",
    ]);
    expect(chosen()).toBe(0);
  });

  it("offers to record a payment from the first customer found, after a new invoice, for a role that records them", async () => {
    await open(recorder, { "GET /admin/search": harborFound });
    await type("harbor");
    expect(headings()).toEqual(["Customers · 5", "Invoices · 7", "Do something"]);
    expect(rows()).toHaveLength(11);
    expect([8, 9, 10].map(main)).toEqual([
      "New invoice for Harbor & Pine Dental",
      "Record a payment from Harbor & Pine Dental",
      "View the portal as Harbor & Pine Dental",
    ]);
    expect(row(9).find(".bi-cash-coin").exists()).toBe(true);
    expect(marked(9)).toEqual(["Harbor"]);
    // It records one from them, on the page that records a payment, with them chosen.
    expect(row(9).attributes("href")).toBe("/payments/new?customer=harbor-pine-dental");
    await row(9).trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/payments/new?customer=harbor-pine-dental");
    expect(isOpen()).toBe(false);
  });

  it("leads invoices of several customers to the list searched, over any time, and badges a draft as it stands", async () => {
    await open(biller, {
      "GET /admin/search": found({ invoices: { total: 9, items: [draft, scheduled, due], of: null } }),
    });
    await type("2026");
    expect(headings()).toEqual(["Invoices · 9"]);
    expect([main(0), sub(0), side(0).text()]).toEqual(["Hosting", "Harbor & Pine Dental · $60.50", "Draft"]);
    expect([main(1), side(1).text()]).toEqual(["No number yet", "Scheduled"]);
    expect(side(1).get(".bc-badge").attributes("data-tone")).toBe("accent");
    expect(marked(2)).toEqual(["2026"]);
    expect(main(3)).toBe("All 9 invoices matching “2026”");
    expect(row(3).attributes("href")).toBe("/invoices?q=2026&when=any-time");
  });

  it("lists the payments found after the invoices, the latest first, with a line to the rest over any time", async () => {
    await open(biller, {
      "GET /admin/search": found({
        invoices: { total: 1, items: [due], of: ref },
        payments: { total: 4, items: [check, transfer, wise] },
      }),
    });
    await type("3134");
    expect(headings()).toEqual(["Invoices", "Payments · 4"]);
    expect([main(1), sub(1), side(1).text()]).toEqual([
      "PAY-2026-0414 · $1,156.25 for INV-2026-0406",
      "Harbor & Pine Dental · Check 3134 · Dec 6",
      "Succeeded",
    ]);
    expect(marked(1)).toEqual(["3134"]);
    expect(row(1).attributes("href")).toBe("/payments/PAY-2026-0414");
    expect(sub(2)).toBe("Kestrel Law · Bank transfer · From Newport Bank · Nov 20");
    expect([main(3), sub(3), row(3).find(".bi-three-dots").exists()]).toEqual([
      "PAY-2026-0377 · $45.00",
      "Harbor & Pine Dental · Wise · Dec 6",
      true,
    ]);
    expect([main(4), row(4).find(".bi-three-dots").exists()]).toEqual(["All 4 payments matching “3134”", true]);
    expect(row(4).attributes("href")).toBe("/payments?q=3134&when=any-time");
    expect(box().find("[role=status]").exists()).toBe(false);
  });

  it("says by which of PayPal's IDs a payment with PayPal was found, and names neither when another word found it", async () => {
    await open(biller, { "GET /admin/search": found({ payments: { total: 1, items: [paypal] } }) });
    await type("7kx40912");
    expect([main(0), sub(0)]).toEqual([
      "PAY-2026-0413 · $269.10 for INV-2026-0419",
      "Harbor & Pine Dental · PayPal · 7KX40912TB3385519 · Dec 3",
    ]);
    expect(marked(0)).toEqual(["7KX40912"]);
    expect(row(0).find(".bi-paypal").exists()).toBe(true);
    await type("5O1901");
    expect(sub(0)).toBe("Harbor & Pine Dental · PayPal · 5O190127TN364715T · Dec 3");
    await type("0419");
    expect(sub(0)).toBe("Harbor & Pine Dental · PayPal · Dec 3");
  });

  it("lists the quotes found after the invoices, a draft opening in the editor, with a line to the rest", async () => {
    await open(biller, {
      "GET /admin/search": found({
        quotes: { total: 4, items: [office, store, setup] },
        payments: { total: 1, items: [check] },
      }),
    });
    await type("o");
    expect(headings()).toEqual(["Quotes · 4", "Payments"]);
    expect([main(0), sub(0), side(0).text()]).toEqual([
      "QUO-2026-0090 · Second office: network, phones and website",
      "Harbor & Pine Dental · $9,138.95 once, then $390.00 a month",
      "Pending",
    ]);
    expect(row(0).find(".bc-org .bi-file-earmark-text").exists()).toBe(true);
    // A quote sent opens its own page.
    expect(row(0).attributes("href")).toBe("/quotes/QUO-2026-0090");
    expect([main(1), row(1).attributes("href")]).toEqual([
      "QUO-2026-0093 · Online store, wholesale portal",
      "/quotes/QUO-2026-0093/edit",
    ]);
    expect(side(1).text()).toBe("Draft");
    // Without a title, its number alone; without a monthly part, what it comes to once.
    expect([main(2), sub(2), side(2).text()]).toEqual([
      "QUO-2026-0091",
      "Maple Street Yoga · $600.00 once",
      "Approved",
    ]);
    expect([main(3), row(3).find(".bi-three-dots").exists()]).toEqual(["All 4 quotes matching “o”", true]);
    expect(row(3).attributes("href")).toBe("/quotes?q=o&when=any-time");
    // What was typed is marked in the number, what it is for and whose it is.
    await type("office");
    expect(marked(0)).toEqual(["office"]);
    await type("0093");
    expect(marked(1)).toEqual(["0093"]);
  });

  it("opens no draft quote for a role that writes none", async () => {
    await open(viewer, { "GET /admin/search": found({ quotes: { total: 1, items: [store] } }) });
    await type("store");
    expect(row(0).attributes("href")).toBeUndefined();
  });

  it("lists the subscriptions found after the payments, as their list orders them, with a line to the rest", async () => {
    await open(biller, {
      "GET /admin/search": found({
        payments: { total: 1, items: [check] },
        subscriptions: { total: 4, items: [care, hosting, domain] },
      }),
    });
    await type("harbor");
    expect(headings()).toEqual(["Payments", "Subscriptions · 4"]);
    expect([main(1), sub(1), side(1).text()]).toEqual([
      "Website care",
      "Harbor & Pine Dental · $950.00 a month · next Jan 1, 2027",
      "Active",
    ]);
    expect(marked(1)).toEqual(["Harbor"]);
    expect(row(1).find(".bc-org .bi-arrow-repeat").exists()).toBe(true);
    expect(side(1).get(".bc-badge").attributes("data-tone")).toBe("ok");
    expect(row(1).attributes("href")).toBe("/subscriptions/3");
    // One its customer cancelled says the day it ends, and is badged so.
    expect([main(2), sub(2), side(2).text()]).toEqual([
      "Online store hosting",
      "Harborview Vets · $125.00 a month · ends Dec 31",
      "Cancelled",
    ]);
    expect(side(2).get(".bc-badge").attributes("data-tone")).toBe("warn");
    // One ended has no run to say, and what was typed is marked in what it bills for too.
    expect([main(3), sub(3), side(3).text()]).toEqual([
      "Harbor domain",
      "Harbor & Pine Dental · $45.00 a year",
      "Ended",
    ]);
    expect(marked(3)).toEqual(["Harbor", "Harbor"]);
    expect([main(4), row(4).find(".bi-three-dots").exists()]).toEqual(["All 4 subscriptions matching “harbor”", true]);
    expect(row(4).attributes("href")).toBe("/subscriptions?q=harbor");
    expect(box().find("[role=status]").exists()).toBe(false);
  });

  it("marks what was typed in a payment's number, its amount, its bank's reference and the invoices it paid", async () => {
    await open(biller, { "GET /admin/search": found({ payments: { total: 2, items: [transfer, check] } }) });
    await type("newport");
    expect(headings()).toEqual(["Payments"]);
    expect(marked(0)).toEqual(["Newport"]);
    await type("1,156.25");
    expect(marked(1)).toEqual(["1,156.25"]);
    await type("0398");
    expect(marked(0)).toEqual(["0398"]);
    await type("0380");
    expect(marked(0)).toEqual(["0380"]);
    expect(main(0)).toBe("PAY-2026-0398 · CA$300.00 for INV-2026-0371 and INV-2026-0380");
  });

  it("finds autopay's tries at a number after its payments, each opening its page, and the invoice says it retries", async () => {
    await open(biller, {
      "GET /admin/search": found({
        invoices: { total: 1, items: [retrying], of: ref },
        payments: { total: 1, items: [check] },
        tries: { total: 3, items: [secondTry, firstTry] },
      }),
    });
    await type("0434");
    expect(headings()).toEqual(["Invoices", "Payments · 4"]);
    expect(sub(0)).toBe("Harbor & Pine Dental · $1,250.00 · autopay retrying, next try Dec 9");
    expect(main(1)).toBe("PAY-2026-0414 · $1,156.25 for INV-2026-0406");
    expect([main(2), sub(2), side(2).text(), marked(2)]).toEqual([
      "Autopay try 2 for INV-2026-0434",
      "Visa ••5100 · Dec 5 · Declined. Your card has insufficient funds.",
      "Failed",
      ["0434"],
    ]);
    expect(row(2).find(".bi-credit-card").exists()).toBe(true);
    expect(row(2).attributes("href")).toBe("/payments/tries/INV-2026-0434/2");
    expect([main(3), sub(3), row(3).find(".bi-bank").exists()]).toEqual([
      "Autopay try 1 for INV-2026-0434",
      "Ledyard Bank ••3307 · Dec 2 · Declined",
      true,
    ]);
    expect(box().find("[role=status]").exists()).toBe(false);
    wrapper!.unmount();
    wrapper = null;
    document.body.innerHTML = "";

    // Tries alone are something found: nothing is said not to match.
    await open(biller, { "GET /admin/search": found({ tries: { total: 1, items: [secondTry] } }) });
    await type("0434");
    expect(headings()).toEqual(["Payments"]);
    expect(box().find("[role=status]").exists()).toBe(false);
  });

  describe("for the one invoice found that autopay could not charge", () => {
    const TRIES = "GET /admin/payments/tries/INV-2026-0434";
    const TRY = "POST /admin/payments/tries/INV-2026-0434";
    const ASK = "POST /admin/payments/tries/INV-2026-0434/card-requests";
    // Where autopay is with it: retrying, the next try charging Visa ••4242 $1,250.00 and the card's fee.
    const tried = retryingAutopay({ invoice: "INV-2026-0434", amount: 128750, fee: 3750 });
    const at = (inv: InvoiceHit, more: Answers = {}): Answers => ({
      "GET /admin/search": found({
        invoices: { total: 1, items: [inv], of: ref },
        tries: { total: 2, items: [secondTry, firstTry] },
      }),
      [TRIES]: tried,
      "GET /admin/subscriptions/failing": { count: 0 },
      ...more,
    });
    const doing = () =>
      box()
        .findAll("[role=group]")
        .filter((g) => g.find("h6").text() === "Do something")
        .flatMap((g) => g.findAll("[role=option]"))
        .map((r) => {
          const under = r.find(".grow > span + span");
          return [r.find(".grow > span").text(), under.exists() ? under.text() : "", r.find(".bi").classes()[1]];
        });
    const toasts = () => useToastsStore().items.map((t) => t.message);

    it("offers to try the card again now, with what it charges, and to ask for a new card, as drawn", async () => {
      await open(charger, at(retrying, { [TRY]: () => json(charged) }));
      await type("0434");
      expect(headings()).toEqual(["Invoices", "Payments", "Do something"]);
      expect(doing()).toEqual([
        ["Try the card again now", "Visa ••4242 · $1,287.50 with the card fee", "bi-arrow-repeat"],
        ["Ask Dana Whitlock for a new card", "Emails a link to update the card in the portal", "bi-envelope"],
      ]);
      // Typing on to the same invoice keeps what was read of it.
      await type("INV-2026-0434");
      expect(asked(fetchMock).filter((a) => a === TRIES)).toHaveLength(1);
      await rows().at(-2)!.trigger("click");
      await flushPromises();
      expect(isOpen()).toBe(false);
      expect(asked(fetchMock)).toContain(TRY);
      expect(toasts()).toEqual(["PAY-2026-0415 charged: $2,407.42 to Visa ••4242."]);
      expect(router.currentRoute.value.fullPath).toBe("/invoices/INV-2026-0434");
    });

    it("says a try declined in a toast and opens the invoice, and asks the contact, or the customer, for a card", async () => {
      const declined = () =>
        json({ error: "Your card has insufficient funds. Nothing was charged.", code: "payment_failed" }, 402);
      await open(charger, at(retrying, { [TRY]: declined, [ASK]: () => new Response(null, { status: 204 }) }));
      await type("0434");
      await rows().at(-2)!.trigger("click");
      await flushPromises();
      expect(toasts()).toEqual(["Your card has insufficient funds. Nothing was charged."]);
      expect(router.currentRoute.value.fullPath).toBe("/invoices/INV-2026-0434");
      wrapper!.unmount();
      wrapper = null;
      document.body.innerHTML = "";
      useToastsStore().items = [];

      await open(
        charger,
        at(retrying, { [TRIES]: { ...tried, contact: "" }, [ASK]: () => new Response(null, { status: 204 }) }),
      );
      await type("0434");
      expect(doing()[1]![0]).toBe("Ask Harbor & Pine Dental for a new card");
      await rows().at(-1)!.trigger("click");
      await flushPromises();
      expect(asked(fetchMock)).toContain(ASK);
      expect(toasts()).toEqual(["Harbor & Pine Dental was emailed for a new card."]);
      expect(router.currentRoute.value.fullPath).toBe("/invoices/INV-2026-0434");
    });

    it("leaves somebody who has gone on since where they are, and says what came of the try", async () => {
      let release: (r: Response) => void = () => {};
      const held = () => new Promise<Response>((resolve) => (release = resolve)) as unknown as Response;
      await open(charger, at(retrying, { [TRY]: held }));
      await type("0434");
      await rows().at(-2)!.trigger("click");
      await router.push("/customers/kestrel-law");
      release(json(charged));
      await flushPromises();
      expect(toasts()).toEqual(["PAY-2026-0415 charged: $2,407.42 to Visa ••4242."]);
      expect(router.currentRoute.value.fullPath).toBe("/customers/kestrel-law");
    });

    it("asks to update a PayPal account it declined, named by its address, and for another bank account", async () => {
      const pal = { method: "paypal" as const, card: "", last4: "", payer_email: "office@harborpine.example" };
      await open(
        charger,
        at(retrying, {
          [TRIES]: { ...tried, tries: [declinedTry(1, 2, pal)], method: palKept },
          [ASK]: () => new Response(null, { status: 204 }),
        }),
      );
      await type("0434");
      expect(doing()[1]).toEqual([
        "Ask Dana Whitlock to update PayPal (office@harborpine.example)",
        "Emails a link to choose another method in the portal",
        "bi-envelope",
      ]);
      await rows().at(-1)!.trigger("click");
      await flushPromises();
      expect(toasts()).toEqual(["Dana Whitlock was emailed to update PayPal (office@harborpine.example)."]);
      wrapper!.unmount();
      wrapper = null;
      document.body.innerHTML = "";

      const bank = { method: "bank_account" as const, card: "", bank: "Ledyard Bank", last4: "3307" };
      await open(charger, at(retrying, { [TRIES]: { ...tried, tries: [declinedTry(1, 2, bank)], method: bankKept } }));
      await type("0434");
      expect(doing()[1]).toEqual([
        "Ask Dana Whitlock for another bank account",
        "Emails a link to update the bank account in the portal",
        "bi-envelope",
      ]);
    });

    it("says what a bank account is charged without a fee, offers only asking once tries are over or to one who asks", async () => {
      const bank = {
        ...tried.method!,
        method: "bank_account" as const,
        brand: "",
        bank: "Ledyard Bank",
        last4: "3307",
      };
      await open(charger, at(retrying, { [TRIES]: { ...tried, method: bank, amount: 125000, fee: 0 } }));
      await type("0434");
      expect(doing()[0]).toEqual([
        "Try the bank account again now",
        "Ledyard Bank ••3307 · $1,250.00",
        "bi-arrow-repeat",
      ]);
      wrapper!.unmount();
      wrapper = null;
      document.body.innerHTML = "";

      // A PayPal account is tried again with PayPal's fee.
      const pal = { ...tried.method!, method: "paypal" as const, brand: "", bank: "", last4: "" };
      await open(charger, at(retrying, { [TRIES]: { ...tried, method: pal, amount: 129375, fee: 4375 } }));
      await type("0434");
      expect(doing()[0]).toEqual([
        "Try the PayPal account again now",
        "PayPal · $1,293.75 with the PayPal fee",
        "bi-arrow-repeat",
      ]);
      wrapper!.unmount();
      wrapper = null;
      document.body.innerHTML = "";

      const kept = invoice({ status: "overdue", autopay: "kept_due" });
      await open(charger, at(kept, { [TRIES]: { ...tried, state: "kept_due", next: "" } }));
      await type("0434");
      expect(doing().map((d) => d[0])).toEqual(["Ask Dana Whitlock for a new card"]);
      wrapper!.unmount();
      wrapper = null;
      document.body.innerHTML = "";

      await open(asker, at(retrying));
      await type("0434");
      expect(doing().map((d) => d[0])).toEqual(["Ask Dana Whitlock for a new card"]);
    });

    it("asks the contact to pay the invoice once the bank wanted them to approve the payment", async () => {
      const kept = invoice({ status: "overdue", autopay: "kept_due" });
      const approving = {
        ...tried,
        state: "kept_due" as const,
        next: "",
        tries: [declinedTry(1, 2, { code: "authentication_required" })],
      };
      await open(charger, at(kept, { [TRIES]: approving, [ASK]: () => new Response(null, { status: 204 }) }));
      await type("0434");
      expect(doing()).toEqual([
        [
          "Ask Dana Whitlock to pay this invoice",
          "Emails its link, to pay it and approve the payment there",
          "bi-envelope",
        ],
      ]);
      await rows().at(-1)!.trigger("click");
      await flushPromises();
      expect(asked(fetchMock)).toContain(ASK);
      expect(toasts()).toEqual(["Dana Whitlock was emailed the invoice's link to pay it."]);
    });

    it("offers nothing for one autopay is not failing at, one paid, two found, a role that may do neither, or on its page", async () => {
      const cases: [string, Staff, Answers][] = [
        ["one waiting", charger, at(invoice({ autopay: "waiting" }))],
        ["one paid", charger, at(invoice({ status: "paid", autopay: "retrying", paid_on: "2026-12-08" }))],
        [
          "two found",
          charger,
          { ...at(retrying), "GET /admin/search": found({ invoices: { total: 2, items: [retrying, due], of: ref } }) },
        ],
        ["a role that may do neither", biller, at(retrying)],
      ];
      for (const [name, me, answers] of cases) {
        await open(me, answers);
        await type("0434");
        expect(headings(), name).not.toContain("Do something");
        expect(asked(fetchMock), name).not.toContain(TRIES);
        wrapper!.unmount();
        wrapper = null;
        document.body.innerHTML = "";
      }
      // Its own page, and its tries' pages, offer both themselves.
      for (const page of ["/invoices/INV-2026-0434", "/payments/tries/INV-2026-0434/2"]) {
        await open(charger, at(retrying));
        await router.push(page);
        await wrapper!.setProps({ open: true });
        await flushPromises();
        await type("0434");
        expect(headings(), page).not.toContain("Do something");
        wrapper!.unmount();
        wrapper = null;
        document.body.innerHTML = "";
      }
    });

    it("offers the rest of Do something when its tries cannot be read", async () => {
      await open(charger, {
        ...at(retrying),
        "GET /admin/search": found({
          customers: { total: 1, items: [harbor] },
          invoices: { total: 1, items: [retrying], of: ref },
        }),
        [TRIES]: () => json({ error: "Something went wrong.", code: "internal" }, 500),
      });
      await type("0434");
      expect(doing().map((d) => d[0])).toEqual([
        "New invoice for Harbor & Pine Dental",
        "View the portal as Harbor & Pine Dental",
      ]);
    });
  });

  it("says an invoice opened lately that autopay retries is retrying, without the day", async () => {
    keep(["invoice:34"]);
    await open(biller, {
      "GET /admin/search/opened": {
        items: [{ kind: "invoice", customer: null, invoice: retrying, quote: null, payment: null }],
      },
    });
    expect(sub(0)).toBe("Harbor & Pine Dental · $1,250.00 · autopay retrying");
  });

  it("says what is left to pay of an invoice part paid, and the day one paid was paid", async () => {
    const partly = invoice({ balance: 25000 });
    const paid = invoice({ id: 35, number: "INV-2026-0435", status: "paid", paid_on: "2026-12-06" });
    await open(biller, { "GET /admin/search": found({ invoices: { total: 2, items: [partly, paid], of: ref } }) });
    await type("website");
    expect([sub(0), side(0).text()]).toEqual(["Harbor & Pine Dental · $250.00 · due Dec 23", "Part paid"]);
    expect(side(0).get(".bc-badge").attributes("data-status")).toBe("due");
    expect([sub(1), side(1).text()]).toEqual(["Harbor & Pine Dental · $1,250.00 · paid Dec 6", "Paid"]);
    expect(side(1).get(".bc-badge").attributes("data-status")).toBe("paid");
  });

  it("puts a number first, chosen, so that ↵ opens it", async () => {
    await open(biller, { "GET /admin/search": found({ invoices: { total: 1, items: [due], of: ref } }) });
    await type("0434");
    expect(headings()).toEqual(["Invoices"]);
    expect(marked(0)).toEqual(["0434"]);
    expect(chosen()).toBe(0);
    await key("Enter");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices/INV-2026-0434");
    expect(isOpen()).toBe(false);
  });

  it("chooses with ↑ and ↓, going round at either end, and ↵ opens the one chosen", async () => {
    await open(biller, { "GET /admin/search": harborFound });
    await type("harbor");
    expect(rows()).toHaveLength(10);
    await key("ArrowUp");
    expect(chosen()).toBe(9);
    expect(field().attributes("aria-activedescendant")).toBe(row(9).attributes("id"));
    await key("ArrowDown");
    expect(chosen()).toBe(0);
    await key("ArrowDown");
    await key("ArrowDown");
    expect(chosen()).toBe(2);
    await field().trigger("keydown", { key: "Enter", isComposing: true });
    expect(isOpen()).toBe(true);
    await key("Enter");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/customers/harbor-hall");
    expect(isOpen()).toBe(false);
  });

  it("views the portal as the first customer found, and leaves for it", async () => {
    await open(biller, {
      "GET /admin/search": harborFound,
      "POST /admin/customers/harbor-pine-dental/views": () => json({ ends_at: "2026-12-09T18:00:00Z" }, 201),
    });
    await type("harbor");
    await row(9).trigger("click");
    await flushPromises();
    expect(isOpen()).toBe(false);
    expect(asked(fetchMock)).toContain("POST /admin/customers/harbor-pine-dental/views");
    expect(leaveFor).toHaveBeenCalledWith("/");
  });

  it("does what is chosen with ↵ when it does rather than leads", async () => {
    await open(biller, {
      "GET /admin/search": harborFound,
      "POST /admin/customers/harbor-pine-dental/views": () => json({ ends_at: "2026-12-09T18:00:00Z" }, 201),
    });
    await type("harbor");
    await key("ArrowUp");
    await key("Enter");
    await flushPromises();
    expect(leaveFor).toHaveBeenCalledWith("/");
  });

  it("gives a Viewer nothing to do, and passes over the drafts they cannot open", async () => {
    await open(viewer, {
      "GET /admin/search": found({
        customers: { total: 1, items: [harbor] },
        invoices: { total: 2, items: [draft, due], of: ref },
      }),
    });
    await type("harbor");
    expect(headings()).toEqual(["Customers", "Invoices"]);
    expect(row(1).attributes("aria-disabled")).toBe("true");
    await key("ArrowDown");
    expect(chosen()).toBe(2);
    await key("ArrowDown");
    expect(chosen()).toBe(0);
  });

  it("says when nothing matches, with the hint, and offers the nearest name, chosen", async () => {
    await open(biller, {
      "GET /admin/search": found({ suggestion: { ...harbor, owed: [] } }),
    });
    await type("harbr");
    const nothing = box().get("[role=status]");
    expect(nothing.text()).toBe(
      "Nothing matches “harbr”Try part of a name or an email, a number such as 0434, or an amount such as 1,250.",
    );
    expect(headings()).toEqual(["Did you mean"]);
    expect([main(0), sub(0), side(0).exists()]).toEqual([
      "Harbor & Pine Dental",
      "Dana Whitfield · billing@harborpine.example",
      false,
    ]);
    expect(chosen()).toBe(0);
    await key("Enter");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/customers/harbor-pine-dental");
  });

  it("says nothing matches without a suggestion when no name is near", async () => {
    await open(biller, { "GET /admin/search": found() });
    await type("zzzz");
    expect(box().get("[role=status]").text()).toContain("Nothing matches “zzzz”");
    expect(headings()).toEqual([]);
  });

  // Whatever a group finds alone is something found: a search whose only hit was a quote said nothing matched, over
  // the very quote it listed.
  const alone: [string, Partial<Found>, string][] = [
    ["a customer", { customers: { total: 1, items: [harbor] } }, "Customers"],
    ["an invoice", { invoices: { total: 1, items: [due], of: null } }, "Invoices"],
    ["a quote", { quotes: { total: 1, items: [office] } }, "Quotes"],
    ["a payment", { payments: { total: 1, items: [check] } }, "Payments"],
    ["an autopay try", { tries: { total: 1, items: [secondTry] } }, "Payments"],
    ["a subscription", { subscriptions: { total: 1, items: [care] } }, "Subscriptions"],
  ];
  it.each(alone)("does not say nothing matches over %s found alone", async (_, more, group) => {
    await open(charger, { "GET /admin/search": found(more) });
    await type("0090");
    expect(headings()[0]).toBe(group);
    expect(box().find("[role=status]").exists()).toBe(false);
  });

  it("keeps what was found until the next is found, and shows no answer that a later one has overtaken", async () => {
    let late: (r: Response) => void = () => undefined;
    let signal: AbortSignal | undefined;
    useAdminSessionStore().me = biller;
    await open(biller, {});
    fetchMock.mockImplementation((input, init) => {
      const url = String(input);
      if (url.endsWith("/admin/search?q=harb")) {
        signal = init?.signal ?? undefined;
        return new Promise<Response>((resolve) => (late = resolve));
      }
      if (url.endsWith("/admin/search?q=harbor")) {
        return Promise.resolve(json(found({ customers: { total: 1, items: [harbor] } })));
      }
      return Promise.resolve(json(found({ customers: { total: 1, items: [kestrel] } })));
    });
    await type("kestrel");
    expect(main(0)).toBe("Kestrel Law");
    await type("harb");
    expect(main(0)).toBe("Kestrel Law");
    await type("harbor");
    expect(signal?.aborted).toBe(true);
    expect(main(0)).toBe("Harbor & Pine Dental");
    late(json(found({ customers: { total: 1, items: [harborview] } })));
    await flushPromises();
    expect(main(0)).toBe("Harbor & Pine Dental");
    expect(marked(0)).toEqual(["Harbor"]);
  });

  it("says why a search could not be made, until the next one is", async () => {
    await open(biller, {
      "GET /admin/search?q=harbor": () => json({ error: "The database is not answering.", code: "unavailable" }, 503),
    });
    await type("harbor");
    expect(box().get("[role=alert]").text()).toBe("The database is not answering.");
    expect(headings()).toEqual([]);
    answer(fetchMock, { "GET /admin/search": found({ customers: { total: 1, items: [harbor] } }) });
    await type("harbor pine");
    expect(box().find("[role=alert]").exists()).toBe(false);
    expect(headings()).toEqual(["Customers", "Do something"]);
  });

  it("goes back to what it lists with nothing typed as soon as the field is emptied", async () => {
    await open(biller, { "GET /admin/search": harborFound });
    await type("harbor");
    expect(headings()[0]).toBe("Customers · 5");
    await field().setValue("  ");
    expect(headings()).toEqual(["Create"]);
  });
});

describe("opening and closing", () => {
  it("follows a result clicked and closes, but stays open for one opened in a tab of its own", async () => {
    await open(biller, { "GET /admin/search": found({ customers: { total: 1, items: [harbor] } }) });
    await type("harbor");
    await row(0).trigger("click", { ctrlKey: true });
    await flushPromises();
    expect(isOpen()).toBe(true);
    expect(router.currentRoute.value.fullPath).toBe("/");
    await row(0).trigger("click", { button: 0 });
    await flushPromises();
    expect(isOpen()).toBe(false);
    expect(router.currentRoute.value.fullPath).toBe("/customers/harbor-pine-dental");
  });

  it("keeps the focus in the field when a result is pressed", async () => {
    await open(biller, { "GET /admin/search": found({ customers: { total: 1, items: [harbor] } }) });
    await type("harbor");
    const pressed = new MouseEvent("mousedown", { bubbles: true, cancelable: true });
    row(0).element.dispatchEvent(pressed);
    expect(pressed.defaultPrevented).toBe(true);
  });

  it("closes when the page changes under it, and opens empty again", async () => {
    await open(biller, { "GET /admin/search": found({ customers: { total: 1, items: [harbor] } }) });
    await type("harbor");
    await router.push("/invoices");
    await flushPromises();
    expect(isOpen()).toBe(false);
    expect(wrapper!.emitted("update:open")!.at(-1)).toEqual([false]);
    await wrapper!.setProps({ open: true });
    await flushPromises();
    expect(isOpen()).toBe(true);
    expect(field().element.value).toBe("");
    expect(headings()).toEqual(["Create"]);
  });

  it("closes on Escape and gives the focus back to what had it", async () => {
    const before = document.createElement("button");
    document.body.append(before);
    before.focus();
    await open(biller);
    expect(document.activeElement).toBe(field().element);
    await field().trigger("keydown", { key: "Escape" });
    await flushPromises();
    expect(isOpen()).toBe(false);
    expect(document.activeElement).toBe(before);
  });

  it("closes from its close button, which a phone shows", async () => {
    await open(biller);
    const close = box().get(".btn-close");
    expect(close.attributes("aria-label")).toBe("Close");
    await close.trigger("click");
    await flushPromises();
    expect(isOpen()).toBe(false);
  });

  it("opens at once when it is drawn open, and tidies the page when it is taken away open", async () => {
    useAdminSessionStore().me = biller;
    answer(fetchMock, { "GET /admin/invoices/overdue": noneOverdue });
    router = createRouter({
      history: createMemoryHistory(),
      routes: routes.map((r) => ({ ...r, name: names[r.path] })),
    });
    await router.push("/");
    wrapper = mount(SearchDialog, { props: { open: true }, global: { plugins: [router] }, attachTo: document.body });
    await flushPromises();
    expect(isOpen()).toBe(true);
    expect(document.querySelector(".modal-backdrop")).not.toBeNull();
    expect(document.body.classList).toContain("modal-open");
    await type("harbor");
    wrapper.unmount();
    wrapper = null;
    expect(document.querySelector(".modal-backdrop")).toBeNull();
    expect(document.body.classList).not.toContain("modal-open");
    await vi.advanceTimersByTimeAsync(500);
  });
});
