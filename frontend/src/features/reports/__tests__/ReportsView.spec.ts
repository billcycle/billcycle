// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type DOMWrapper, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import ReportsView from "@/features/reports/ReportsView.vue";
import { useAdminSessionStore } from "@/stores/adminSession";

import { aging, fees, lastYear, methods, oneRate, online, revenue, tax, way } from "./reports";

const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
let router: Router;
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

const Blank = { template: "<p>page</p>" };

// open shows Reports at the address given, with the API answering as answers say, for an Admin who reads the records.
async function open(path: string, answers: Answers) {
  useAdminSessionStore().me = { ...sam, permissions: ["records.read", "settings.read"] };
  answer(fetchMock, answers);
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/reports/:report(revenue|aging|methods|tax|fees)", name: "admin-reports", component: ReportsView },
      { path: "/invoices", name: "admin-invoices", component: Blank },
      { path: "/invoices/:number", name: "admin-invoice", component: Blank },
      { path: "/payments", name: "admin-payments", component: Blank },
      { path: "/customers", name: "admin-customers", component: Blank },
      { path: "/customers/:slug", name: "admin-customer", component: Blank },
      { path: "/settings/taxes", name: "admin-settings-taxes", component: Blank },
      { path: "/settings/payments", name: "admin-settings-payments", component: Blank },
    ],
  });
  await router.push(path);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] } });
  await flushPromises();
  return wrapper;
}

// tiles are the figures as they read: what each counts, the figure, and the lines under it.
const tiles = (w: VueWrapper) =>
  w
    .findAll(".bc-kpi")
    .map((k) => [k.get(".lbl").text(), k.get(".val").text(), ...k.findAll(".sub").map((s) => s.text())]);
// cells are a table's rows in a card, each as its cells read, and foot its total row.
const cells = (rows: DOMWrapper<Element>[]) => rows.map((r) => r.findAll("td").map((c) => c.text()));
const body = (w: VueWrapper, card: string) => cells(w.findAll(`[data-test=${card}] tbody tr`));
const foot = (w: VueWrapper, card: string) => cells(w.findAll(`[data-test=${card}] tfoot tr`))[0];
const sub = (w: VueWrapper, card: string) => w.get(`[data-test=${card}] .card-header .bc-sub`).text();
const bars = (w: VueWrapper, card: string) =>
  w.findAll(`[data-test=${card}] .bc-bar-row`).map((r) => r.findAll("span").map((s) => s.text()));

