// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, held, type Answers } from "@/__tests__/answer";
import { notices } from "@/__tests__/notices";
import { json, sam } from "@/__tests__/staff";
import PageView from "@/components/PageView.vue";
import { app } from "@/content/app";
import { kept as keptNote, noteList, used as usedNote } from "@/features/credit-notes/__tests__/creditNotes";
import { drawn } from "@/features/custom-fields/__tests__/fields";
import CustomerView from "@/features/customers/CustomerView.vue";
import { invoicePage, listedDraft, listedOverdue } from "@/features/invoices/__tests__/invoices";
import {
  autopayOff,
  bankKept,
  kept,
  listedCheck,
  listedOnline,
  paymentPage,
  visaKept,
} from "@/features/payments/__tests__/payments";
import type { Listed } from "@/features/payments/api";
import { archive, move, portal } from "@/features/projects/__tests__/projects";
import { harbor as harborQuote, maple, northwind, quoteList } from "@/features/quotes/__tests__/quotes";
import { listed, subscriptionList } from "@/features/subscriptions/__tests__/subscriptions";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useTitleStore } from "@/stores/title";
import { useToastsStore } from "@/stores/toasts";
import { leaveFor } from "@/utils/leave";

import { entry, harbor, harborAccount, harborPeople, notes } from "./customers";

// Opening the portal is a new page, which a test cannot make: it is watched instead.
vi.mock("@/utils/leave", () => ({ leaveFor: vi.fn() }));

const fetchMock = vi.fn<typeof fetch>();
// Days are said as this year's, which leaves the year out, so the clock is held at a day in the year they are of.
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.setSystemTime(new Date(2026, 11, 8, 12, 0));
  localStorage.clear();
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
  vi.mocked(leaveFor).mockClear();
});

// The roles, by what they may do with customers.
const admin: Staff = { ...sam, permissions: ["customers.read", "customers.edit", "records.read"] };
const staff: Staff = { ...sam, role: "staff", permissions: ["customers.read", "customers.edit"] };
const viewer: Staff = { ...sam, role: "viewer", permissions: ["customers.read", "records.read"] };
const biller: Staff = {
  ...admin,
  role: "billing",
  permissions: [...admin.permissions, "documents.write", "invoices.send"],
};

const HARBOR = "/admin/customers/harbor-pine-dental";
// Their invoices, whenever they are dated, a page at a time; and how many are dated this year.
const INVOICES = "/admin/invoices?customer=harbor-pine-dental&when=any-time&limit=20&offset=0";
const YEAR = "/admin/invoices?customer=harbor-pine-dental&limit=1";
// Their quotes, whenever they are dated, a page at a time, which the Quotes tab lists and counts.
const QUOTES = "/admin/quotes?customer=harbor-pine-dental&when=any-time&limit=20&offset=0";
// The latest quote waiting on them, for the Overview.
const WAITING = "/admin/quotes?customer=harbor-pine-dental&status=pending&when=any-time&limit=1";
// Their payments, whenever they came in, a page at a time; and the latest three, for the Overview.
const PAYMENTS = "/admin/payments?customer=harbor-pine-dental&when=any-time&limit=20&offset=0";
const LATEST = "/admin/payments?customer=harbor-pine-dental&when=any-time&limit=3";
// Their subscriptions, which the Subscriptions tab lists and counts; and the latest four invoices those issued, which the
// tab lists under them.
const SUBSCRIPTIONS = "GET /admin/subscriptions?customer=harbor-pine-dental&limit=50";
const LATELY = "GET /admin/invoices?customer=harbor-pine-dental&made=subscription&when=any-time&limit=4";
// The cards and bank accounts they saved, which the Payment methods tab lists and counts; and their autopay, off unless a
// test says otherwise, which the Overview and that tab say.
const KEPT = "GET /admin/payments/methods/harbor-pine-dental";
const AUTOPAY = "GET /admin/payments/autopay/harbor-pine-dental";
// No payments at all, which is any customer's unless a test says otherwise.
const noPayments = paymentPage([], {
  this_year: 0,
  this_year_autopay: 0,
  this_year_by_hand: 0,
  paid: [{ currency: "USD", amount: 0 }],
  fees: [{ currency: "USD", amount: 0 }],
  collected: [{ currency: "USD", amount: 0 }],
  collected_count: 0,
});
const six = [6, 5, 4, 3, 2, 1].map((id) =>
  entry(id, id === 1 ? "customers.added" : "customers.note_added", { details: { note: `Note ${id}` } }),
);
const answers = (more: Answers = {}): Answers => ({
  [`GET ${HARBOR}`]: harbor,
  [`GET ${HARBOR}/activity?limit=20`]: { items: six },
  [`GET ${HARBOR}/notes`]: { items: notes },
  [`GET ${HARBOR}/account`]: harborAccount,
  "GET /admin/invoices": invoicePage([]),
  [`GET ${INVOICES}`]: invoicePage([listedDraft], { limit: 20 }),
  [`GET ${YEAR}`]: invoicePage([listedDraft], { limit: 1 }),
  "GET /admin/payments": noPayments,
  "GET /admin/subscriptions": subscriptionList([]),
  "GET /admin/quotes": quoteList([]),
  [KEPT]: kept(),
  [AUTOPAY]: autopayOff(),
  "GET /admin/payments/autopay/juniper-ridge-veterinary": autopayOff(),
  "GET /admin/custom-fields": { items: [] },
  "GET /admin/credit-notes": noteList([]),
  [`GET ${HARBOR}/projects`]: { items: [] },
  ...more,
});

const Blank = { template: "<p>page</p>" };
async function open(at: string, me: Staff = admin, more: Answers = {}): Promise<Router> {
  useAdminSessionStore().me = me;
  answer(fetchMock, answers(more));
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/customers", name: "admin-customers", component: Blank },
      { path: "/customers/:slug", name: "admin-customer", component: CustomerView },
      { path: "/customers/:slug/invoices", name: "admin-customer-invoices", component: CustomerView },
      { path: "/customers/:slug/quotes", name: "admin-customer-quotes", component: CustomerView },
      { path: "/quotes/new", name: "admin-quote-new", component: Blank },
      { path: "/quotes/:number", name: "admin-quote", component: Blank },
      { path: "/quotes/:number/edit", name: "admin-quote-edit", component: Blank },
      { path: "/customers/:slug/subscriptions", name: "admin-customer-subscriptions", component: CustomerView },
      { path: "/subscriptions/new", name: "admin-subscription-new", component: Blank },
      { path: "/subscriptions/:id", name: "admin-subscription", component: Blank },
      { path: "/subscriptions/:id/edit", name: "admin-subscription-edit", component: Blank },
      { path: "/customers/:slug/payments", name: "admin-customer-payments", component: CustomerView },
      { path: "/customers/:slug/credit", name: "admin-customer-credit", component: CustomerView },
      { path: "/customers/:slug/payment-methods", name: "admin-customer-methods", component: CustomerView },
      { path: "/customers/:slug/people", name: "admin-customer-people", component: CustomerView },
      { path: "/customers/:slug/projects", name: "admin-customer-projects", component: CustomerView },
      { path: "/projects", name: "admin-projects", component: Blank },
      { path: "/projects/:id", name: "admin-project", component: Blank },
      { path: "/payments/new", name: "admin-payment-new", component: Blank },
      { path: "/payments/:number", name: "admin-payment", component: Blank },
      { path: "/credit-notes/new", name: "admin-credit-note-new", component: Blank },
      { path: "/credit-notes/:number", name: "admin-credit-note", component: Blank },
      { path: "/customers/:slug/notes", name: "admin-customer-notes", component: CustomerView },
      { path: "/invoices/new", name: "admin-invoice-new", component: Blank },
      { path: "/invoices/drafts/:id", name: "admin-invoice-draft", component: Blank },
      { path: "/customers/:slug/edit", name: "admin-customer-edit", component: Blank },
      { path: "/activity", name: "admin-activity", component: Blank },
      { path: "/invoices/:number", name: "admin-invoice", component: Blank },
      { path: "/:pathMatch(.*)*", name: "admin-not-found", component: { template: "<p>Page not found</p>" } },
    ],
  });
  await router.push(at);
  // Shown as the frame shows it: a customer's tabs are one page, and another customer's another.
  wrapper = mount(PageView, { global: { plugins: [router] } });
  await flushPromises();
  return router;
}

