// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { readIn } from "@/__tests__/language";
import { json } from "@/__tests__/staff";
import type { Rate, TaxPage } from "@/features/taxes/api";
import TaxRateModal from "@/features/taxes/components/TaxRateModal.vue";

import { button, field, footer, once, page, submit, under, win } from "./taxes";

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
const salesTax: Rate = { id: 1, name: "Sales tax", rate: "6", default: true, invoices: 9 };
const reduced: Rate = { id: 2, name: "Reduced", rate: "2.5", default: false, invoices: 1 };

async function open(rate: Rate | null, rates: Rate[], answers: Answers = {}) {
  answer(fetchMock, answers);
  wrapper = mount(TaxRateModal, { props: { open: false, rate, rates }, attachTo: document.body });
  const shown = once(win().element, "shown.bs.modal");
  await wrapper.setProps({ open: true });
  await shown;
  return wrapper;
}

const byDefault = () => win().get<HTMLInputElement>("input[role=switch]");
const help = () => win().get(".form-switch .form-text").text();

describe("Add a rate", () => {
  it("adds the first rate as the default, whatever is asked", async () => {
    const w = await open(null, [], { "POST /admin/taxes/rates": () => json(answered, 201) });
    expect(win().get(".modal-title").text()).toBe("Add a rate");
    expect(document.activeElement).toBe(field("Name").element);
    expect(field("Name").attributes("placeholder")).toBe("Sales tax");
    expect(byDefault().element.checked).toBe(true);
    expect(byDefault().element.disabled).toBe(true);
    expect(help()).toBe("The first rate is the default.");
    expect(win().get("[role=note]").text()).toBe(
      "Invoices issued from today use it as saved. Invoices already sent keep their tax.",
    );
    expect(footer()).toEqual(["Cancel", "Add rate"]);
    await field("Name").setValue(" Sales tax ");
    await field("Rate").setValue("6 %");
    await submit();
    expect(sent(fetchMock, "POST /admin/taxes/rates")).toEqual({ name: "Sales tax", rate: "6", default: true });
    expect(w.emitted("saved")).toEqual([[answered, "Added Sales tax.", ""]]);
  });

  it("tells of a rate added after the window was closed while it was being added", async () => {
    let release: (r: Response) => void = () => {};
    const w = await open(null, [], {
      ["POST /admin/taxes/rates"]: () => new Promise<Response>((resolve) => (release = resolve)) as unknown as Response,
    });
    await field("Name").setValue("Sales tax");
    await field("Rate").setValue("6");
    await submit(false);
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get('[data-bs-dismiss="modal"]').trigger("click");
    await hidden;
    expect(w.emitted("saved")).toBeUndefined();
    release(json(answered, 201));
    await flushPromises();
    expect(w.emitted("saved")).toEqual([[answered, "Added Sales tax.", ""]]);
  });

  it("adds another, made the default when asked", async () => {
    const w = await open(null, [salesTax], { "POST /admin/taxes/rates": () => json(answered, 201) });
    expect(byDefault().element.checked).toBe(false);
    expect(byDefault().element.disabled).toBe(false);
    expect(help()).toBe("The rate every customer’s taxable lines take.");
    await field("Name").setValue("Reduced");
    await field("Rate").setValue("2.5");
    await byDefault().setValue(true);
    await submit();
    expect(sent(fetchMock, "POST /admin/taxes/rates")).toEqual({ name: "Reduced", rate: "2.5", default: true });
    expect(w.emitted("saved")).toEqual([[answered, "Added Reduced.", ""]]);
  });

  it("starts afresh each time it opens", async () => {
    const w = await open(null, [salesTax]);
    await field("Name").setValue("Reduced");
    const hidden = once(win().element, "hidden.bs.modal");
    await w.setProps({ open: false });
    await hidden;
    const shown = once(win().element, "shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    expect(field("Name").element.value).toBe("");
  });
});

describe("Edit of a rate", () => {
  it("shows its rate as the reader's language writes one, and saves it unchanged", async () => {
    readIn("fr");
    await open(reduced, [salesTax, reduced], { "PUT /admin/taxes/rates/2": answered });
    expect(field("Rate").element.value).toBe("2,5");
    expect(field("Rate").attributes("placeholder")).toBe("0,000");
    await submit();
    expect(sent(fetchMock, "PUT /admin/taxes/rates/2")).toEqual({ name: "Reduced", rate: "2.5", default: false });
  });

  it("saves the default, which stays it and cannot be taken off while others are listed", async () => {
    const w = await open(salesTax, [salesTax, reduced], { "PUT /admin/taxes/rates/1": answered });
    expect(win().get(".modal-title").text()).toBe("Edit Sales tax");
    expect(field("Name").element.value).toBe("Sales tax");
    expect(field("Rate").element.value).toBe("6");
    expect(byDefault().element.checked).toBe(true);
    expect(byDefault().element.disabled).toBe(true);
    expect(help()).toBe("It stays the default until another rate is made it.");
    expect(footer()).toEqual(["Cancel", "Save"]);
    await field("Rate").setValue("6.25");
    await submit();
    expect(sent(fetchMock, "PUT /admin/taxes/rates/1")).toEqual({ name: "Sales tax", rate: "6.25", default: true });
    expect(w.emitted("saved")).toEqual([[answered, "Saved Sales tax.", ""]]);
  });

  it("takes off a rate that is not the default once asked again, and keeps it when told to", async () => {
    const w = await open(reduced, [salesTax, reduced], { "DELETE /admin/taxes/rates/2": answered });
    expect(footer()).toEqual(["Take off the list", "Cancel", "Save"]);
    await button("Take off the list").trigger("click");
    expect(win().get(".alert-warning").text()).toBe("Take Reduced off the list? Invoices already sent keep their tax.");
    expect(footer()).toEqual(["Keep it", "Take it off"]);
    await button("Keep it").trigger("click");
    expect(field("Name").element.value).toBe("Reduced");
    await button("Take off the list").trigger("click");
    await submit();
    expect(asked(fetchMock)).toEqual(["DELETE /admin/taxes/rates/2"]);
    expect(w.emitted("saved")).toEqual([[answered, "Took Reduced off the list.", ""]]);
  });

  it("takes off the last rate, saying no tax is charged until another is added", async () => {
    const w = await open(salesTax, [salesTax], { "DELETE /admin/taxes/rates/1": answered });
    await button("Take off the list").trigger("click");
    expect(win().get(".alert-warning").text()).toBe(
      "Take Sales tax off the list? It is the only rate: until another is added, no tax is charged. Invoices already sent keep their tax.",
    );
    await submit();
    expect(w.emitted("saved")).toEqual([
      [answered, "Took Sales tax off the list.", "No tax is charged until a rate is added."],
    ]);
  });
});

describe("a refusal of a rate", () => {
  const refused = (field: string, error: string) => () =>
    json({ error, code: "invalid", details: field ? { field } : {} }, 422);

  it("is said under the field it names, or over the window", async () => {
    const w = await open(reduced, [salesTax, reduced], {
      "PUT /admin/taxes/rates/2": refused("name", "Another rate is called that."),
    });
    await submit(false);
    expect(field("Name").classes()).toContain("is-invalid");
    expect(under("Name")).toBe("Another rate is called that.");
    expect(w.emitted("saved")).toBeUndefined();

    answer(fetchMock, { "PUT /admin/taxes/rates/2": refused("rate", "That is not a rate.") });
    await submit(false);
    expect(win().get(".input-group .invalid-feedback").text()).toBe("That is not a rate.");
    answer(fetchMock, { "PUT /admin/taxes/rates/2": refused("default", "There must be a default.") });
    await submit(false);
    expect(win().get(".invalid-feedback.d-block").text()).toBe("There must be a default.");
    answer(fetchMock, { "PUT /admin/taxes/rates/2": refused("", "The database is not answering.") });
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe("The database is not answering.");
  });

  it("of taking a rate off is said over the window, which stays open", async () => {
    await open(reduced, [salesTax, reduced], { "DELETE /admin/taxes/rates/2": refused("", "Reduced is not listed.") });
    await button("Take off the list").trigger("click");
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe("Reduced is not listed.");
    expect(win().element.classList).toContain("show");
  });
});