describe("Reports", () => {
  it("opens on Revenue this year, in the business's currency, with the tabs in the drawing's order", async () => {
    const w = await open("/reports/revenue", { "GET /admin/reports/revenue": revenue() });
    expect(asked(fetchMock)).toEqual(["GET /admin/reports/revenue?period=this-year"]);
    expect(w.get("h1").text()).toBe("Reports");
    expect(w.get(".bc-head .bc-sub").text()).toBe("Billed and collected, Jan 1 to Dec 6, 2026");
    const tabs = w.findAll(".bc-tabs .nav-link");
    expect(tabs.map((t) => t.text())).toEqual(["Revenue", "Aging", "By method", "Tax collected", "Fees collected"]);
    expect(tabs.map((t) => t.attributes("aria-current") ?? "")).toEqual(["page", "", "", "", ""]);
    expect(w.get("[data-test=currency-line]").text()).toBe(
      "In USD, the one currency your customers are billed in. Each currency is totalled on its own, and nothing is converted.",
    );
    const [period, currency] = w.findAll<HTMLSelectElement>(".bc-head select");
    expect(period!.attributes("aria-label")).toBe("Period");
    expect(period!.element.value).toBe("this-year");
    expect(period!.findAll("option").map((o) => o.text())).toEqual([
      "This year",
      "Last 12 months",
      "This quarter",
      "Last year",
    ]);
    expect(currency!.attributes("aria-label")).toBe("Currency");
    expect(currency!.findAll("option").map((o) => o.text())).toEqual(["USD"]);
    expect(currency!.element.value).toBe("USD");
    expect(w.get(".bc-head .bc-acts button").text()).toBe("Download CSV");
  });

  it("asks again for the period and the currency chosen, and every tab keeps them", async () => {
    const two = { currencies: ["USD", "CAD"] };
    const w = await open("/reports/revenue", {
      "GET /admin/reports/revenue": revenue(two),
      "GET /admin/reports/revenue?period=last-year": revenue({ ...two, period: lastYear }),
      "GET /admin/reports/revenue?period=last-year&currency=cad": revenue({
        ...two,
        period: lastYear,
        currency: "CAD",
      }),
    });
    await w.findAll("select")[0]!.setValue("last-year");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ period: "last-year" });
    expect(w.get(".bc-head .bc-sub").text()).toBe("Billed and collected, Jan 1 to Dec 31, 2025");
    expect(w.get("[data-test=billed-chart] .bc-sub").text()).toBe("2025, by month");
    await w.findAll("select")[1]!.setValue("CAD");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ period: "last-year", currency: "cad" });
    expect(asked(fetchMock)).toEqual([
      "GET /admin/reports/revenue?period=this-year",
      "GET /admin/reports/revenue?period=last-year",
      "GET /admin/reports/revenue?period=last-year&currency=cad",
    ]);
    expect(w.get("[data-test=currency-line]").text()).toMatch(
      /^In CAD, one of the currencies your customers are billed/,
    );
    expect(w.findAll(".bc-tabs .nav-link").map((t) => t.attributes("href"))).toEqual([
      "/reports/revenue?period=last-year&currency=cad",
      "/reports/aging?period=last-year&currency=cad",
      "/reports/methods?period=last-year&currency=cad",
      "/reports/tax?period=last-year&currency=cad",
      "/reports/fees?period=last-year&currency=cad",
    ]);
  });

  it("reads Aging of today, in the currency chosen, with no period to choose", async () => {
    const w = await open("/reports/aging?period=last-year&currency=usd", { "GET /admin/reports/aging": aging() });
    expect(asked(fetchMock)).toEqual(["GET /admin/reports/aging?currency=usd"]);
    expect(w.get(".bc-head .bc-sub").text()).toBe("What is owed on December 6, 2026, by how late it is");
    expect(w.findAll(".bc-head select").map((s) => s.attributes("aria-label"))).toEqual(["Currency"]);
  });

  it("shows no tab another's figures while its own are on their way", async () => {
    let arrive: (r: Response) => void = () => {};
    const w = await open("/reports/revenue", {
      "GET /admin/reports/revenue": revenue(),
      "GET /admin/reports/aging": () => new Promise<Response>((r) => (arrive = r)) as unknown as Response,
    });
    expect(w.find("[data-test=billed-chart]").exists()).toBe(true);
    await w.findAll(".bc-tabs .nav-link")[1]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/reports/aging");
    expect(w.find("[data-test=billed-chart]").exists()).toBe(false);
    expect(w.find("[data-test=currency-line]").exists()).toBe(false);
    expect(w.get(".bc-head .bc-acts button").attributes("disabled")).toBeDefined();
    arrive(json(aging()));
    await flushPromises();
    expect(w.find("[data-test=by-age]").exists()).toBe(true);
  });

  it("says when a report could not be read", async () => {
    const w = await open("/reports/tax", {
      "GET /admin/reports/tax": () => Promise.reject(new TypeError("Failed to fetch")) as unknown as Response,
    });
    expect(w.get(".alert-danger").text()).toBe("Couldn't reach the server. Check your connection and try again.");
    expect(w.findAll(".bc-head select")[1]!.attributes("disabled")).toBeDefined();
  });
});

