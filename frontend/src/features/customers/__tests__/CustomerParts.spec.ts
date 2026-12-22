// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type DOMWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { json } from "@/__tests__/staff";
import type { Customer, Listed, ListedAutopay, ListedSubscription } from "@/features/customers/api";
import CustomerActivity from "@/features/customers/components/CustomerActivity.vue";
import CustomerBalance from "@/features/customers/components/CustomerBalance.vue";
import CustomerDetails from "@/features/customers/components/CustomerDetails.vue";
import CustomerNotes from "@/features/customers/components/CustomerNotes.vue";
import CustomerOpenInvoices from "@/features/customers/components/CustomerOpenInvoices.vue";
import CustomerTable from "@/features/customers/components/CustomerTable.vue";
import type { Applied } from "@/features/taxes/api";

import { entry, harbor, harborAccount, harborListed, juniper, juniperListed, notes } from "./customers";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const Blank = { template: "<p>page</p>" };
function makeRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/customers", name: "admin-customers", component: Blank },
      { path: "/customers/:slug", name: "admin-customer", component: Blank },
      { path: "/customers/:slug/edit", name: "admin-customer-edit", component: Blank },
      { path: "/customers/:slug/invoices", name: "admin-customer-invoices", component: Blank },
      { path: "/invoices/:number", name: "admin-invoice", component: Blank },
    ],
  });
}

describe("a list of customers", () => {
  it("shows each one's tile, name, contact and town, and opens them from anywhere on the row", async () => {
    const router = makeRouter();
    const wrapper = mount(CustomerTable, {
      props: { customers: [harborListed, juniperListed], empty: "" },
      global: { plugins: [router] },
    });
    const rows = wrapper.findAll("tbody tr");
    expect(rows).toHaveLength(2);
    expect(rows[0]!.find(".bc-org").text()).toBe("HP");
    expect(rows[0]!.find("a").text()).toBe("Harbor & Pine Dental");
    expect(rows[0]!.find("a").attributes("href")).toBe("/customers/harbor-pine-dental");
    expect(rows[0]!.find(".bc-cell-sub").text()).toBe("Dana Whitfield · Portland, ME");
    expect(rows[1]!.find("td .bc-cell-sub").exists()).toBe(false);
    await rows[1]!.find("td").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.params.slug).toBe("juniper-ridge-veterinary");
  });

  it("says how far each contact has come into the portal, in a column left out below the widest screens", () => {
    vi.useFakeTimers({ now: new Date(2026, 11, 9, 12), toFake: ["Date"] });
    const invited: Listed = {
      ...juniperListed,
      slug: "maple-street-yoga",
      portal: {
        standing: "invited",
        at: "2026-12-08T15:00:00Z",
        contact: { standing: "invited", at: "2026-12-08T15:00:00Z", password: false },
        people: 1,
        signers: 1,
      },
    };
    const wrapper = mount(CustomerTable, {
      props: { customers: [harborListed, invited, juniperListed], empty: "" },
      global: { plugins: [makeRouter()] },
    });
    vi.useRealTimers();
    const th = wrapper.findAll("thead th");
    expect(th.map((h) => h.text())).toEqual(["Customer", "Subscription", "Autopay", "Portal", "Balance"]);
    expect(th[3]!.classes()).toEqual(["d-none", "d-xl-table-cell"]);
    const cells = wrapper.findAll("tbody tr").map((r) => r.findAll("td")[3]!);
    expect(cells[0]!.text()).toBe("Visited Dec 4");
    expect(cells[1]!.get(".bc-badge").text()).toBe("Invited");
    expect(cells[2]!.text()).toBe("Never signed in");
    expect(cells.every((c) => c.classes().includes("d-xl-table-cell"))).toBe(true);
    expect(cells[0]!.find(".bc-dot.ok").attributes("aria-hidden")).toBe("true");
    expect(cells[1]!.find(".bc-badge").attributes("data-tone")).toBe("accent");
    expect(cells[1]!.find(".bc-cell-sub").text()).toBe("Dec 8");
    expect(cells[2]!.find(".text-body-secondary").exists()).toBe(true);
  });

  it("gives each one's subscription and autopay as drawn, in columns folded away on smaller screens", () => {
    // The days are said as this year's, which leaves the year out, on the tests' today.
    vi.useFakeTimers({ now: new Date(2026, 11, 8, 12), toFake: ["Date"] });
    const care: ListedSubscription = {
      id: 1,
      name: "Website care",
      status: "active",
      currency: "USD",
      amount: 95000,
      every_count: 1,
      every_unit: "months",
      on_day: 1,
      starts_on: "2024-09-01",
      paused_until: null,
      cancelled: null,
      ended_on: null,
      more: 0,
    };
    const visa = { method: "card" as const, brand: "visa", bank: "", last4: "4242", expires_in: null };
    const bank = { method: "bank_account" as const, brand: "", bank: "Ledyard Bank", last4: "3307", expires_in: null };
    const pal = { method: "paypal" as const, brand: "", bank: "", last4: "", expires_in: null };
    const as = (slug: string, subscription: ListedSubscription | null, autopay: ListedAutopay): Listed => ({
      ...juniperListed,
      slug,
      subscription,
      autopay,
    });
    const off: ListedAutopay = { status: "off", method: null, failing: null };
    const wrapper = mount(CustomerTable, {
      props: {
        customers: [
          as("harbor", { ...care, more: 2 }, { status: "on", method: { ...visa, expires_in: 1 }, failing: null }),
          // Autopay has no try left at Wildflower's invoice, which says how many the bank declined alone.
          as(
            "wildflower",
            { ...care, cancelled: { ends_on: "2026-12-31" } },
            { status: "on", method: bank, failing: { tries: 4, next: "" } },
          ),
          as(
            "larkspur",
            { ...care, status: "scheduled", starts_on: "2027-01-01" },
            { status: "paused", method: null, failing: null },
          ),
          // Autopay is failing for Atlas, which the line says rather than the card's running out, as drawn.
          as(
            "atlas",
            { ...care, status: "paused", paused_until: "2027-01-01", currency: "EUR", every_unit: "years" },
            { status: "on", method: { ...visa, expires_in: 0 }, failing: { tries: 2, next: "2026-12-09" } },
          ),
          as(
            "held",
            { ...care, status: "paused" },
            { status: "on", method: { ...visa, expires_in: 0 }, failing: null },
          ),
          as("kestrel", { ...care, status: "ended", ended_on: "2026-07-31" }, off),
          as("maple", { ...care, status: "ended" }, off),
          juniperListed,
          as("blue-heron", care, { status: "on", method: pal, failing: null }),
        ],
        empty: "",
      },
      global: { plugins: [makeRouter()] },
    });
    vi.useRealTimers();
    const heads = wrapper.findAll("thead th");
    expect(heads.map((th) => th.text())).toEqual(["Customer", "Subscription", "Autopay", "Portal", "Balance"]);
    expect(heads.slice(1, 4).map((th) => th.classes())).toEqual([
      ["d-none", "d-lg-table-cell"],
      ["d-none", "d-md-table-cell"],
      ["d-none", "d-xl-table-cell"],
    ]);
    const parts = (cell: DOMWrapper<Element>): string[] => cell.findAll("span").map((s) => s.text());
    expect(wrapper.findAll("td[data-test=subscription]").map(parts)).toEqual([
      ["$950.00", "a month", "Website care · 2 more"],
      ["$950.00", "a month", "Cancelled, ends Dec 31"],
      ["$950.00", "a month", "Starts Jan 1, 2027"],
      ["€950.00", "a year", "Paused until Jan 1, 2027"],
      ["$950.00", "a month", "Paused"],
      ["$950.00", "a month", "Ended Jul 31"],
      ["$950.00", "a month", "Ended"],
      ["None"],
      ["$950.00", "a month", "Website care"],
    ]);
    const autopay = wrapper.findAll("td[data-test=autopay]");
    expect(autopay.map((td) => td.text().replace(/\s+/g, " "))).toEqual([
      "Visa ••4242Card expires next month",
      "Ledyard Bank ••3307Declined 4 times",
      "Paused",
      "Visa ••4242Declined twice · next try Dec 9",
      "Visa ••4242Card expires this month",
      "Off",
      "Off",
      "Off",
      "PayPal",
    ]);
    expect(autopay[0]!.find(".badge").classes()).toContain("bg-success-subtle");
    expect(autopay[0]!.find(".badge i").classes()).toContain("bi-credit-card");
    expect(autopay[0]!.find(".bc-cell-sub").classes()).toContain("text-warning-emphasis");
    expect(autopay[1]!.find(".badge i").classes()).toContain("bi-bank");
    expect(autopay[2]!.find(".badge").classes()).toContain("bg-warning-subtle");
    expect(autopay[2]!.find(".badge i").classes()).toContain("bi-pause-circle");
    expect(autopay[3]!.find(".badge").classes()).toContain("bg-danger-subtle");
    expect(autopay[3]!.find(".bc-cell-sub").classes()).toContain("text-danger");
    expect(autopay[4]!.find(".badge").classes()).toContain("bg-success-subtle");
    expect(autopay[5]!.find("span").classes()).toContain("text-body-secondary");
    // A PayPal account is marked with PayPal's mark, as drawn.
    expect(autopay[8]!.find(".badge i").classes()).toContain("bi-paypal");
  });

  it("leaves a click on the name to the link", async () => {
    const router = makeRouter();
    const push = vi.spyOn(router, "push");
    const wrapper = mount(CustomerTable, {
      props: { customers: [harborListed], empty: "" },
      global: { plugins: [router] },
    });
    await wrapper.find("a").trigger("click");
    expect(push).toHaveBeenCalledTimes(1);
  });

  it("says why it is empty", () => {
    const wrapper = mount(CustomerTable, {
      props: { customers: [], empty: "No customer matches “nobody”." },
      global: { plugins: [makeRouter()] },
    });
    expect(wrapper.find("tbody").text()).toBe("No customer matches “nobody”.");
    expect(wrapper.find("tbody td").attributes("colspan")).toBe("5");
    expect(wrapper.find("tfoot").exists()).toBe(false);
  });

  it("gives each one's balance, kept on a phone, with what of it is overdue, or nothing owed, muted, in their currency", () => {
    const both: Listed = {
      ...juniperListed,
      slug: "lakeshore",
      currency: "CAD",
      owed: [
        { currency: "CAD", total: 70000 },
        { currency: "USD", total: 10000 },
      ],
      overdue: [{ currency: "USD", total: 10000 }],
    };
    const nothing: Listed = { ...juniperListed, slug: "maple", currency: "CAD" };
    const wrapper = mount(CustomerTable, {
      props: { customers: [harborListed, both, nothing], empty: "" },
      global: { plugins: [makeRouter()] },
    });
    expect(wrapper.findAll("thead th")[4]!.classes()).toEqual(["bc-money"]);
    const cells = wrapper.findAll("tbody tr").map((r) => r.findAll("td")[4]!);
    expect(cells[0]!.classes()).toEqual(["bc-money"]);
    expect(cells[0]!.findAll("span").map((x) => x.text())).toEqual(["$3,607.50", "$1,200.00 overdue"]);
    expect(cells[0]!.find(".bc-cell-sub").classes()).toContain("text-danger");
    expect(cells[1]!.findAll(".d-block").map((x) => x.text())).toEqual(["CA$700.00", "$100.00"]);
    expect(cells[1]!.find(".text-danger").text()).toBe("$100.00 overdue");
    expect(cells[2]!.text()).toBe("CA$0.00");
    expect(cells[2]!.find(".text-body-secondary").exists()).toBe(true);
  });

  it("says the account credit each has in green under their balance, in their currency, owing or not", () => {
    const owing: Listed = { ...harborListed, credit: 7500 };
    const owingNothing: Listed = { ...juniperListed, slug: "maple", currency: "CAD", credit: 5000 };
    const wrapper = mount(CustomerTable, {
      props: { customers: [owing, owingNothing, juniperListed], empty: "" },
      global: { plugins: [makeRouter()] },
    });
    const cells = wrapper.findAll("tbody tr").map((r) => r.findAll("td")[4]!);
    expect(cells[0]!.findAll("span").map((x) => x.text())).toEqual(["$3,607.50", "$1,200.00 overdue", "$75.00 credit"]);
    expect(cells[0]!.find(".bc-cell-sub.text-success").text()).toBe("$75.00 credit");
    expect(cells[1]!.findAll("span").map((x) => x.text())).toEqual(["CA$0.00", "CA$50.00 credit"]);
    expect(cells[1]!.find(".text-body-secondary").text()).toBe("CA$0.00");
    expect(cells[2]!.find(".text-success").exists()).toBe(false);
  });

  it("adds up at its foot how many it holds and what they owe, under the balances, when it is given one", () => {
    const wrapper = mount(CustomerTable, {
      props: {
        customers: [harborListed],
        empty: "",
        foot: {
          count: 9,
          owed: [
            { currency: "USD", total: 611250 },
            { currency: "CAD", total: 2000 },
          ],
        },
      },
      global: { plugins: [makeRouter()] },
    });
    expect(wrapper.find("tfoot").classes()).toEqual(["bc-admin-foot"]);
    const cells = wrapper.findAll("tfoot td");
    expect(cells[0]!.text()).toBe("9 customers owe");
    expect(cells.slice(1, 4).map((c) => c.classes())).toEqual([
      ["d-none", "d-lg-table-cell"],
      ["d-none", "d-md-table-cell"],
      ["d-none", "d-xl-table-cell"],
    ]);
    expect(cells[4]!.findAll(".fw-bold").map((x) => x.text())).toEqual(["$6,112.50", "CA$20.00"]);
  });
});

