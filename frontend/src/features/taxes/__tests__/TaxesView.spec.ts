// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import type { Region, TaxPage } from "@/features/taxes/api";
import TaxesView from "@/features/taxes/TaxesView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

import { canada, europe, maine, newHampshire, norway, once, page, quebec, settings, vermont } from "./taxes";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  // The day a change starts is said without its year when it is this year's.
  vi.useFakeTimers({ now: new Date(2026, 11, 8, 12), toFake: ["Date"] });
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const admin: Staff = { ...sam, permissions: [...sam.permissions, "settings.billing"] };
const viewer: Staff = { ...sam, role: "viewer", permissions: ["settings.read"] };
// reader may read the reports too, as every role but Staff may.
const reader: Staff = { ...admin, permissions: [...admin.permissions, "records.read"] };

const answers = (more: Answers = {}): Answers => ({
  "GET /admin/settings": settings(),
  "GET /admin/taxes": page(),
  ...more,
});

const Blank = { template: "<p>page</p>" };
async function open(more: Answers = {}, me: Staff = admin): Promise<VueWrapper> {
  useAdminSessionStore().me = me;
  answer(fetchMock, answers(more));
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/settings/general", name: "admin-settings-general", component: Blank },
      { path: "/settings/branding", name: "admin-settings-branding", component: Blank },
      { path: "/settings/invoicing", name: "admin-settings-invoicing", component: Blank },
      { path: "/settings/taxes", name: "admin-settings-taxes", component: TaxesView },
      { path: "/settings/payments", name: "admin-settings-payments", component: Blank },
      { path: "/settings/autopay", name: "admin-settings-autopay", component: Blank },
      { path: "/settings/late-fees", name: "admin-settings-late-fees", component: Blank },
      { path: "/settings/custom-fields", name: "admin-settings-custom-fields", component: Blank },
      { path: "/settings/portal", name: "admin-settings-portal", component: Blank },
      { path: "/settings/templates", name: "admin-settings-templates", component: Blank },
      { path: "/settings/mail", name: "admin-settings-mail", component: Blank },
      { path: "/settings/signin", name: "admin-settings-signin", component: Blank },
      { path: "/settings/team", name: "admin-settings-team", component: Blank },
      { path: "/settings/roles", name: "admin-settings-roles", component: Blank },
      { path: "/settings/server", name: "admin-settings-server", component: Blank },
      { path: "/customers/:slug", name: "admin-customer", component: Blank },
      { path: "/reports/:report", name: "admin-reports", component: Blank },
    ],
  });
  await router.push("/settings/taxes");
  wrapper = mount(TaxesView, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return wrapper;
}

// row is the row of a setting, found by its title.
function row(w: VueWrapper, title: string) {
  const found = w.findAll(".bc-set").find((r) => r.get("h3").text().startsWith(title));
  if (!found) {
    throw new Error(`no row ${title}`);
  }
  return found;
}
// source is a row's source line as it reads.
const source = (w: VueWrapper, title: string): string =>
  row(w, title)
    .get(".src")
    .findAll(":scope > *")
    .map((part) => part.text())
    .join(" ");
// section is a section of the page, found by its title.
function section(w: VueWrapper, title: string) {
  const found = w.findAll("section.card").find((s) => s.get("h2").text() === title);
  if (!found) {
    throw new Error(`no section ${title}`);
  }
  return found;
}
// parts is what an element says, part by part, joined by " / ": its own text, each element in it, and each button in
// it by its name.
function parts(el: Element): string {
  return [...el.childNodes]
    .flatMap((n) => {
      if (n.nodeType === Node.TEXT_NODE) {
        return [n.textContent!];
      }
      if (!(n instanceof Element)) {
        return [];
      }
      const buttons = n.tagName === "BUTTON" ? [n] : [...n.querySelectorAll("button")];
      return buttons.length > 0 ? buttons.map((b) => b.getAttribute("aria-label") ?? b.textContent!) : [n.textContent!];
    })
    .map((text) => text.replace(/\s+/g, " ").trim())
    .filter(Boolean)
    .join(" / ");
}
// table is what a section's table says, row by row, cell by cell.
const table = (w: VueWrapper, title: string): string[][] =>
  section(w, title)
    .findAll("tbody tr")
    .map((tr) => tr.findAll("td").map((td) => parts(td.element)));
const foot = (w: VueWrapper, title: string): string => parts(section(w, title).get(".border-top").element);
// button is a button by its name: what a screen reader calls it, which is what it says unless it is labelled.
function button(w: VueWrapper, label: string) {
  const found = w.findAll("button").find((b) => (b.attributes("aria-label") ?? b.text()) === label);
  if (!found) {
    throw new Error(`no button ${label}`);
  }
  return found;
}
const note = (w: VueWrapper) => w.find(".alert-warning[role=note]");
const bar = (w: VueWrapper) => w.get(".bc-savebar .grow").text();
const towns = (rates: [string, string][]): Region["locals"] => rates.map(([town, rate]) => ({ town, rate }));