describe("Revenue", () => {
  it("adds up what was billed and collected, each month, and the customers billed the most", async () => {
    const w = await open("/reports/revenue", { "GET /admin/reports/revenue": revenue() });
    expect(tiles(w)).toEqual([
      ["Billed", "$24,360.00", "41 invoices"],
      ["Collected", "$18,700.50", "37 payments"],
      ["Collected of billed", "77%", "$5,659.50 still open"],
      ["Days to get paid", "12.4", "On average, leaving out autopay"],
    ]);
    expect(w.findAll(".bc-kpis a").map((a) => a.attributes("href"))).toEqual(["/invoices", "/payments"]);
    expect(w.get("[data-test=billed-chart] .bc-sub").text()).toBe("2026, by month · December so far");
    expect(w.get("[data-test=billed-chart] [role=img]").attributes("aria-label")).toBe(
      "Billed and collected by month, 2026",
    );
    expect(sub(w, "top")).toBe("By what was billed this year");
    expect(body(w, "top")).toEqual([
      ["HPHarbor & Pine Dental", "12", "$11,000.00", "45%", "—"],
      ["KLKestrel Law", "8", "$5,500.00", "23%", "$1,200.00"],
    ]);
    expect(w.get("[data-test=top] .progress").attributes("aria-valuenow")).toBe("100");
    expect(w.findAll("[data-test=top] .progress")[1]!.attributes("aria-valuenow")).toBe("50");
    const months = body(w, "figures");
    expect(months).toHaveLength(12);
    expect(months[0]).toEqual(["Jan", "$2,000.00", "$1,500.00"]);
    expect(months[11]).toEqual(["Dec", "$2,360.00", "$2,200.50"]);
    expect(foot(w, "figures")).toEqual(["Year", "$24,360.00", "$18,700.50"]);
  });

  it("opens a customer from their row, and leaves a click on their name to its link", async () => {
    const w = await open("/reports/revenue", { "GET /admin/reports/revenue": revenue() });
    await w.findAll("[data-test=top] tbody tr")[1]!.findAll("td")[2]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/customers/kestrel-law");
  });

  it("says when nothing was billed, and has no days to get paid while nothing is paid", async () => {
    const w = await open("/reports/revenue?period=last-year", {
      "GET /admin/reports/revenue": revenue({
        period: lastYear,
        billed: { amount: 0, count: 0 },
        collected: { amount: 0, count: 0 },
        open: 0,
        days_to_pay: null,
        top: [],
      }),
    });
    expect(tiles(w)[2]).toEqual(["Collected of billed", "0%", "$0.00 still open"]);
    expect(tiles(w)[3]).toEqual(["Days to get paid", "—", "On average, leaving out autopay"]);
    expect(body(w, "top")).toEqual([["Nothing was billed last year."]]);
  });
});

