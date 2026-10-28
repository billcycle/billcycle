// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import type { Opened } from "@/features/projects/api";
import ProjectModal from "@/features/projects/components/ProjectModal.vue";
import { useAdminSessionStore } from "@/stores/adminSession";

import { costCentre, poRequired } from "../../custom-fields/__tests__/fields";
import { choices, openedBackups, openedMove, openedPortal } from "./projects";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

// once is when the window next says it has opened or closed: Bootstrap takes a moment over each. Ask for it before
// what opens or closes the window.
async function once(el: Element, event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
function field(label: string): DOMWrapper<HTMLInputElement> {
  const found = win()
    .findAll("label")
    .find((l) => l.text().replace(/\s*\*$/, "") === label || l.text().startsWith(`${label} (`));
  if (!found) {
    throw new Error(`no field ${label}`);
  }
  return win().find<HTMLInputElement>(`#${CSS.escape(found.attributes("for")!)}`);
}
const has = (label: string): boolean =>
  win()
    .findAll("label")
    .some((l) => l.text().replace(/\s*\*$/, "") === label || l.text().startsWith(`${label} (`));
const value = (label: string): string => (field(label).element as unknown as HTMLSelectElement).value;
// chosen is the option a select shows.
const chosen = (label: string): string => {
  const select = field(label).element as unknown as HTMLSelectElement;
  return select.options[select.selectedIndex]?.text ?? "";
};
const options = (label: string): string[] =>
  field(label)
    .findAll("option")
    .map((o) => o.text());
// under is what is said under a field, in its column: its refusal, else its help.
const under = (label: string): string =>
  field(label)
    .element.closest("[class*=col]")!
    .querySelector(".invalid-feedback, .form-text")
    ?.textContent?.replace(/\s+/g, " ")
    .trim() ?? "";
const footer = () =>
  win()
    .findAll(".modal-footer button")
    .map((b) => b.text());
const button = (label: string) =>
  win()
    .findAll(".modal-footer button")
    .find((b) => b.text() === label)!;
const radio = (b: string) => win().find<HTMLInputElement>(`input[type=radio][value=${b}]`);
const radioLabels = () =>
  win()
    .findAll(".form-check-label")
    .map((l) => l.text().replace(/\s+/g, " ").trim());
const milestones = () => win().findAll("[data-test=milestone]");
const inputs = (i: number) => milestones()[i]!.findAll<HTMLInputElement>("input");

async function open(project: Opened | null, answers: Answers = {}) {
  useAdminSessionStore().me = { ...sam, permissions: ["customers.read", "projects.manage", "time.log"] };
  answer(fetchMock, {
    "GET /admin/projects/choices": choices(),
    "GET /admin/custom-fields": { items: [] },
    ...answers,
  });
  wrapper = mount(ProjectModal, { props: { open: false, project }, attachTo: document.body });
  const shown = once(win().element, "shown.bs.modal");
  await wrapper.setProps({ open: true });
  await shown;
  return wrapper;
}

async function submit(): Promise<void> {
  await win().get("form").trigger("submit");
  await flushPromises();
}

describe("a new project", () => {
  it("starts by the hour, led by whoever starts it, and starts from a quote of the customer chosen", async () => {
    const w = await open(null, {
      "GET /admin/projects/choices?customer=kestrel-law": choices(true),
      "POST /admin/projects": () => json(openedMove, 201),
    });
    expect(win().get(".modal-title").text()).toBe("New project");
    expect(document.activeElement).toBe(field("Customer").element);
    expect(asked(fetchMock)).toEqual(["GET /admin/projects/choices", "GET /admin/custom-fields"]);
    expect(options("Customer")).toEqual(["Choose a customer", "Kestrel Law", "Maple Co"]);
    expect(radio("hourly").element.checked).toBe(true);
    expect(radioLabels()).toEqual(["By the hour", "Fixed price, in milestones", "Internal, not billed"]);
    expect(
      win()
        .findAll(".form-check .form-text")
        .map((h) => h.text()),
    ).toEqual([
      "Logged time is invoiced from the project, all of it or what you choose.",
      "Each milestone becomes a draft invoice on its date. Time is tracked against the budget.",
      "For your own work. Its time counts as not billable.",
    ]);
    expect(options("Lead")).toEqual(["Priya Nair", "Sam Ortiz"]);
    expect(chosen("Lead")).toBe("Sam Ortiz");
    expect(under("Lead")).toBe("Told when the hours pass 80% of the budget.");
    expect(options("From a quote")).toEqual(["None"]);
    expect(footer()).toEqual(["Cancel", "Create project"]);

    await field("Customer").setValue("kestrel-law");
    await flushPromises();
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/projects/choices?customer=kestrel-law");
    expect(options("From a quote")).toEqual(["None", "QUO-2026-0089 · Office move"]);
    await field("From a quote").setValue("QUO-2026-0089");
    await flushPromises();
    expect(field("Name").element.value).toBe("Office move");
    expect(field("Rate").element.value).toBe("125.00");
    // Drawn without the required mark, where the customer and the name carry one.
    expect(
      win()
        .findAll("label")
        .filter((l) => l.find(".text-danger").exists())
        .map((l) => l.text()),
    ).toEqual(["Customer *", "Name *"]);
    expect(under("Rate")).toBe("From Web development");
    expect(field("Budget").element.value).toBe("24");
    expect(under("Budget")).toBe("The hours on QUO-2026-0089");
    expect(under("From a quote")).toBe("Waiting for approval. Its lines become the first tasks.");
    expect(radioLabels()[0]).toBe("By the hour, at $125.00");
    // A rate changed is no longer the quote's.
    await field("Rate").setValue("135");
    expect(under("Rate")).toBe("");
    expect(radioLabels()[0]).toBe("By the hour, at $135.00");
    await field("Name").setValue("Office move, network and phones");
    await field("Due").setValue("2027-02-26");
    await submit();
    expect(sent(fetchMock, "POST /admin/projects")).toEqual({
      customer: "kestrel-law",
      name: "Office move, network and phones",
      billing: "hourly",
      rate: 13500,
      budget_minutes: 1440,
      due_on: "2027-02-26",
      lead: sam.id,
      quote: "QUO-2026-0089",
      milestones: [],
      done: null,
      fields: {},
    });
    expect(w.emitted("saved")).toEqual([[openedMove, true]]);
  });

  it("keeps the name typed when a quote is chosen, and lets another customer's quotes go", async () => {
    await open(null, {
      "GET /admin/projects/choices?customer=kestrel-law": {
        ...choices(true),
        quotes: [{ ...choices(true).quotes[0]!, standing: "approved", product: null, budget_minutes: null, rate: 0 }],
      },
      "GET /admin/projects/choices?customer=maple-co": choices(),
    });
    await field("Name").setValue("Move");
    await field("Customer").setValue("kestrel-law");
    await flushPromises();
    await field("From a quote").setValue("QUO-2026-0089");
    await flushPromises();
    expect(field("Name").element.value).toBe("Move");
    expect(field("Rate").element.value).toBe("");
    expect(field("Budget").element.value).toBe("");
    expect(under("From a quote")).toBe("Approved. Its lines become the first tasks.");
    await field("Customer").setValue("maple-co");
    await flushPromises();
    expect(value("From a quote")).toBe("");
    expect(options("From a quote")).toEqual(["None"]);
    // Maple Co is billed in Canadian dollars.
    expect(win().find(".input-group-text").text()).toBe("CA$");
  });

  it("takes a fixed price as its milestones, added up under them", async () => {
    await open(null, { "POST /admin/projects": () => json(openedPortal, 201) });
    await field("Customer").setValue("kestrel-law");
    await flushPromises();
    await radio("fixed").setValue(true);
    expect(has("Rate")).toBe(false);
    expect(has("From a quote")).toBe(false);
    expect(milestones()).toHaveLength(1);
    expect(milestones()[0]!.find("button").attributes("disabled")).toBeDefined();
    expect(inputs(0).map((i) => i.attributes("placeholder") ?? "")).toEqual(["Milestone", "", "", "When it launches"]);
    await inputs(0)[0]!.setValue("Design");
    await inputs(0)[1]!.setValue("3,000");
    await inputs(0)[2]!.setValue("2026-12-18");
    await win().find("[data-test=milestones] .btn-sm").trigger("click");
    await win().find("[data-test=milestones] .btn-sm").trigger("click");
    expect(milestones()).toHaveLength(3);
    await inputs(1)[0]!.setValue("Launch");
    await inputs(1)[1]!.setValue("9000");
    await inputs(1)[3]!.setValue("When it launches");
    expect(win().find("[data-test=milestones-total]").text()).toBe("Total $12,000.00");
    await milestones()[2]!.find("button").trigger("click");
    expect(milestones()).toHaveLength(2);
    await field("Name").setValue("Client portal");
    await field("Budget").setValue("80");
    await submit();
    expect(sent(fetchMock, "POST /admin/projects")).toEqual({
      customer: "kestrel-law",
      name: "Client portal",
      billing: "fixed",
      rate: 0,
      budget_minutes: 4800,
      due_on: "",
      lead: sam.id,
      quote: "",
      milestones: [
        { id: 0, name: "Design", amount: 300000, due_on: "2026-12-18", waits_for: "" },
        { id: 0, name: "Launch", amount: 900000, due_on: "", waits_for: "When it launches" },
      ],
      done: null,
      fields: {},
    });
  });

  it("is for nobody when internal, in the business's currency", async () => {
    await open(null, { "POST /admin/projects": () => json(openedBackups, 201) });
    await field("Customer").setValue("maple-co");
    await radio("internal").setValue(true);
    expect(has("Customer")).toBe(false);
    expect(has("Rate")).toBe(false);
    await field("Name").setValue("Backup rotation");
    await submit();
    expect(sent(fetchMock, "POST /admin/projects")).toMatchObject({
      customer: "",
      billing: "internal",
      rate: 0,
      budget_minutes: null,
      quote: "",
      milestones: [],
    });
  });

  it("refuses what it cannot read before sending it, and says the server's refusal where it belongs", async () => {
    await open(null, {
      "POST /admin/projects": () =>
        json(
          { code: "validation_failed", error: "Choose who the project is for.", details: { field: "customer" } },
          422,
        ),
    });
    await field("Rate").setValue("lots");
    await submit();
    expect(under("Rate")).toBe("Type the rate as a number, such as 125.00.");
    await field("Rate").setValue("125");
    await field("Budget").setValue("a day");
    await submit();
    expect(under("Budget")).toBe("Type the budget in hours, such as 40 or 7.5.");
    expect(asked(fetchMock).filter((a) => a.startsWith("POST"))).toEqual([]);
    await field("Budget").setValue("7,5");
    await submit();
    expect(sent(fetchMock, "POST /admin/projects")).toMatchObject({ rate: 12500, budget_minutes: 450 });
    expect(under("Customer")).toBe("Choose who the project is for.");

    await field("Customer").setValue("kestrel-law");
    await flushPromises();
    await radio("fixed").setValue(true);
    await inputs(0)[1]!.setValue("much");
    await submit();
    expect(milestones()[0]!.find(".invalid-feedback").text()).toBe("Type the amount as a number, such as 125.00.");
    // A milestone the server refuses is said under its row; anything the window does not show, over the form.
    answer(fetchMock, {
      "GET /admin/projects/choices": choices(),
      "POST /admin/projects": () =>
        json(
          { code: "validation_failed", error: "A milestone needs a name.", details: { field: "milestones.0.name" } },
          422,
        ),
    });
    await inputs(0)[1]!.setValue("100");
    await submit();
    expect(milestones()[0]!.find(".invalid-feedback").text()).toBe("A milestone needs a name.");
    await milestones()[0]!.find("button").trigger("click");
    answer(fetchMock, {
      "GET /admin/projects/choices": choices(),
      "POST /admin/projects": () => json({ code: "validation_failed", error: "No.", details: { field: "rate" } }, 422),
    });
    await submit();
    expect(win().find(".alert-danger").text()).toBe("No.");
  });

  // A project may be led by those who log time, which whoever starts it may not.
  it("is led by nobody until one is chosen, where whoever starts it may not lead one", async () => {
    await open(null, {
      "GET /admin/projects/choices": { ...choices(), leads: choices().leads.filter((m) => m.id !== sam.id) },
      "POST /admin/projects": () => json(openedMove, 201),
    });
    expect(options("Lead")).toEqual(["Nobody", "Priya Nair"]);
    expect(chosen("Lead")).toBe("Nobody");
    await submit();
    expect(sent(fetchMock, "POST /admin/projects")).toMatchObject({ lead: null });
    await field("Lead").setValue("3");
    await submit();
    expect(sent(fetchMock, "POST /admin/projects")).toMatchObject({ lead: 3 });
  });

  // The quotes of a customer chosen by mistake, or why they could not be read, are nothing to the next one.
  it.each<[string, () => Response]>([
    ["read", () => json(choices(true))],
    ["refused", () => json({ code: "internal_error", error: "internal error" }, 500)],
  ])("keeps to the customer chosen when the quotes of the one before are %s late", async (_what, late) => {
    let before: (r: Response) => void = () => {};
    await open(null, {
      "GET /admin/projects/choices?customer=kestrel-law": () => new Promise<Response>((resolve) => (before = resolve)),
      "GET /admin/projects/choices?customer=maple-co": choices(),
    });
    await field("Customer").setValue("kestrel-law");
    await field("Customer").setValue("maple-co");
    await flushPromises();
    before(late());
    await flushPromises();
    expect(options("From a quote")).toEqual(["None"]);
    expect(win().find(".alert-danger").exists()).toBe(false);
  });

  it.each([
    ["name", "Name", "Another project of theirs has that name."],
    ["due_on", "Due", "The day it is due is before it starts."],
    ["lead", "Lead", "Priya Nair does not log time."],
    ["quote", "From a quote", "Another project started from that quote."],
  ])("says a refusal of its %s under it", async (refused, label, error) => {
    await open(null, {
      "POST /admin/projects": () => json({ code: "validation_failed", error, details: { field: refused } }, 422),
    });
    expect(field(label).classes()).not.toContain("is-invalid");
    await submit();
    expect(under(label)).toBe(error);
    expect(field(label).classes()).toContain("is-invalid");
    expect(win().find(".alert-danger").exists()).toBe(false);
  });

  it("says a refusal of how it is billed under the three ways", async () => {
    await open(null, {
      "POST /admin/projects": () =>
        json({ code: "validation_failed", error: "Choose how it is billed.", details: { field: "billing" } }, 422),
    });
    await submit();
    expect(win().get("[role=radiogroup] + .invalid-feedback").text()).toBe("Choose how it is billed.");
    expect(radio("hourly").classes()).toContain("is-invalid");
    expect(win().find(".alert-danger").exists()).toBe(false);
  });

  // An amount left empty is sent as nothing, for the server to refuse in its own words.
  it("says a refusal of its milestones under them, and forgets one of a row as the rows change", async () => {
    const refuse = (error: string, refused: string) => () =>
      json({ code: "validation_failed", error, details: { field: refused } }, 422);
    await open(null, { "POST /admin/projects": refuse("The milestones add up to nothing.", "milestones") });
    await radio("fixed").setValue(true);
    await win().find("[data-test=milestones] .btn-sm").trigger("click");
    await inputs(0)[0]!.setValue("Design");
    await inputs(1)[0]!.setValue("Build");
    await submit();
    expect(sent(fetchMock, "POST /admin/projects")).toMatchObject({
      milestones: [
        { name: "Design", amount: 0 },
        { name: "Build", amount: 0 },
      ],
    });
    const said = () =>
      win()
        .findAll("[data-test=milestones] .invalid-feedback")
        .map((e) => e.text());
    expect(said()).toEqual(["The milestones add up to nothing."]);
    expect(milestones()[0]!.find(".invalid-feedback").exists()).toBe(false);

    // What is wrong with the second row is not said of the row that takes its place.
    answer(fetchMock, { "POST /admin/projects": refuse("Build needs an amount.", "milestones.1.amount") });
    await submit();
    expect(milestones()[1]!.find(".invalid-feedback").text()).toBe("Build needs an amount.");
    await milestones()[0]!.find("button").trigger("click");
    expect(milestones()).toHaveLength(1);
    expect(said()).toEqual([]);
  });

  it("starts one project, however often it is sent before the answer comes", async () => {
    let answered: (r: Response) => void = () => {};
    const w = await open(null, {
      "POST /admin/projects": () => new Promise<Response>((resolve) => (answered = resolve)),
    });
    void win().get("form").trigger("submit");
    await win().get("form").trigger("submit");
    expect(asked(fetchMock).filter((a) => a.startsWith("POST"))).toHaveLength(1);
    expect(button("Create project").attributes("disabled")).toBeDefined();
    answered(json(openedMove, 201));
    await flushPromises();
    expect(w.emitted("saved")).toEqual([[openedMove, true]]);
  });

  it("says why the choices could not be read, and sends nothing until they are", async () => {
    await open(null, {
      "GET /admin/projects/choices": () => json({ code: "internal_error", message: "internal error" }, 500),
    });
    expect(win().find(".alert-danger").exists()).toBe(true);
    expect(button("Create project").attributes("disabled")).toBeDefined();
    await submit();
    expect(asked(fetchMock).filter((a) => a.startsWith("POST"))).toEqual([]);
    // Nor is an amount typed read as money until its currency is known.
    await radio("fixed").setValue(true);
    await inputs(0)[1]!.setValue("3000");
    expect(win().find("[data-test=milestones] .input-group-text").text()).toBe("");
    expect(win().find("[data-test=milestones-total]").text()).toBe("Total");
  });
});

describe("a project being changed", () => {
  it("opens as it is kept, its customer offered though archived since, and saves it", async () => {
    const w = await open(openedPortal, { "PUT /admin/projects/2": openedPortal });
    expect(win().get(".modal-title").text()).toBe("Edit Client portal");
    // A project being changed asks about its customer, for what they hold in their own fields.
    expect(asked(fetchMock)).toEqual(["GET /admin/projects/choices?customer=copper-vine", "GET /admin/custom-fields"]);
    expect(document.activeElement).toBe(field("Customer").element);
    expect(options("Customer")).toEqual(["Choose a customer", "Kestrel Law", "Maple Co", "Copper & Vine"]);
    expect(value("Customer")).toBe("copper-vine");
    expect(radio("fixed").element.checked).toBe(true);
    expect(field("Budget").element.value).toBe("80");
    expect(field("Due").element.value).toBe("2027-03-31");
    expect(chosen("Lead")).toBe("Sam Ortiz");
    expect(milestones().map((m) => m.findAll("input").map((i) => (i.element as HTMLInputElement).value))).toEqual([
      ["Design", "3000.00", "2026-12-18", ""],
      ["Build", "6000.00", "2027-01-15", ""],
      ["Launch", "3000.00", "", "When it launches"],
    ]);
    expect(footer()).toEqual(["Mark as done", "Cancel", "Save project"]);
    await submit();
    expect(sent(fetchMock, "PUT /admin/projects/2")).toMatchObject({
      customer: "copper-vine",
      billing: "fixed",
      milestones: [
        { id: 21, name: "Design", amount: 300000, due_on: "2026-12-18", waits_for: "" },
        { id: 22, name: "Build", amount: 600000, due_on: "2027-01-15", waits_for: "" },
        { id: 23, name: "Launch", amount: 300000, due_on: "", waits_for: "When it launches" },
      ],
      done: null,
    });
    expect(w.emitted("saved")).toEqual([[openedPortal, false]]);
  });

  it("is marked done from its foot, and one done is reopened", async () => {
    const done: Opened = { ...openedMove, status: "done" };
    const w = await open(openedMove, { "PUT /admin/projects/4": done });
    expect(field("Rate").element.value).toBe("125.00");
    expect(has("From a quote")).toBe(false);
    await button("Mark as done").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, "PUT /admin/projects/4")).toMatchObject({ done: true, quote: "", rate: 12500 });
    expect(w.emitted("saved")).toEqual([[done, false]]);
    await w.setProps({ project: done });
    await flushPromises();
    expect(footer()[0]).toBe("Reopen");
    await button("Reopen").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, "PUT /admin/projects/4")).toMatchObject({ done: false });
  });

  it("offers nobody to lead one nobody leads, and keeps a lead who no longer logs time", async () => {
    const w = await open(openedBackups);
    expect(has("Customer")).toBe(false);
    expect(options("Lead")).toEqual(["Nobody", "Priya Nair", "Sam Ortiz"]);
    expect(chosen("Lead")).toBe("Nobody");
    await w.setProps({ project: { ...openedMove, lead: { id: 8, name: "Jo Former" } } });
    await flushPromises();
    expect(options("Lead")).toEqual(["Priya Nair", "Sam Ortiz", "Jo Former"]);
    expect(chosen("Lead")).toBe("Jo Former");
  });
});