describe("Settings › Taxes, by location", () => {
  it("lists each state with its rate, its towns, its registration and its customers, then everywhere else", async () => {
    const w = await open();
    expect(w.get(".bc-sub").text()).toBe(
      "Where tax is charged and at what rate, how it is worked out, and the customers who pay none.",
    );
    expect(source(w, "Tax by")).toBe("Changed by Sam Ortiz, Dec 8 · default one rate everywhere Reset");
    expect(row(w, "Where a customer is").text()).toContain("From the billing address");
    expect(source(w, "Where a customer is")).toBe("How BillCycle always works");
    expect(
      section(w, "United States")
        .findAll("thead th")
        .map((th) => th.text()),
    ).toEqual(["State", "Rate", "Registration", "Customers", "Actions"]);
    expect(table(w, "United States")).toEqual([
      [
        "Vermont / Plus 1% local tax in Burlington, Stowe, Woodstock, Middlebury, Brattleboro, and Rutland",
        "6% / 7% there",
        "4021-7781",
        "5",
        "Change Vermont / Edit Vermont",
      ],
      ["Maine", "5.5%", "1186-0042", "2", "Change Maine / Edit Maine"],
      ["New Hampshire / No sales tax", "None", "Not needed", "2", "Change New Hampshire / Edit New Hampshire"],
      ["Everywhere else / Not registered, so no tax: New York and Rhode Island", "None", "—", "2", ""],
    ]);
    expect(foot(w, "United States")).toBe(
      "Add a state or region / 3 customers are in a town with Vermont’s local tax.",
    );
    expect(w.find(".alert-warning").exists()).toBe(false);
    expect(asked(fetchMock)).toEqual(["GET /admin/settings", "GET /admin/taxes"]);
  });

  it("says a change set for later, towns at several rates, a number not given, and who says nowhere", async () => {
    const killington: Region = {
      ...vermont,
      taxes: [{ ...vermont.taxes[0]!, next: { rate: "6.5", from: "2027-01-01" } }],
      locals: towns([
        ["Burlington", "1"],
        ["Stowe", "1"],
        ["Killington", "2"],
      ]),
    };
    const later: Region = {
      ...maine,
      taxes: [{ ...maine.taxes[0]!, registration: "", next: { rate: "6", from: "2026-12-20" } }],
    };
    const many: Region = {
      ...newHampshire,
      id: 4,
      region: "MA",
      taxes: [{ id: 4, name: "", registration: "MA-1", rate: "6.25", next: null }],
      locals: towns([
        ["Ashby", "1"],
        ["Boston", "1"],
        ["Concord", "1"],
        ["Dover", "1"],
        ["Essex", "1"],
        ["Foxborough", "1"],
        ["Groton", "1"],
      ]),
      in_towns: 1,
    };
    const w = await open({
      "GET /admin/taxes": page({
        regions: [killington, later, many],
        elsewhere: { customers: 3, places: [{ country: "CA", region: "", customers: 2 }], no_place: 1 },
      }),
    });
    expect(table(w, "United States").map((r) => r.slice(0, 3))).toEqual([
      [
        "Vermont / Plus 1% local tax in Burlington and Stowe; 2% in Killington",
        "6% / 6.5% from Jan 1, 2027",
        "4021-7781",
      ],
      ["Maine", "5.5% / 6% from Dec 20", "Not given"],
      [
        "Massachusetts / Plus 1% local tax in Ashby, Boston, Concord, Dover, Essex, and 2 more",
        "6.25% / 7.25% there",
        "MA-1",
      ],
      [
        "Everywhere else / Not registered, so no tax: Canada and 1 customer with no state or country given",
        "None",
        "—",
      ],
    ]);
    expect(foot(w, "United States")).toBe("Add a state or region / 4 customers are in a town with a local tax.");
  });

  it("says when nobody is anywhere else, and says nothing of towns when no state has them", async () => {
    const w = await open({
      "GET /admin/taxes": page({
        regions: [maine],
        elsewhere: { customers: 0, places: [], no_place: 0 },
      }),
    });
    expect(table(w, "United States")[1]![0]).toBe("Everywhere else / Not registered, so no tax");
    expect(foot(w, "United States")).toBe("Add a state or region");
  });
});

describe("Other countries", () => {
  it("says that none is listed until one is, with Everywhere else under the states", async () => {
    const w = await open();
    expect(parts(section(w, "Other countries").element.querySelector("p.bc-set-pad")!)).toBe(
      "None is listed, so customers outside the United States pay no tax.",
    );
    expect(section(w, "Other countries").find("table").exists()).toBe(false);
    expect(foot(w, "Other countries")).toBe("Add a country");
    wrapper!.unmount();
    const looking = await open({}, viewer);
    expect(section(looking, "Other countries").find("button").exists()).toBe(false);
  });

  it("lists each place with its taxes, a row each, and then everywhere else", async () => {
    const w = await open({
      "GET /admin/taxes": page({
        regions: [
          quebec,
          canada,
          { ...norway, taxes: [{ ...norway.taxes[0]!, registration: "" }], reverse_charge: true },
        ],
        elsewhere: {
          customers: 2,
          places: [
            { country: "US", region: "NY", customers: 1 },
            { country: "DE", region: "", customers: 1 },
          ],
          no_place: 0,
        },
      }),
    });
    expect(table(w, "United States")).toEqual([["No state is listed, so customers in the United States pay no tax."]]);
    expect(foot(w, "United States")).toBe("Add a state or region");
    expect(
      section(w, "Other countries")
        .findAll("thead th")
        .map((th) => th.text()),
    ).toEqual(["Place", "Tax", "Registration", "Customers", "Actions"]);
    expect(table(w, "Other countries")).toEqual([
      ["Quebec / Canada", "GST 5%", "123456789 RT0001", "3", "Change Quebec / Edit Quebec"],
      ["QST 9.975% / 10% from Jan 1, 2027", "Not given"],
      ["Canada / Except Quebec", "GST 5%", "123456789 RT0001", "1", "Change Canada / Edit Canada"],
      ["Norway / Reverse charge for a Tax ID", "VAT 25%", "Not given", "2", "Change Norway / Edit Norway"],
      ["Everywhere else / Not registered, so no tax: New York and Germany", "None", "—", "2", ""],
    ]);
    expect(section(w, "Other countries").get("tbody td").attributes("rowspan")).toBe("2");
  });
});