describe("Aging", () => {
  it("adds up what is owed by how late it is, the invoices overdue and each customer who owes", async () => {
    const w = await open("/reports/aging", { "GET /admin/reports/aging": aging() });
    expect(tiles(w)).toEqual([
      ["Outstanding", "$5,659.50", "6 open invoices"],
      ["Overdue", "$2,659.50", "3 invoices"],
      ["Not yet due", "$3,000.00", "3 invoices"],
      ["Oldest", "93 days", "INV-2026-0281 · Osprey Charter Services"],
    ]);
    expect(w.findAll(".bc-kpi")[1]!.classes()).toContain("danger");
    expect(w.findAll(".bc-kpis a").map((a) => a.attributes("href"))).toEqual([
      "/invoices",
      "/invoices?status=overdue",
      "/invoices/INV-2026-0281",
    ]);
    expect(sub(w, "by-age")).toBe("$5,659.50 in 6 open invoices");
    expect(w.findAll("[data-test=by-age] .bc-stackbar span").map((s) => s.attributes("title"))).toEqual([
      "Not yet due: $3,000.00",
      "1–30 days: $1,200.00",
      "31–60 days: $440.00",
      "Over 90 days: $1,019.50",
    ]);
    expect(body(w, "by-age")).toEqual([
      ["Not yet due", "3", "$3,000.00", "53%"],
      ["1–30 days", "1", "$1,200.00", "21%"],
      ["31–60 days", "1", "$440.00", "8%"],
      ["61–90 days", "0", "$0.00", "0%"],
      ["Over 90 days", "1", "$1,019.50", "18%"],
    ]);
    expect(foot(w, "by-age")).toEqual(["Total", "6", "$5,659.50", "100%"]);
    expect(sub(w, "overdue")).toBe("3 invoices · reminders and late fees go out on their own");
    expect(body(w, "overdue")).toEqual([
      ["INV-2026-0281Charter season", "Osprey Charter Services", "Sep 4", "93", "$1,019.50"],
      ["INV-2026-0402", "Kestrel Law", "Oct 20", "47", "$440.00"],
      ["INV-2026-0455Retainer", "Kestrel Law", "Nov 21", "15", "$1,200.00"],
    ]);
    expect(foot(w, "overdue")).toEqual(["Total", "", "", "", "$2,659.50"]);
    expect(sub(w, "by-customer")).toBe("3 customers with an open balance, the most overdue first");
    expect(w.findAll("[data-test=by-customer] thead th").map((h) => h.text())).toEqual([
      "Customer",
      "Not yet due",
      "1–30",
      "31–60",
      "61–90",
      "Over 90",
      "Overdue",
      "Total",
    ]);
    expect(body(w, "by-customer")).toEqual([
      ["Osprey Charter Services", "—", "—", "—", "—", "$1,019.50", "$1,019.50", "$1,019.50"],
      ["Kestrel Law", "$1,000.00", "$1,200.00", "$440.00", "—", "—", "$1,640.00", "$2,640.00"],
      ["Harbor & Pine Dental", "$2,000.00", "—", "—", "—", "—", "—", "$2,000.00"],
    ]);
    expect(foot(w, "by-customer")).toEqual([
      "Total",
      "$3,000.00",
      "$1,200.00",
      "$440.00",
      "$0.00",
      "$1,019.50",
      "$2,659.50",
      "$5,659.50",
    ]);
  });

  it("opens an invoice and a customer from their rows", async () => {
    const w = await open("/reports/aging", { "GET /admin/reports/aging": aging() });
    await w.findAll("[data-test=overdue] tbody tr")[1]!.findAll("td")[4]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices/INV-2026-0402");
    await router.push("/reports/aging");
    await flushPromises();
    await w.findAll("[data-test=by-customer] tbody tr")[0]!.findAll("td")[7]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/customers/osprey-charter");
  });

  it("says so when nothing is owed", async () => {
    const nothing = { amount: 0, count: 0 };
    const w = await open("/reports/aging", {
      "GET /admin/reports/aging": aging({
        spans: [nothing, nothing, nothing, nothing, nothing],
        outstanding: nothing,
        overdue: nothing,
        late: [],
        customers: [],
      }),
    });
    expect(tiles(w)[1]).toEqual(["Overdue", "$0.00", "No invoices"]);
    expect(w.findAll(".bc-kpi")[1]!.classes()).not.toContain("danger");
    expect(tiles(w)[3]).toEqual(["Oldest", "—", "Nothing overdue"]);
    expect(w.findAll("[data-test=by-age] .bc-stackbar span")).toHaveLength(0);
    expect(body(w, "overdue")).toEqual([["Nothing is overdue."]]);
    expect(body(w, "by-customer")).toEqual([["Nobody owes anything."]]);
  });
});