describe("a customer's page", () => {
  it("says who they are and where they stand, with the latest of what happened under their details", async () => {
    await open("/customers/harbor-pine-dental");
    expect(wrapper!.find("h1").text()).toBe("HPHarbor & Pine Dental");
    expect(wrapper!.find("h1 .bc-org").exists()).toBe(true);
    expect(wrapper!.find(".bc-sub").text()).toBe(
      "Dana Whitfield · billing@harborpine.example · Portland, ME · customer since Dec 2026",
    );
    expect(useTitleStore().own).toBe("Harbor & Pine Dental");
    expect(wrapper!.find(".bc-head .bc-acts a").attributes("href")).toBe("/customers/harbor-pine-dental/edit");
    const tabs = wrapper!.findAll(".bc-tabs a");
    // Credit, as drawn, has no count.
    expect(tabs.map((a) => a.text())).toEqual([
      "Overview",
      "Invoices 1",
      "Quotes 0",
      "Subscriptions 0",
      "Payments 0",
      "Credit",
      "Payment methods 1",
      "People 1",
      "Projects 0",
      "Notes",
    ]);
    expect(tabs[0]!.attributes("aria-current")).toBe("page");
    expect(tabs[1]!.attributes("href")).toBe("/customers/harbor-pine-dental/invoices");
    expect(tabs[2]!.attributes("href")).toBe("/customers/harbor-pine-dental/quotes");
    expect(tabs[3]!.attributes("href")).toBe("/customers/harbor-pine-dental/subscriptions");
    expect(tabs[4]!.attributes("href")).toBe("/customers/harbor-pine-dental/payments");
    expect(tabs[5]!.attributes("href")).toBe("/customers/harbor-pine-dental/credit");
    expect(tabs[6]!.attributes("href")).toBe("/customers/harbor-pine-dental/payment-methods");
    expect(tabs[7]!.attributes("href")).toBe("/customers/harbor-pine-dental/people");
    expect(tabs[8]!.attributes("href")).toBe("/customers/harbor-pine-dental/projects");
    expect(tabs[9]!.attributes("href")).toBe("/customers/harbor-pine-dental/notes");
    // The year's invoices are counted for the Invoices tab alone.
    expect(asked(fetchMock)).not.toContain(`GET ${YEAR}`);
    // Where they stand down the wide column: the balance, then the invoices open.
    expect(asked(fetchMock)).toContain(`GET ${HARBOR}/account`);
    const wide = wrapper!.get(".col-xl-8");
    expect(wide.get(".bc-label").text()).toBe("Balance due");
    expect(wide.get(".bc-figure").text()).toBe("$3,607.50");
    expect(wide.findAll("h2").map((h) => h.text())).toEqual(["Open invoices"]);
    expect(wide.findAll("tbody tr")).toHaveLength(2);
    // The details, and under them the latest of what happened, down the narrow one.
    const narrow = wrapper!.get(".col-xl-4");
    expect(narrow.findAll("h2").map((h) => h.text())).toEqual(["Details", "Activity"]);
    expect(wrapper!.findAll(".bc-tl li")).toHaveLength(4);
    expect(narrow.findAll(".card")[1]!.get(".bc-acts a").attributes("href")).toBe(
      "/customers/harbor-pine-dental/notes",
    );
    expect(wrapper!.find(".alert").exists()).toBe(false);
    // The search box lists it among what was opened lately.
    expect(localStorage.getItem(`${app.openedKey}-${sam.id}`)).toBe('["customer:harbor-pine-dental"]');
  });

  it("shows the latest quote waiting on them, under the invoices open, and says why it could not", async () => {
    await open("/customers/harbor-pine-dental", biller, { [`GET ${WAITING}`]: quoteList([harborQuote]) });
    const wide = wrapper!.get(".col-xl-8");
    expect(wide.findAll("h2").map((h) => h.text())).toEqual(["Open invoices", "Waiting on them Pending"]);
    expect(wide.get('a[href="/quotes/QUO-2026-0090"]').text()).toBe("Open");
    wrapper!.unmount();

    await open("/customers/harbor-pine-dental", biller, {
      [`GET ${WAITING}`]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".col-xl-8 .alert-danger").text()).toBe(
      "Something went wrong on the server. Try again in a moment.",
    );
  });

  it("shows Staff where the customer stands and their details, without asking what happened", async () => {
    await open("/customers/harbor-pine-dental", staff);
    expect(asked(fetchMock)).toEqual([
      `GET ${HARBOR}`,
      `GET ${HARBOR}/account`,
      `GET ${LATEST}`,
      `GET ${WAITING}`,
      SUBSCRIPTIONS,
      KEPT,
      AUTOPAY,
      `GET ${HARBOR}/projects`,
      `GET ${INVOICES}`,
      `GET ${QUOTES}`,
      `GET ${PAYMENTS}`,
      "GET /admin/custom-fields",
    ]);
    expect(wrapper!.find(".bc-tl").exists()).toBe(false);
    expect(wrapper!.get(".col-xl-8 .bc-label").text()).toBe("Balance due");
    expect(wrapper!.findAll(".col-xl-4 h2").map((h) => h.text())).toEqual(["Details"]);
  });

  it("says what they hold in the business's own fields under who their invoices go to, as drawn", async () => {
    await open("/customers/harbor-pine-dental", admin, {
      "GET /admin/custom-fields": { items: drawn() },
      [`GET ${HARBOR}`]: { ...harbor, fields: { account_manager: "Priya Nair", contract_renews: "2027-04-11" } },
    });
    const list = wrapper!.get('.col-xl-4 [data-test="custom-fields"]');
    expect(list.element.previousElementSibling!.textContent).toBe("Custom fields");
    expect(list.element.previousElementSibling!.previousElementSibling!.tagName).toBe("HR");
    // Those on customers alone, in the list's order.
    expect(list.findAll("dt").map((d) => d.text())).toEqual(["PO required", "Account manager", "Contract renews"]);
    expect(list.findAll("dd").map((d) => d.text())).toEqual(["No", "Priya Nair", "Apr 11, 2027"]);
  });

  it("says nothing of the business's own fields while there are none, and says when they could not be read", async () => {
    await open("/customers/harbor-pine-dental");
    expect(wrapper!.find('[data-test="custom-fields"]').exists()).toBe(false);
    expect(wrapper!.get(".col-xl-4").text()).not.toContain("Custom fields");
    wrapper!.unmount();
    await open("/customers/harbor-pine-dental", admin, {
      "GET /admin/custom-fields": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".col-xl-4 .alert-danger").text()).toBe(
      "Something went wrong on the server. Try again in a moment.",
    );
  });

  it("leaves the open invoices out while none is, and says when where they stand could not be read", async () => {
    await open("/customers/harbor-pine-dental", admin, {
      [`GET ${HARBOR}/account`]: { ...harborAccount, owed: [], late: [], open: [], next_due: "", overdue: 0 },
    });
    const wide = wrapper!.get(".col-xl-8");
    expect(wide.get(".bc-figure").text()).toBe("$0.00");
    expect(wide.get("p.small").text()).toBe("No open invoices · nothing overdue");
    expect(wide.find("h2").exists()).toBe(false);
    wrapper!.unmount();
    await open("/customers/harbor-pine-dental", admin, {
      [`GET ${HARBOR}/account`]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".col-xl-8 .alert-danger").text()).toBe(
      "Something went wrong on the server. Try again in a moment.",
    );
    expect(wrapper!.find(".bc-figure").exists()).toBe(false);
  });

  it("has the notes beside everything that happened on its Notes tab, and says a new note there", async () => {
    await open("/customers/harbor-pine-dental/notes");
    expect(wrapper!.findAll(".bc-tabs a")[9]!.attributes("aria-current")).toBe("page");
    expect(wrapper!.find(".col-xl-6 h2").text()).toBe("Notes");
    expect(wrapper!.findAll(".bc-tl li")).toHaveLength(6);
    // The whole trail about them is on the Activity page, from the first entry.
    const all = wrapper!.findAll(".col-xl-6")[1]!.get(".bc-acts a");
    expect(all.text()).toBe("All activity");
    expect(all.attributes("href")).toBe("/activity?customer=harbor-pine-dental&when=any");
    answer(
      fetchMock,
      answers({
        [`POST ${HARBOR}/notes`]: () => json(notes[0], 201),
        [`GET ${HARBOR}/activity?limit=20`]: {
          items: [entry(7, "customers.note_added", { details: { note: "Pays by check." } }), ...six],
        },
      }),
    );
    await wrapper!.find("textarea").setValue("Pays by check.");
    await wrapper!.find("form").trigger("submit");
    await flushPromises();
    expect(wrapper!.findAll(".bc-tl li")).toHaveLength(7);
  });

  it("has a Notes tab without the activity for Staff, wider, and asks nothing more when a note is written", async () => {
    await open("/customers/harbor-pine-dental/notes", staff, { [`POST ${HARBOR}/notes`]: () => json(notes[0], 201) });
    expect(wrapper!.find(".col-xl-8 h2").text()).toBe("Notes");
    await wrapper!.find("textarea").setValue("Pays by check.");
    await wrapper!.find("form").trigger("submit");
    await flushPromises();
    expect(asked(fetchMock).filter((a) => a.includes("activity"))).toEqual([]);
  });

  it("says a customer is archived, and brings them back", async () => {
    const archived = { ...harbor, archived_at: "2026-12-07T16:00:00Z" };
    await open("/customers/harbor-pine-dental", admin, {
      [`GET ${HARBOR}`]: archived,
      [`DELETE ${HARBOR}/archive`]: harbor,
    });
    const alert = wrapper!.find(".alert-warning");
    expect(alert.text()).toContain("Archived on Dec 7.");
    expect(alert.text()).toContain("Harbor & Pine Dental is off the lists, with everything kept.");
    expect(alert.classes()).toContain("bc-alert-acts");
    await alert.find("button").trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain(`DELETE ${HARBOR}/archive`);
    expect(wrapper!.find(".alert-warning").exists()).toBe(false);
    expect(useToastsStore().items.map((t) => t.message)).toEqual(["Harbor & Pine Dental is back on the lists."]);
    expect(asked(fetchMock).filter((a) => a.includes("activity"))).toHaveLength(2);
  });

  it("says when bringing them back failed, and brings Staff's back without asking what happened", async () => {
    const archived = { ...harbor, archived_at: "2026-12-07T16:00:00Z" };
    await open("/customers/harbor-pine-dental", staff, {
      [`GET ${HARBOR}`]: archived,
      [`DELETE ${HARBOR}/archive`]: () => json({ error: "You may not do that.", code: "forbidden" }, 403),
    });
    await wrapper!.find(".alert-warning button").trigger("click");
    await flushPromises();
    expect(wrapper!.find(".alert-warning .text-danger").text()).toBe("You may not do that.");
    answer(fetchMock, answers({ [`GET ${HARBOR}`]: archived, [`DELETE ${HARBOR}/archive`]: harbor }));
    await wrapper!.find(".alert-warning button").trigger("click");
    await flushPromises();
    expect(asked(fetchMock).filter((a) => a.includes("activity"))).toEqual([]);
  });

  it("shows a viewer the customer without Edit or Bring back", async () => {
    await open("/customers/harbor-pine-dental", viewer, {
      [`GET ${HARBOR}`]: { ...harbor, archived_at: "2026-12-07T16:00:00Z" },
    });
    expect(wrapper!.find(".bc-head .bc-acts").exists()).toBe(false);
    expect(wrapper!.find(".alert-warning button").exists()).toBe(false);
    expect(wrapper!.find(".alert-warning").classes()).not.toContain("bc-alert-acts");
  });

  it("is the not-found page, at the address asked for, for a customer nobody has", async () => {
    const router = await open("/customers/nobody?from=search#notes", admin, {
      "GET /admin/customers/nobody": () => json({ error: "There is no customer nobody.", code: "not_found" }, 404),
      "GET /admin/customers/nobody/activity?limit=20": () =>
        json({ error: "There is no customer nobody.", code: "not_found" }, 404),
    });
    expect(router.currentRoute.value.name).toBe("admin-not-found");
    expect(router.currentRoute.value.fullPath).toBe("/customers/nobody?from=search#notes");
    expect(wrapper!.text()).toBe("Page not found");
  });

  it("says when the customer could not be read, and when what happened could not", async () => {
    await open("/customers/harbor-pine-dental", admin, {
      [`GET ${HARBOR}/activity?limit=20`]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.find(".col-xl-4 .alert-danger").text()).toBe(
      "Something went wrong on the server. Try again in a moment.",
    );
    wrapper!.unmount();
    await open("/customers/harbor-pine-dental", admin, {
      [`GET ${HARBOR}`]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.find(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find("h1").exists()).toBe(false);
  });

  it("says when nothing has happened yet, on either tab", async () => {
    const router = await open("/customers/harbor-pine-dental", admin, {
      [`GET ${HARBOR}/activity?limit=20`]: { items: [] },
    });
    expect(wrapper!.find(".col-xl-4").text()).toContain("Nothing has happened yet.");
    await router.push("/customers/harbor-pine-dental/notes");
    await flushPromises();
    expect(wrapper!.find(".col-xl-6 + .col-xl-6").text()).toContain("Nothing has happened yet.");
  });

  it("says when what happened could not be read on the Notes tab", async () => {
    await open("/customers/harbor-pine-dental/notes", admin, {
      [`GET ${HARBOR}/activity?limit=20`]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.find(".col-xl-6 + .col-xl-6 .alert-danger").text()).toBe(
      "Something went wrong on the server. Try again in a moment.",
    );
  });

  it("reads another customer when the address names them, without reading again for a tab", async () => {
    const router = await open("/customers/harbor-pine-dental", admin, {
      "GET /admin/customers/juniper-ridge-veterinary": {
        ...harbor,
        slug: "juniper-ridge-veterinary",
        name: "Juniper Ridge Veterinary",
      },
      "GET /admin/customers/juniper-ridge-veterinary/activity?limit=20": { items: [] },
    });
    await router.push("/customers/harbor-pine-dental/notes");
    await flushPromises();
    expect(asked(fetchMock).filter((a) => a === `GET ${HARBOR}`)).toHaveLength(1);
    await router.push("/customers/juniper-ridge-veterinary");
    await flushPromises();
    expect(wrapper!.find("h1").text()).toBe("JRJuniper Ridge Veterinary");
  });

  it("has every invoice written to them on its Invoices tab, under how many are dated this year", async () => {
    await open("/customers/harbor-pine-dental/invoices", biller);
    expect(wrapper!.findAll(".bc-tabs a")[1]!.attributes("aria-current")).toBe("page");
    const card = wrapper!.get(".card");
    expect(card.get("h2").text()).toBe("1 invoice this year");
    // And under that, what they were billed this year and what is open now.
    expect(card.get(".card-header .bc-sub").text()).toBe("$9,450.00 billed · $3,607.50 open");
    const row = card.get("tbody tr");
    expect(row.text()).toContain("No number yet");
    expect(row.text()).toContain("Website care, December");
    // Their own invoices need no column saying whose they are.
    expect(card.text()).not.toContain("Harbor & Pine Dental");
    expect(row.get("a").attributes("href")).toBe("/invoices/drafts/4");
    expect(asked(fetchMock)).toContain(`GET ${YEAR}`);
  });

  it("starts an invoice to them from the head and the tab, for the roles that write invoices", async () => {
    await open("/customers/harbor-pine-dental/invoices", biller);
    const head = wrapper!.findAll(".bc-head .bc-acts a");
    expect(head.map((a) => a.text())).toEqual(["Edit", "New invoice"]);
    expect(head[1]!.attributes("href")).toBe("/invoices/new?customer=harbor-pine-dental");
    expect(head[1]!.classes()).toContain("btn-primary");
    const tab = wrapper!.findAll(".card .bc-acts a");
    expect(tab.map((a) => a.text())).toEqual(["Statement", "New invoice"]);
    expect(tab[1]!.attributes("href")).toBe("/invoices/new?customer=harbor-pine-dental");
    wrapper!.unmount();

    // An admin who writes no invoices has Edit alone; a role that writes them but changes no customers, New invoice.
    await open("/customers/harbor-pine-dental/invoices", admin);
    expect(wrapper!.findAll(".bc-head .bc-acts a").map((a) => a.text())).toEqual(["Edit"]);
    expect(wrapper!.findAll(".card .bc-acts a").map((a) => a.text())).toEqual(["Statement"]);
    wrapper!.unmount();
    await open("/customers/harbor-pine-dental", { ...viewer, permissions: [...viewer.permissions, "documents.write"] });
    expect(wrapper!.findAll(".bc-head .bc-acts a").map((a) => a.text())).toEqual(["New invoice"]);
  });

  it("starts no invoice to an archived customer", async () => {
    await open("/customers/harbor-pine-dental/invoices", biller, {
      [`GET ${HARBOR}`]: { ...harbor, archived_at: "2026-12-07T16:00:00Z" },
    });
    expect(wrapper!.findAll(".bc-head .bc-acts a").map((a) => a.text())).toEqual(["Edit"]);
    expect(wrapper!.findAll(".card .bc-acts a").map((a) => a.text())).toEqual(["Statement"]);
  });

  it("views their portal as their contact sees it, from the head, for the roles that may", async () => {
    await open(
      "/customers/harbor-pine-dental",
      { ...admin, permissions: [...admin.permissions, "customers.view_as"] },
      {
        [`POST ${HARBOR}/views`]: () => json({ ends_at: "2026-12-08T18:00:00Z" }, 201),
      },
    );
    const view = wrapper!.get(".bc-head .bc-acts button");
    expect(view.text()).toBe("View as customer");
    expect(view.find(".bi-eye").exists()).toBe(true);
    expect(view.element.nextElementSibling!.textContent).toContain("Edit");
    await view.trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain(`POST ${HARBOR}/views`);
    expect(leaveFor).toHaveBeenCalledWith("/");
  });

  it("takes the view's ticket to the portal's own address when admin has another", async () => {
    document.head.innerHTML = '<meta name="billcycle-site" content="https://billing.fjord.example" />';
    await open(
      "/customers/harbor-pine-dental",
      { ...admin, permissions: [...admin.permissions, "customers.view_as"] },
      {
        [`POST ${HARBOR}/views`]: () => json({ ends_at: "2026-12-08T18:00:00Z", ticket: "a-ticket" }, 201),
      },
    );
    await wrapper!.get(".bc-head .bc-acts button").trigger("click");
    await flushPromises();
    expect(leaveFor).toHaveBeenCalledWith("https://billing.fjord.example/sign-in/view?to=%2F#a-ticket");
    document.head.innerHTML = "";
  });

  it("says when their portal could not be opened, and stays", async () => {
    await open(
      "/customers/harbor-pine-dental",
      { ...viewer, permissions: [...viewer.permissions, "customers.view_as"] },
      {
        [`POST ${HARBOR}/views`]: () =>
          json({ error: "Harbor & Pine Dental is archived, so their portal is closed.", code: "conflict" }, 409),
      },
    );
    // A viewer who may view the portal has it alone in the head.
    expect(wrapper!.findAll(".bc-head .bc-acts > *").map((e) => e.text())).toEqual(["View as customer"]);
    await wrapper!.get(".bc-head .bc-acts button").trigger("click");
    await flushPromises();
    expect(useToastsStore().items.at(-1)).toMatchObject({
      kind: "danger",
      message: "Harbor & Pine Dental is archived, so their portal is closed.",
    });
    expect(leaveFor).not.toHaveBeenCalled();
  });

  it("views no archived customer's portal, nor offers it to a role that may not", async () => {
    const may: Staff = { ...admin, permissions: [...admin.permissions, "customers.view_as"] };
    await open("/customers/harbor-pine-dental", may, {
      [`GET ${HARBOR}`]: { ...harbor, archived_at: "2026-12-07T16:00:00Z" },
    });
    expect(wrapper!.find(".bc-head .bc-acts button").exists()).toBe(false);
    wrapper!.unmount();
    await open("/customers/harbor-pine-dental", admin);
    expect(wrapper!.find(".bc-head .bc-acts button").exists()).toBe(false);
  });

  it("offers no view of a portal nobody at the customer can sign in to", async () => {
    const may: Staff = { ...admin, permissions: [...admin.permissions, "customers.view_as"] };
    await open("/customers/harbor-pine-dental", may, {
      [`GET ${HARBOR}`]: { ...harbor, portal: { ...harbor.portal, people: 2, signers: 0 } },
    });
    expect(wrapper!.find(".bc-head .bc-acts button").exists()).toBe(false);
    expect(wrapper!.findAll(".bc-head .bc-acts a").map((a) => a.text())).toEqual(["Edit"]);
  });

  it("opens their statement as its PDF, in a tab of its own, for everybody who sees them", async () => {
    await open("/customers/harbor-pine-dental/invoices", viewer);
    const statement = wrapper!.get(".card .bc-acts a");
    expect(statement.text()).toBe("Statement");
    expect(statement.attributes("href")).toBe("/api/v1/admin/customers/harbor-pine-dental/statement");
    expect(statement.attributes("target")).toBe("_blank");
    expect(statement.attributes("rel")).toBe("noopener");
    expect(statement.classes()).toContain("btn-outline-secondary");
    expect(statement.find(".bi-file-earmark-text").exists()).toBe(true);
  });

  it("says when they have no invoices yet", async () => {
    await open("/customers/harbor-pine-dental/invoices", admin, {
      [`GET ${INVOICES}`]: invoicePage([], { limit: 20 }),
      [`GET ${YEAR}`]: invoicePage([], { limit: 1 }),
      [`GET ${HARBOR}/account`]: { ...harborAccount, owed: [], late: [], billed: [], open: [] },
    });
    expect(wrapper!.findAll(".bc-tabs a")[1]!.text()).toBe("Invoices 0");
    const card = wrapper!.get(".card");
    expect(card.get("h2").text()).toBe("0 invoices this year");
    // Nothing billed nor open is nothing in their currency.
    expect(card.get(".card-header .bc-sub").text()).toBe("$0.00 billed · $0.00 open");
    expect(card.get(".bc-empty-title").text()).toBe("No invoices yet");
    expect(card.text()).toContain("Invoices written to Harbor & Pine Dental are listed here, drafts and sent alike.");
    expect(card.find("table").exists()).toBe(false);
  });

  it("ends a tab that fits one page with its last row, as drawn", async () => {
    await open("/customers/harbor-pine-dental/invoices");
    const card = wrapper!.get(".card");
    expect(card.findAll("tbody tr")).toHaveLength(1);
    expect(card.text()).not.toContain("1 of 1 invoice");
    expect(card.find(".pagination").exists()).toBe(false);
  });

  it("titles the card plainly until the year's are counted, and pages through the rest", async () => {
    const many = Array.from({ length: 20 }, (_, i) => ({ ...listedDraft, id: 100 + i }));
    let yearAnswered: (r: Response) => void = () => {};
    await open("/customers/harbor-pine-dental/invoices", admin, {
      [`GET ${INVOICES}`]: invoicePage(many, { limit: 20, total: 45 }),
      [`GET ${YEAR}`]: () => new Promise<Response>((resolve) => (yearAnswered = resolve)) as unknown as Response,
      "GET /admin/invoices?customer=harbor-pine-dental&when=any-time&limit=20&offset=20": invoicePage(
        many.slice(0, 5),
        { limit: 20, offset: 20, total: 45 },
      ),
    });
    expect(wrapper!.get(".card h2").text()).toBe("Invoices");
    expect(wrapper!.findAll(".bc-tabs a")[1]!.text()).toBe("Invoices 45");
    expect(wrapper!.findAll("tbody tr")).toHaveLength(20);
    // Past a page, the tab ends with the line under every list.
    expect(wrapper!.get(".card").text()).toContain("20 of 45 invoices");
    await wrapper!.get('.card button[aria-label="Next page"]').trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain(
      "GET /admin/invoices?customer=harbor-pine-dental&when=any-time&limit=20&offset=20",
    );
    expect(wrapper!.findAll("tbody tr")).toHaveLength(5);
    yearAnswered(new Response(JSON.stringify(invoicePage([], { total: 12 })), { status: 200 }));
    await flushPromises();
    expect(wrapper!.get(".card h2").text()).toBe("12 invoices this year");
  });

  it("counts the year's once, however often the tab is opened", async () => {
    const router = await open("/customers/harbor-pine-dental");
    const years = () => asked(fetchMock).filter((a) => a.startsWith("GET /admin/invoices") && a.endsWith("&limit=1"));
    expect(years()).toEqual([]);
    await router.push("/customers/harbor-pine-dental/invoices");
    await flushPromises();
    expect(years()).toEqual([`GET ${YEAR}`]);
    await router.push("/customers/harbor-pine-dental/notes");
    await flushPromises();
    await router.push("/customers/harbor-pine-dental/invoices");
    await flushPromises();
    expect(years()).toEqual([`GET ${YEAR}`]);
  });

  it("says when their invoices could not be read", async () => {
    await open("/customers/harbor-pine-dental/invoices", admin, {
      [`GET ${INVOICES}`]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find(".card").exists()).toBe(false);
  });
});

describe("a customer's quotes", () => {
  // Harbor & Pine Dental's quotes: one waiting on them, one approved and a draft.
  const theirs = quoteList([harborQuote, maple, northwind], {
    counts: { all: 3, draft: 1, pending: 1, approved: 1, declined: 0, expired: 0, this_year: 3 },
  });
  const card = () => wrapper!.get(".card");

  it("has every quote written to them on its Quotes tab, under how many were approved and wait on them", async () => {
    await open("/customers/harbor-pine-dental/quotes", biller, { [`GET ${QUOTES}`]: theirs });
    const tab = wrapper!.findAll(".bc-tabs a")[2]!;
    expect(tab.text()).toBe("Quotes 3");
    expect(tab.attributes("aria-current")).toBe("page");
    expect(card().get("h2").text()).toBe("3 quotes");
    expect(card().get(".card-header .bc-sub").text()).toBe("1 approved, 1 waiting");
    // Their own quotes need no column saying whose they are, nor how soon one runs out.
    expect(
      card()
        .findAll("th")
        .map((th) => th.text()),
    ).toEqual(["Quote", "Sent", "Valid until", "One-time", "Monthly", "Status"]);
    expect(card().findAll("tbody tr")[0]!.findAll("td")[2]!.text()).toBe("Dec 30");
    const link = card().get(".bc-acts a");
    expect(link.text()).toBe("New quote");
    expect(link.attributes("href")).toBe("/quotes/new?customer=harbor-pine-dental");
    expect(link.classes()).toContain("btn-outline-secondary");
    // A draft opens in the editor.
    expect(card().get("tbody tr:last-child a").attributes("href")).toBe("/quotes/QUO-2026-0093/edit");
  });

  it("starts no quote for a role that writes none, nor to an archived customer", async () => {
    await open("/customers/harbor-pine-dental/quotes", admin, { [`GET ${QUOTES}`]: theirs });
    expect(card().find(".bc-acts").exists()).toBe(false);
    wrapper!.unmount();
    await open("/customers/harbor-pine-dental/quotes", biller, {
      [`GET ${QUOTES}`]: theirs,
      [`GET ${HARBOR}`]: { ...harbor, archived_at: "2026-12-07T16:00:00Z" },
    });
    expect(card().find(".bc-acts").exists()).toBe(false);
  });

  it("says when they have no quotes yet", async () => {
    await open("/customers/harbor-pine-dental/quotes", biller);
    expect(wrapper!.findAll(".bc-tabs a")[2]!.text()).toBe("Quotes 0");
    expect(card().get("h2").text()).toBe("Quotes");
    expect(card().find(".card-header .bc-sub").exists()).toBe(false);
    expect(card().get(".bc-empty-title").text()).toBe("No quotes yet");
    expect(card().text()).toContain("Quotes written to Harbor & Pine Dental are listed here, drafts and sent alike.");
    expect(card().find("table").exists()).toBe(false);
    expect(card().get(".bc-acts a").text()).toBe("New quote");
  });

  it("pages through the rest", async () => {
    const many = Array.from({ length: 20 }, (_, i) => ({ ...northwind, number: `QUO-2026-${1000 + i}` }));
    await open("/customers/harbor-pine-dental/quotes", admin, {
      [`GET ${QUOTES}`]: quoteList(many, { total: 45 }),
      "GET /admin/quotes?customer=harbor-pine-dental&when=any-time&limit=20&offset=20": quoteList(many.slice(0, 5), {
        offset: 20,
        total: 45,
      }),
    });
    expect(card().get("h2").text()).toBe("45 quotes");
    expect(wrapper!.findAll("tbody tr")).toHaveLength(20);
    await card().get('button[aria-label="Next page"]').trigger("click");
    await flushPromises();
    expect(wrapper!.findAll("tbody tr")).toHaveLength(5);
  });

  it("says when their quotes could not be read", async () => {
    await open("/customers/harbor-pine-dental/quotes", admin, {
      [`GET ${QUOTES}`]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find(".card").exists()).toBe(false);
  });
});

describe("a customer's payments", () => {
  const harborRef = { slug: "harbor-pine-dental", name: "Harbor & Pine Dental" };
  const check: Listed = { ...listedCheck, customer: harborRef };
  const transfer: Listed = {
    ...check,
    number: "PAY-2026-0398",
    receipt: "RCT-2026-0398",
    received_on: "2026-11-02",
    method: "transfer",
    reference: "",
    recorded_by: "Lee Chen",
    amount: 334375,
  };
  const theirs = paymentPage([check, transfer], {
    limit: 20,
    this_year: 2,
    this_year_autopay: 0,
    this_year_by_hand: 2,
    paid: [{ currency: "USD", amount: 450000 }],
    fees: [{ currency: "USD", amount: 0 }],
    collected: [{ currency: "USD", amount: 115625 }],
    collected_count: 1,
  });
  const recorder: Staff = { ...admin, permissions: [...admin.permissions, "payments.record"] };

  it("lists the latest on the Overview, each opening its page, with a way to all of them", async () => {
    await open("/customers/harbor-pine-dental", admin, {
      [`GET ${LATEST}`]: paymentPage([check, transfer], { limit: 3 }),
      [`GET ${PAYMENTS}`]: theirs,
    });
    const wide = wrapper!.get(".col-xl-8");
    expect(wide.findAll("h2").map((h) => h.text())).toEqual(["Open invoices", "Recent payments"]);
    const card = wide.findAll(".card").at(-1)!;
    expect(card.get(".bc-acts a").attributes("href")).toBe("/customers/harbor-pine-dental/payments");
    expect(
      card
        .findAll(".list-group-item")
        .map((row) => [
          row.attributes("href"),
          row.get(".bc-brand i").classes(),
          row.get(".fw-semibold").text(),
          row.get(".small").text(),
          row.get(".bc-badge").text(),
        ]),
    ).toEqual([
      [
        "/payments/PAY-2026-0414",
        ["bi", "bi-envelope-paper"],
        "$1,156.25",
        "Dec 6, 2026 · PAY-2026-0414 · recorded by Sam Ortiz",
        "Succeeded",
      ],
      [
        "/payments/PAY-2026-0398",
        ["bi", "bi-arrow-left-right"],
        "$3,343.75",
        "Nov 2, 2026 · PAY-2026-0398 · recorded by Lee Chen",
        "Succeeded",
      ],
    ]);
    expect(wrapper!.findAll(".bc-tabs a")[4]!.text()).toBe("Payments 2");
  });

  it("marks a payment made online by its card, and says it was paid online, with its fee on top, as drawn", async () => {
    await open("/customers/harbor-pine-dental", admin, {
      [`GET ${LATEST}`]: paymentPage(
        [
          listedOnline,
          { ...listedOnline, number: "PAY-2026-0413", method: "paypal", card: "", last4: "", fee: 3150 },
          { ...listedOnline, number: "PAY-2026-0395", autopay: true },
        ],
        { limit: 3 },
      ),
      [`GET ${PAYMENTS}`]: theirs,
    });
    const rows = wrapper!.get(".col-xl-8").findAll(".card").at(-1)!.findAll(".list-group-item");
    expect(
      rows.map((row) => [
        row.get(".bc-brand").text(),
        row.get(".fw-semibold").text(),
        row.get(".fw-semibold .small").text(),
        row.get(".d-block.small").text(),
      ]),
    ).toEqual([
      ["VISA", "$950.00 + $28.50 card fee", "+ $28.50 card fee", "Dec 1, 2026 · PAY-2026-0398 · paid online"],
      ["", "$950.00 + $31.50 PayPal fee", "+ $31.50 PayPal fee", "Dec 1, 2026 · PAY-2026-0413 · paid online"],
      ["VISA", "$950.00 + $28.50 card fee", "+ $28.50 card fee", "Dec 1, 2026 · PAY-2026-0395 · autopay"],
    ]);
    expect(rows[1]!.find(".bc-brand .bi-paypal").exists()).toBe(true);
  });

  it("says who charged a payment to the customer's saved card", async () => {
    await open("/customers/harbor-pine-dental", admin, {
      [`GET ${LATEST}`]: paymentPage([{ ...listedOnline, recorded_by: "Sam Ortiz" }], { limit: 3 }),
      [`GET ${PAYMENTS}`]: theirs,
    });
    const row = wrapper!.get(".col-xl-8").findAll(".card").at(-1)!.get(".list-group-item");
    expect(row.get(".d-block.small").text()).toBe("Dec 1, 2026 · PAY-2026-0398 · charged by Sam Ortiz");
  });

  it("leaves the latest out while there are none, and says when they could not be read", async () => {
    await open("/customers/harbor-pine-dental");
    expect(
      wrapper!
        .get(".col-xl-8")
        .findAll("h2")
        .map((h) => h.text()),
    ).toEqual(["Open invoices"]);
    wrapper!.unmount();
    await open("/customers/harbor-pine-dental", admin, {
      [`GET ${LATEST}`]: () => json({ error: "The database did not answer.", code: "unavailable" }, 503),
    });
    expect(wrapper!.get(".col-xl-8 .alert-danger").text()).toBe("The database did not answer.");
  });

  it("offers Record a payment with the balance to a role that records payments, for a customer not archived", async () => {
    const record = () =>
      wrapper!
        .get(".col-xl-8 .card")
        .findAll("a.btn")
        .map((b) => [b.text(), b.attributes("href"), b.classes("btn-primary")]);
    await open("/customers/harbor-pine-dental", recorder);
    expect(record()).toEqual([
      ["Record a payment", "/payments/new?customer=harbor-pine-dental", true],
      ["Statement", "/api/v1/admin/customers/harbor-pine-dental/statement", false],
    ]);
    wrapper!.unmount();
    await open("/customers/harbor-pine-dental", admin);
    expect(record().map(([words]) => words)).toEqual(["Statement"]);
    wrapper!.unmount();
    await open("/customers/harbor-pine-dental", recorder, {
      [`GET ${HARBOR}`]: { ...harbor, archived_at: "2026-12-07T16:00:00Z" },
    });
    expect(record().map(([words]) => words)).toEqual(["Statement"]);
  });

  it("sends them a statement for a role that sends invoices, archived or not, and says who it went to", async () => {
    const statements = `${HARBOR}/statements`;
    const email = { to: ["a@h.example"], subject: "Yours", message: "Hi.", from: "2026-11-01", today: "2026-12-08" };
    await open("/customers/harbor-pine-dental", biller, {
      [`GET ${HARBOR}`]: { ...harbor, archived_at: "2026-12-07T16:00:00Z" },
      [`GET ${HARBOR}/statement/outgoing`]: email,
      [`POST ${statements}`]: {
        id: 7,
        to: ["ap@harborpine.example", "dana@harborpine.example"],
        from: "2026-11-01",
        until: "2026-12-08",
      },
    });
    const card = wrapper!.get(".col-xl-8 .card");
    expect(card.findAll("a.btn")).toHaveLength(0);
    const button = card.get("button.btn");
    expect(button.text()).toBe("Send a statement");
    expect(button.find(".bi-file-earmark-text").exists()).toBe(true);
    const modal = document.body.querySelector(".modal")!;
    const shown = new Promise((resolve) => modal.addEventListener("shown.bs.modal", resolve, { once: true }));
    await button.trigger("click");
    await shown;
    await flushPromises();
    const reads = asked(fetchMock).filter((a) => a.includes("/activity")).length;
    const hidden = new Promise((resolve) => modal.addEventListener("hidden.bs.modal", resolve, { once: true }));
    modal.querySelector("form")!.dispatchEvent(new Event("submit"));
    await hidden;
    await flushPromises();
    expect(notices()).toEqual(["Sent the statement to ap@harborpine.example and dana@harborpine.example."]);
    expect(asked(fetchMock).filter((a) => a.includes("/activity"))).toHaveLength(reads + 1);
  });

  it("has every payment from them on its Payments tab, under what this year's brought in", async () => {
    await open("/customers/harbor-pine-dental/payments", recorder, { [`GET ${PAYMENTS}`]: theirs });
    expect(wrapper!.findAll(".bc-tabs a")[4]!.attributes("aria-current")).toBe("page");
    const card = wrapper!.get(".card");
    expect(card.get("h2").text()).toBe("$4,500.00 paid this year");
    expect(card.get(".bc-sub").text()).toBe("2 payments this year");
    const make = card.get(".bc-acts a");
    expect([make.text(), make.attributes("href")]).toEqual([
      "Record a payment",
      "/payments/new?customer=harbor-pine-dental",
    ]);
    // Their own list names nobody else, and on a phone says the day each came in under its number.
    expect(card.findAll("th").map((th) => th.text())).toEqual([
      "Payment",
      "Date",
      "Method",
      "Amount",
      "Fee",
      "Status",
      "Receipt",
    ]);
    expect(card.findAll("tbody tr").map((tr) => tr.get(".bc-cell-sub").text())).toEqual([
      "Dec 6 · Recorded by Sam Ortiz",
      "Nov 2 · Recorded by Lee Chen",
    ]);
    // Each payment's receipt opens as a PDF, its number heard after the word.
    expect(card.findAll("tbody td:last-child a").map((a) => [a.text(), a.attributes("href")])).toEqual([
      ["Receipt RCT-2026-0414", "/api/v1/admin/payments/PAY-2026-0414/receipt"],
      ["Receipt RCT-2026-0398", "/api/v1/admin/payments/PAY-2026-0398/receipt"],
    ]);
    expect(card.find(".pagination").exists()).toBe(false);
    wrapper!.unmount();
    await open("/customers/harbor-pine-dental/payments", admin, { [`GET ${PAYMENTS}`]: theirs });
    expect(wrapper!.get(".card").find(".bc-acts").exists()).toBe(false);
  });

  it("says how this year's payments came, when all came by autopay or some online and some recorded, and their fees", async () => {
    const cases = [
      {
        name: "all by autopay",
        n: 12,
        autopay: 12,
        byHand: 0,
        fees: [1420],
        want: "12 payments this year, all by autopay · $14.20 in processing fees",
      },
      { name: "one, by autopay", n: 1, autopay: 1, byHand: 0, fees: [0], want: "1 payment this year, by autopay" },
      {
        name: "online and recorded",
        n: 5,
        autopay: 2,
        byHand: 1,
        fees: [0],
        want: "5 payments this year, online and recorded",
      },
      { name: "all recorded", n: 2, autopay: 0, byHand: 2, fees: [0], want: "2 payments this year" },
      {
        name: "all online, not all by autopay",
        n: 3,
        autopay: 1,
        byHand: 0,
        fees: [930],
        want: "3 payments this year · $9.30 in processing fees",
      },
    ];
    for (const c of cases) {
      await open("/customers/harbor-pine-dental/payments", admin, {
        [`GET ${PAYMENTS}`]: paymentPage([check], {
          this_year: c.n,
          this_year_autopay: c.autopay,
          this_year_by_hand: c.byHand,
          fees: c.fees.map((amount) => ({ currency: "USD", amount })),
        }),
      });
      expect(wrapper!.get(".card .bc-sub").text(), c.name).toBe(c.want);
      wrapper!.unmount();
    }
    // Fees in another currency follow the customer's own.
    await open("/customers/harbor-pine-dental/payments", admin, {
      [`GET ${PAYMENTS}`]: paymentPage([check], {
        this_year: 3,
        this_year_autopay: 3,
        this_year_by_hand: 0,
        fees: [
          { currency: "USD", amount: 1420 },
          { currency: "EUR", amount: 300 },
        ],
      }),
    });
    expect(wrapper!.get(".card .bc-sub").text()).toBe(
      "3 payments this year, all by autopay · $14.20 + €3.00 in processing fees",
    );
  });

  it("says when they have no payments yet, and when their payments could not be read", async () => {
    await open("/customers/harbor-pine-dental/payments");
    const card = wrapper!.get(".card");
    expect([card.get("h2").text(), card.get(".bc-sub").text()]).toEqual([
      "$0.00 paid this year",
      "No payments this year",
    ]);
    expect(card.get(".bc-empty-title").text()).toBe("No payments yet");
    expect(card.get(".bc-empty p").text()).toBe(
      "Payments from Harbor & Pine Dental are listed here, with what each paid.",
    );
    wrapper!.unmount();
    await open("/customers/harbor-pine-dental/payments", admin, {
      [`GET ${PAYMENTS}`]: () => json({ error: "The database did not answer.", code: "unavailable" }, 503),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("The database did not answer.");
  });

  it("pages through their payments", async () => {
    const many = Array.from({ length: 20 }, (_, i) => ({
      ...check,
      number: `PAY-2026-${String(i + 1).padStart(4, "0")}`,
    }));
    await open("/customers/harbor-pine-dental/payments", admin, {
      [`GET ${PAYMENTS}`]: paymentPage(many, { limit: 20, total: 45 }),
    });
    expect(wrapper!.findAll(".bc-tabs a")[4]!.text()).toBe("Payments 45");
    await wrapper!.get('.card button[aria-label="Next page"]').trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain(
      "GET /admin/payments?customer=harbor-pine-dental&when=any-time&limit=20&offset=20",
    );
  });
});

describe("a customer's subscriptions", () => {
  const TAB = "/customers/harbor-pine-dental/subscriptions";
  // A member of Billing, who sends invoices, and so makes and changes subscriptions.
  const sender: Staff = { ...admin, role: "billing", permissions: ["customers.read", "invoices.send"] };
  const three = subscriptionList([
    listed(7),
    listed(8, {
      status: "paused",
      name: "Backups",
      every_count: 2,
      every_unit: "weeks",
      on_day: 0,
      next_run_on: "2027-02-05",
      send_itself: false,
      this_year: 1,
    }),
    listed(9, { status: "ended", name: "Old retainer", next_run_on: null, this_year: 12 }),
  ]);
  const items = () => wrapper!.findAll(".card-body > .d-flex");

  it("lists each of theirs, with what it bills, how often and when next, what it issued this year, and how each invoice goes", async () => {
    await open(TAB, sender, { [SUBSCRIPTIONS]: three });
    const tab = wrapper!.findAll(".bc-tabs a")[3]!;
    expect([tab.text(), tab.attributes("aria-current")]).toEqual(["Subscriptions 3", "page"]);
    const card = wrapper!.get(".card");
    expect(card.get(".card-header h2").text()).toBe("Subscriptions");
    const make = card.get(".card-header .bc-acts a");
    expect([make.text(), make.attributes("href")]).toEqual([
      "New subscription",
      "/subscriptions/new?customer=harbor-pine-dental",
    ]);
    expect(
      items().map((i) => [
        i.get(".fw-semibold").text(),
        i.get(".bc-badge").text(),
        i.get(".small.text-body-secondary").text(),
        i.find(".small.mt-2").exists() ? i.get(".small.mt-2").text() : "",
        i.findAll("a").map((a) => [a.text(), a.attributes("href"), a.attributes("aria-label")]),
      ]),
    ).toEqual([
      [
        "Website care",
        "Scheduled",
        "$950.00 a month, on the 1st · next January 1, 2027",
        "Each invoice emailed to billing@harborpine.example and 1 other",
        [
          ["Open", "/subscriptions/7", "Open: Website care"],
          ["Edit", "/subscriptions/7/edit", "Edit: Website care"],
        ],
      ],
      [
        "Backups",
        "Paused",
        "$950.00 every 2 weeks · next February 5, 2027 · 1 invoice this year",
        "Each invoice made as a draft, for you to check and send",
        [
          ["Open", "/subscriptions/8", "Open: Backups"],
          ["Edit", "/subscriptions/8/edit", "Edit: Backups"],
        ],
      ],
      [
        "Old retainer",
        "Ended",
        "$950.00 a month, on the 1st · no more runs · 12 invoices this year",
        "",
        [["Open", "/subscriptions/9", "Open: Old retainer"]],
      ],
    ]);
    expect(items()[0]!.get(".small.mt-2 i").classes()).toContain("bi-check-circle-fill");
  });

  it("names who each invoice goes to by the one address, or the customer when there is none", async () => {
    await open(TAB, sender, {
      [SUBSCRIPTIONS]: subscriptionList([listed(7)]),
      [`GET ${HARBOR}`]: { ...harbor, send_to: ["dana@harborpine.example"] },
    });
    expect(items()[0]!.get(".small.mt-2").text()).toBe("Each invoice emailed to dana@harborpine.example");
    wrapper!.unmount();
    await open(TAB, sender, {
      [SUBSCRIPTIONS]: subscriptionList([listed(7)]),
      [`GET ${HARBOR}`]: { ...harbor, send_to: [] },
    });
    expect(items()[0]!.get(".small.mt-2").text()).toBe("Each invoice emailed to Harbor & Pine Dental");
  });

  it("has no New subscription or Edit for a role that may not send invoices, nor New subscription for an archived customer", async () => {
    await open(TAB, viewer, { [SUBSCRIPTIONS]: three });
    expect(wrapper!.find(".card-header .bc-acts").exists()).toBe(false);
    expect(items().map((i) => i.findAll("a").map((a) => a.text()))).toEqual([["Open"], ["Open"], ["Open"]]);
    wrapper!.unmount();
    await open(TAB, sender, {
      [SUBSCRIPTIONS]: three,
      [`GET ${HARBOR}`]: { ...harbor, archived_at: "2026-12-01T10:00:00Z" },
    });
    expect(wrapper!.find(".card-header .bc-acts").exists()).toBe(false);
    expect(
      items()[0]!
        .findAll("a")
        .map((a) => a.text()),
    ).toEqual(["Open", "Edit"]);
  });

  it("lists the invoices they issued lately under them, with All of them for the one", async () => {
    const november: typeof listedOverdue = {
      ...listedOverdue,
      id: 5,
      number: "INV-2026-0005",
      status: "paid",
      title: "Website care, November",
      issued_on: "2026-11-01",
      due_on: "2026-12-01",
      balance: 0,
    };
    const router = await open("/customers/harbor-pine-dental", sender, {
      [SUBSCRIPTIONS]: subscriptionList([listed(7, { status: "active", this_year: 12 })]),
      [LATELY]: invoicePage([november, listedOverdue], { limit: 4 }),
    });
    // They are read when the tab is first opened, and not again when it is opened again.
    expect(asked(fetchMock)).not.toContain(LATELY);
    await router.push(TAB);
    await flushPromises();
    const card = wrapper!.get("[data-test=subscriptions-lately]");
    expect(card.get(".card-header h2").text()).toBe("The invoices it issued lately");
    const all = card.get(".card-header .bc-acts a");
    expect([all.text(), all.attributes("href")]).toEqual(["All of them", "/subscriptions/7"]);
    expect(card.findAll("tbody tr").map((tr) => tr.get("a").attributes("href"))).toEqual([
      "/invoices/INV-2026-0005",
      "/invoices/INV-2026-0002",
    ]);
    // As the customer's own list: no column saying whose they are.
    expect(card.text()).not.toContain("Harbor & Pine Dental");
    await router.push("/customers/harbor-pine-dental");
    await flushPromises();
    await router.push(TAB);
    await flushPromises();
    expect(asked(fetchMock).filter((a) => a === LATELY)).toHaveLength(1);
  });

  it("says they for the invoices of more than one, and leaves All of them to each one's page", async () => {
    await open(TAB, sender, { [SUBSCRIPTIONS]: three, [LATELY]: invoicePage([listedOverdue], { limit: 4 }) });
    const card = wrapper!.get("[data-test=subscriptions-lately]");
    expect(card.get(".card-header h2").text()).toBe("The invoices they issued lately");
    expect(card.find(".card-header .bc-acts").exists()).toBe(false);
  });

  it("says when they have none, and when theirs could not be read", async () => {
    await open(TAB, sender);
    expect(wrapper!.findAll(".bc-tabs a")[3]!.text()).toBe("Subscriptions 0");
    expect(wrapper!.get(".bc-empty-title").text()).toBe("No subscriptions");
    // Nothing issued, nothing lately: the card is left out.
    expect(wrapper!.find("[data-test=subscriptions-lately]").exists()).toBe(false);
    expect(wrapper!.get(".bc-empty p").text()).toBe(
      "Harbor & Pine Dental has no subscription. A subscription issues an invoice to them on a schedule.",
    );
    wrapper!.unmount();
    await open(TAB, sender, {
      [SUBSCRIPTIONS]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.findAll(".bc-tabs a")[3]!.text()).toBe("Subscriptions");
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find(".card").exists()).toBe(false);
  });
});

describe("a customer's payment methods", () => {
  const METHODS = "/customers/harbor-pine-dental/payment-methods";
  // A member of Billing, who charges saved cards, and so may remove them.
  const charger: Staff = { ...admin, role: "billing", permissions: ["customers.read", "payments.charge"] };
  const rows = () => wrapper!.findAll(".card li");

  it("lists what they saved in the portal, who saved it and who keeps it, as the drawing has it", async () => {
    const expiredVisa = { ...visaKept, id: 6, last4: "1881", exp_month: 3, exp_year: 2026 };
    const devCard = { ...visaKept, id: 5, brand: "mastercard", last4: "4444", exp_month: 0, exp_year: 0 };
    await open(METHODS, charger, { [KEPT]: kept({ saved: [visaKept, bankKept, expiredVisa, devCard] }) });
    const tabs = wrapper!.findAll(".bc-tabs a");
    expect(tabs[6]!.text()).toBe("Payment methods 4");
    expect(tabs[6]!.attributes("aria-current")).toBe("page");
    expect(wrapper!.get(".card h2").text()).toBe("Payment methods");
    expect(wrapper!.get(".card .bc-sub").text()).toBe(
      "Only the customer adds a card or bank account, in the portal. Paying an invoice never saves one.",
    );
    expect(rows().map((r) => r.get(".fw-semibold").text())).toEqual([
      "Visa ••4242",
      "Ledyard Bank ••3307",
      "Visa ••1881",
      "Mastercard ••4444",
    ]);
    expect(rows().map((r) => r.get(".small").text())).toEqual([
      "Expires 08/28 · saved by Dana Whitlock in the portal · kept by Stripe",
      "US bank account · saved by Dana Whitlock in the portal · kept by Stripe",
      "Expired 03/26 · saved by Dana Whitlock in the portal · kept by Stripe",
      "Saved by Dana Whitlock in the portal · kept by Stripe",
    ]);
    expect(rows()[0]!.get(".bc-brand").text()).toBe("VISA");
    // Each is chipped by whether autopay charges it, which it does not while it is off; and a card that has run out is
    // chipped so as well, as nothing charges it any more.
    expect(rows().map((r) => r.findAll(".badge").map((b) => b.text()))).toEqual([
      ["Saved, not on autopay"],
      ["Saved, not on autopay"],
      ["Saved, not on autopay", "Expired"],
      ["Saved, not on autopay"],
    ]);
    expect(rows()[2]!.findAll(".badge")[1]!.classes()).toContain("text-danger-emphasis");
    expect(rows().map((r) => r.get("button").attributes("aria-label"))).toEqual([
      "Remove Visa ••4242",
      "Remove Ledyard Bank ••3307",
      "Remove Visa ••1881",
      "Remove Mastercard ••4444",
    ]);
  });

  it("lists a PayPal account by its address, kept by PayPal, and names PayPal accounts among what is added", async () => {
    const stay = {
      ...visaKept,
      id: 12,
      method: "paypal" as const,
      brand: "",
      last4: "",
      exp_month: 0,
      exp_year: 0,
      email: "stay@blueheroninn.example",
      provider: "paypal",
    };
    await open(METHODS, charger, { [KEPT]: kept({ saved: [stay, visaKept] }) });
    expect(wrapper!.get(".card .bc-sub").text()).toBe(
      "Only the customer adds a card, bank account or PayPal account, in the portal. Paying an invoice never saves one.",
    );
    expect(rows()[0]!.get(".fw-semibold").text()).toBe("PayPal");
    expect(rows()[0]!.find(".bc-brand .bi-paypal").exists()).toBe(true);
    expect(rows()[0]!.get(".small").text()).toBe(
      "stay@blueheroninn.example · saved by Dana Whitlock in the portal · kept by PayPal",
    );
    expect(rows()[0]!.get(".small").classes()).toContain("text-break");
    expect(rows()[0]!.get("button").attributes("aria-label")).toBe("Remove PayPal");
    wrapper!.unmount();

    // A PayPal account the customer may save is named before one is.
    await open(METHODS, charger, { [KEPT]: kept({ paypal: true }) });
    expect(wrapper!.get(".card .bc-sub").text()).toBe(
      "Only the customer adds a card, bank account or PayPal account, in the portal. Paying an invoice never saves one.",
    );
    wrapper!.unmount();
    await open(METHODS, charger, { [KEPT]: kept({ saved: [{ ...stay, provider: "dev_paypal" }] }) });
    expect(rows()[0]!.get(".small").text()).toBe(
      "stay@blueheroninn.example · saved by Dana Whitlock in the portal · kept by the PayPal stand-in",
    );
  });

  it("names the payment provider that keeps each by its name in a sentence, or as it is called", async () => {
    await open(METHODS, charger, { [KEPT]: kept({ saved: [{ ...visaKept, provider: "dev" }] }) });
    expect(rows()[0]!.get(".small").text()).toBe(
      "Expires 08/28 · saved by Dana Whitlock in the portal · kept by the stand-in",
    );
    wrapper!.unmount();
    await open(METHODS, charger, { [KEPT]: kept({ saved: [{ ...visaKept, provider: "paypal" }] }) });
    expect(rows()[0]!.get(".small").text()).toBe(
      "Expires 08/28 · saved by Dana Whitlock in the portal · kept by PayPal",
    );
    wrapper!.unmount();
    await open(METHODS, charger, { [KEPT]: kept({ saved: [{ ...visaKept, provider: "acme" }] }) });
    expect(rows()[0]!.get(".small").text()).toBe("Expires 08/28 · saved by Dana Whitlock in the portal · kept by acme");
  });

  it("removes one for a role that may charge them, says so, and reads them again with their autopay", async () => {
    await open(METHODS, charger, { [KEPT]: kept({ saved: [visaKept, bankKept] }) });
    answer(fetchMock, {
      ...answers(),
      [KEPT]: kept({ saved: [bankKept] }),
      "DELETE /admin/payments/methods/harbor-pine-dental/7": () => new Response(null, { status: 204 }),
    });
    fetchMock.mockClear();
    await rows()[0]!.get("button").trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toEqual([
      "DELETE /admin/payments/methods/harbor-pine-dental/7",
      KEPT,
      AUTOPAY,
      SUBSCRIPTIONS,
    ]);
    expect(useToastsStore().items.map((t) => t.message)).toEqual(["Visa ••4242 is removed."]);
    expect(rows().map((r) => r.get(".fw-semibold").text())).toEqual(["Ledyard Bank ••3307"]);
    expect(wrapper!.findAll(".bc-tabs a")[6]!.text()).toBe("Payment methods 1");
  });

  it("turns every Remove off while one is removed, spinning it, and says when it could not be", async () => {
    let release: (r: Response) => void = () => {};
    await open(METHODS, charger, {
      [KEPT]: kept({ saved: [visaKept, bankKept] }),
      "DELETE /admin/payments/methods/harbor-pine-dental/9": () =>
        new Promise<Response>((resolve) => (release = resolve)) as unknown as Response,
    });
    await rows()[1]!.get("button").trigger("click");
    await flushPromises();
    expect(rows().map((r) => r.get("button").element.disabled)).toEqual([true, true]);
    expect(rows()[1]!.find(".spinner-border").exists()).toBe(true);
    expect(rows()[0]!.find(".spinner-border").exists()).toBe(false);
    release(json({ error: "That card or bank account is no longer saved.", code: "not_found" }, 404));
    await flushPromises();
    expect(wrapper!.get(".card .alert-danger").text()).toBe("That card or bank account is no longer saved.");
    expect(rows().map((r) => r.get("button").element.disabled)).toEqual([false, false]);
    expect(useToastsStore().items).toEqual([]);
  });

  it("says whose was removed once the page has been left", async () => {
    const late = held();
    const router = await open(METHODS, charger, {
      "DELETE /admin/payments/methods/harbor-pine-dental/7": late.answer,
    });
    await rows()[0]!.get("button").trigger("click");
    await router.push("/nowhere");
    await late.give(new Response(null, { status: 204 }));
    expect(notices()).toEqual(["Harbor & Pine Dental Visa ••4242 is removed."]);
  });

  it("no longer lists one removed while another of the customer's tabs was open", async () => {
    const late = held();
    const router = await open(METHODS, charger, {
      [KEPT]: kept({ saved: [visaKept, bankKept] }),
      "DELETE /admin/payments/methods/harbor-pine-dental/7": late.answer,
    });
    await rows()[0]!.get("button").trigger("click");
    await router.push("/customers/harbor-pine-dental");
    answer(fetchMock, { ...answers(), [KEPT]: kept({ saved: [bankKept] }) });
    await late.give(new Response(null, { status: 204 }));
    await router.push(METHODS);
    await flushPromises();
    expect(rows().map((r) => r.get(".fw-semibold").text())).toEqual(["Ledyard Bank ••3307"]);
  });

  it("lists them without Remove for a role that may not charge them, and says when nothing is saved", async () => {
    await open(METHODS, admin);
    expect(rows()).toHaveLength(1);
    expect(rows()[0]!.find("button").exists()).toBe(false);
    wrapper!.unmount();
    await open(METHODS, charger, { [KEPT]: kept({ saved: [] }) });
    expect(wrapper!.findAll(".bc-tabs a")[6]!.text()).toBe("Payment methods 0");
    expect(rows()).toHaveLength(0);
    expect(wrapper!.get(".card p.text-body-secondary").text()).toBe("Nothing saved yet.");
  });

  describe("Ask for a method", () => {
    // A member of Billing, who may turn autopay on, and so ask for a new card or a method.
    const asker: Staff = { ...charger, permissions: [...charger.permissions, "autopay.turn_on"] };
    const ASK = "POST /admin/payments/methods/harbor-pine-dental/requests";
    const button = () => wrapper!.find<HTMLButtonElement>(".card .card-header .bc-acts button");
    const stay = { ...visaKept, id: 12, method: "paypal" as const, brand: "", last4: "", provider: "paypal" };

    it("emails the account owner, as drawn, for a role that may turn autopay on, and toasts where it went", async () => {
      await open(METHODS, asker, { [ASK]: () => json({ sent_to: "dana@harborpine.example" }, 201) });
      expect(button().text()).toBe("Ask for a method");
      expect(button().classes()).toEqual([
        "btn",
        "btn-outline-secondary",
        "btn-sm",
        "d-inline-flex",
        "align-items-center",
        "gap-2",
      ]);
      expect(button().find("i.bi-envelope").exists()).toBe(true);
      fetchMock.mockClear();
      await button().trigger("click");
      await flushPromises();
      expect(asked(fetchMock)).toEqual([ASK]);
      expect(useToastsStore().items.map((t) => t.message)).toEqual([
        "An email asking for a payment method is on its way to dana@harborpine.example.",
      ]);
      expect(button().element.disabled).toBe(false);
    });

    it("spins while it asks, and says when the ask is refused", async () => {
      let release: (r: Response) => void = () => {};
      await open(METHODS, asker, {
        [ASK]: () => new Promise<Response>((resolve) => (release = resolve)) as unknown as Response,
      });
      await button().trigger("click");
      await flushPromises();
      expect(button().element.disabled).toBe(true);
      expect(button().find(".spinner-border").exists()).toBe(true);
      expect(button().find("i.bi-envelope").exists()).toBe(false);
      release(json({ error: "Harbor & Pine Dental has no email address to ask at.", code: "no_owner_address" }, 409));
      await flushPromises();
      expect(wrapper!.get(".card .alert-danger").text()).toBe("Harbor & Pine Dental has no email address to ask at.");
      expect(button().element.disabled).toBe(false);
      expect(useToastsStore().items).toEqual([]);
    });

    it("is offered while the customer can add a method in the portal, to a role that may ask, unless they are archived", async () => {
      const offered = async (me: Staff, more: Answers): Promise<boolean> => {
        await open(METHODS, me, more);
        const there = button().exists();
        wrapper!.unmount();
        return there;
      };
      expect(await offered(charger, {})).toBe(false);
      expect(await offered(asker, { [`GET ${HARBOR}`]: { ...harbor, archived_at: "2026-12-07T16:00:00Z" } })).toBe(
        false,
      );
      // A card or bank account is added while the payment provider takes them, and a PayPal account while one may
      // be saved and none is.
      expect(await offered(asker, { [KEPT]: kept({ ready: false }) })).toBe(false);
      expect(await offered(asker, { [KEPT]: kept({ methods: [], paypal: true, saved: [stay] }) })).toBe(false);
      expect(await offered(asker, { [KEPT]: kept({ ready: false, paypal: true }) })).toBe(true);
      expect(await offered(asker, { [KEPT]: kept({ methods: ["bank_account"] }) })).toBe(true);
    });
  });

  it("says when they could not be read", async () => {
    await open(METHODS, charger, {
      [KEPT]: () => json({ error: "Something went wrong.", code: "internal" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong.");
    expect(wrapper!.find(".card h2").exists()).toBe(false);
    // The tab is there, uncounted.
    expect(wrapper!.findAll(".bc-tabs a")[6]!.text()).toBe("Payment methods");
  });
});

describe("a customer's account credit", () => {
  const CREDIT = "GET /admin/payments/credit/harbor-pine-dental";
  const NOTES = "GET /admin/credit-notes?customer=harbor-pine-dental&limit=20&offset=0";
  // A role that issues credit notes, which is one that voids invoices.
  const issuer: Staff = { ...admin, permissions: [...admin.permissions, "invoices.void"] };
  const held = {
    amount: 27500,
    currency: "USD",
    from: [
      {
        number: "PAY-2025-0040",
        received_on: "2025-11-30",
        credit_note: false,
        issued_on: "",
        reason: "",
        amount: 5000,
      },
      {
        number: "CN-2026-0007",
        received_on: "",
        credit_note: true,
        issued_on: "2026-12-02",
        reason: "Community website down Nov 12–14",
        amount: 15000,
      },
      {
        number: "PAY-2026-0002",
        received_on: "2026-12-01",
        credit_note: false,
        issued_on: "",
        reason: "",
        amount: 7500,
      },
    ],
  };
  const none = { amount: 0, currency: "USD", from: [] };
  const theirs = noteList([keptNote, usedNote]);
  const creditCard = () => wrapper!.findAll(".card")[0]!;
  const notesCard = () => wrapper!.findAll(".card")[1];
  const rows = () =>
    creditCard()
      .findAll("tbody tr")
      .map((tr) => tr.findAll("td").map((td) => td.text()));

  it("lists each payment and credit note that holds some, the oldest first, with what they come to, read as the tab opens", async () => {
    const router = await open("/customers/harbor-pine-dental/credit", admin, { [CREDIT]: held, [NOTES]: theirs });
    const tabs = wrapper!.findAll(".bc-tabs a");
    expect(tabs[5]!.text()).toBe("Credit");
    expect(tabs[5]!.attributes("aria-current")).toBe("page");
    expect(creditCard().get("h2").text()).toBe("Credit");
    expect(creditCard().get(".bc-sub").text()).toBe(
      "It comes off their next invoice on its own, or can be applied to an open one from its page.",
    );
    expect(
      creditCard()
        .findAll("thead th")
        .map((th) => th.text()),
    ).toEqual(["From", "Date", "Credit"]);
    // On a phone, where Date is hidden, the day is under the number, before why a credit note was given; a day of
    // another year says its year.
    expect(rows()).toEqual([
      ["PAY-2025-0040Nov 30, 2025", "Nov 30, 2025", "$50.00"],
      ["CN-2026-0007Dec 2 · Community website down Nov 12–14", "Dec 2", "$150.00"],
      ["PAY-2026-0002Dec 1", "Dec 1", "$75.00"],
    ]);
    expect(
      creditCard()
        .findAll("tbody a")
        .map((a) => a.attributes("href")),
    ).toEqual(["/payments/PAY-2025-0040", "/credit-notes/CN-2026-0007", "/payments/PAY-2026-0002"]);
    expect(creditCard().get("tfoot").text()).toBe("Account credit$275.00");
    // Only a role that issues credit notes is offered one.
    expect(creditCard().find(".bc-acts").exists()).toBe(false);
    // Their credit notes follow, without the customer, whose page this is.
    expect(notesCard()!.get("h2").text()).toBe("Credit notes");
    expect(
      notesCard()!
        .findAll("thead th")
        .map((th) => th.text()),
    ).not.toContain("Customer");
    expect(
      notesCard()!
        .findAll("tbody tr td:first-child a")
        .map((a) => a.text()),
    ).toEqual(["CN-2026-0007", "CN-2026-0001"]);
    expect(notesCard()!.find("nav").exists()).toBe(false);
    // Both are read again each time the tab is opened, as an invoice's page may have spent some credit since, or a
    // credit note been issued.
    await router.push("/customers/harbor-pine-dental");
    await flushPromises();
    await router.push("/customers/harbor-pine-dental/credit");
    await flushPromises();
    expect(asked(fetchMock).filter((a) => a === CREDIT)).toHaveLength(2);
    expect(asked(fetchMock).filter((a) => a === NOTES)).toHaveLength(2);
  });

  it("offers a role that issues credit notes a new one to them, unless they are archived", async () => {
    await open("/customers/harbor-pine-dental/credit", issuer, { [CREDIT]: held });
    const link = creditCard().get(".bc-acts a");
    expect(link.text()).toBe("New credit note");
    expect(link.attributes("href")).toBe("/credit-notes/new?customer=harbor-pine-dental");
    expect(link.classes()).toContain("btn-sm");
    // Without credit notes there is no card for them.
    expect(wrapper!.findAll(".card")).toHaveLength(1);
    wrapper!.unmount();
    wrapper = null;
    await open("/customers/harbor-pine-dental/credit", issuer, {
      [`GET ${HARBOR}`]: { ...harbor, archived_at: "2026-12-07T16:00:00Z" },
      [CREDIT]: held,
    });
    expect(creditCard().find(".bc-acts").exists()).toBe(false);
  });

  it("says where credit comes from while they have none, and starts a credit note to them, as drawn", async () => {
    await open("/customers/harbor-pine-dental/credit", issuer, { [CREDIT]: none });
    expect(creditCard().get("h2").text()).toBe("Credit");
    expect(creditCard().find(".bc-sub").exists()).toBe(false);
    expect(creditCard().find("table").exists()).toBe(false);
    expect(wrapper!.get(".bc-empty h3").text()).toBe("No account credit");
    expect(wrapper!.get(".bc-empty p").text()).toBe(
      "Harbor & Pine Dental has no credit and no credit notes. Credit comes from a credit note or an overpayment, and comes off the next invoice on its own.",
    );
    const link = wrapper!.get(".bc-empty a");
    expect(link.text()).toBe("New credit note");
    expect(link.attributes("href")).toBe("/credit-notes/new?customer=harbor-pine-dental");
    expect(link.classes()).toEqual(expect.arrayContaining(["btn", "btn-outline-secondary"]));
    expect(link.find(".bi-plus-lg").exists()).toBe(true);
    expect(wrapper!.findAll(".card")).toHaveLength(1);
  });

  it("does not say they have no credit notes while they have some, and pages through them", async () => {
    const many = noteList([usedNote], { total: 45, limit: 20 });
    await open("/customers/harbor-pine-dental/credit", admin, { [CREDIT]: none, [NOTES]: many });
    expect(wrapper!.get(".bc-empty p").text()).toBe(
      "Harbor & Pine Dental has no credit. Credit comes from a credit note or an overpayment, and comes off the next invoice on its own.",
    );
    // A role that does not issue them is not offered one.
    expect(wrapper!.find(".bc-empty a").exists()).toBe(false);
    const next = "GET /admin/credit-notes?customer=harbor-pine-dental&limit=20&offset=20";
    answer(
      fetchMock,
      answers({ [CREDIT]: none, [NOTES]: many, [next]: noteList([keptNote], { total: 45, offset: 20 }) }),
    );
    await notesCard()!.get('button[aria-label="Next page"]').trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain(next);
    expect(
      notesCard()!
        .findAll("tbody tr td:first-child a")
        .map((a) => a.text()),
    ).toEqual(["CN-2026-0007"]);
  });

  it("is read only for its tab, and says when it could not be", async () => {
    await open("/customers/harbor-pine-dental");
    expect(asked(fetchMock)).not.toContain(CREDIT);
    expect(asked(fetchMock)).not.toContain(NOTES);
    wrapper!.unmount();
    wrapper = null;
    await open("/customers/harbor-pine-dental/credit", admin, {
      [CREDIT]: () => json({ error: "Something went wrong.", code: "internal" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong.");
    expect(wrapper!.find(".card h2").exists()).toBe(false);
    wrapper!.unmount();
    wrapper = null;
    await open("/customers/harbor-pine-dental/credit", admin, {
      [CREDIT]: none,
      [NOTES]: () => json({ error: "Something went wrong.", code: "internal" }, 500),
    });
    expect(wrapper!.findAll(".alert-danger").map((a) => a.text())).toEqual(["Something went wrong."]);
    expect(wrapper!.find(".card h2").exists()).toBe(false);
  });
});

describe("a customer's people", () => {
  const PEOPLE = `GET ${HARBOR}/people`;
  const LINK = `POST ${HARBOR}/people/1/sign-in-links`;
  const withFour = { ...harbor, portal: { ...harbor.portal, people: 4, signers: 3 } };

  it("lists who signs in for them on the People tab, counted, read as the tab opens", async () => {
    await open("/customers/harbor-pine-dental");
    expect(asked(fetchMock)).not.toContain(PEOPLE);
    wrapper!.unmount();
    wrapper = null;
    await open("/customers/harbor-pine-dental/people", admin, {
      [`GET ${HARBOR}`]: withFour,
      [PEOPLE]: { items: harborPeople() },
    });
    const tab = wrapper!.findAll(".bc-tabs a")[7]!;
    expect([tab.text(), tab.attributes("aria-current")]).toEqual(["People 4", "page"]);
    expect(wrapper!.get(".card-header h2").text()).toBe("People");
    expect(wrapper!.findAll("tbody tr")).toHaveLength(4);
    // A role that may change the customer adds and changes them.
    expect(wrapper!.get(".card-header .bc-acts button").text()).toBe("Add a person");
  });

  it("reads them again with the customer and what happened once somebody changed", async () => {
    await open("/customers/harbor-pine-dental/people", admin, {
      [PEOPLE]: { items: harborPeople() },
      [LINK]: () => new Response(null, { status: 204 }),
    });
    fetchMock.mockClear();
    await wrapper!.findAll("tbody tr")[0]!.get(".d-none.d-md-inline button").trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toEqual([LINK, PEOPLE, `GET ${HARBOR}`, `GET ${HARBOR}/activity?limit=20`]);
  });

  it("lists them alone for a viewer, and says when they could not be read", async () => {
    await open("/customers/harbor-pine-dental/people", viewer, { [PEOPLE]: { items: harborPeople() } });
    expect(wrapper!.find(".card-header .bc-acts").exists()).toBe(false);
    wrapper!.unmount();
    wrapper = null;
    await open("/customers/harbor-pine-dental/people", admin, {
      [PEOPLE]: () => json({ error: "Something went wrong.", code: "internal" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong.");
    expect(wrapper!.find(".card h2").exists()).toBe(false);
  });
});

describe("a customer's projects", () => {
  const PROJECTS = `GET ${HARBOR}/projects`;

  it("lists each of their projects, with how it is billed, who leads it, when it is due and its hours", async () => {
    await open("/customers/harbor-pine-dental/projects", viewer, {
      [PROJECTS]: { items: [move, { ...portal, lead: null, due_on: "", budget_minutes: null }, archive] },
    });
    const tabs = wrapper!.findAll(".bc-tabs a");
    expect(tabs[8]!.text()).toBe("Projects 3");
    expect(tabs[8]!.attributes("aria-current")).toBe("page");
    const card = wrapper!.get(".card");
    expect(card.get("h2").text()).toBe("Projects");
    expect(card.get(".bc-acts a").text()).toBe("All projects");
    expect(card.get(".bc-acts a").attributes("href")).toBe("/projects");
    const rows = card.findAll(".card-body > div");
    expect(rows.map((r) => [r.get("a").text(), r.get(".bc-badge").text(), r.get(".small").text()].join(" | "))).toEqual(
      [
        "Office move, network and phones | Active | By the hour at $125.00 · led by Priya Nair · due Feb 26, 2027",
        "Client portal | Active | Fixed price, $12,000.00",
        "Records archive | Done | By the hour at $125.00 · led by Priya Nair · due Oct 30",
      ],
    );
    expect(rows[0]!.get("a").attributes("href")).toBe("/projects/4");
    expect(rows[0]!.find(".bc-org .bi-kanban").exists()).toBe(true);
    // Under each, the hours logged of its budget over a bar of them, amber once past it, or the hours alone.
    expect(rows.map((r) => r.get("[data-test=hours]").text())).toEqual([
      "9.25 h logged of 24 h0 h invoiced · 8.25 h not yet",
      "71 h logged",
      "40.5 h logged of 24 h40.5 h invoiced · 0 h not yet",
    ]);
    // Invoice unbilled time is for the roles that invoice time.
    expect(card.find(".card-body .btn").exists()).toBe(false);
    expect(rows.map((r) => r.find(".progress").exists())).toEqual([true, false, true]);
    expect(rows[0]!.get(".progress").attributes("aria-valuenow")).toBe("39");
    expect(rows[0]!.get(".progress").attributes("style")).toContain("height: 8px");
    expect(rows[2]!.get(".progress-bar").classes()).toContain("bg-warning");
  });

  it("has Invoice unbilled time for a project with time on no invoice, for the roles that invoice time", async () => {
    const invoicer: Staff = { ...admin, permissions: [...admin.permissions, "time.invoice"] };
    await open("/customers/harbor-pine-dental/projects", invoicer, {
      [PROJECTS]: { items: [move, { ...move, id: 8, name: "Phones", drafted_minutes: 495 }, archive] },
    });
    const buttons = wrapper!.findAll(".card-body .btn");
    expect(buttons.map((b) => [b.text(), b.attributes("href")])).toEqual([
      ["Invoice unbilled time", "/projects/4?invoice=1"],
    ]);
  });

  it("says when they have none, and why they could not be read", async () => {
    await open("/customers/harbor-pine-dental/projects");
    expect(wrapper!.get(".bc-empty h3").text()).toBe("No projects");
    expect(wrapper!.get(".bc-empty p").text()).toBe(
      "Harbor & Pine Dental has no project. The projects started for them are listed here.",
    );
    wrapper!.unmount();
    await open("/customers/harbor-pine-dental/projects", admin, {
      [PROJECTS]: () => json({ error: "Something went wrong.", code: "internal_error" }, 500),
    });
    expect(wrapper!.find(".alert-danger").exists()).toBe(true);
    expect(wrapper!.find(".bc-tabs a[aria-current=page]").text()).toBe("Projects");
  });
});