describe("EU VAT", () => {
  // rates is the table of the countries' rates, a row each: the country, its rate, and its Change.
  const rates = (w: VueWrapper) =>
    w
      .get("[data-test=eu-rates]")
      .findAll("tbody tr")
      .map((r) => r.findAll("td").map((td) => parts(td.element)));
  const about = (w: VueWrapper): string => section(w, "EU VAT").get(".bc-sec-head p").text();
  const charged = { tax_eu_vat: { value: true, changed: null }, tax_eu_number: { value: "DE123456789" } };

  it("is off until somebody is in the EU, with the likeliest countries' rates", async () => {
    const w = await open();
    expect(about(w)).toBe("For customers in the European Union. Off: no customer is in the EU.");
    expect(source(w, "Charge VAT")).toBe("Default: off");
    expect(row(w, "Your VAT number").get("input").attributes("placeholder")).toBe("None");
    expect(source(w, "Your VAT number")).toBe("Default: none");
    expect(w.text()).not.toContain("Consumers in other EU countries");
    expect(rates(w)).toEqual([
      ["France", "20%", "Change France"],
      ["Germany", "19%", "Change Germany"],
      ["Ireland", "23%", "Change Ireland"],
      ["Italy", "22%", "Change Italy"],
      ["Netherlands", "21%", "Change Netherlands"],
      ["Spain", "21%", "Change Spain"],
    ]);
    expect(source(w, "Rates by country")).toBe("Default: each country’s standard rate");
    expect(row(w, "Rates by country").text()).toContain("27 countries in all");
    await button(w, "Show the other 21").trigger("click");
    expect(rates(w)).toHaveLength(27);
    expect(rates(w)[0]).toEqual(["Austria", "20%", "Change Austria"]);
    await button(w, "Show fewer").trigger("click");
    expect(rates(w)).toHaveLength(6);
  });

  it("shows first the countries with something to see, and what will change in them", async () => {
    const eu = europe({
      FI: { customers: 2 },
      FR: { rate: "5.5", own: true, customers: 1 },
      DE: { next: { rate: "21", from: "2027-01-01" }, own: true },
    });
    const w = await open({ "GET /admin/settings": settings(charged), "GET /admin/taxes": page({ eu }) });
    expect(about(w)).toBe("For customers in the European Union. 3 customers are in the EU.");
    expect(rates(w).slice(0, 3)).toEqual([
      ["Finland / 2 customers", "25.5%", "Change Finland"],
      ["France / 1 customer", "5.5% / Standard rate 20%", "Change France"],
      ["Germany", "19% / 21% from Jan 1, 2027", "Change Germany"],
    ]);
    expect(rates(w)).toHaveLength(6);
    expect(source(w, "Rates by country")).toBe("Changed for France and Germany");
    expect(parts(section(w, "Other countries").element.querySelector("p.bc-set-pad")!)).toBe(
      "None is listed, so customers outside the United States and the European Union pay no tax.",
    );
  });

  it("charges everybody the business's own country's rate when asked to, and says what it leaves alone", async () => {
    const saved = settings(charged);
    const w = await open({ "GET /admin/settings": saved, "PATCH /admin/settings/taxes": saved });
    const whose = row(w, "Consumers in other EU countries");
    expect(whose.findAll("label").map((l) => l.text())).toEqual([
      "The rate of their own country",
      "The rate of your own country, Germany",
    ]);
    await whose.findAll("input")[1]!.setValue(true);
    expect(source(w, "Consumers in other EU countries")).toBe("Not saved yet · was their own country’s rate");
    expect(rates(w)).toEqual([["Germany", "19%", "Change Germany"]]);
    expect(row(w, "Rates by country").text()).toContain("Every consumer pays the rate of your own country.");
    expect(w.text()).not.toContain("countries in all");
    expect(w.text()).toContain("invoices already sent keep their tax");

    // Greece's numbers start with EL; one of no country leaves nobody's own to charge.
    const number = row(w, "Your VAT number").get("input");
    await number.setValue("el 123 456 789");
    expect(rates(w)).toEqual([["Greece", "24%", "Change Greece"]]);
    await number.setValue("EU372000041");
    expect(row(w, "Consumers in other EU countries").findAll("label")[1]!.text()).toBe("The rate of your own country");
    expect(rates(w)).toHaveLength(6);
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "PATCH /admin/settings/taxes")).toEqual({
      tax_eu_number: "EU372000041",
      tax_eu_consumers: "our_rate",
    });
  });

  it("leaves the VAT to a business with a VAT number, unless told not to", async () => {
    const saved = settings(charged);
    const w = await open({ "GET /admin/settings": saved, "PATCH /admin/settings/taxes": saved });
    const business = row(w, "Business customers");
    expect(business.text()).toContain("A business with a VAT number accounts for the VAT itself.");
    expect(business.get("label").text()).toBe("Reverse charge for a VAT number");
    expect(business.text()).toContain(
      "No VAT is charged. The invoice shows both VAT numbers and says the customer accounts for the VAT.",
    );
    expect(source(w, "Business customers")).toBe("Default: on");
    expect(business.get<HTMLInputElement>("input").element.checked).toBe(true);
    await business.get("input").setValue(false);
    expect(source(w, "Business customers")).toBe("Not saved yet · was on");
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "PATCH /admin/settings/taxes")).toEqual({ tax_eu_reverse_charge: false });
  });

  it("is turned on with a number, which a refusal marks, and each setting goes back to what it was", async () => {
    const eu = europe({ FR: { customers: 1 } });
    const refusal = () =>
      json(
        { error: "The VAT number is needed.", code: "validation_failed", details: { setting: "tax_eu_number" } },
        422,
      );
    const w = await open({ "GET /admin/taxes": page({ eu }), "PATCH /admin/settings/taxes": refusal });
    expect(about(w)).toBe("For customers in the European Union. Off: the one customer in the EU pays no tax.");
    await row(w, "Charge VAT").get("input").setValue(true);
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(row(w, "Your VAT number").get(".invalid-feedback").text()).toBe("The VAT number is needed.");
    expect(w.find(".alert-danger").exists()).toBe(false);
    // With one rate everywhere there is no row to mark, so it is said over the bar.
    await row(w, "Tax by").findAll("input")[1]!.setValue(true);
    expect(w.text()).not.toContain("EU VAT");
    expect(w.get(".alert-danger").text()).toBe("The VAT number is needed.");
  });

  it("puts each setting back to its default", async () => {
    const changed = { at: "2026-12-08T14:00:00Z", by: "Sam Ortiz" };
    const w = await open({
      "GET /admin/settings": settings({
        tax_eu_vat: { value: true, default: false, changed },
        tax_eu_number: { value: "DE123456789", default: "", changed },
        tax_eu_consumers: { value: "our_rate", default: "their_rate", changed },
        tax_eu_reverse_charge: { value: false, default: true, changed },
      }),
    });
    expect(source(w, "Charge VAT")).toBe("Changed by Sam Ortiz, Dec 8 · default off Reset");
    expect(source(w, "Your VAT number")).toBe("Set by Sam Ortiz, Dec 8");
    await row(w, "Charge VAT").get(".src button").trigger("click");
    await row(w, "Consumers in other EU countries").get(".src button").trigger("click");
    await row(w, "Business customers").get(".src button").trigger("click");
    expect(source(w, "Business customers")).toBe("Not saved yet · was off");
    expect(source(w, "Charge VAT")).toBe("Not saved yet · was on");
    expect(source(w, "Consumers in other EU countries")).toBe("Not saved yet · was your own country’s rate");
    await row(w, "Your VAT number").get("input").setValue("");
    expect(source(w, "Your VAT number")).toBe("Not saved yet · was DE123456789");
  });

  it("offers no change to whoever may only look", async () => {
    const w = await open({}, viewer);
    expect(rates(w)[0]).toEqual(["France", "20%"]);
  });
});