describe("By method", () => {
  it("adds up how customers paid, each way it came, and what each provider kept", async () => {
    const w = await open("/reports/methods", { "GET /admin/reports/methods": methods() });
    expect(asked(fetchMock)).toEqual(["GET /admin/reports/methods?period=this-year"]);
    expect(w.get(".bc-head .bc-sub").text()).toBe("How customers paid this year");
    expect(tiles(w)).toEqual([
      ["Collected", "$18,700.50", "37 payments"],
      ["Paid online", "$15,200.00", "81% of it, by card, bank account or PayPal"],
      ["By autopay", "$6,000.00", "8 payments"],
      ["Recorded by staff", "$3,500.50", "Checks and bank transfers"],
    ]);
    expect(sub(w, "how-paid")).toBe("Money collected this year, by method");
    expect(bars(w, "how-paid")).toEqual([
      ["Card", "$10,000.00"],
      ["Bank account", "$4,000.00"],
      ["Check", "$3,500.50"],
      ["PayPal", "$1,200.00"],
    ]);
    expect(w.findAll("[data-test=how-paid] .bc-bar-row i").map((i) => i.classes().join(" "))).toEqual([
      "bi bi-credit-card",
      "bi bi-bank",
      "bi bi-envelope-paper",
      "bi bi-paypal",
    ]);
    expect(sub(w, "brands")).toBe("$10,000.00 on 20 card payments");
    expect(bars(w, "brands")).toEqual([
      ["Visa", "$6,000.00"],
      ["Mastercard", "$3,000.00"],
      ["Other cards", "$1,000.00"],
    ]);
    expect(body(w, "by-method")).toEqual([
      ["CardThrough Stripe", "20", "$10,000.00", "53%", "6", "$300.00", "$303.00"],
      ["Bank accountThrough Stripe", "5", "$4,000.00", "21%", "2", "No fee", "$18.00"],
      ["PayPalThrough PayPal", "3", "$1,200.00", "6%", "—", "$42.00", "$44.28"],
      ["CheckRecorded by staff", "9", "$3,500.50", "19%", "—", "—", "—"],
    ]);
    expect(foot(w, "by-method")).toEqual(["Total", "37", "$18,700.50", "100%", "8", "$342.00", "$365.28"]);
    expect(w.get("[data-test=by-method] .card-footer").text()).toBe(
      "Of what was paid before the processing fee, Stripe kept 3.03% on cards and 0.45% on bank accounts, and PayPal kept 3.69%. See fees collected.",
    );
    expect(w.get("[data-test=by-method] .card-footer a").attributes("href")).toBe("/reports/fees");
  });

  it("says when nothing came in, and says nothing of what was kept while no provider has said", async () => {
    const w = await open("/reports/methods", {
      "GET /admin/reports/methods": methods({
        collected: { amount: 0, count: 0 },
        online: 0,
        by_staff: 0,
        autopay: { amount: 0, count: 0 },
        ways: [],
        brands: [],
      }),
    });
    expect(w.get("[data-test=how-paid] .card-body").text()).toBe("Nothing came in this year.");
    expect(w.get("[data-test=brands] .card-body").text()).toBe("Nothing was paid by card this year.");
    expect(sub(w, "brands")).toBe("$0.00 on no card payments");
    expect(body(w, "by-method")).toEqual([["Nothing came in this year."]]);
    expect(w.find("[data-test=by-method] .card-footer").exists()).toBe(false);
  });
});