describe("a customer's balance", () => {
  it("says what they owe, how many invoices are open, when the next is due and what is overdue, beside the year", () => {
    vi.useFakeTimers({ now: new Date(2026, 11, 8, 12), toFake: ["Date"] });
    const wrapper = mount(CustomerBalance, {
      props: { slug: harbor.slug, name: harbor.name, account: harborAccount, record: false, send: false },
    });
    vi.useRealTimers();
    expect(wrapper.get(".bc-label").text()).toBe("Balance due");
    expect(wrapper.get(".bc-figure").text()).toBe("$3,607.50");
    expect(wrapper.get("p.small").text()).toBe("2 open invoices · next due Jan 7, 2027 · $1,200.00 overdue");
    // Their statement, as its PDF in a tab of its own, for a role that sends none.
    const statement = wrapper.get("a.btn");
    expect(statement.text()).toBe("Statement");
    expect(statement.attributes("href")).toBe("/api/v1/admin/customers/harbor-pine-dental/statement");
    expect(statement.attributes("target")).toBe("_blank");
    expect(wrapper.get("[role=img]").attributes("aria-label")).toBe("The balance over the last twelve months");
    expect(wrapper.findAll("p.small")[1]!.text()).toBe(
      "The last twelve months: up when an invoice goes out, down when it is paid.",
    );
  });

  it("says what they owe in each other currency on a line of its own, never converted", () => {
    const account = {
      ...harborAccount,
      owed: [
        { currency: "USD", total: 360750 },
        { currency: "CAD", total: 2000 },
      ],
      late: [
        { currency: "USD", total: 120000 },
        { currency: "CAD", total: 2000 },
      ],
      open: harborAccount.open.slice(0, 1),
      next_due: "",
    };
    const wrapper = mount(CustomerBalance, {
      props: { slug: harbor.slug, name: harbor.name, account, record: false, send: false },
    });
    expect(wrapper.get(".bc-figure").text()).toBe("$3,607.50");
    expect(wrapper.get(".bc-figure-box + div").text()).toBe("+ CA$20.00");
    expect(wrapper.get("p.small").text()).toBe("1 open invoice · $1,200.00 + CA$20.00 overdue");
  });
});

describe("a customer's open invoices", () => {
  it("lists each, the oldest due first, with how far its due day is, and opens it from anywhere on the row", async () => {
    vi.useFakeTimers({ now: new Date(2026, 11, 8, 12), toFake: ["Date"] });
    const router = makeRouter();
    const wrapper = mount(CustomerOpenInvoices, {
      props: { slug: harbor.slug, account: harborAccount },
      global: { plugins: [router] },
    });
    vi.useRealTimers();
    expect(wrapper.get("h2").text()).toBe("Open invoices");
    expect(wrapper.get(".bc-acts a").text()).toBe("All invoices");
    expect(wrapper.get(".bc-acts a").attributes("href")).toBe("/customers/harbor-pine-dental/invoices");
    const th = wrapper.findAll("thead th");
    expect(th.map((h) => h.text())).toEqual(["Invoice", "Issued", "Due", "Balance", "Status"]);
    expect(th.map((h) => h.classes().includes("d-none"))).toEqual([false, true, true, false, false]);
    const [late, due] = wrapper.findAll("tbody tr");
    const cells = late!.findAll("td");
    expect(cells[0]!.get("a").text()).toBe("INV-2026-0001");
    expect(cells[0]!.get("a").attributes("href")).toBe("/invoices/INV-2026-0001");
    // What it is for, and on a phone, when it was due instead.
    expect(cells[0]!.get(".d-md-inline").text()).toBe("Website care, October");
    expect(cells[0]!.get(".d-md-none").text()).toBe("Due Nov 20, 3 weeks ago");
    expect(cells[1]!.text()).toBe("Oct 21");
    expect(cells[2]!.get(".bc-num").text()).toBe("Nov 20");
    expect(cells[2]!.get(".bc-cell-sub").text()).toBe("3 weeks ago");
    expect(cells[3]!.text()).toBe("$1,200.00");
    expect(cells[4]!.get(".bc-badge").text()).toBe("Overdue");
    expect(due!.findAll("td")[2]!.get(".bc-num").text()).toBe("Jan 7, 2027");
    expect(due!.findAll("td")[2]!.get(".bc-cell-sub").text()).toBe("in 4 weeks");
    expect(due!.findAll("td")[4]!.text()).toBe("Due");
    await due!.findAll("td")[3]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.params.number).toBe("INV-2026-0003");
  });

  it("says what is still owed of each once payments have paid some, Part paid while not late, and a bank payment clearing", () => {
    vi.useFakeTimers({ now: new Date(2026, 11, 8, 12), toFake: ["Date"] });
    const [late, due] = harborAccount.open;
    const account = {
      ...harborAccount,
      open: [
        { ...late!, balance: 20000 },
        { ...due!, balance: 140750 },
        { ...due!, number: "INV-2026-0004", balance: 50000, clearing: 50000, total: 50000 },
      ],
    };
    const wrapper = mount(CustomerOpenInvoices, {
      props: { slug: harbor.slug, account },
      global: { plugins: [makeRouter()] },
    });
    vi.useRealTimers();
    const rows = wrapper.findAll("tbody tr").map((r) => r.findAll("td"));
    expect(rows.map((cells) => cells[3]!.text())).toEqual(["$200.00", "$1,407.50", "$500.00"]);
    // One late stays Overdue however much of it is paid; one due and part paid is badged so.
    expect(rows.map((cells) => cells[4]!.text())).toEqual(["Overdue", "Part paid", "Due"]);
    expect(rows[1]![4]!.get(".bc-badge").attributes("data-status")).toBe("due");
    // The one a bank payment is clearing towards says so, in blue, where how far its due day is would be.
    expect(rows.map((cells) => cells[2]!.get(".bc-cell-sub").text())).toEqual([
      "3 weeks ago",
      "in 4 weeks",
      "Payment clearing",
    ]);
    expect(rows[2]![2]!.get(".bc-cell-sub").classes()).toContain("text-primary");
    expect(rows[1]![2]!.get(".bc-cell-sub").classes()).not.toContain("text-primary");
  });

  it("leaves a click on the number to the link", async () => {
    const router = makeRouter();
    const push = vi.spyOn(router, "push");
    const wrapper = mount(CustomerOpenInvoices, {
      props: { slug: harbor.slug, account: harborAccount },
      global: { plugins: [router] },
    });
    await wrapper.get("tbody a").trigger("click");
    expect(push).toHaveBeenCalledTimes(1);
  });
});