describe("choosing one rate everywhere", () => {
  const choose = async (w: VueWrapper) => {
    await row(w, "Tax by").findAll("input[type=radio]")[1]!.setValue(true);
  };

  it("says who would start paying, and where, before it is saved, with the rates it would charge", async () => {
    const w = await open();
    await choose(w);
    expect(source(w, "Tax by")).toBe("Not saved yet · was by location");
    expect(note(w).text()).toBe(
      "With one rate, every customer’s taxable lines take 6%, wherever they are: the 4 customers in New Hampshire, New York, and Rhode Island, where no tax is charged now, would start paying it, unless exempt. Invoices already sent keep their tax.",
    );
    expect(w.findAll(".bc-set h3").map((h) => h.text())).not.toContain("Where a customer is");
    expect(section(w, "Tax rates").text()).toContain("Sales tax");
    expect(w.findAll("section.card h2").map((h) => h.text())).not.toContain("United States");
    expect(bar(w)).toBe("1 unsaved change · invoices already sent keep their tax");
  });

  it("says one customer, and leaves out those in a state's towns, who pay the towns' rate now", async () => {
    const w = await open({
      "GET /admin/taxes": page({
        regions: [
          { ...newHampshire, customers: 3, in_towns: 2 },
          { ...maine, taxes: [{ ...maine.taxes[0]!, rate: "0" }], customers: 1, in_towns: 1 },
        ],
        elsewhere: { customers: 0, places: [], no_place: 0 },
      }),
    });
    await choose(w);
    expect(note(w).text()).toBe(
      "With one rate, every customer’s taxable lines take 6%, wherever they are: the one customer in New Hampshire, where no tax is charged now, would start paying it, unless exempt. Invoices already sent keep their tax.",
    );
  });

  it("names no place when some customers say nowhere", async () => {
    const w = await open({
      "GET /admin/taxes": page({ elsewhere: { customers: 3, places: [], no_place: 3 } }),
    });
    await choose(w);
    expect(note(w).text()).toBe(
      "With one rate, every customer’s taxable lines take 6%, wherever they are: the 5 customers where no tax is charged now would start paying it, unless exempt. Invoices already sent keep their tax.",
    );
  });

  it("says when everyone pays tax now, and when there is no rate to charge", async () => {
    const w = await open({
      "GET /admin/taxes": page({ regions: [vermont], elsewhere: { customers: 0, places: [], no_place: 0 } }),
    });
    await choose(w);
    expect(note(w).text()).toBe(
      "With one rate, every customer’s taxable lines take 6%, wherever they are. Invoices already sent keep their tax.",
    );
    wrapper!.unmount();
    const bare = await open({ "GET /admin/taxes": page({ rates: [] }) });
    await choose(bare);
    expect(note(bare).text()).toBe(
      "No rate is added yet: until one is, no customer pays tax. Invoices already sent keep their tax.",
    );
    expect(section(bare, "Tax rates").get("tbody td").attributes("colspan")).toBe("5");
    expect(table(bare, "Tax rates")).toEqual([
      ["No rate yet. Until one is added, no customer pays tax."],
      ["Exempt", "0%", "Customers with an exemption certificate", "2 invoices", ""],
    ]);
  });
});

