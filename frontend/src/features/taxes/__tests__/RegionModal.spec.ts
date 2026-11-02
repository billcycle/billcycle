// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import type { Region, TaxPage } from "@/features/taxes/api";
import RegionModal from "@/features/taxes/components/RegionModal.vue";

import { button, field, footer, maine, once, page, submit, under, vermont, win } from "./taxes";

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

async function open(region: Region | null = null, answers: Answers = {}, more: Partial<TaxPage> = {}) {
  answer(fetchMock, answers);
  wrapper = mount(RegionModal, {
    props: { open: false, region, page: page(more) },
    attachTo: document.body,
  });
  const shown = once(win().element, "shown.bs.modal");
  await wrapper.setProps({ open: true });
  await shown;
  return wrapper;
}

const towns = () => win().findAll('[role=group][aria-label^="Local rate"]');
const town = (i: number) => towns()[i]!.findAll("input");

describe("Add a state or region", () => {
  it("starts from the state not listed with the most customers, and adds it with its towns", async () => {
    const w = await open(null, { "POST /admin/taxes/regions": () => json(answered, 201) });
    expect(win().get(".modal-title").text()).toBe("Add a state or region");
    expect(field("Country").element.disabled).toBe(true);
    expect(field("Country").text()).toBe("United States");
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
      rate: "4",
      registration: "NY-0551",
      locals: [{ town: "New York City", rate: "4.5" }],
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
      registration: "4021-7782",
      locals: [
        { town: "Burlington", rate: "1.25" },
        { town: "Woodstock", rate: "1" },
        { town: "Middlebury", rate: "1" },
        { town: "Brattleboro", rate: "1" },
        { town: "Rutland", rate: "1" },
      ],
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
    answer(fetchMock, { "PUT /admin/taxes/regions/1": refused("registration", "That is too long.") });
    await submit(false);
    expect(under("Registration number")).toBe("That is too long.");
    answer(fetchMock, { "PUT /admin/taxes/regions/1": refused("", "The database is not answering.") });
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe("The database is not answering.");
  });

  it("of a new state is said under its state or its rate", async () => {
    await open(null, { "POST /admin/taxes/regions": refused("rate", "That is not a rate.") });
    await submit(false);
    expect(field("Rate").classes()).toContain("is-invalid");
    expect(win().get(".input-group .invalid-feedback").text()).toBe("That is not a rate.");
    answer(fetchMock, { "POST /admin/taxes/regions": refused("region", "New York is listed already.") });
    await submit(false);
    expect(under("State")).toBe("New York is listed already.");
  });

  it("of taking a state off is said over the window", async () => {
    await open(maine, { "DELETE /admin/taxes/regions/2": refused("", "Maine is not listed.") });
    await button("Take off the list").trigger("click");
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe("Maine is not listed.");
  });
});