describe("a customer's details", () => {
  it("say who to deal with, where they are, how they are billed, the tax they pay and who gets the invoices", () => {
    vi.useFakeTimers({ now: new Date(2026, 11, 9, 12), toFake: ["Date"] });
    const wrapper = mount(CustomerDetails, {
      props: { customer: harbor, canEdit: true },
      global: { plugins: [makeRouter()] },
    });
    vi.useRealTimers();
    const facts = Object.fromEntries(
      wrapper.findAll("dt").map((dt, i) => [dt.text(), wrapper.findAll("dd")[i]!.text()]),
    );
    expect(facts).toEqual({
      Contact: "Dana Whitfield Account owner · signs in to the portal",
      Phone: "(207) 555-0186",
      Address: "88 Commercial StreetSuite 2Portland, ME 04101United States",
      "Tax ID": "47-2918360",
      Terms: "Net 15",
      "Sales tax": "Maine sales tax 5.5% From the address, on taxable products",
      Currency: "US dollar (USD)",
      Language: "English",
      Reminders: "On",
      Portal: "Last visit Dec 4",
    });
    expect(wrapper.findAll(".small .d-block").map((s) => s.text())).toEqual([
      "billing@harborpine.example",
      "dana@harborpine.example",
    ]);
    expect(wrapper.find(".bc-acts a").attributes("href")).toBe("/customers/harbor-pine-dental/edit");
  });

  it("leave out the phone and the tax ID when there are none, say a dash for what is missing, and have no Edit for a viewer", () => {
    const wrapper = mount(CustomerDetails, {
      props: { customer: juniper, canEdit: false },
      global: { plugins: [makeRouter()] },
    });
    expect(wrapper.findAll("dt").map((dt) => dt.text())).toEqual([
      "Contact",
      "Address",
      "Terms",
      "Sales tax",
      "Currency",
      "Language",
      "Reminders",
      "Portal",
    ]);
    expect(wrapper.findAll("dd").map((dd) => dd.text())).toEqual([
      "—",
      "—",
      "Due on receipt",
      "None until the address says where they are From the address, on taxable products",
      "US dollar (USD)",
      "English",
      "On",
      "Never signed in",
    ]);
    expect(wrapper.find(".bc-acts").exists()).toBe(false);
  });

  it("say an exempt customer's certificate, the business's one rate, and nothing of tax when it was not read", () => {
    const tax = (customer: Customer): string => {
      const wrapper = mount(CustomerDetails, {
        props: { customer, canEdit: false },
        global: { plugins: [makeRouter()] },
      });
      const at = wrapper.findAll("dt").findIndex((dt) => ["Sales tax", "Tax"].includes(dt.text()));
      return at < 0 ? "" : wrapper.findAll("dd")[at]!.text();
    };
    const exempt = {
      ...harbor,
      tax_exempt: true,
      tax: { by: "location" as const, rates: [], none: "exempt" as const, bad_number: false },
    };
    vi.useFakeTimers({ now: new Date(2026, 11, 8, 12) });
    expect(tax({ ...exempt, exemption_certificate: "EX-4410", exemption_expires: "2027-06-30" })).toBe(
      "Exempt Certificate EX-4410, until Jun 30, 2027",
    );
    expect(tax({ ...exempt, exemption_certificate: "EX-4410", exemption_expires: "2026-11-30" })).toBe(
      "Exempt Certificate EX-4410, expired Nov 30",
    );
    expect(tax({ ...exempt, exemption_certificate: "EX-4410" })).toBe("Exempt Certificate EX-4410");
    expect(tax(exempt)).toBe("Exempt No certificate on file");
    vi.useRealTimers();
    // A copy kept downloads from what is said of the certificate, which is on file though its number is not.
    const copy = { id: 31, name: "ST-5.pdf", content_type: "application/pdf", bytes: 2048 };
    const copied = mount(CustomerDetails, {
      props: { customer: { ...exempt, exemption_certificate: "EX-4410", exemption_copy: copy }, canEdit: false },
      global: { plugins: [makeRouter()] },
    });
    const link = copied.get('a[data-test="copy"]');
    expect(link.text()).toBe("Certificate EX-4410");
    expect(link.attributes("href")).toBe("/api/v1/admin/files/31");
    expect(link.attributes("download")).toBe("");
    expect(tax({ ...exempt, exemption_copy: copy })).toBe("Exempt Certificate on file");
    // One no longer exempt has no copy to download.
    const taxed = mount(CustomerDetails, {
      props: { customer: { ...harbor, exemption_copy: copy, tax: exempt.tax }, canEdit: false },
      global: { plugins: [makeRouter()] },
    });
    expect(taxed.find('a[data-test="copy"]').exists()).toBe(false);
    expect(
      tax({
        ...harbor,
        tax: {
          by: "one_rate",
          rates: [{ kind: "rate", region: "", town: "", name: "Sales tax", rate: "6" }],
          none: "",
          bad_number: false,
        },
      }),
    ).toBe("Sales tax 6% The business’s rate, on taxable products");
    expect(tax({ ...harbor, tax: undefined })).toBe("");
    // A business in the European Union accounts for its VAT itself, by a VAT number of the country it is in.
    const vat = { kind: "reverse" as const, region: "FR", town: "", name: "VAT", rate: "0" };
    const french = { ...harbor, country: "FR", region: "", tax_id: "FR12345678901" };
    const pays = (rates: Applied[], bad_number: boolean) =>
      tax({ ...french, tax: { by: "location", rates, none: "", bad_number } });
    expect(pays([vat], false)).toBe("VAT reverse charge They account for it themselves, by their Tax ID");
    expect(pays([{ ...vat, kind: "place", rate: "20" }], true)).toBe(
      "VAT 20% Not a VAT number of France, so VAT is charged.",
    );
  });

  it("say when a contact was invited to the portal and has not signed in yet", () => {
    vi.useFakeTimers({ now: new Date(2026, 11, 9, 12), toFake: ["Date"] });
    const wrapper = mount(CustomerDetails, {
      props: {
        customer: {
          ...juniper,
          portal: {
            standing: "invited",
            at: "2026-12-08T15:00:00Z",
            contact: { standing: "invited", at: "2026-12-08T15:00:00Z", password: false },
            people: 1,
            signers: 1,
          },
        },
        canEdit: false,
      },
      global: { plugins: [makeRouter()] },
    });
    vi.useRealTimers();
    const at = wrapper.findAll("dt").findIndex((dt) => dt.text() === "Portal");
    expect(wrapper.findAll("dd")[at]!.text()).toBe("Invited Dec 8, not signed in yet");
  });

  it("say under the contact's name that they own the account, and that they sign in to the portal once they have", () => {
    const cases = [
      { standing: "visited" as const, want: "Account owner · signs in to the portal" },
      { standing: "invited" as const, want: "Account owner" },
      { standing: "never" as const, want: "Account owner" },
    ];
    for (const c of cases) {
      const at = c.standing === "never" ? null : "2026-12-08T15:00:00Z";
      const wrapper = mount(CustomerDetails, {
        props: {
          customer: {
            ...harbor,
            portal: {
              ...harbor.portal,
              standing: c.standing,
              at,
              contact: { standing: c.standing, at, password: false },
            },
          },
          canEdit: false,
        },
        global: { plugins: [makeRouter()] },
      });
      expect(wrapper.get('[data-test="contact-role"]').text(), c.standing).toBe(c.want);
    }
    // Nobody to deal with has no role to say.
    const nobody = mount(CustomerDetails, {
      props: { customer: juniper, canEdit: false },
      global: { plugins: [makeRouter()] },
    });
    expect(nobody.find('[data-test="contact-role"]').exists()).toBe(false);
  });

  it("say when the customer is left out of reminders", () => {
    const wrapper = mount(CustomerDetails, {
      props: { customer: { ...harbor, reminders: false }, canEdit: false },
      global: { plugins: [makeRouter()] },
    });
    const at = wrapper.findAll("dt").findIndex((dt) => dt.text() === "Reminders");
    expect(wrapper.findAll("dd")[at]!.text()).toBe("Off");
  });

  it("say whether the customer takes late fees under Reminders, as drawn, only while Settings adds them", () => {
    const details = (customer: Customer): [string, string][] => {
      const wrapper = mount(CustomerDetails, {
        props: { customer, canEdit: false },
        global: { plugins: [makeRouter()] },
      });
      const dd = wrapper.findAll("dd").map((d) => d.text());
      return wrapper.findAll("dt").map((dt, i) => [dt.text(), dd[i]!] as [string, string]);
    };
    const around = (rows: [string, string][]) =>
      rows.slice(
        rows.findIndex(([dt]) => dt === "Reminders"),
        -1,
      );
    expect(around(details({ ...harbor, adds_fees: true }))).toEqual([
      ["Reminders", "On"],
      ["Late fees", "On"],
    ]);
    expect(around(details({ ...harbor, adds_fees: true, late_fees: false }))).toEqual([
      ["Reminders", "On"],
      ["Late fees", "Off"],
    ]);
    expect(around(details({ ...harbor, adds_fees: false }))).toEqual([["Reminders", "On"]]);
  });

  it("say a waiver of the processing fees after the language, only while Settings › Payments adds a fee", () => {
    const rows = (customer: Customer): string[] =>
      mount(CustomerDetails, { props: { customer, canEdit: false }, global: { plugins: [makeRouter()] } })
        .findAll("dt")
        .map((dt) => dt.text());
    const wrapper = mount(CustomerDetails, {
      props: { customer: { ...harbor, fees: false, processing_fees: true }, canEdit: false },
      global: { plugins: [makeRouter()] },
    });
    const dt = wrapper.findAll("dt").map((d) => d.text());
    const at = dt.indexOf("Processing fee");
    expect(dt[at - 1]).toBe("Language");
    expect(wrapper.findAll("dd")[at]!.text()).toBe("Waived");
    expect(rows({ ...harbor, fees: true, processing_fees: true })).not.toContain("Processing fee");
    expect(rows({ ...harbor, fees: false, processing_fees: false })).not.toContain("Processing fee");
    expect(rows({ ...harbor, fees: false })).not.toContain("Processing fee");
  });

  it("say a currency and a language the words have no name for by their codes", () => {
    const wrapper = mount(CustomerDetails, {
      props: { customer: { ...juniper, currency: "XTS", language: "tlh", country: "ZZ" }, canEdit: false },
      global: { plugins: [makeRouter()] },
    });
    const dd = wrapper.findAll("dd").map((d) => d.text());
    expect(dd).toContain("XTS");
    expect(dd).toContain("tlh");
  });
});

