// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import type { CustomField } from "@/features/custom-fields/api";
import CustomFieldModal from "@/features/custom-fields/components/CustomFieldModal.vue";

import {
  accountManager,
  button,
  control,
  depositSlip,
  drawn,
  footer,
  once,
  poNumber,
  poRequired,
  submit,
  win,
} from "./fields";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const answered = drawn();

async function open(field: CustomField | null, fields: CustomField[], answers: Answers = {}) {
  answer(fetchMock, answers);
  wrapper = mount(CustomFieldModal, { props: { open: false, field, fields }, attachTo: document.body });
  const shown = once(win().element, "shown.bs.modal");
  await wrapper.setProps({ open: true });
  await shown;
  return wrapper;
}

const select = (label: string) => control<HTMLSelectElement>(label);
const options = (label: string) => Array.from(select(label).element.options).map((o) => o.text);
const check = (label: string) => control<HTMLInputElement>(label);
const when = () => win().find<HTMLSelectElement>("select[aria-label='When it is required']");
const variable = () => win().get("p.small code").text();

describe("Add a field", () => {
  it("offers the records and types, and adds a list on customers the customer can change", async () => {
    const w = await open(null, answered, { "POST /admin/custom-fields": () => json({ items: answered }, 201) });
    expect(win().get(".modal-title").text()).toBe("Add a field");
    expect(document.activeElement).toBe(control("Name").element);
    expect(options("On")).toEqual(["Customers", "Invoices", "Quotes", "Payments", "Projects"]);
    expect(options("Type")).toEqual(["Text", "Number", "Date", "Yes or no", "One of a list", "Several of a list"]);
    expect(win().get("legend").text()).toBe("Shows");
    expect(footer()).toEqual(["Cancel", "Add field"]);
    // Choices are a list's alone; the customer's switch waits for the portal.
    expect(win().find("textarea").exists()).toBe(false);
    expect(check("The customer can change it in the portal").element.disabled).toBe(true);
    expect(variable()).toBe("{{customer.…}}");

    await select("Type").setValue("one_of");
    await control("Name").setValue("Preferred contact");
    expect(variable()).toBe("{{customer.preferred_contact}}");
    await control<HTMLTextAreaElement>("Choices").setValue("Email\nPhone\nText message");
    expect(win().get("textarea + .form-text").text()).toBe("One a line.");
    await check("In the portal").setValue(true);
    await check("In emails, as a variable").setValue(true);
    await check("The customer can change it in the portal").setValue(true);
    await submit();
    expect(sent(fetchMock, "POST /admin/custom-fields")).toEqual({
      on: "customer",
      kind: "one_of",
      name: "Preferred contact",
      choices: ["Email", "Phone", "Text message"],
      on_pdf: false,
      in_portal: true,
      in_emails: true,
      customer_edits: true,
      required: false,
      required_when: "",
    });
    expect(w.emitted("saved")).toEqual([[answered, "Preferred contact added."]]);
  });

  it("tells of a field added after the window was closed while it was being added", async () => {
    let release: (r: Response) => void = () => {};
    const w = await open(null, answered, {
      ["POST /admin/custom-fields"]: () =>
        new Promise<Response>((resolve) => (release = resolve)) as unknown as Response,
    });
    await control("Name").setValue("Preferred contact");
    await submit(false);
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get('[data-bs-dismiss="modal"]').trigger("click");
    await hidden;
    expect(w.emitted("saved")).toBeUndefined();
    release(json({ items: answered }, 201));
    await flushPromises();
    expect(w.emitted("saved")).toHaveLength(1);
    expect(w.emitted("saved")![0]![0]).toEqual(answered);
  });

  it("makes a field required while the customer's yes-or-no field is yes, or always", async () => {
    const w = await open(null, answered, { "POST /admin/custom-fields": () => json({ items: answered }, 201) });
    await select("On").setValue("invoice");
    // Only customers' fields are the customer's to change.
    expect(win().text()).not.toContain("The customer can change it in the portal");
    await control("Name").setValue("Cost centre");
    expect(when().exists()).toBe(false);
    await check("Required").setValue(true);
    expect(Array.from(when().element.options).map((o) => o.text)).toEqual(["Always", "When PO required is yes"]);
    await when().setValue("po_required");
    await submit();
    expect(sent(fetchMock, "POST /admin/custom-fields")).toMatchObject({
      on: "invoice",
      name: "Cost centre",
      choices: [],
      customer_edits: false,
      required: true,
      required_when: "po_required",
    });
    expect(w.emitted("saved")).toHaveLength(1);
  });

  it("asks nothing of when a field is required while the customer has no yes-or-no field", async () => {
    await open(null, [accountManager]);
    await check("Required").setValue(true);
    expect(when().exists()).toBe(false);
  });

  it("never makes a yes-or-no field required, which always holds an answer", async () => {
    await open(null, answered, { "POST /admin/custom-fields": () => json({ items: answered }, 201) });
    await check("Required").setValue(true);
    await when().setValue("po_required");
    await select("Type").setValue("yes_no");
    expect(win().text()).not.toContain("Required");
    await control("Name").setValue("Tax exempt");
    await submit();
    expect(sent(fetchMock, "POST /admin/custom-fields")).toMatchObject({ required: false, required_when: "" });
  });

  it("leaves a list on another record's change to the customer off, and says a refusal under its field", async () => {
    await open(null, answered, {
      "POST /admin/custom-fields": () =>
        json(
          { error: "Another field on customers is called that.", code: "conflict", details: { field: "name", id: 2 } },
          409,
        ),
    });
    await check("In the portal").setValue(true);
    await check("The customer can change it in the portal").setValue(true);
    await select("On").setValue("quote");
    await control("Name").setValue("Account manager");
    await submit(false);
    expect(sent(fetchMock, "POST /admin/custom-fields")).toMatchObject({ on: "quote", customer_edits: false });
    expect(control("Name").classes()).toContain("is-invalid");
    expect(win().get(".invalid-feedback").text()).toBe("Another field on customers is called that.");
    expect(win().find(".alert-danger").exists()).toBe(false);
  });

  it("asks nothing of where a field on projects shows, which is staff's alone", async () => {
    await open(null, answered, { "POST /admin/custom-fields": () => json({ items: answered }, 201) });
    await check("On PDF documents").setValue(true);
    await check("In emails, as a variable").setValue(true);
    await select("On").setValue("project");
    expect(win().find("legend").exists()).toBe(false);
    expect(win().text()).not.toContain("On PDF documents");
    await control("Name").setValue("Cost centre");
    expect(variable()).toBe("{{project.cost_centre}}");
    await check("Required").setValue(true);
    await when().setValue("po_required");
    await submit();
    expect(sent(fetchMock, "POST /admin/custom-fields")).toEqual({
      on: "project",
      kind: "text",
      name: "Cost centre",
      choices: [],
      on_pdf: false,
      in_portal: false,
      in_emails: false,
      customer_edits: false,
      required: true,
      required_when: "po_required",
    });
  });

  it("says above the form a refusal no field of it is named in", async () => {
    await open(null, answered, {
      "POST /admin/custom-fields": () => json({ error: "Your role cannot change settings.", code: "forbidden" }, 403),
    });
    await control("Name").setValue("Batch");
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe("Your role cannot change settings.");
  });

  it("starts afresh each time it opens", async () => {
    const w = await open(null, answered);
    await control("Name").setValue("Batch");
    const hidden = once(win().element, "hidden.bs.modal");
    await w.setProps({ open: false });
    await hidden;
    const shown = once(win().element, "shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    expect(control("Name").element.value).toBe("");
    expect(w.emitted("saved")).toBeUndefined();
  });
});

describe("Edit of a field", () => {
  it("keeps the record, the type and the variable, and saves the rest", async () => {
    const w = await open(poNumber, answered, { "PUT /admin/custom-fields/4": { items: answered } });
    expect(win().get(".modal-title").text()).toBe("Edit PO number");
    expect(select("On").element.value).toBe("invoice");
    expect(select("On").element.disabled).toBe(true);
    expect(select("Type").element.disabled).toBe(true);
    expect(control("Name").element.value).toBe("PO number");
    expect(check("On PDF documents").element.checked).toBe(true);
    expect(check("Required").element.checked).toBe(true);
    expect(when().element.value).toBe("po_required");
    expect(variable()).toBe("{{invoice.po_number}}");
    expect(footer()).toEqual(["Remove", "Cancel", "Save"]);
    await control("Name").setValue("Purchase order number");
    // The variable stays the field's, whatever its name becomes.
    expect(variable()).toBe("{{invoice.po_number}}");
    await when().setValue("");
    await submit();
    expect(sent(fetchMock, "PUT /admin/custom-fields/4")).toMatchObject({
      name: "Purchase order number",
      required: true,
      required_when: "",
    });
    expect(w.emitted("saved")).toEqual([[answered, "Purchase order number saved."]]);
  });

  it("offers every yes-or-no field on customers as what a field is required by, and no other", async () => {
    const other = { ...poRequired, id: 7, name: "Tax exempt", var: "tax_exempt" };
    const elsewhere = { ...poRequired, id: 8, on: "invoice" as const, name: "Signed", var: "signed" };
    await open({ ...accountManager, required: true }, [poRequired, other, elsewhere, accountManager]);
    expect(Array.from(when().element.options).map((o) => o.text)).toEqual([
      "Always",
      "When PO required is yes",
      "When Tax exempt is yes",
    ]);
  });

  it("shows a list's choices one a line", async () => {
    await open(accountManager, answered);
    expect(control<HTMLTextAreaElement>("Choices").element.value).toBe("Alex Rivera\nSam Ortiz\nPriya Nair");
  });

  it("removes a field once asked again, saying what goes with it, and keeps it when told to", async () => {
    const w = await open(accountManager, answered, { "DELETE /admin/custom-fields/2": { items: answered } });
    await button("Remove").trigger("click");
    expect(win().get(".alert-warning").text()).toBe(
      "Remove Account manager? What 3 records hold in it is removed with it.",
    );
    expect(footer()).toEqual(["Keep it", "Remove field"]);
    await button("Keep it").trigger("click");
    expect(control("Name").element.value).toBe("Account manager");
    await button("Remove").trigger("click");
    await submit();
    expect(asked(fetchMock)).toEqual(["DELETE /admin/custom-fields/2"]);
    expect(w.emitted("saved")).toEqual([[answered, "Account manager removed."]]);
  });

  it("says a field nothing is held in goes alone, and a refusal to remove it above", async () => {
    await open(depositSlip, answered, {
      "DELETE /admin/custom-fields/6": () =>
        json({ error: "PO number is required while PO required is yes. Change that first.", code: "conflict" }, 409),
    });
    await button("Remove").trigger("click");
    expect(win().get(".alert-warning").text()).toBe("Remove Deposit slip? No record holds anything in it yet.");
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe(
      "PO number is required while PO required is yes. Change that first.",
    );
  });

  it("names the email template that writes a field it may not remove, or take out of emails", async () => {
    const inUse = (field?: string) => () =>
      json(
        {
          error: "An email template writes {{invoice.po_number}}.",
          code: "in_use",
          details: { template: "overdue", language: "en", var: "invoice.po_number", ...(field ? { field } : {}) },
        },
        409,
      );
    await open(poNumber, answered, {
      "DELETE /admin/custom-fields/4": inUse(),
      "PUT /admin/custom-fields/4": inUse("in_emails"),
    });
    await button("Remove").trigger("click");
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe(
      "The email template “Overdue reminder” writes {{invoice.po_number}} in English: take it out of the template, under Settings › Email templates, before removing PO number.",
    );
    await button("Keep it").trigger("click");
    await check("In emails, as a variable").setValue(false);
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe(
      "The email template “Overdue reminder” writes {{invoice.po_number}} in English: take it out of the template, under Settings › Email templates, before taking PO number out of emails.",
    );
  });

  it("says a refusal over something else in use in the server's words", async () => {
    await open(depositSlip, answered, {
      "DELETE /admin/custom-fields/6": () => json({ error: "Something holds Deposit slip.", code: "in_use" }, 409),
    });
    await button("Remove").trigger("click");
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe("Something holds Deposit slip.");
  });

  it("does nothing while a change is on its way", async () => {
    let release: (r: Response) => void = () => {};
    await open(depositSlip, answered, {
      "PUT /admin/custom-fields/6": () => new Promise<Response>((r) => (release = r)) as unknown as Response,
    });
    await win().get("form").trigger("submit");
    await win().get("form").trigger("submit");
    expect(asked(fetchMock)).toEqual(["PUT /admin/custom-fields/6"]);
    release(json({ items: answered }));
    await once(win().element, "hidden.bs.modal");
  });
});