describe("Settings › Taxes, one rate everywhere", () => {
  it("lists the rates, the default first, with the exempt rate, and no note once it is saved", async () => {
    const w = await open({
      "GET /admin/settings": settings({ tax_by: { value: "one_rate", changed: null } }),
      "GET /admin/taxes": page({
        rates: [
          { id: 1, name: "Sales tax", rate: "6", default: true, invoices: 9 },
          { id: 2, name: "Reduced", rate: "2.5", default: false, invoices: 1 },
        ],
        exempt_invoices: 0,
      }),
    });
    expect(source(w, "Tax by")).toBe("Default: one rate everywhere");
    expect(note(w).exists()).toBe(false);
    expect(w.findAll(".bc-set h3").map((h) => h.text())).not.toContain("Where a customer is");
    // This year is how many invoices paid this year each rate taxed, and how many the exempt customers were sent.
    expect(
      section(w, "Tax rates")
        .findAll("th")
        .map((th) => th.text()),
    ).toEqual(["Name", "Rate", "Applies to", "This year", "Actions"]);
    expect(table(w, "Tax rates")).toEqual([
      ["Sales tax / Default", "6%", "Products marked taxable", "9 invoices", "Edit Sales tax"],
      ["Reduced", "2.5%", "None while another is the default", "1 invoice", "Edit Reduced"],
      ["Exempt", "0%", "Customers with an exemption certificate", "0 invoices", ""],
    ]);
    expect(foot(w, "Tax rates")).toBe("Add a rate");
  });
});