describe("Tax collected", () => {
  it("adds up the tax by where the customer is, each quarter, and how tax is worked out now", async () => {
    const w = await open("/reports/tax", { "GET /admin/reports/tax": tax() });
    expect(asked(fetchMock)).toEqual(["GET /admin/reports/tax?period=this-year"]);
    expect(w.get(".bc-head .bc-sub").text()).toBe("Sales tax by where the customer is, on the invoices paid this year");
    expect(tiles(w)).toEqual([
      ["Tax collected", "$1,023.12", "On invoices paid this year"],
      ["Taxable sales", "$16,238.54", "of $18,700.50 in sales"],
      ["Still to collect", "$102.30", "On invoices not yet paid"],
      ["Exempt customers", "1", "Mapleton Library Foundation"],
    ]);
    expect(w.get("[data-test=by-rate] h2").text()).toBe("By region");
    expect(body(w, "by-rate")).toEqual([
      ["VermontSUT-0042871$96.00 still to collect", "6%", "28", "$16,000.00", "$960.00", "$96.00"],
      ["BurlingtonLocal tax$6.30 still to collect", "1%", "10", "$5,000.00", "$50.00", "$6.30"],
      ["Maine", "5.5%", "2", "$238.54", "$13.12", "—"],
    ]);
    expect(foot(w, "by-rate")).toEqual(["Total", "", "30", "$16,238.54", "$1,023.12", "$102.30"]);
    expect(body(w, "by-quarter")).toEqual([
      ["Q1 2026", "7", "$4,500.00", "$4,000.00", "$250.00"],
      ["Q2 2026", "8", "$4,600.00", "$4,000.00", "$250.00"],
      ["Q3 2026", "7", "$4,700.00", "$4,000.00", "$260.00"],
      ["Q4 2026", "8", "$4,900.50", "$4,238.54", "$263.12"],
    ]);
    expect(foot(w, "by-quarter")).toEqual(["Year", "30", "$18,700.50", "$16,238.54", "$1,023.12"]);
    expect(sub(w, "how")).toBe("By where the customer is");
    expect(w.findAll("[data-test=how] .bc-row-line").map((l) => l.findAll("span").map((s) => s.text()))).toEqual([
      ["Vermont", "6%, plus 1% in 2 towns"],
      ["Maine", "5.5%"],
      ["New Hampshire", "No sales tax"],
      ["Anywhere else", "None"],
      ["Taxed", "Lines marked taxable"],
      ["Not taxed", "Not taxed", "Lines not marked taxable"],
    ]);
    expect(w.findAll("[data-test=how] .card-body p").map((p) => p.text())).toEqual([
      "Vermont’s local tax is charged in Burlington and Winooski.",
      "Exempt, with a certificate on file:",
      "Settings › Taxes sets the rates and where each applies.",
    ]);
    expect(w.findAll("[data-test=how] li").map((l) => l.text())).toEqual([
      "Mapleton Library Foundation, 2 invoices for $1,590.00",
    ]);
    expect(w.get("[data-test=how] a").attributes("href")).toBe("/settings/taxes");
  });

  it("adds up the tax at each rate where one rate is charged everywhere", async () => {
    const w = await open("/reports/tax", { "GET /admin/reports/tax": oneRate() });
    expect(w.get(".bc-head .bc-sub").text()).toBe("Sales tax at each rate, on the invoices paid this year");
    expect(tiles(w)[3]).toEqual(["Exempt customers", "0", "None"]);
    expect(w.get("[data-test=by-rate] h2").text()).toBe("By rate");
    expect(sub(w, "by-rate")).toBe("From each invoice's own tax lines");
    expect(body(w, "by-rate")).toEqual([
      ["Sales tax$102.30 still to collect", "6%", "30", "$16,238.54", "$1,023.12", "$102.30"],
    ]);
    expect(sub(w, "how")).toBe("One rate everywhere");
    expect(w.findAll("[data-test=how] .bc-row-line").map((l) => l.findAll("span").map((s) => s.text()))).toEqual([
      ["Sales tax", "6%, the default"],
      ["Reduced", "2.5%"],
      ["Taxed", "Lines marked taxable"],
      ["Not taxed", "Not taxed", "Lines not marked taxable"],
    ]);
    expect(w.findAll("[data-test=how] .card-body p").map((p) => p.text())).toEqual([
      "No customer is marked exempt.",
      "Settings › Taxes sets the rates and where each applies.",
    ]);
  });

  it("says when no tax was charged, and lists the exempt without a certificate as exempt", async () => {
    const w = await open("/reports/tax", {
      "GET /admin/reports/tax": tax({
        rates: [],
        exempt: [
          { slug: "mapleton-library", name: "Mapleton Library Foundation", certificate: "", invoices: 0, billed: 0 },
        ],
      }),
    });
    expect(body(w, "by-rate")).toEqual([["No tax was charged, and none is owed."]]);
    expect(w.findAll("[data-test=how] .card-body p")[1]!.text()).toBe("Exempt:");
    expect(w.get("[data-test=how] li").text()).toBe("Mapleton Library Foundation, No invoices for $0.00");
  });
});