describe("what happened with a customer", () => {
  it("says each thing in words, with who did it in bold unless it was the customer", () => {
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [
          entry(7, "customers.note_pinned", { details: { note: "Call Dana first." } }),
          entry(6, "customers.changed", { details: { fields: ["address", "terms_days", "send_to", "mystery", 3] } }),
          entry(5, "customers.restored"),
          entry(4, "customers.archived"),
          entry(3, "customers.portal_signed_in", { actor_kind: "customer", actor_name: "Dana Whitfield" }),
          entry(2, "customers.merged", { actor_kind: "system", actor_name: "BillCycle" }),
          entry(1, "customers.added"),
        ],
      },
    });
    const items = wrapper.findAll("li");
    const said = (li: (typeof items)[number]): string =>
      li.text().replace(li.find(".when").text(), "").replace(/\s+/g, " ");
    expect(items.map(said)).toEqual([
      "Sam Ortiz pinned a note: “Call Dana first.”",
      "Sam Ortiz changed the address, terms, invoice recipients, and mystery",
      "Sam Ortiz brought the customer back",
      "Sam Ortiz archived the customer",
      "Dana Whitfield: customers.portal_signed_in",
      "BillCycle: customers.merged",
      "Sam Ortiz added the customer",
    ]);
    expect(items[0]!.find("b").text()).toBe("Sam Ortiz");
    expect(items[4]!.find("b").exists()).toBe(false);
    expect(items[5]!.find("b").text()).toBe("BillCycle");
    expect(items.map((li) => li.classes().join(" "))).toEqual(["", "", "ok", "warn", "", "", "ok"]);
    expect(items[0]!.find(".when").text()).toMatch(/^\p{Lu}.*, \d{1,2}:\d{2}\s[AP]M$/u);
  });

  it("says a draft invoice by what it comes to, and by what it is for when it says, a deletion in amber", () => {
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [
          entry(5, "invoices.draft_deleted", { details: { title: "", total: 50_000, currency: "USD" } }),
          entry(4, "invoices.draft_changed", {
            details: { title: "Website care, December", total: 103_869, total_before: 100_800, currency: "USD" },
          }),
          entry(3, "invoices.draft_made", { details: { title: "", total: 62_000, currency: "EUR" } }),
          entry(2, "invoices.draft_made", { details: { title: "Hosting", total: "lots", currency: "USD" } }),
          entry(1, "invoices.paid", { details: { title: "Hosting" } }),
          entry(0, "invoices.draft_made", {
            details: { title: "Office move", total: 181_250, currency: "USD", project: "Office move", minutes: 870 },
          }),
        ],
      },
    });
    const items = wrapper.findAll("li");
    const said = (li: (typeof items)[number]): string =>
      li.text().replace(li.find(".when").text(), "").replace(/\s+/g, " ").trim();
    expect(items.map(said)).toEqual([
      "Sam Ortiz deleted a draft invoice for $500.00",
      "Sam Ortiz changed “Website care, December”, a draft invoice for $1,038.69",
      "Sam Ortiz drafted an invoice for €620.00",
      // A total it cannot read is left out rather than guessed.
      "Sam Ortiz drafted “Hosting”, an invoice for",
      "Sam Ortiz: invoices.paid",
      // One made from a project's time, by its hours, as drawn.
      "Sam Ortiz invoiced 14.5 h of project time",
    ]);
    expect(items.map((li) => li.classes().join(" "))).toEqual(["warn", "", "", "", "", ""]);
  });

  it("says a quote by its number, a draft deleted in amber and an approval in green", () => {
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [
          entry(4, "quotes.draft_deleted", { details: { number: "QUO-2026-0094", title: "Phones" } }),
          entry(3, "quotes.draft_changed", { details: { number: "QUO-2026-0093" } }),
          entry(2, "quotes.draft_made", { details: { number: "QUO-2026-0093" } }),
          entry(1, "quotes.approved", { details: { number: "QUO-2026-0093" } }),
        ],
      },
    });
    const items = wrapper.findAll("li");
    const said = (li: (typeof items)[number]): string =>
      li.text().replace(li.find(".when").text(), "").replace(/\s+/g, " ").trim();
    expect(items.map(said)).toEqual([
      "Sam Ortiz deleted draft quote QUO-2026-0094",
      "Sam Ortiz changed draft quote QUO-2026-0093",
      "Sam Ortiz drafted quote QUO-2026-0093",
      "Sam Ortiz approved quote QUO-2026-0093",
    ]);
    expect(items.map((li) => li.classes().join(" "))).toEqual(["warn", "", "", "ok"]);
    // A number is kept whole on its line, as drawn.
    expect(items[0]!.find(".text-nowrap").text()).toBe("QUO-2026-0094");
  });

  it("says a quote sent, viewed and reminded of, as drawn, sent in blue", () => {
    const dana = { actor_kind: "customer" as const, actor_name: "Dana Whitlock" };
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [
          entry(6, "quotes.link_renewed", { ...dana, details: { number: "QUO-2026-0090" } }),
          entry(5, "quotes.reminded", { details: { number: "QUO-2026-0090" } }),
          entry(4, "quotes.extended", { details: { number: "QUO-2026-0090" } }),
          entry(3, "quotes.sent_again", { details: { number: "QUO-2026-0090" } }),
          entry(2, "quotes.viewed", { ...dana, details: { number: "QUO-2026-0090" } }),
          entry(1, "quotes.sent", { details: { number: "QUO-2026-0090" } }),
        ],
      },
    });
    const items = wrapper.findAll("li");
    const said = (li: (typeof items)[number]): string =>
      li.text().replace(li.find(".when").text(), "").replace(/\s+/g, " ").trim();
    expect(items.map(said)).toEqual([
      "Dana Whitlock asked for a fresh link to quote QUO-2026-0090",
      "Sam Ortiz sent a reminder for quote QUO-2026-0090",
      "Sam Ortiz extended quote QUO-2026-0090 and sent it again",
      "Sam Ortiz sent quote QUO-2026-0090 again",
      "Dana Whitlock viewed quote QUO-2026-0090",
      "Sam Ortiz sent quote QUO-2026-0090",
    ]);
    expect(items.map((li) => li.classes().join(" "))).toEqual(["", "", "accent", "accent", "", "accent"]);
  });

  it("says an invoice sent by its number, sent in blue and voided in red, and the customer by name, plainly", () => {
    const customer = { actor_kind: "customer" as const, actor_name: "Dana Whitfield" };
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [
          entry(7, "invoices.link_renewed", { ...customer, details: { number: "INV-2026-0003" } }),
          entry(6, "invoices.viewed", { ...customer, details: { number: "INV-2026-0003" } }),
          entry(5, "invoices.voided", { details: { number: "INV-2026-0002", title: "Fitting room network" } }),
          entry(4, "invoices.voided", { details: { number: "INV-2026-0002" } }),
          entry(3, "invoices.sent_again", { details: { number: "INV-2026-0003", title: "Front desk refresh" } }),
          entry(2, "invoices.sent", { details: { number: "INV-2026-0003", title: "Front desk refresh" } }),
          entry(1, "invoices.sent", { details: { number: "INV-2026-0001" } }),
        ],
      },
    });
    const items = wrapper.findAll("li");
    const said = (li: (typeof items)[number]): string =>
      li.text().replace(li.find(".when").text(), "").replace(/\s+/g, " ").trim();
    expect(items.map(said)).toEqual([
      "Dana Whitfield asked for a fresh link to INV-2026-0003",
      "Dana Whitfield viewed INV-2026-0003",
      "Sam Ortiz voided INV-2026-0002, Fitting room network",
      "Sam Ortiz voided INV-2026-0002",
      // Sent again, it is said by its number alone: the words for it have no title.
      "Sam Ortiz sent INV-2026-0003 again",
      "Sam Ortiz sent INV-2026-0003, Front desk refresh",
      "Sam Ortiz sent INV-2026-0001",
    ]);
    expect(items.map((li) => li.classes().join(" "))).toEqual([
      "",
      "",
      "danger",
      "danger",
      "accent",
      "accent",
      "accent",
    ]);
    expect(items[0]!.find("b").exists()).toBe(false);
    expect(items[2]!.get("b").text()).toBe("Sam Ortiz");
  });

  it("says a send later by when it goes, scheduled in blue, called off in amber and not made in red", () => {
    vi.useFakeTimers({ now: new Date(2026, 11, 8, 12), toFake: ["Date"] });
    const details = { title: "Website care, December", total: 103_869, currency: "USD", at: "2026-12-09T08:00" };
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [
          entry(4, "invoices.not_sent", {
            actor_kind: "system",
            actor_name: "BillCycle",
            details: { ...details, title: "", problem: "Harbor & Pine Dental is archived." },
          }),
          entry(3, "invoices.unscheduled", { details }),
          entry(2, "invoices.scheduled", { details: { ...details, to: ["dana@harborpine.example"] } }),
          entry(1, "invoices.scheduled", { details: { ...details, title: "", at: "soon" } }),
        ],
      },
    });
    const items = wrapper.findAll("li");
    const said = (li: (typeof items)[number]): string =>
      li.text().replace(li.find(".when").text(), "").replace(/\s+/g, " ").trim();
    expect(items.map(said)).toEqual([
      "BillCycle could not send an invoice for $1,038.69 as scheduled",
      "Sam Ortiz cancelled sending “Website care, December”, an invoice for $1,038.69",
      "Sam Ortiz scheduled “Website care, December”, an invoice for $1,038.69, to be sent Wed, Dec 9, 8:00 AM",
      // A time it cannot read is left out rather than guessed.
      "Sam Ortiz scheduled an invoice for $1,038.69 to be sent",
    ]);
    expect(items.map((li) => li.classes().join(" "))).toEqual(["danger", "warn", "accent", "accent"]);
    expect(items[0]!.get("b").text()).toBe("BillCycle");
    vi.useRealTimers();
  });

  it("says how the contact gets into the portal, and the ways in staff sent them, in blue, with where each went", () => {
    const dana = { actor_kind: "customer" as const, actor_name: "Dana Whitfield" };
    const to = { to: "billing@harborpine.example" };
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [
          entry(5, "portal.signed_out_elsewhere", { ...dana, details: { sessions: 2 } }),
          entry(4, "portal.password_removed", dana),
          entry(3, "portal.password_set", dana),
          entry(2, "portal.link_sent", { details: { name: "Harbor & Pine Dental", contact: "Dana Whitfield", ...to } }),
          entry(1, "portal.invited", { details: { name: "Harbor & Pine Dental", contact: "Dana Whitfield", ...to } }),
          entry(0, "portal.autopay_link_sent", {
            details: { name: "Harbor & Pine Dental", contact: "Dana Whitfield", subscription: "Website care", ...to },
          }),
        ],
      },
    });
    const items = wrapper.findAll("li");
    const said = (li: (typeof items)[number]): string =>
      li.text().replace(li.find(".when").text(), "").replace(/\s+/g, " ");
    expect(items.map(said)).toEqual([
      "Dana Whitfield signed out of the portal everywhere else",
      "Dana Whitfield took away their portal password",
      "Dana Whitfield chose a password for the portal",
      "Sam Ortiz sent the contact a sign-in link, at billing@harborpine.example",
      "Sam Ortiz invited the contact to the portal, at billing@harborpine.example",
      "Sam Ortiz sent the contact a link to turn on autopay for Website care, at billing@harborpine.example",
    ]);
    expect(items.map((li) => li.classes().join(" "))).toEqual(["", "", "", "accent", "accent", "accent"]);
    expect(items[3]!.get("b").text()).toBe("Sam Ortiz");
  });

  it("says staff viewed the portal as the customer, in amber, as the strip they looked through is", () => {
    const wrapper = mount(CustomerActivity, {
      props: { entries: [entry(1, "portal.viewed", { details: { name: "Harbor & Pine Dental" } })] },
    });
    const li = wrapper.get("li");
    expect(li.text().replace(li.get(".when").text(), "")).toBe("Sam Ortiz viewed the portal as the customer");
    expect(li.classes()).toEqual(["warn"]);
  });

  it("says what was done with their people, by name, and a way in sent to one who is not the contact", () => {
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [
          entry(5, "customers.person_added", { details: { person: "Jamie Cole", role: "pays" } }),
          entry(4, "customers.person_changed", { details: { person: "Jamie Cole", fields: ["title", "emails"] } }),
          entry(3, "customers.person_removed", { details: { person: "Front desk", role: "email" } }),
          entry(2, "portal.invited", { details: { person: "Jamie Cole", to: "jamie@cole.example" } }),
          entry(1, "portal.link_sent", { details: { person: "Jamie Cole", to: "jamie@cole.example" } }),
        ],
      },
    });
    expect(wrapper.findAll("li").map((li) => li.text().replace(li.get(".when").text(), ""))).toEqual([
      "Sam Ortiz added Jamie Cole, who pays invoices",
      "Sam Ortiz changed Jamie Cole’s title and emails",
      "Sam Ortiz took Front desk off their people",
      "Sam Ortiz invited Jamie Cole to the portal, at jamie@cole.example",
      "Sam Ortiz sent Jamie Cole a sign-in link, at jamie@cole.example",
    ]);
  });

  it("names whom staff viewed the portal as, once a look records it", () => {
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [entry(1, "portal.viewed", { details: { name: "Harbor & Pine Dental", person: "Jamie Cole" } })],
      },
    });
    const li = wrapper.get("li");
    expect(li.text().replace(li.get(".when").text(), "")).toBe("Sam Ortiz viewed the portal as Jamie Cole");
    expect(li.classes()).toEqual(["warn"]);
  });

  it("says a reminder by the invoice's number and what it is for, in amber once the invoice was overdue", () => {
    const system = { actor_kind: "system" as const, actor_name: "BillCycle" };
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [
          entry(2, "invoices.reminded", {
            ...system,
            details: { number: "INV-2026-0003", title: "Front desk refresh", step: "after", days: 3 },
          }),
          entry(1, "invoices.reminded", { ...system, details: { number: "INV-2026-0003", step: "before", days: 3 } }),
        ],
      },
    });
    const items = wrapper.findAll("li");
    const said = (li: (typeof items)[number]): string =>
      li.text().replace(li.find(".when").text(), "").replace(/\s+/g, " ").trim();
    expect(items.map(said)).toEqual([
      "BillCycle sent a reminder for INV-2026-0003, Front desk refresh",
      "BillCycle sent a reminder for INV-2026-0003",
    ]);
    expect(items.map((li) => li.classes().join(" "))).toEqual(["warn", ""]);
    expect(items[0]!.get("b").text()).toBe("BillCycle");
  });

  it("says who asked the contact to add a payment method, and at which address", () => {
    const wrapper = mount(CustomerActivity, {
      props: { entries: [entry(1, "payments.method_asked", { details: { to: "office@granitepeak.example" } })] },
    });
    const li = wrapper.get("li");
    expect(li.text().replace(li.get(".when").text(), "").replace(/\s+/g, " ").trim()).toBe(
      "Sam Ortiz asked the contact to add a payment method, at office@granitepeak.example",
    );
    expect(li.classes()).toEqual(["accent"]);
  });

  it("says BillCycle reminded the contact that a saved card is about to expire, by the card, in amber", () => {
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [
          entry(1, "payments.expiry_reminded", {
            actor_kind: "system",
            actor_name: "BillCycle",
            details: {
              method: "card",
              card: "visa",
              bank: "",
              last4: "1881",
              to: "office@granitepeak.example",
              contact: "Luis Moreno",
              ends_on: "2026-12-31",
            },
          }),
        ],
      },
    });
    const li = wrapper.get("li");
    expect(li.text().replace(li.get(".when").text(), "").replace(/\s+/g, " ").trim()).toBe(
      "BillCycle reminded the contact that Visa ••1881 is about to expire, at office@granitepeak.example",
    );
    expect(li.classes()).toEqual(["warn"]);
  });

  it("says a payment recorded by its number, what it came to and how it came, in green", () => {
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [
          entry(2, "payments.recorded", {
            details: { number: "PAY-2026-0414", amount: 115625, currency: "USD", method: "check", reference: "3134" },
          }),
          entry(1, "payments.recorded", {
            actor_name: "Lee Chen",
            details: { number: "PAY-2026-0398", amount: 30000, currency: "CAD", method: "transfer", reference: "" },
          }),
        ],
      },
    });
    const items = wrapper.findAll("li");
    const said = (li: (typeof items)[number]): string =>
      li.text().replace(li.find(".when").text(), "").replace(/\s+/g, " ").trim();
    expect(items.map(said)).toEqual([
      "Sam Ortiz recorded payment PAY-2026-0414, $1,156.25 by Check 3134",
      "Lee Chen recorded payment PAY-2026-0398, CA$300.00 by Bank transfer",
    ]);
    expect(items.map((li) => li.classes().join(" "))).toEqual(["ok", "ok"]);
    expect(items[1]!.get("b").text()).toBe("Lee Chen");
  });

  it("says a payment the customer made online by its number, what it came to and its card, the name plain", () => {
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [
          entry(1, "payments.paid_online", {
            actor_kind: "customer",
            actor_name: "Dana Whitlock",
            details: {
              number: "PAY-2026-0415",
              amount: 95000,
              currency: "USD",
              method: "card",
              card: "visa",
              last4: "4242",
            },
          }),
        ],
      },
    });
    const li = wrapper.get("li");
    expect(li.text().replace(li.get(".when").text(), "").trim()).toBe(
      "Dana Whitlock made payment PAY-2026-0415 online, $950.00 by Visa ••4242",
    );
    expect(li.classes()).toEqual(["ok"]);
    expect(li.find("b").exists()).toBe(false);
  });

  it("says who charged a payment to the customer's saved card or bank account, with their agreement", () => {
    const charged = (action: string, how: Record<string, unknown>) =>
      entry(1, action, {
        details: { number: "PAY-2026-0417", amount: 95000, currency: "USD", charged: true, ...how },
      });
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [
          charged("payments.paid_online", { method: "card", card: "visa", last4: "4242" }),
          charged("payments.bank_started", { method: "bank_account", bank: "Ledyard Bank", last4: "3307" }),
        ],
      },
    });
    const items = wrapper.findAll("li");
    expect(items.map((li) => li.text().replace(li.get(".when").text(), "").trim())).toEqual([
      "Sam Ortiz charged payment PAY-2026-0417, $950.00 by Visa ••4242",
      "Sam Ortiz charged payment PAY-2026-0417, $950.00 by Ledyard Bank ••3307",
    ]);
    // How it went is as it was paid: through, in green, or on its way from the bank, in blue.
    expect(items.map((li) => li.classes().join(" "))).toEqual(["ok", "accent"]);
  });

  it("says a bank payment the customer started by its number, what it came to and its bank, in blue", () => {
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [
          entry(1, "payments.bank_started", {
            actor_kind: "customer",
            actor_name: "Dana Whitlock",
            details: {
              number: "PAY-2026-0416",
              amount: 95000,
              currency: "USD",
              method: "bank_account",
              bank: "Ledyard Bank",
              last4: "3307",
            },
          }),
        ],
      },
    });
    const li = wrapper.get("li");
    expect(li.text().replace(li.get(".when").text(), "").trim()).toBe(
      "Dana Whitlock started bank payment PAY-2026-0416, $950.00 by Ledyard Bank ••3307",
    );
    expect(li.classes()).toEqual(["accent"]);
  });

  it("says in the provider's name that a bank payment cleared, in green, or that the bank returned it, in red", () => {
    const bank = (action: string) =>
      entry(1, action, {
        actor_kind: "system",
        actor_name: "Stripe",
        details: {
          number: "PAY-2026-0416",
          amount: 95000,
          currency: "USD",
          method: "bank_account",
          bank: "Ledyard Bank",
          last4: "3307",
        },
      });
    const wrapper = mount(CustomerActivity, {
      props: { entries: [bank("payments.cleared"), bank("payments.returned")] },
    });
    const items = wrapper.findAll("li");
    const said = (li: (typeof items)[number]): string => li.text().replace(li.find(".when").text(), "").trim();
    expect(items.map(said)).toEqual([
      "Stripe said bank payment PAY-2026-0416 cleared, $950.00 by Ledyard Bank ••3307",
      "Stripe said the bank returned payment PAY-2026-0416, $950.00 by Ledyard Bank ••3307",
    ]);
    expect(items.map((li) => li.classes().join(" "))).toEqual(["ok", "danger"]);
    expect(items[0]!.find("b").text()).toBe("Stripe");
  });

  it("says a payment method saved, in green, and one removed, in amber, by what it is, in the provider's name too", () => {
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [
          entry(1, "payments.method_saved", {
            actor_kind: "customer",
            actor_name: "Maya Brooks",
            details: { method: "card", card: "visa", bank: "", last4: "4242" },
          }),
          entry(2, "payments.method_removed", {
            actor_kind: "system",
            actor_name: "Stripe",
            details: { method: "bank_account", card: "", bank: "TEST BANK", last4: "6789" },
          }),
        ],
      },
    });
    const items = wrapper.findAll("li");
    const said = (li: (typeof items)[number]): string => li.text().replace(li.find(".when").text(), "").trim();
    expect(items.map(said)).toEqual([
      "Maya Brooks saved Visa ••4242 to pay with",
      "Stripe removed the saved TEST BANK ••6789",
    ]);
    expect(items.map((li) => li.classes().join(" "))).toEqual(["ok", "warn"]);
  });

  it("says autopay turned on with their PayPal account, in green, as drawn, and with a card by the card", () => {
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [
          entry(2, "payments.autopay_on", {
            actor_kind: "customer",
            actor_name: "Martha Quinn",
            details: { method: "paypal", card: "", bank: "", last4: "", email: "stay@blueheroninn.example" },
          }),
          entry(1, "payments.autopay_on", {
            actor_kind: "customer",
            actor_name: "Martha Quinn",
            details: { method: "card", card: "visa", bank: "", last4: "4242" },
          }),
        ],
      },
    });
    const items = wrapper.findAll("li");
    const said = (li: (typeof items)[number]): string => li.text().replace(li.find(".when").text(), "").trim();
    expect(items.map(said)).toEqual([
      "Martha Quinn turned on autopay with their PayPal account",
      "Martha Quinn turned on autopay with Visa ••4242",
    ]);
    expect(items.map((li) => li.classes().join(" "))).toEqual(["ok", "ok"]);
  });

  it("says money given back from a payment by how much and the payment's number, in amber", () => {
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [
          entry(1, "payments.refunded", {
            details: { number: "PAY-2026-0414", amount: 5000, currency: "USD", reason: "customer_asked" },
          }),
        ],
      },
    });
    const li = wrapper.get("li");
    expect(li.text().replace(li.get(".when").text(), "").replace(/\s+/g, " ").trim()).toBe(
      "Sam Ortiz refunded $50.00 of payment PAY-2026-0414",
    );
    expect(li.classes()).toEqual(["warn"]);
  });

  it("says a payment disputed by the card holder's bank, or with PayPal by its payer, as the provider told of it", () => {
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [
          entry(2, "payments.disputed", {
            actor_kind: "system",
            actor_name: "PayPal",
            details: { number: "PAY-2026-0418", amount: 31_085, currency: "USD", method: "paypal" },
          }),
          entry(1, "payments.disputed", {
            actor_kind: "system",
            actor_name: "Stripe",
            details: {
              number: "PAY-2026-0397",
              amount: 22_000,
              currency: "USD",
              method: "card",
              card: "mastercard",
              last4: "5100",
            },
          }),
        ],
      },
    });
    const items = wrapper.findAll("li");
    const said = (li: (typeof items)[number]): string =>
      li.text().replace(li.get(".when").text(), "").replace(/\s+/g, " ").trim();
    expect(items.map(said)).toEqual([
      "PayPal said the payer disputed payment PAY-2026-0418, $310.85 by PayPal",
      "Stripe said the card holder's bank disputed payment PAY-2026-0397, $220.00 by Mastercard ••5100",
    ]);
    expect(items.map((li) => li.classes().join(" "))).toEqual(["danger", "danger"]);
  });

  it("says how the provider told a dispute ended: won, or lost, with what went back for it", () => {
    const card = { method: "card", card: "mastercard", last4: "5100" };
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [
          entry(2, "payments.refunded", {
            actor_kind: "system",
            actor_name: "Stripe",
            details: { number: "PAY-2026-0398", amount: 22_000, currency: "USD", reason: "dispute_lost", ...card },
          }),
          entry(1, "payments.dispute_won", {
            actor_kind: "system",
            actor_name: "Stripe",
            details: { number: "PAY-2026-0397", amount: 22_000, currency: "USD", ...card },
          }),
        ],
      },
    });
    const items = wrapper.findAll("li");
    const said = (li: (typeof items)[number]): string =>
      li.text().replace(li.get(".when").text(), "").replace(/\s+/g, " ").trim();
    expect(items.map(said)).toEqual([
      "Stripe said the dispute of payment PAY-2026-0398 was lost, and $220.00 of it went back",
      "Stripe said the dispute of payment PAY-2026-0397, $220.00 by Mastercard ••5100, was won",
    ]);
    expect(items.map((li) => li.classes().join(" "))).toEqual(["warn", "ok"]);
  });

  it("says how else the provider told a dispute ended, each in its colour", () => {
    const card = { method: "card", card: "mastercard", last4: "5100" };
    const told = (id: number, action: string, details: Record<string, unknown>) =>
      entry(id, action, {
        actor_kind: "system",
        actor_name: "Stripe",
        details: { number: "PAY-2026-0397", amount: 22_000, currency: "USD", ...card, ...details },
      });
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [
          told(5, "payments.dispute_currency", { amount: 21_500, currency: "EUR", paid_in: "USD" }),
          told(4, "payments.dispute_over", { amount: 23_500, left: 22_000, over: 1_500 }),
          told(3, "payments.dispute_reversed", { settled: false }),
          told(2, "payments.dispute_reversed", { settled: true }),
          told(1, "payments.inquiry_closed", {}),
        ],
      },
    });
    const items = wrapper.findAll("li");
    const said = (li: (typeof items)[number]): string =>
      li.text().replace(li.get(".when").text(), "").replace(/\s+/g, " ").trim();
    expect(items.map(said)).toEqual([
      "Stripe said the dispute of payment PAY-2026-0397 was lost for €215.00, in another currency",
      "Stripe said the dispute of payment PAY-2026-0397 was lost for $235.00, more than was left of it, and $220.00 " +
        "was recorded lost: check the dispute at Stripe, which usually gives back what was refunded before",
      "Stripe said the lost dispute of payment PAY-2026-0397 was reversed, and $220.00 came back",
      "Stripe said the lost dispute of payment PAY-2026-0397 was reversed, and $220.00 came back",
      "Stripe said the inquiry into payment PAY-2026-0397, $220.00 by Mastercard ••5100, closed with no dispute",
    ]);
    expect(items.map((li) => li.classes().join(" "))).toEqual(["danger", "danger", "warn", "ok", "ok"]);
  });

  it("says account credit applied to an invoice by how much and the invoice's number, in green, by whoever applied it", () => {
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [
          entry(2, "payments.credit_applied", {
            actor_kind: "system",
            actor_name: "BillCycle",
            details: { number: "INV-2026-0432", amount: 12000, currency: "USD", how: "sent" },
          }),
          entry(1, "payments.credit_applied", {
            details: { number: "INV-2026-0431", amount: 5000, currency: "USD", how: "staff" },
          }),
        ],
      },
    });
    const items = wrapper.findAll("li");
    const said = (li: (typeof items)[number]): string =>
      li.text().replace(li.get(".when").text(), "").replace(/\s+/g, " ").trim();
    expect(items.map(said)).toEqual([
      "BillCycle applied $120.00 of account credit to invoice INV-2026-0432",
      "Sam Ortiz applied $50.00 of account credit to invoice INV-2026-0431",
    ]);
    expect(items.map((li) => li.classes().join(" "))).toEqual(["ok", "ok"]);
  });

  it("says money marked to give back kept as account credit by how much and the payment's number, in green", () => {
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [
          entry(1, "payments.kept_as_credit", {
            details: { number: "PAY-2026-0415", customer: "Harbor & Pine Dental", amount: 7500, currency: "USD" },
          }),
        ],
      },
    });
    const li = wrapper.get("li");
    expect(li.text().replace(li.get(".when").text(), "").replace(/\s+/g, " ").trim()).toBe(
      "Sam Ortiz kept $75.00 of payment PAY-2026-0415 as account credit",
    );
    expect(li.classes()).toEqual(["ok"]);
  });

  // A day of another year than this one says its year, as everywhere.
  it("says each thing done with a subscription of theirs by its name, and the day it names, as Activity colours it", () => {
    const sub = { name: "Managed IT", amount: 95000, currency: "USD", every_count: 1, every_unit: "month" };
    const portal = { actor_kind: "customer" as const, actor_name: "Dana Whitlock" };
    const system = { actor_kind: "system" as const, actor_name: "BillCycle" };
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [
          entry(15, "subscriptions.made", { details: { ...sub, quote: "QUO-2027-0004" } }),
          entry(14, "subscriptions.changed", { details: { ...sub, amount_before: 90000 } }),
          entry(13, "subscriptions.ran_now", { details: { ...sub, run_on: "2027-01-01" } }),
          entry(12, "subscriptions.started_now", { details: sub }),
          entry(11, "subscriptions.paused", { details: { ...sub, until: "2027-02-15" } }),
          entry(10, "subscriptions.paused", { ...system, details: { ...sub, autopay: "INV-2027-0012" } }),
          entry(9, "subscriptions.resumed", { details: { ...sub, next_run_on: "2027-03-01" } }),
          entry(8, "subscriptions.skipped", { details: { ...sub, skipped: "2027-01-01" } }),
          entry(7, "subscriptions.end_set", { details: { ...sub, ends_on: "2027-06-30" } }),
          entry(6, "subscriptions.start_moved", {
            details: { ...sub, number: "QUO-2027-0004", starts_on: "2027-03-01", from: "2027-02-01" },
          }),
          entry(5, "subscriptions.cancelled", { ...portal, details: { ...sub, ends_on: "2027-12-31" } }),
          entry(4, "subscriptions.kept", { details: { ...sub, how: "By phone" } }),
          entry(3, "subscriptions.change_asked", { ...portal, details: { ...sub, what: "fewer" } }),
          entry(2, "subscriptions.ended", { ...system, details: sub }),
          entry(1, "subscriptions.mystery", { details: sub }),
        ],
      },
    });
    const items = wrapper.findAll("li");
    const said = (li: (typeof items)[number]): string =>
      li.text().replace(li.get(".when").text(), "").replace(/\s+/g, " ").trim();
    expect(items.map(said)).toEqual([
      "Sam Ortiz made the subscription Managed IT",
      "Sam Ortiz changed the subscription Managed IT",
      "Sam Ortiz ran the subscription Managed IT now",
      "Sam Ortiz started the subscription Managed IT now",
      "Sam Ortiz paused the subscription Managed IT until Feb 15, 2027",
      "BillCycle paused the subscription Managed IT after autopay's last try at INV-2027-0012",
      "Sam Ortiz resumed the subscription Managed IT",
      "Sam Ortiz skipped the Jan 1, 2027 run of Managed IT",
      "Sam Ortiz set the subscription Managed IT to end on Jun 30, 2027",
      "Sam Ortiz moved the start of quote QUO-2027-0004 on Managed IT to Mar 1, 2027",
      "Dana Whitlock cancelled the subscription Managed IT, which runs to Dec 31, 2027",
      "Sam Ortiz kept the subscription Managed IT going",
      "Dana Whitlock asked for a change to the subscription Managed IT",
      "BillCycle ended the subscription Managed IT",
      "Sam Ortiz: subscriptions.mystery",
    ]);
    expect(items.map((li) => li.classes().join(" "))).toEqual([
      "ok",
      "",
      "ok",
      "ok",
      "warn",
      "warn",
      "ok",
      "warn",
      "warn",
      "",
      "warn",
      "ok",
      "accent",
      "warn",
      "",
    ]);
    expect(items[10]!.find("b").exists()).toBe(false);
  });

  it("says each thing done with a credit note of theirs by its number, as Activity colours it", () => {
    const note = { number: "CN-2026-0007", amount: 22100, currency: "USD" };
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [
          entry(5, "credit_notes.issued", { details: note }),
          entry(4, "credit_notes.sent", { details: note }),
          entry(3, "credit_notes.refunded", { details: note }),
          entry(2, "credit_notes.given_back", {
            actor_kind: "system",
            actor_name: "BillCycle",
            details: { ...note, invoice: "INV-2026-0068" },
          }),
          entry(1, "credit_notes.voided", { details: note }),
        ],
      },
    });
    const items = wrapper.findAll("li");
    const said = (li: (typeof items)[number]): string =>
      li.text().replace(li.get(".when").text(), "").replace(/\s+/g, " ").trim();
    expect(items.map(said)).toEqual([
      "Sam Ortiz issued credit note CN-2026-0007",
      "Sam Ortiz emailed credit note CN-2026-0007 again",
      "Sam Ortiz refunded credit note CN-2026-0007",
      "BillCycle gave credit note CN-2026-0007 back its share of voided invoice INV-2026-0068",
      "Sam Ortiz voided credit note CN-2026-0007",
    ]);
    expect(items.map((li) => li.classes().join(" "))).toEqual(["warn", "accent", "warn", "warn", "danger"]);
    expect(items[3]!.findAll(".text-nowrap").map((n) => n.text())).toEqual(["CN-2026-0007", "INV-2026-0068"]);
  });

  it("says a late fee added and removed, and autopay's tries at an invoice, by the invoice's number", () => {
    const system = { actor_kind: "system" as const, actor_name: "BillCycle" };
    const tried = {
      number: "INV-2026-0388",
      amount: 97850,
      currency: "USD",
      method: "card",
      card: "visa",
      last4: "4242",
    };
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [
          entry(6, "invoices.late_fee_added", { ...system, details: { number: "INV-2026-0388", amount: 2500 } }),
          entry(5, "invoices.late_fee_removed", { details: { number: "INV-2026-0388", amount: 2500 } }),
          entry(4, "payments.autopay_declined", { ...system, details: tried }),
          entry(3, "payments.autopay_gave_up", { ...system, details: tried }),
          entry(2, "payments.autopay_paused", {
            ...system,
            details: { method: "card", card: "visa", last4: "4242", declined: true, invoice: "INV-2026-0388" },
          }),
          entry(1, "payments.autopay_asked", { details: { ...tried, to: "dana@harborpine.example" } }),
          entry(0, "payments.autopay_asked", {
            details: { ...tried, code: "authentication_required", to: "dana@harborpine.example" },
          }),
        ],
      },
    });
    const items = wrapper.findAll("li");
    const said = (li: (typeof items)[number]): string =>
      li.text().replace(li.get(".when").text(), "").replace(/\s+/g, " ").trim();
    expect(items.map(said)).toEqual([
      "BillCycle added a late fee to INV-2026-0388",
      "Sam Ortiz removed a late fee from INV-2026-0388",
      "BillCycle charged INV-2026-0388 by autopay, and the bank declined it",
      "BillCycle stopped trying INV-2026-0388 by autopay after the last try was declined",
      "BillCycle paused autopay after the last try at INV-2026-0388 was declined",
      "Sam Ortiz asked the customer for another card for INV-2026-0388",
      "Sam Ortiz asked the customer to pay INV-2026-0388 from its link",
    ]);
    expect(items.map((li) => li.classes().join(" "))).toEqual([
      "warn",
      "",
      "danger",
      "danger",
      "warn",
      "accent",
      "accent",
    ]);
  });

  it("names PayPal for autopay's try PayPal declined, and asks for what autopay could not charge, as the emails do", () => {
    const system = { actor_kind: "system" as const, actor_name: "BillCycle" };
    const payPal = { number: "INV-2026-0419", amount: 26910, currency: "USD", method: "paypal" };
    const bank = { number: "INV-2026-0431", amount: 95000, currency: "USD", method: "bank_account" };
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [
          entry(4, "payments.autopay_declined", { ...system, details: payPal }),
          entry(3, "payments.autopay_asked", { details: { ...payPal, to: "stay@blueheroninn.example" } }),
          entry(2, "payments.autopay_declined", { ...system, details: bank }),
          entry(1, "payments.autopay_asked", { details: { ...bank, to: "stay@blueheroninn.example" } }),
        ],
      },
    });
    const items = wrapper.findAll("li");
    const said = (li: (typeof items)[number]): string =>
      li.text().replace(li.get(".when").text(), "").replace(/\s+/g, " ").trim();
    expect(items.map(said)).toEqual([
      "BillCycle charged INV-2026-0419 by autopay, and PayPal declined it",
      "Sam Ortiz asked the customer to update PayPal for INV-2026-0419",
      "BillCycle charged INV-2026-0431 by autopay, and the bank declined it",
      "Sam Ortiz asked the customer for another bank account for INV-2026-0431",
    ]);
    expect(items.map((li) => li.classes().join(" "))).toEqual(["danger", "accent", "danger", "accent"]);
  });

  it("names each switch a change turned, late fees and receipts among them", () => {
    const wrapper = mount(CustomerActivity, {
      props: {
        entries: [
          entry(1, "customers.changed", { details: { fields: ["reminders", "late_fees", "quotes", "receipts"] } }),
        ],
      },
    });
    const li = wrapper.get("li");
    expect(li.text().replace(li.get(".when").text(), "").replace(/\s+/g, " ").trim()).toBe(
      "Sam Ortiz changed the reminders, late fees, quote emails, and receipt emails",
    );
  });

  it("says a change that names no fields, and a note entry without its note, with what it has", () => {
    const wrapper = mount(CustomerActivity, {
      props: { entries: [entry(2, "customers.note_added", { details: { note: 12 } }), entry(1, "customers.changed")] },
    });
    const items = wrapper.findAll("li");
    expect(items[0]!.text()).toContain("Sam Ortiz wrote a note: “”");
    expect(items[1]!.text()).toContain("Sam Ortiz changed the");
  });
});