describe("the business's own fields on projects", () => {
  // purchaseOrder is required of a project while its customer's PO required is yes.
  const purchaseOrder = {
    ...costCentre,
    id: 8,
    name: "Purchase order",
    var: "purchase_order",
    required: true,
    required_when: "po_required",
  };
  const fields = { "GET /admin/custom-fields": { items: [poRequired, costCentre, purchaseOrder] } };

  it("asks for each, marks one the customer's yes requires, and sends what is typed", async () => {
    await open(null, {
      ...fields,
      "GET /admin/projects/choices?customer=kestrel-law": choices(true),
      "POST /admin/projects": () => json(openedMove, 201),
    });
    // A customer's own fields are theirs, not the project's.
    expect(has("PO required")).toBe(false);
    expect(has("Cost centre")).toBe(true);
    expect(
      win()
        .find(`label[for="${field("Purchase order").attributes("id")}"]`)
        .text(),
    ).toBe("Purchase order (optional)");
    await field("Customer").setValue("kestrel-law");
    await flushPromises();
    expect(
      win()
        .find(`label[for="${field("Purchase order").attributes("id")}"]`)
        .text(),
    ).toBe("Purchase order *");
    expect(field("Purchase order").attributes("required")).toBeDefined();
    await field("Name").setValue("Office move");
    await field("Rate").setValue("125");
    await field("Cost centre").setValue("CC-104");
    await field("Purchase order").setValue("PO-7781");
    await submit();
    expect(sent(fetchMock, "POST /admin/projects")).toMatchObject({
      customer: "kestrel-law",
      fields: { cost_centre: "CC-104", purchase_order: "PO-7781" },
    });
    // An internal project is nobody's, so no customer's yes requires anything of it.
    await radio("internal").setValue(true);
    expect(field("Purchase order").attributes("required")).toBeUndefined();
  });

  it("says a refusal of one under it", async () => {
    await open(null, {
      ...fields,
      "POST /admin/projects": () =>
        json(
          {
            code: "validation_failed",
            error: "Purchase order is required: Kestrel Law's PO required is yes.",
            details: { field: "fields.purchase_order" },
          },
          422,
        ),
    });
    await field("Customer").setValue("kestrel-law");
    await flushPromises();
    await field("Name").setValue("Office move");
    await field("Rate").setValue("125");
    await submit();
    expect(under("Purchase order")).toBe("Purchase order is required: Kestrel Law's PO required is yes.");
    expect(field("Purchase order").classes()).toContain("is-invalid");
    expect(win().find(".alert-danger").exists()).toBe(false);
  });

  it("opens with what a project holds, and keeps it", async () => {
    await open(
      { ...openedMove, fields: { cost_centre: "CC-104" } },
      { ...fields, "PUT /admin/projects/4": openedMove },
    );
    expect(field("Cost centre").element.value).toBe("CC-104");
    await field("Cost centre").setValue("CC-200");
    await submit();
    expect(sent(fetchMock, "PUT /admin/projects/4")).toMatchObject({ fields: { cost_centre: "CC-200" } });
  });

  it("says why the fields could not be read", async () => {
    await open(null, {
      "GET /admin/custom-fields": () => json({ code: "forbidden", error: "Your role cannot see them." }, 403),
    });
    expect(win().find(".alert-danger").text()).toBe("Your role cannot see them.");
    expect(has("Cost centre")).toBe(false);
  });
});