describe("how tax is worked out, and exemptions", () => {
  it("shows each setting as it is, and the exempt customers with their certificates", async () => {
    const w = await open({
      "GET /admin/taxes": page({
        exempt: [
          {
            slug: "mapleton-library-foundation",
            name: "Mapleton Library Foundation",
            certificate: "E-2291",
            expires: "2027-06-30",
          },
          { slug: "old-mill", name: "Old Mill", certificate: "E-1", expires: "2026-11-30" },
          { slug: "pine-school", name: "Pine School", certificate: "", expires: "" },
        ],
      }),
    });
    expect(row(w, "Prices").get<HTMLInputElement>("input:checked").element.value).toBe("before_tax");
    expect(source(w, "Prices")).toBe("Default: before tax");
    const rounding = row(w, "Rounding").get<HTMLSelectElement>("select");
    expect(rounding.element.value).toBe("total");
    expect(rounding.findAll("option").map((o) => o.text())).toEqual(["On the invoice’s taxable total", "On each line"]);
    expect(source(w, "Rounding")).toBe("Default: on the taxable total");
    expect(row(w, "On documents").get<HTMLInputElement>("input").element.checked).toBe(true);
    expect(source(w, "On documents")).toBe("Default: on");
    // The words some countries want on an invoice that charges tax follow, off as first start leaves them.
    const titles = w.findAll(".bc-set h3").map((h) => h.text());
    const heading = row(w, "Tax invoice");
    expect(titles.indexOf("Tax invoice")).toBe(titles.indexOf("On documents") + 1);
    expect(heading.get("p").text()).toBe(
      "Some countries, such as Australia and Singapore, want an invoice that charges tax to be called a tax invoice.",
    );
    expect(heading.get<HTMLInputElement>("input[role=switch]").element.checked).toBe(false);
    expect(heading.get("label").text()).toBe("Use “Tax invoice” as the heading");
    expect(source(w, "Tax invoice")).toBe("Default: off");
    // Then Tax on late fees, off as well.
    const lateFees = row(w, "Tax on late fees");
    expect(lateFees.get("p").text()).toBe("Whether tax is worked out on a late fee too.");
    expect(lateFees.get<HTMLInputElement>("input[role=switch]").element.checked).toBe(false);
    expect(lateFees.get("label").text()).toBe("Tax late fees");
    expect(source(w, "Tax on late fees")).toBe("Default: off");
    expect(titles.indexOf("Tax on late fees")).toBe(titles.indexOf("Tax invoice") + 1);
    // When tax counts is a choice of two days, the day an invoice is paid until it is changed.
    const counts = row(w, "When tax counts");
    expect(titles.indexOf("When tax counts")).toBe(titles.indexOf("Tax on late fees") + 1);
    expect(counts.get("p").text()).toBe(
      "The day an invoice’s tax goes into Reports › Tax collected. Choose the one your tax returns go by.",
    );
    expect(counts.findAll(".form-check").map((c) => [c.get("label").text(), c.get(".form-text").text()])).toEqual([
      ["When the invoice is paid", "Often called cash accounting."],
      ["When the invoice is issued", "Paid or not. A void invoice doesn’t count."],
    ]);
    expect(counts.get<HTMLInputElement>("input:checked").element.value).toBe("paid");
    expect(source(w, "When tax counts")).toBe("Default: when paid");
    // The processing fee follows, as drawn: set for each payment provider under Settings › Payments, and taxed by
    // nothing, which is how BillCycle always works.
    const fee = row(w, "The processing fee");
    expect(titles.indexOf("The processing fee")).toBe(titles.indexOf("When tax counts") + 1);
    expect(fee.get("p").text()).toBe("Set for each payment provider under Payments: not taxed.");
    expect(fee.get("p a").attributes("href")).toBe("/settings/payments");
    const notTaxed = fee.get(":scope fieldset > span");
    expect(notTaxed.text()).toBe("Not taxed");
    expect(notTaxed.classes()).toContain("text-body-secondary");
    expect(source(w, "The processing fee")).toBe("How BillCycle always works");
    const exempt = row(w, "Exempt customers");
    expect(exempt.findAll("li").map((li) => parts(li.element))).toEqual([
      "Mapleton Library Foundation / Certificate E-2291, until Jun 30, 2027",
      "Old Mill / Certificate E-1, expired Nov 30",
      "Pine School / No certificate on file",
    ]);
    expect(exempt.get("a").attributes("href")).toBe("/customers/mapleton-library-foundation");
    expect(source(w, "Exempt customers")).toBe("3 customers, marked on the customer");
    expect(source(w, "Ask for the certificate")).toBe("Default: on");
    expect(bar(w)).toBe("Every change here is saved when you press Save, and logged under Activity.");
  });

  it("says the tax collected this year in each currency, and leads to the report that adds it up", async () => {
    const w = await open(
      {
        "GET /admin/taxes": page({
          collected: [
            { currency: "USD", amount: 37610 },
            { currency: "CAD", amount: 1200 },
            { currency: "EUR", amount: 0 },
          ],
        }),
      },
      reader,
    );
    const titles = w.findAll(".bc-set h3").map((h) => h.text());
    expect(titles.indexOf("Tax collected")).toBe(titles.indexOf("Ask for the certificate") + 1);
    const collected = row(w, "Tax collected");
    expect(collected.find("p").exists()).toBe(false);
    expect(collected.get(".fw-semibold").text()).toBe("$376.10");
    // A currency nothing was collected in is left out; none is added to another.
    expect(collected.get("fieldset").element.textContent).toBe(
      "$376.10 on paid invoices this year · Reports+ CA$12.00",
    );
    expect(collected.get("a").attributes("href")).toBe("/reports/tax");
    expect(source(w, "Tax collected")).toBe("Added up from the invoices");
  });

  it("says nothing collected, and leads nowhere for whoever may not read the reports", async () => {
    const w = await open({ "GET /admin/taxes": page({ collected: [{ currency: "USD", amount: 0 }] }) });
    const collected = row(w, "Tax collected");
    expect(collected.get("fieldset").element.textContent).toBe("$0.00 on paid invoices this year");
    expect(collected.find("a").exists()).toBe(false);
  });

  it("says when nobody is exempt", async () => {
    const w = await open({ "GET /admin/taxes": page({ exempt: [] }) });
    expect(row(w, "Exempt customers").get(".min-w-0 + .min-w-0 span").text()).toBe("None");
    expect(source(w, "Exempt customers")).toBe("0 customers, marked on the customer");
  });
});