describe("Fees collected", () => {
  it("adds up the fees customers paid against what each provider kept, by month and by provider", async () => {
    const w = await open("/reports/fees", { "GET /admin/reports/fees": fees() });
    expect(asked(fetchMock)).toEqual(["GET /admin/reports/fees?period=this-year"]);
    expect(w.get(".bc-head .bc-sub").text()).toBe(
      "The processing fees customers paid, against what each provider kept",
    );
    expect(tiles(w)).toEqual([
      ["Fees collected", "$342.00", "Stripe 3% on cards, PayPal 3.5%"],
      ["Providers' fees", "$365.28", "What Stripe and PayPal kept"],
      ["Not covered", "$23.28", "Providers' fees less the fees collected"],
      ["Costs covered", "98%", "On cards and PayPal, the fees against what the providers kept"],
    ]);
    expect(sub(w, "fees-chart")).toBe("2026 · December so far");
    expect(w.get("[data-test=fees-chart] [role=img]").attributes("aria-label")).toBe(
      "Fees collected and providers' fees by month, 2026",
    );
    expect(body(w, "by-provider")).toEqual([
      ["StripeCard · 3%", "20", "3%", "$300.00", "$303.00", "−$3.00"],
      ["StripeBank account · No fee", "5", "No fee", "—", "$18.00", "−$18.00"],
      ["PayPalEvery payment · 3.5%", "3", "3.5%", "$42.00", "$44.28", "−$2.28"],
    ]);
    expect(foot(w, "by-provider")).toEqual(["Total", "28", "", "$342.00", "$365.28", "−$23.28"]);
    expect(w.get("[data-test=by-provider] .card-footer").text()).toBe(
      "Of what was paid before the processing fee, Stripe kept 3.03% on cards and 0.45% on bank accounts, and PayPal kept 3.69%. Customers pay 3% on cards, 3.5% with PayPal, and nothing from a bank account; Settings › Payments sets the rates.",
    );
    expect(w.get("[data-test=by-provider] .card-footer a").attributes("href")).toBe("/settings/payments");
    const months = body(w, "fee-figures");
    expect(months[0]).toEqual(["Jan", "$0.00", "$0.00"]);
    expect(months[11]).toEqual(["Dec", "$342.00", "$365.28"]);
    expect(foot(w, "fee-figures")).toEqual(["Year", "$342.00", "$365.28"]);
  });

  it("lists each way the providers take though nothing came, says what is not known, and charges no fee", async () => {
    const card = online[0]!;
    const w = await open("/reports/fees", {
      "GET /admin/reports/fees": fees({
        fees: 0,
        kept: 0,
        not_known: 2,
        ways: [way("card", "dev", { ...card, provider: "dev", fees: 0, kept: 0, kept_of: 0, not_known: 2 })],
        terms: {
          card_provider: "stripe",
          card: { on: false, percent: 0, fixed: 0 },
          paypal_provider: "paypal",
          paypal: false,
          paypal_fee: { on: true, percent: 3.5, fixed: 0 },
        },
      }),
    });
    expect(tiles(w)).toEqual([
      ["Fees collected", "$0.00", "No fee is charged now"],
      ["Providers' fees", "$0.00", "What Stripe and Stripe stand-in kept", "2 payments' fees not yet known"],
      ["Not covered", "$0.00", "Providers' fees less the fees collected"],
      ["Costs covered", "0%", "On cards and PayPal, the fees against what the providers kept"],
    ]);
    expect(body(w, "by-provider")).toEqual([
      ["StripeCard · No fee", "0", "No fee", "—", "$0.00", "$0.00"],
      ["StripeBank account · No fee", "0", "No fee", "—", "$0.00", "$0.00"],
      ["Stripe stand-inCard · —", "20", "—", "—", "$0.00", "$0.00"],
    ]);
    expect(w.get("[data-test=by-provider] .card-footer").text()).toBe(
      "Customers pay nothing on cards and nothing from a bank account; Settings › Payments sets the rates.",
    );
  });
});