describe("the notes on a customer", () => {
  it("shows the pinned first with its chip, and lets an editor write one, pin one and let one go", async () => {
    fetchMock.mockResolvedValueOnce(json({ items: notes }));
    const wrapper = mount(CustomerNotes, { props: { slug: harbor.slug, canEdit: true } });
    await flushPromises();
    expect(fetchMock.mock.calls[0]![0]).toBe("/api/v1/admin/customers/harbor-pine-dental/notes");
    const items = wrapper.findAll("li");
    expect(items).toHaveLength(2);
    expect(items[0]!.text()).toContain("Sam Ortiz");
    expect(items[0]!.text()).toContain("Pinned");
    expect(items[0]!.find(".bc-note").text()).toBe("Call Dana before any on-site visit.");
    expect(items[0]!.find("button").text()).toBe("Unpin");
    expect(items[0]!.find("button").attributes("title")).toBe("Let it go from the top");
    expect(items[1]!.find("button").text()).toBe("Pin");
    expect(items[1]!.find("button").attributes("title")).toBe("Pin to the top");

    expect(wrapper.find("button[type=submit]").attributes("disabled")).toBeUndefined();
    await wrapper.find("textarea").setValue("Pays by check.");
    fetchMock.mockResolvedValueOnce(
      json(
        { id: 3, author_name: "Sam Ortiz", body: "Pays by check.", pinned: false, created_at: "2026-12-07T16:00:00Z" },
        201,
      ),
    );
    fetchMock.mockResolvedValueOnce(json({ items: notes }));
    await wrapper.find("form").trigger("submit");
    await flushPromises();
    const [path, init] = fetchMock.mock.calls[1]!;
    expect([path, init?.method, init?.body]).toEqual([
      "/api/v1/admin/customers/harbor-pine-dental/notes",
      "POST",
      JSON.stringify({ body: "Pays by check." }),
    ]);
    expect((wrapper.find("textarea").element as HTMLTextAreaElement).value).toBe("");
    expect(wrapper.emitted("changed")).toHaveLength(1);

    fetchMock.mockResolvedValueOnce(json({ ...notes[1], pinned: true }));
    fetchMock.mockResolvedValueOnce(json({ items: notes }));
    await wrapper.findAll("li")[1]!.find("button").trigger("click");
    await flushPromises();
    const [pinPath, pinInit] = fetchMock.mock.calls[3]!;
    expect([pinPath, pinInit?.method, pinInit?.body]).toEqual([
      "/api/v1/admin/customers/harbor-pine-dental/notes/1",
      "PATCH",
      JSON.stringify({ pinned: true }),
    ]);
    expect(wrapper.emitted("changed")).toHaveLength(2);
  });

  it("says what the server refused under the box, and when pinning failed", async () => {
    fetchMock.mockResolvedValueOnce(json({ items: notes }));
    const wrapper = mount(CustomerNotes, { props: { slug: harbor.slug, canEdit: true } });
    await flushPromises();
    fetchMock.mockResolvedValueOnce(json({ error: "Write the note first.", code: "validation" }, 422));
    await wrapper.find("form").trigger("submit");
    await flushPromises();
    expect(wrapper.find("textarea").classes()).toContain("is-invalid");
    expect(wrapper.find(".invalid-feedback").text()).toBe("Write the note first.");
    fetchMock.mockResolvedValueOnce(json({ error: "Harbor & Pine Dental has no note 1.", code: "not_found" }, 404));
    await wrapper.findAll("li")[1]!.find("button").trigger("click");
    await flushPromises();
    expect(wrapper.find(".alert-danger").text()).toBe("Harbor & Pine Dental has no note 1.");
  });

  it("shows a viewer the notes without the box or the buttons, says when there are none, and reads another customer's", async () => {
    fetchMock.mockResolvedValueOnce(json({ items: [notes[1]] }));
    const wrapper = mount(CustomerNotes, { props: { slug: harbor.slug, canEdit: false } });
    await flushPromises();
    expect(wrapper.find("textarea").exists()).toBe(false);
    expect(wrapper.find("li button").exists()).toBe(false);
    expect(wrapper.find("li").text()).not.toContain("Pinned");
    fetchMock.mockResolvedValueOnce(json({ items: [] }));
    await wrapper.setProps({ slug: juniper.slug });
    await flushPromises();
    expect(fetchMock.mock.calls[1]![0]).toBe("/api/v1/admin/customers/juniper-ridge-veterinary/notes");
    expect(wrapper.text()).toContain("No notes yet.");
  });

  it("says when the notes could not be read", async () => {
    fetchMock.mockRejectedValueOnce(new TypeError("offline"));
    const wrapper = mount(CustomerNotes, { props: { slug: harbor.slug, canEdit: false } });
    await flushPromises();
    expect(wrapper.find(".alert-danger").exists()).toBe(true);
    expect(wrapper.text()).not.toContain("No notes yet.");
  });
});