describe("saving", () => {
  it("saves the changes together, says what they leave alone, and that they are saved", async () => {
    const w = await open({
      "PATCH /admin/settings/taxes": {
        changed: ["tax_rounding", "tax_show_rates"],
        cleared: [],
        settings: settings({
          tax_rounding: { value: "line", changed: { at: "2026-12-08T15:00:00Z", by: "Sam Ortiz" } },
          tax_show_rates: { value: false, changed: { at: "2026-12-08T15:00:00Z", by: "Sam Ortiz" } },
        }),
      },
    });
    await row(w, "On documents").get("input").setValue(false);
    expect(bar(w)).toBe("1 unsaved change");
    expect(source(w, "On documents")).toBe("Not saved yet · was on");
    await row(w, "Rounding").get("select").setValue("line");
    expect(bar(w)).toBe("2 unsaved changes · invoices already sent keep their tax");
    expect(source(w, "Rounding")).toBe("Not saved yet · was on the taxable total");
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "PATCH /admin/settings/taxes")).toEqual({ tax_rounding: "line", tax_show_rates: false });
    expect(source(w, "Rounding")).toBe("Changed by Sam Ortiz, Dec 8 · default on the taxable total Reset");
    expect(source(w, "On documents")).toBe("Changed by Sam Ortiz, Dec 8 · default on Reset");
    expect(useToastsStore().items.map((i) => i.message)).toEqual(["Saved."]);
  });

  it("adds the year up again once the day tax counts is saved, and heads invoices Tax invoice", async () => {
    let counts: TaxPage["counts"] = "paid";
    const w = await open({
      "GET /admin/taxes": () =>
        json(page({ counts, collected: [{ currency: "USD", amount: counts === "paid" ? 37610 : 41200 }] })),
      "PATCH /admin/settings/taxes": () => {
        counts = "issued";
        return json({
          changed: ["tax_counts", "tax_invoice_heading"],
          cleared: [],
          settings: settings({ tax_counts: { value: "issued" }, tax_invoice_heading: { value: true } }),
        });
      },
    });
    const says = (title: string): string | null => row(w, title).get("fieldset").element.textContent;
    expect(says("Tax collected")).toBe("$376.10 on paid invoices this year");
    await row(w, "When tax counts").get("input[value=issued]").setValue(true);
    expect(source(w, "When tax counts")).toBe("Not saved yet · was when paid");
    await row(w, "Tax invoice").get("input").setValue(true);
    expect(source(w, "Tax invoice")).toBe("Not saved yet · was off");
    // No invoice's tax changes, so the bar says no more; and until it is saved, the year is as it was counted.
    expect(bar(w)).toBe("2 unsaved changes");
    expect(says("Tax collected")).toBe("$376.10 on paid invoices this year");
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "PATCH /admin/settings/taxes")).toEqual({ tax_counts: "issued", tax_invoice_heading: true });
    expect(says("Tax charged")).toBe("$412.00 on invoices issued this year");
    expect(asked(fetchMock).filter((a) => a === "GET /admin/taxes")).toHaveLength(2);
    // Nothing else read it again: what else is saved leaves the year as it is.
    await row(w, "Tax invoice").get("input").setValue(false);
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(asked(fetchMock).filter((a) => a === "GET /admin/taxes")).toHaveLength(2);
  });

  it("puts a default back, discards changes, and does nothing with nothing to save", async () => {
    const w = await open();
    await w.get("form").trigger("submit");
    expect(asked(fetchMock)).not.toContain("PATCH /admin/settings/taxes");
    await row(w, "Tax by").get(".src button").trigger("click");
    expect(row(w, "Tax by").get<HTMLInputElement>("input:checked").element.value).toBe("one_rate");
    await row(w, "Ask for the certificate").get("input").setValue(false);
    expect(source(w, "Ask for the certificate")).toBe("Not saved yet · was on");
    await row(w, "Tax on late fees").get("input").setValue(true);
    expect(source(w, "Tax on late fees")).toBe("Not saved yet · was off");
    await button(w, "Discard").trigger("click");
    expect(row(w, "Tax by").get<HTMLInputElement>("input:checked").element.value).toBe("location");
    expect(row(w, "Ask for the certificate").get<HTMLInputElement>("input").element.checked).toBe(true);
  });

  it("puts the heading and the day tax counts back to their defaults", async () => {
    const changed = { at: "2026-12-08T15:00:00Z", by: "Sam Ortiz" };
    const w = await open({
      "GET /admin/settings": settings({
        tax_counts: { value: "issued", changed },
        tax_invoice_heading: { value: true, changed },
      }),
    });
    expect(source(w, "When tax counts")).toBe("Changed by Sam Ortiz, Dec 8 · default when paid Reset");
    for (const title of ["When tax counts", "Tax invoice"]) {
      await row(w, title).get(".src button").trigger("click");
    }
    expect(row(w, "When tax counts").get<HTMLInputElement>("input:checked").element.value).toBe("paid");
    expect(row(w, "Tax invoice").get<HTMLInputElement>("input").element.checked).toBe(false);
  });

  it("marks the setting a refusal names, and says one it has no row for above the bar", async () => {
    const refusal = (setting: string) => () =>
      json({ error: "That is not one of the choices.", code: "invalid", details: { setting } }, 422);
    const w = await open({ "PATCH /admin/settings/taxes": refusal("tax_prices") });
    await row(w, "Prices").findAll("input")[1]!.setValue(true);
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(row(w, "Prices").get(".invalid-feedback").text()).toBe("That is not one of the choices.");
    expect(w.find(".alert-danger").exists()).toBe(false);

    answer(fetchMock, answers({ "PATCH /admin/settings/taxes": refusal("tax_elsewhere") }));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(w.get(".alert-danger").text()).toBe("That is not one of the choices.");
  });
});

describe("whoever may only look", () => {
  it("sees it all, and can change none of it", async () => {
    const w = await open({}, viewer);
    expect(w.get("fieldset").attributes("disabled")).toBeDefined();
    expect(w.findAll("button").map((b) => b.text())).not.toContain("Add a state or region");
    expect(w.findAll("section.card tbody button")).toHaveLength(0);
    expect(bar(w)).toBe("Your role can look at these settings, not change them.");
    expect(foot(w, "United States")).toBe("3 customers are in a town with Vermont’s local tax.");
  });

  it("sees the rates without Edit or Add a rate", async () => {
    const w = await open({ "GET /admin/settings": settings({ tax_by: { value: "one_rate" } }) }, viewer);
    expect(table(w, "Tax rates")[0]).toEqual([
      "Sales tax / Default",
      "6%",
      "Products marked taxable",
      "9 invoices",
      "",
    ]);
    expect(section(w, "Tax rates").find(".border-top").exists()).toBe(false);
  });
});

describe("a page that cannot be read", () => {
  it("says why the settings could not be read", async () => {
    const w = await open({ "GET /admin/settings": () => json({ error: "The database is not answering." }, 503) });
    expect(w.get(".alert-danger").text()).toBe("The database is not answering.");
    expect(w.find("form").exists()).toBe(false);
  });

  it("says why the states and rates could not be read, and shows the settings", async () => {
    const w = await open({ "GET /admin/taxes": () => json({ error: "The database is not answering." }, 503) });
    expect(w.get(".alert-danger").text()).toBe("The database is not answering.");
    expect(w.findAll("section.card h2").map((h) => h.text())).toEqual([
      "How tax is charged",
      "How tax is worked out",
      "Exemptions",
    ]);
    expect(row(w, "Exempt customers").text()).toContain("None");
  });
});