describe("Download CSV", () => {
  // The file the page gave, by its name and its lines, read as its bytes are: a Blob's text() takes the byte order mark
  // away.
  let saved: { name: string; text: Promise<string> } | null = null;
  beforeEach(() => {
    saved = null;
    let blob: Blob | null = null;
    vi.spyOn(URL, "createObjectURL").mockImplementation((b) => {
      blob = b as Blob;
      return "blob:report";
    });
    vi.spyOn(URL, "revokeObjectURL").mockImplementation(() => {});
    vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (this: HTMLAnchorElement) {
      saved = {
        name: this.download,
        text: blob!.arrayBuffer().then((bytes) => new TextDecoder("utf-8", { ignoreBOM: true }).decode(bytes)),
      };
    });
  });

  async function download(path: string, answers: Answers): Promise<string[]> {
    const w = await open(path, answers);
    await w.get(".bc-head .bc-acts button").trigger("click");
    return (await saved!.text).split("\r\n");
  }

  it("gives Revenue's figures and tables in the tab's words, named for the report, its last day and currency", async () => {
    const lines = await download("/reports/revenue", { "GET /admin/reports/revenue": revenue() });
    expect(saved!.name).toBe("revenue-2026-12-06-usd.csv");
    expect(lines.slice(0, 18)).toEqual([
      '\uFEFF"Revenue","Billed and collected, Jan 1 to Dec 6, 2026","USD"',
      "",
      '"Billed","24360.00"',
      '"Invoices","41"',
      '"Collected","18700.50"',
      '"Payments","37"',
      '"Collected of billed","77%"',
      '"Open now","5659.50"',
      '"Days to get paid","12.4"',
      "",
      '"Top customers"',
      '"Customer","Invoices","Billed","Share","Open now"',
      '"Harbor & Pine Dental","12","11000.00","45%","0.00"',
      '"Kestrel Law","8","5500.00","23%","1200.00"',
      "",
      '"The figures"',
      '"Month","Billed","Collected"',
      '"Jan 2026","2000.00","1500.00"',
    ]);
    expect(lines.slice(-4)).toEqual(['"Dec 2026","2360.00","2200.50"', '"Year","24360.00","18700.50"', "", ""]);
  });

  it("gives Aging's spans, the invoices overdue and each customer, named for today", async () => {
    const lines = await download("/reports/aging", { "GET /admin/reports/aging": aging() });
    expect(saved!.name).toBe("aging-2026-12-06-usd.csv");
    expect(lines).toContain('"Over 90 days","1","1019.50","18%"');
    expect(lines).toContain('"INV-2026-0281","Charter season","Osprey Charter Services","2026-09-04","93","1019.50"');
    expect(lines).toContain('"Kestrel Law","1000.00","1200.00","440.00","0.00","0.00","1640.00","2640.00"');
  });

  it("gives By method's ways by method and provider", async () => {
    const lines = await download("/reports/methods", { "GET /admin/reports/methods": methods() });
    expect(lines).toContain(
      '"Method","Provider","Payments","Amount","Share","By autopay","Fees collected","Provider\'s fees"',
    );
    expect(lines).toContain('"Card","Stripe","20","10000.00","53%","6","300.00","303.00"');
    expect(lines).toContain('"Check","Recorded by staff","9","3500.50","19%","0","0.00","0.00"');
    expect(lines).toContain('"Other cards","2","1000.00"');
  });

  it("gives Tax collected's rates with each town by its state", async () => {
    const lines = await download("/reports/tax", { "GET /admin/reports/tax": tax() });
    expect(lines).toContain('"Vermont","SUT-0042871","6%","28","16000.00","960.00","96.00"');
    expect(lines).toContain('"Burlington, Vermont","","1%","10","5000.00","50.00","6.30"');
    expect(lines).toContain('"Q4 2026","8","4900.50","4238.54","263.12"');
    expect(lines).toContain('"Mapleton Library Foundation","EX-2231","2","1590.00"');
  });

  it("gives Fees collected's differences as numbers a spreadsheet adds up", async () => {
    const lines = await download("/reports/fees?period=last-year", {
      "GET /admin/reports/fees": fees({ period: lastYear }),
    });
    expect(saved!.name).toBe("fees-2025-12-31-usd.csv");
    expect(lines).toContain('"Stripe","Card","20","3%","300.00","303.00","-3.00"');
    expect(lines).toContain('"Total","","28","","342.00","365.28","-23.28"');
    expect(lines).toContain('"Not covered","23.28"');
  });
});
