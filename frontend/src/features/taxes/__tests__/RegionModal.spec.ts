// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { readIn } from "@/__tests__/language";
import { json } from "@/__tests__/staff";
import type { Region, TaxPage } from "@/features/taxes/api";
import RegionModal from "@/features/taxes/components/RegionModal.vue";

import { button, canada, field, footer, maine, norway, once, page, quebec, submit, under, vermont, win } from "./taxes";

// The window is drawn over the page, as it is in the browser, and Bootstrap opens and closes it as it does there, which
// the test waits out.
const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const answered: TaxPage = page({ today: "2026-12-09" });

async function open(
  region: Region | null = null,
  answers: Answers = {},
  more: Partial<TaxPage> = {},
  states = true,
): Promise<VueWrapper> {
  answer(fetchMock, answers);
  wrapper = mount(RegionModal, {
    props: { open: false, region, page: page(more), states },
    attachTo: document.body,
  });
  const shown = once(win().element, "shown.bs.modal");
  await wrapper.setProps({ open: true });
  await shown;
  return wrapper;
}

const towns = () => win().findAll('[role=group][aria-label^="Local rate"]');
const town = (i: number) => towns()[i]!.findAll("input");
const taxRows = () => win().findAll('[role=group][aria-label^="Tax "]');

describe("Add a state or region", () => {
  it("starts from the state not listed with the most customers, and adds it with its towns", async () => {
    const w = await open(null, { "POST /admin/taxes/regions": () => json(answered, 201) });
    expect(win().get(".modal-title").text()).toBe("Add a state or region");
    expect(field("Country").element.value).toBe("US");
    const state = field("State");
    expect(state.element.value).toBe("NY");
    expect(document.activeElement).toBe(state.element);
    const names = state.findAll("option").map((o) => o.text());
    expect(names).toHaveLength(53);
    expect(names.slice(0, 4)).toEqual(["Alabama", "Alaska", "American Samoa", "Arizona"]);
    expect(names).not.toContain("Vermont");
    expect(under("State")).toBe("1 customer is there");
    expect(win().get("[role=note]").text()).toBe(
      "Customers whose billing address is there are charged it from today. Invoices already sent keep their tax.",
    );
    expect(footer()).toEqual(["Cancel", "Add state"]);

    await state.setValue("RI");
    expect(under("State")).toBe("1 customer is there");
    await state.setValue("AL");
    expect(under("State")).toBe("No customers are there yet");
    await state.setValue("NY");
    await field("Rate").setValue(" 4 ");
    await field("Registration number").setValue(" NY-0551 ");
    expect(towns()).toHaveLength(0);
    await button("Add a town").trigger("click");
    expect(town(0).map((i) => i.attributes("aria-label"))).toEqual(["Town", "Rate"]);
    expect(button("Take Local rate 1 off").exists()).toBe(true);
    await town(0)[0]!.setValue(" New York City ");
    await town(0)[1]!.setValue("4.5");
    expect(button("Take New York City off").exists()).toBe(true);
    await submit();
    expect(sent(fetchMock, "POST /admin/taxes/regions")).toEqual({
      country: "US",
      region: "NY",
      taxes: [{ name: "", rate: "4", registration: "NY-0551" }],
      locals: [{ town: "New York City", rate: "4.5" }],
      reverse_charge: false,
    });
    expect(w.emitted("saved")).toEqual([[answered, "Added New York.", "Its customers pay its sales tax from today."]]);
  });

  it("tells of a state added after the window was closed while it was being added", async () => {
    let release: (r: Response) => void = () => {};
    const w = await open(null, {
      ["POST /admin/taxes/regions"]: () =>
        new Promise<Response>((resolve) => (release = resolve)) as unknown as Response,
    });
    await field("Rate").setValue("4");
    await submit(false);
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get('[data-bs-dismiss="modal"]').trigger("click");
    await hidden;
    expect(w.emitted("saved")).toBeUndefined();
    release(json(answered, 201));
    await flushPromises();
    expect(w.emitted("saved")).toHaveLength(1);
    expect(w.emitted("saved")![0]![0]).toEqual(answered);
  });

  it("starts afresh each time it opens, and sends once however often it is asked", async () => {
    let answer: (r: Response) => void = () => undefined;
    const w = await open(null, {
      "POST /admin/taxes/regions": () => new Promise<Response>((resolve) => (answer = resolve)) as never,
    });
    await field("Rate").setValue("4");
    await button("Add a town").trigger("click");
    const el = win().element;
    let hidden = once(el, "hidden.bs.modal");
    await w.setProps({ open: false });
    await hidden;
    expect(w.emitted("saved")).toBeUndefined();

    const shown = once(el, "shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    expect(field("Rate").element.value).toBe("");
    expect(towns()).toHaveLength(0);

    await field("Rate").setValue("4");
    hidden = once(el, "hidden.bs.modal");
    await win().get("form").trigger("submit");
    await win().get("form").trigger("submit");
    expect(
      win()
        .findAll(".modal-footer button")
        .map((b) => b.attributes("disabled")),
    ).toEqual([undefined, ""]);
    answer(json(answered, 201));
    await flushPromises();
    await hidden;
    expect(asked(fetchMock).filter((a) => a === "POST /admin/taxes/regions")).toHaveLength(1);
  });

  it("offers no state when every state is listed", async () => {
    const all = (await import("@/content/places")).usStates.map((code, id) => ({ ...maine, id, region: code }));
    await open(null, {}, { regions: all });
    expect(field("State").findAll("option")).toHaveLength(0);
    expect(win().findAll(".modal-footer button")[1]!.attributes("disabled")).toBe("");
  });
});

// Customers in Ontario, Norway and New York, none of which is listed.
const abroad: Partial<TaxPage> = {
  elsewhere: {
    customers: 6,
    places: [
      { country: "CA", region: "ON", customers: 2 },
      { country: "NO", region: "", customers: 1 },
      { country: "CA", region: "BC", customers: 1 },
      { country: "US", region: "NY", customers: 2 },
    ],
    no_place: 0,
  },
};
const FILLED = "The standard rate as of Dec 28, 2026 is filled in. Check it before adding it.";
const helps = () =>
  win()
    .findAll(".form-text")
    .map((h) => h.text());
const kept = () => taxRows().map((r) => r.findAll("input").map((i) => i.element.value));

describe("Add a country", () => {
  const POST = "POST /admin/taxes/regions";

  it("starts from the country with the most customers, at its standard rate, and adds a province with its taxes", async () => {
    const w = await open(null, { [POST]: () => json(answered, 201) }, abroad, false);
    expect(win().get(".modal-title").text()).toBe("Add a country");
    const country = field("Country");
    expect(country.element.value).toBe("CA");
    expect(document.activeElement).toBe(country.element);
    expect(country.findAll("option").map((o) => o.text())).toEqual([
      "Australia",
      "Canada",
      "Germany",
      "Norway",
      "Spain",
      "United Kingdom",
      "United States",
    ]);
    const province = field("Province");
    expect(
      province
        .findAll("option")
        .map((o) => o.text())
        .slice(0, 3),
    ).toEqual(["All of Canada", "Alberta", "British Columbia"]);
    expect(under("Province")).toBe("3 customers are there");
    expect(kept()).toEqual([["GST", "5", ""]]);
    expect(helps()).toContain(FILLED);
    expect(footer()).toEqual(["Cancel", "Add country"]);
    expect(win().findAll('[role=group][aria-label^="Local rate"]')).toHaveLength(0);
    expect(win().text()).not.toContain("Add a town");

    await province.setValue("ON");
    expect(under("Province")).toBe("2 customers are there");
    expect(kept()).toEqual([["HST", "13", ""]]);
    await province.setValue("QC");
    expect(kept()).toEqual([
      ["GST", "5", ""],
      ["QST", "9.975", ""],
    ]);
    expect(footer()).toEqual(["Cancel", "Add region"]);
    await taxRows()[0]!.findAll("input")[2]!.setValue(" 123456789 RT0001 ");
    await submit();
    expect(sent(fetchMock, POST)).toEqual({
      country: "CA",
      region: "QC",
      taxes: [
        { name: "GST", rate: "5", registration: "123456789 RT0001" },
        { name: "QST", rate: "9.975", registration: "" },
      ],
      locals: [],
      reverse_charge: false,
    });
    expect(w.emitted("saved")).toEqual([[answered, "Added Quebec.", "Its customers pay its tax from today."]]);
  });

  it("fills the standard rates in as the reader's language writes them, and sends them as the API does", async () => {
    readIn("de");
    await open(null, { [POST]: () => json(answered, 201) }, abroad, false);
    await field("Province").setValue("QC");
    expect(kept().map(([, rate]) => rate)).toEqual(["5", "9,975"]);
    expect(taxRows()[0]!.findAll("input")[1]!.attributes("placeholder")).toBe("0,000");
    // Filled in, and not typed: another province brings its own.
    await field("Province").setValue("ON");
    expect(kept().map(([, rate]) => rate)).toEqual(["13"]);
    await field("Province").setValue("QC");
    await taxRows()[0]!.findAll("input")[1]!.setValue("5,5");
    await submit();
    const body = sent(fetchMock, POST) as { taxes: { rate: string }[] };
    expect(body.taxes.map((x) => x.rate)).toEqual(["5.5", "9.975"]);
  });

  it("keeps what was typed when another province is chosen, and starts afresh for another country", async () => {
    await open(null, {}, abroad, false);
    await taxRows()[0]!.findAll("input")[1]!.setValue("5.5");
    expect(helps()).not.toContain(FILLED);
    await field("Province").setValue("ON");
    expect(kept()).toEqual([["GST", "5.5", ""]]);

    await field("Country").setValue("NO");
    expect(kept()).toEqual([["VAT", "25", ""]]);
    expect(helps()).toContain(FILLED);
    expect(under("Region (optional)")).toBe(
      "Only for a region with taxes of its own, such as the Canary Islands. They take the place of the country’s.",
    );
    // A country whose rate is not known here starts with nothing filled in.
    await field("Country").setValue("DE");
    expect(kept()).toEqual([["", "", ""]]);
    expect(helps()).not.toContain(FILLED);
    await field("Country").setValue("US");
    expect(win().get(".modal-title").text()).toBe("Add a state or region");
    expect(field("State").element.value).toBe("NY");
    expect(field("Rate").element.value).toBe("");
  });

  it("adds a region by the name typed, with as many taxes as it charges", async () => {
    const w = await open(null, { [POST]: () => json(answered, 201) }, { elsewhere: page().elsewhere }, false);
    // With nobody abroad, there is no country to start from.
    expect(field("Country").element.value).toBe("");
    expect(field("Country").text()).toContain("Choose a country");
    expect(win().findAll(".modal-footer button")[1]!.attributes("disabled")).toBe("");
    // Spain's own VAT is the European Union's, so a region of it is needed.
    await field("Country").setValue("ES");
    expect(under("Region")).toBe(
      "Spain’s VAT is charged under EU VAT. Name a region that has taxes of its own instead, such as the Canary Islands.",
    );
    expect(button("Add country").attributes("disabled")).toBe("");
    await field("Region").setValue(" Canary Islands ");
    expect(win().find('[aria-label^="Take"]').exists()).toBe(false);
    for (let i = 0; i < 4; i++) {
      await button("Add another tax").trigger("click");
    }
    expect(taxRows()).toHaveLength(5);
    expect(win().text()).not.toContain("Add another tax");
    await button("Take Tax 5 off").trigger("click");
    await button("Take Tax 4 off").trigger("click");
    await button("Take Tax 3 off").trigger("click");
    await button("Take Tax 2 off").trigger("click");
    await taxRows()[0]!.findAll("input")[0]!.setValue(" IGIC ");
    await taxRows()[0]!.findAll("input")[1]!.setValue(" 7 ");
    await submit();
    expect(sent(fetchMock, POST)).toEqual({
      country: "ES",
      region: "Canary Islands",
      taxes: [{ name: "IGIC", rate: "7", registration: "" }],
      locals: [],
      reverse_charge: false,
    });
    expect(w.emitted("saved")![0]![1]).toBe("Added Canary Islands.");
  });

  it("offers what is left of a country listed: its regions alone", async () => {
    await open(null, {}, { ...abroad, regions: [canada, quebec] }, false);
    const names = field("Province")
      .findAll("option")
      .map((o) => o.text());
    expect(names).toHaveLength(12);
    expect(names[0]).toBe("Alberta");
    expect(names).not.toContain("Quebec");
  });
});

describe("Add a country, with customers in the European Union", () => {
  it("starts from the country outside it with the most customers", async () => {
    const places = [
      { country: "DE", region: "", customers: 9 },
      { country: "NO", region: "", customers: 1 },
    ];
    await open(null, {}, { elsewhere: { customers: 10, places, no_place: 0 } }, false);
    expect(field("Country").element.value).toBe("NO");
  });
});

describe("Edit of a place in another country", () => {
  it("changes its taxes' names and numbers, adds one and takes one off, leaving their rates to Change", async () => {
    const w = await open(quebec, { "PUT /admin/taxes/regions/4": answered });
    expect(win().get(".modal-title").text()).toBe("Edit Quebec");
    expect(kept()).toEqual([
      ["GST", "5", "123456789 RT0001"],
      ["QST", "9.975", ""],
    ]);
    expect(
      taxRows()[0]!
        .findAll("input")
        .map((i) => i.element.disabled),
    ).toEqual([false, true, false]);
    expect(helps()[0]).toBe("A listed tax’s rate changes from a day, with Change.");
    expect(win().get("[role=note]").text()).toBe(
      "Invoices issued from today use the taxes as saved. Invoices already sent keep theirs.",
    );
    expect(footer()).toEqual(["Take off the list", "Cancel", "Save"]);
    await button("Take QST off").trigger("click");
    await taxRows()[0]!.findAll("input")[0]!.setValue("TPS");
    await button("Add another tax").trigger("click");
    await taxRows()[1]!.findAll("input")[0]!.setValue("TVQ");
    await taxRows()[1]!.findAll("input")[1]!.setValue("9.975");
    await submit();
    expect(sent(fetchMock, "PUT /admin/taxes/regions/4")).toEqual({
      taxes: [
        { id: 4, name: "TPS", rate: "5", registration: "123456789 RT0001" },
        { name: "TVQ", rate: "9.975", registration: "" },
      ],
      locals: [],
      reverse_charge: false,
    });
    expect(w.emitted("saved")).toEqual([[answered, "Saved Quebec.", ""]]);
    // The taxes sent are the window's, not the page's.
    expect(quebec.taxes).toHaveLength(2);
  });

  it("leaves its taxes to a customer with a Tax ID when told to, which no state may", async () => {
    await open({ ...norway, reverse_charge: true }, { "PUT /admin/taxes/regions/7": answered });
    const reverse = field("Reverse charge for a Tax ID");
    expect(reverse.element.checked).toBe(true);
    expect(under("Reverse charge for a Tax ID")).toBe(
      "A customer there with a Tax ID is charged none. The invoice shows it and says they account for the tax themselves.",
    );
    await reverse.setValue(false);
    await submit();
    expect(sent(fetchMock, "PUT /admin/taxes/regions/7")).toMatchObject({ reverse_charge: false });
    wrapper!.unmount();

    await open(null, { "POST /admin/taxes/regions": () => json(answered, 201) }, abroad, false);
    await field("Country").setValue("NO");
    expect(field("Reverse charge for a Tax ID").element.checked).toBe(false);
    await field("Reverse charge for a Tax ID").setValue(true);
    await submit();
    expect(sent(fetchMock, "POST /admin/taxes/regions")).toMatchObject({ country: "NO", reverse_charge: true });
    wrapper!.unmount();

    await open(vermont);
    expect(win().text()).not.toContain("Reverse charge");
  });

  it("takes a country off, or a region whose country's taxes are charged there then", async () => {
    const w = await open(norway, { "DELETE /admin/taxes/regions/7": answered });
    await button("Take off the list").trigger("click");
    expect(win().get(".alert-warning").text()).toBe(
      "Take Norway off the list? Customers there pay no tax from today, as everywhere not listed. Invoices already sent keep their tax.",
    );
    await submit();
    expect(w.emitted("saved")).toEqual([
      [answered, "Took Norway off the list.", "Its customers pay no tax from today."],
    ]);
    wrapper!.unmount();

    const q = await open(quebec, { "DELETE /admin/taxes/regions/4": answered }, { regions: [canada, quebec] });
    await button("Take off the list").trigger("click");
    expect(win().get(".alert-warning").text()).toBe(
      "Take Quebec off the list? Customers there pay the taxes of the rest of Canada from today. Invoices already sent keep their tax.",
    );
    await submit();
    expect(q.emitted("saved")).toEqual([
      [answered, "Took Quebec off the list.", "Its customers pay the taxes of the rest of Canada from today."],
    ]);
  });
});

describe("Edit of a listed state", () => {
  it("changes its registration and its towns, leaving its rate to Change", async () => {
    const w = await open(vermont, { "PUT /admin/taxes/regions/1": answered });
    expect(win().get(".modal-title").text()).toBe("Edit Vermont");
    expect(
      win()
        .findAll("label")
        .map((l) => l.text()),
    ).toEqual(["Registration number"]);
    const registration = field("Registration number");
    expect(registration.element.value).toBe("4021-7781");
    expect(document.activeElement).toBe(registration.element);
    expect(towns().map((t) => t.get("input").element.value)).toEqual([
      "Burlington",
      "Stowe",
      "Woodstock",
      "Middlebury",
      "Brattleboro",
      "Rutland",
    ]);
    expect(win().get("[role=note]").text()).toBe(
      "Invoices issued from today use the towns’ rates as saved. Invoices already sent keep their tax.",
    );
    expect(footer()).toEqual(["Take off the list", "Cancel", "Save"]);

    await registration.setValue("4021-7782 ");
    await button("Take Stowe off").trigger("click");
    await town(0)[1]!.setValue("1.25");
    await submit();
    expect(sent(fetchMock, "PUT /admin/taxes/regions/1")).toEqual({
      taxes: [{ id: 1, name: "", rate: "6", registration: "4021-7782" }],
      locals: [
        { town: "Burlington", rate: "1.25" },
        { town: "Woodstock", rate: "1" },
        { town: "Middlebury", rate: "1" },
        { town: "Brattleboro", rate: "1" },
        { town: "Rutland", rate: "1" },
      ],
      reverse_charge: false,
    });
    expect(w.emitted("saved")).toEqual([[answered, "Saved Vermont.", ""]]);
    // The towns sent are the window's, not the page's.
    expect(vermont.locals).toHaveLength(6);
  });

  it("takes the state off once asked again, and keeps it when told to", async () => {
    const w = await open(maine, { "DELETE /admin/taxes/regions/2": answered });
    await button("Take off the list").trigger("click");
    expect(win().get(".alert-warning").text()).toBe(
      "Take Maine off the list? Customers there pay no sales tax from today, as everywhere not listed. Invoices already sent keep their tax.",
    );
    expect(win().find("input").exists()).toBe(false);
    expect(footer()).toEqual(["Keep it", "Take it off"]);
    await button("Keep it").trigger("click");
    expect(field("Registration number").element.value).toBe("1186-0042");

    await button("Take off the list").trigger("click");
    await submit();
    expect(asked(fetchMock)).toEqual(["DELETE /admin/taxes/regions/2"]);
    expect(w.emitted("saved")).toEqual([
      [answered, "Took Maine off the list.", "Its customers pay no sales tax from today."],
    ]);
  });
});

describe("a refusal", () => {
  const refused = (field: string, error: string) => () =>
    json({ error, code: "invalid", details: field ? { field } : {} }, 422);

  it("is said under the field it names, a town's by its place, until that town is taken off", async () => {
    const w = await open(vermont, { "PUT /admin/taxes/regions/1": refused("locals.1.rate", "That is not a rate.") });
    await submit(false);
    const stowe = town(1);
    expect(stowe[1]!.classes()).toContain("is-invalid");
    expect(towns()[1]!.get(".invalid-feedback").text()).toBe("That is not a rate.");
    expect(win().find(".alert-danger").exists()).toBe(false);
    expect(w.emitted("saved")).toBeUndefined();
    await button("Take Rutland off").trigger("click");
    expect(win().find(".is-invalid").exists()).toBe(false);

    answer(fetchMock, { "PUT /admin/taxes/regions/1": refused("locals.0.town", "Name the town.") });
    await submit(false);
    expect(towns()[0]!.get(".invalid-feedback").text()).toBe("Name the town.");
    answer(fetchMock, {
      "PUT /admin/taxes/regions/1": refused("locals", "A state can list 200 towns' rates at most."),
    });
    await submit(false);
    expect(win().get(".invalid-feedback.d-block").text()).toBe("A state can list 200 towns' rates at most.");
    answer(fetchMock, { "PUT /admin/taxes/regions/1": refused("taxes.0.registration", "That is too long.") });
    await submit(false);
    expect(under("Registration number")).toBe("That is too long.");
    answer(fetchMock, { "PUT /admin/taxes/regions/1": refused("", "The database is not answering.") });
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe("The database is not answering.");
  });

  it("of a new state is said under its state or its rate", async () => {
    await open(null, { "POST /admin/taxes/regions": refused("taxes.0.rate", "That is not a rate.") });
    await submit(false);
    expect(field("Rate").classes()).toContain("is-invalid");
    expect(win().get(".input-group .invalid-feedback").text()).toBe("That is not a rate.");
    answer(fetchMock, { "POST /admin/taxes/regions": refused("region", "New York is listed already.") });
    await submit(false);
    expect(under("State")).toBe("New York is listed already.");
    // A state's one tax has no list to say it under.
    answer(fetchMock, { "POST /admin/taxes/regions": refused("taxes", "A state has one sales tax.") });
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe("A state has one sales tax.");
  });

  it("of a tax by its place is said under it, until a tax is taken off", async () => {
    await open(quebec, { "PUT /admin/taxes/regions/4": refused("taxes.1.name", "GST is listed twice.") });
    await submit(false);
    expect(taxRows()[1]!.get(".invalid-feedback").text()).toBe("GST is listed twice.");
    answer(fetchMock, { "PUT /admin/taxes/regions/4": refused("taxes.1.registration", "That is too long.") });
    await submit(false);
    expect(taxRows()[1]!.get(".invalid-feedback").text()).toBe("That is too long.");
    await button("Take GST off").trigger("click");
    expect(win().find(".is-invalid").exists()).toBe(false);
    answer(fetchMock, { "PUT /admin/taxes/regions/4": refused("taxes", "Give the tax charged there, with its rate.") });
    await submit(false);
    expect(win().get(".invalid-feedback.d-block").text()).toBe("Give the tax charged there, with its rate.");
  });

  it("of a new place is said under its country, its region or its tax's rate", async () => {
    const POST = "POST /admin/taxes/regions";
    await open(null, { [POST]: refused("country", "Norway is listed already.") }, {}, false);
    await field("Country").setValue("NO");
    await submit(false);
    expect(under("Country")).toBe("Norway is listed already.");
    answer(fetchMock, { [POST]: refused("region", "A region's name is 60 characters at most.") });
    await submit(false);
    expect(under("Region (optional)")).toBe("A region's name is 60 characters at most.");
    answer(fetchMock, { [POST]: refused("taxes.0.rate", "That is not a rate.") });
    await submit(false);
    expect(win().get(".input-group .invalid-feedback").text()).toBe("That is not a rate.");
  });

  it("of taking a state off is said over the window", async () => {
    await open(maine, { "DELETE /admin/taxes/regions/2": refused("", "Maine is not listed.") });
    await button("Take off the list").trigger("click");
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe("Maine is not listed.");
  });
});