describe("the windows", () => {
  // modal is a window by its title as it stands before it is opened: the state's Change has none until it is.
  const modal = (title: string): HTMLElement => {
    const found = [...document.body.querySelectorAll<HTMLElement>(".modal")].find(
      (m) => m.querySelector(".modal-title")?.textContent === title,
    );
    if (!found) {
      throw new Error(`no window ${title}`);
    }
    return found;
  };

  it("adds a state, then shows the page it answered and says so", async () => {
    const added: TaxPage = page({
      regions: [
        vermont,
        maine,
        newHampshire,
        {
          ...maine,
          id: 4,
          region: "NY",
          taxes: [{ id: 4, name: "", registration: "", rate: "4", next: null }],
          customers: 1,
        },
      ],
      elsewhere: { customers: 1, places: [{ country: "US", region: "RI", customers: 1 }], no_place: 0 },
    });
    const w = await open({ "POST /admin/taxes/regions": () => json(added, 201) });
    const el = modal("Add a state or region");
    const shown = once(el, "shown.bs.modal");
    await button(w, "Add a state or region").trigger("click");
    await shown;
    expect(el.querySelectorAll("select")[1]!.value).toBe("NY");
    const rate = el.querySelector<HTMLInputElement>("input[inputmode=decimal]")!;
    rate.value = "4";
    rate.dispatchEvent(new Event("input"));
    const hidden = once(el, "hidden.bs.modal");
    el.querySelector("form")!.dispatchEvent(new Event("submit"));
    await hidden;
    expect(sent(fetchMock, "POST /admin/taxes/regions")).toEqual({
      country: "US",
      region: "NY",
      taxes: [{ name: "", rate: "4", registration: "" }],
      locals: [],
      reverse_charge: false,
    });
    expect(table(w, "United States").map((r) => r[0])).toEqual([
      expect.stringMatching(/^Vermont/),
      "Maine",
      "New Hampshire / No sales tax",
      "New York",
      "Everywhere else / Not registered, so no tax: Rhode Island",
    ]);
    expect(useToastsStore().items.map((i) => [i.message, i.detail])).toEqual([
      ["Added New York.", "Its customers pay its sales tax from today."],
    ]);
  });

  it("opens Add, Change and Edit from the other countries", async () => {
    const w = await open({ "GET /admin/taxes": page({ regions: [quebec] }) });
    const edit = modal("Add a state or region");
    let shown = once(edit, "shown.bs.modal");
    await button(w, "Add a country").trigger("click");
    await shown;
    expect(edit.querySelector(".modal-title")!.textContent).toBe("Add a country");
    let hidden = once(edit, "hidden.bs.modal");
    edit.querySelector<HTMLButtonElement>(".btn-close")!.click();
    await hidden;
    shown = once(edit, "shown.bs.modal");
    await button(w, "Edit Quebec").trigger("click");
    await shown;
    expect(edit.querySelector(".modal-title")!.textContent).toBe("Edit Quebec");
    hidden = once(edit, "hidden.bs.modal");
    edit.querySelector<HTMLButtonElement>(".btn-close")!.click();
    await hidden;
    const change = document.body.querySelectorAll<HTMLElement>(".modal")[1]!;
    shown = once(change, "shown.bs.modal");
    await button(w, "Change Quebec").trigger("click");
    await shown;
    expect(change.querySelector(".modal-title")!.textContent).toBe("Change Quebec GST");
    hidden = once(change, "hidden.bs.modal");
    change.querySelector<HTMLButtonElement>(".btn-close")!.click();
    await hidden;
    shown = once(change, "shown.bs.modal");
    await button(w, "Change Germany").trigger("click");
    await shown;
    expect(change.querySelector(".modal-title")!.textContent).toBe("Change Germany VAT");
  });

  it("opens Change and Edit of a state, and Add and Edit of a rate", async () => {
    const w = await open();
    const change = document.body.querySelectorAll<HTMLElement>(".modal")[1]!;
    let shown = once(change, "shown.bs.modal");
    await button(w, "Change Vermont").trigger("click");
    await shown;
    expect(change.querySelector(".modal-title")!.textContent).toBe("Change Vermont sales tax");

    let hidden = once(change, "hidden.bs.modal");
    change.querySelector<HTMLButtonElement>("[data-bs-dismiss=modal]")!.click();
    await hidden;
    const edit = modal("Add a state or region");
    shown = once(edit, "shown.bs.modal");
    await button(w, "Edit Maine").trigger("click");
    await shown;
    expect(edit.querySelector(".modal-title")!.textContent).toBe("Edit Maine");
    hidden = once(edit, "hidden.bs.modal");
    edit.querySelector<HTMLButtonElement>(".btn-close")!.click();
    await hidden;
    expect(useToastsStore().items).toEqual([]);

    await row(w, "Tax by").findAll("input[type=radio]")[1]!.setValue(true);
    const rate = modal("Add a rate");
    shown = once(rate, "shown.bs.modal");
    await button(w, "Edit Sales tax").trigger("click");
    await shown;
    expect(rate.querySelector(".modal-title")!.textContent).toBe("Edit Sales tax");
    hidden = once(rate, "hidden.bs.modal");
    rate.querySelector<HTMLButtonElement>(".btn-close")!.click();
    await hidden;
    shown = once(rate, "shown.bs.modal");
    await button(w, "Add a rate").trigger("click");
    await shown;
    expect(rate.querySelector(".modal-title")!.textContent).toBe("Add a rate");
  });
});
