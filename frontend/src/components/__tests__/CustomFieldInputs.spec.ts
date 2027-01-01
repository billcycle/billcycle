// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import { defineComponent, ref } from "vue";

import { readIn } from "@/__tests__/language";
import CustomFieldInputs from "@/components/CustomFieldInputs.vue";
import type { FieldShape, FieldValues } from "@/utils/customFields";

const field = (more: Partial<FieldShape> & Pick<FieldShape, "var" | "name" | "kind">): FieldShape => ({
  choices: [],
  required: false,
  required_when: "",
  ...more,
});
const poRequired = field({ var: "po_required", name: "PO required", kind: "yes_no" });
const manager = field({
  var: "account_manager",
  name: "Account manager",
  kind: "one_of",
  choices: ["Alex Rivera", "Sam Ortiz", "Priya Nair"],
});
const renews = field({ var: "contract_renews", name: "Contract renews", kind: "date" });
const poNumber = field({
  var: "po_number",
  name: "PO number",
  kind: "text",
  required: true,
  required_when: "po_required",
});
const seats = field({ var: "seats", name: "Seats", kind: "number" });
const services = field({ var: "services", name: "Services", kind: "several_of", choices: ["Cleaning", "Whitening"] });

// inputs draws fields in a row, as a form does, holding values, which stay as they are given: what the inputs send up
// is read from what they emitted.
const Row = defineComponent({
  components: { CustomFieldInputs },
  inheritAttrs: false,
  template: `<div class="row g-3"><CustomFieldInputs v-bind="$attrs" /></div>`,
});
function inputs(fields: FieldShape[], values: FieldValues = {}, more: Record<string, unknown> = {}) {
  return mount(Row, { attrs: { fields, modelValue: values, ...more }, attachTo: document.body });
}

const emitted = (w: ReturnType<typeof inputs>): FieldValues[] =>
  (w.findComponent(CustomFieldInputs).emitted("update:modelValue") ?? []).map((e) => e[0] as FieldValues);

// label is the label of the field with the variable v, as it reads.
const label = (w: ReturnType<typeof inputs>, v: string): string =>
  w.get(`[data-field="${v}"] .form-label`).text().replace(/\s+/g, " ");

// control is the control a field's label names.
function control<T extends Element = HTMLInputElement>(w: ReturnType<typeof inputs>, v: string): DOMWrapper<T> {
  return w.find<T>(`#${CSS.escape(w.get(`[data-field="${v}"] label`).attributes("for")!)}`);
}

describe("the custom field inputs", () => {
  it("asks for each in its column, in their order, as drawn on the customer's form", () => {
    const w = inputs([manager, renews, poRequired], { account_manager: "Priya Nair", contract_renews: "2027-04-11" });
    expect(w.findAll(".col-md-6").map((c) => c.attributes("data-field"))).toEqual([
      "account_manager",
      "contract_renews",
      "po_required",
    ]);
    expect(label(w, "account_manager")).toBe("Account manager");
    expect(
      control<HTMLSelectElement>(w, "account_manager")
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["Not set", "Alex Rivera", "Sam Ortiz", "Priya Nair"]);
    expect(control<HTMLSelectElement>(w, "account_manager").element.value).toBe("Priya Nair");
    expect(label(w, "contract_renews")).toBe("Contract renews (optional)");
    expect(control(w, "contract_renews").attributes("type")).toBe("date");
    expect(control(w, "contract_renews").element.value).toBe("2027-04-11");
    expect(label(w, "po_required")).toBe("PO required");
    expect(
      control<HTMLSelectElement>(w, "po_required")
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["No", "Yes"]);
    expect(control<HTMLSelectElement>(w, "po_required").element.value).toBe("no");
    w.unmount();
  });

  it("types text up to what the server keeps, and a number on the keypad with a decimal point", () => {
    const w = inputs([poNumber, seats], { po_number: "PO-1182", seats: "12" });
    expect(control(w, "po_number").attributes()).toMatchObject({ type: "text", maxlength: "500" });
    expect(control(w, "po_number").element.value).toBe("PO-1182");
    expect(control(w, "seats").attributes()).toMatchObject({ type: "text", inputmode: "decimal" });
    expect(control(w, "seats").attributes("maxlength")).toBeUndefined();
    w.unmount();
  });

  it("takes a number in the reader's own way, and goes on showing it as it is typed", async () => {
    readIn("de");
    const held = ref<FieldValues>({ seats: "2.5" });
    const w = mount({
      components: { CustomFieldInputs },
      setup: () => ({ held, fields: [seats, poNumber] }),
      template: `<div class="row g-3"><CustomFieldInputs v-model="held" :fields="fields" /></div>`,
    });
    const box = w.get<HTMLInputElement>('[data-field="seats"] input');
    expect(box.element.value).toBe("2,5");
    const typed: [string, string][] = [
      ["3", "3"],
      ["3,", "3"],
      ["3,5", "3.5"],
      ["3.50", "3.50"],
      ["1.250", "1250"],
      ["ein paar", "ein paar"],
      ["", ""],
    ];
    for (const [as, kept] of typed) {
      await box.setValue(as);
      expect(held.value).toEqual({ seats: kept });
      expect(box.element.value).toBe(as);
    }
    // What the record comes to hold otherwise, as when a save answers, is shown as the reader writes it.
    held.value = { seats: "1250.5" };
    await w.vm.$nextTick();
    expect(box.element.value).toBe("1250,5");
    // Text is what was typed, whatever it looks like.
    await w.get('[data-field="po_number"] input').setValue("3,5");
    expect(held.value).toEqual({ seats: "1250.5", po_number: "3,5" });
    w.unmount();
  });

  it("sends each change up, with what the others hold", async () => {
    const w = inputs([manager, renews, poRequired, poNumber, services], {
      account_manager: "Priya Nair",
      services: ["Whitening"],
    });
    await control<HTMLSelectElement>(w, "po_required").setValue("yes");
    expect(emitted(w).at(-1)).toEqual({ account_manager: "Priya Nair", services: ["Whitening"], po_required: "yes" });
    await control<HTMLSelectElement>(w, "account_manager").setValue("");
    expect(emitted(w).at(-1)).toEqual({ account_manager: "", services: ["Whitening"] });
    await control(w, "contract_renews").setValue("2027-04-11");
    expect(emitted(w).at(-1)).toMatchObject({ contract_renews: "2027-04-11" });
    await control(w, "po_number").setValue("PO-1182");
    expect(emitted(w).at(-1)).toMatchObject({ po_number: "PO-1182" });
    const checks = w.findAll<HTMLInputElement>('[data-field="services"] input[type="checkbox"]');
    expect(checks.map((c) => c.element.checked)).toEqual([false, true]);
    await checks[0]!.setValue(true);
    expect(emitted(w).at(-1)).toMatchObject({ services: ["Whitening", "Cleaning"] });
    await checks[1]!.setValue(false);
    expect(emitted(w).at(-1)).toMatchObject({ services: [] });
    w.unmount();
  });

  it("names several of a list's choices for its group, each ticked by its own label", () => {
    const w = inputs([services], {});
    const group = w.get('[data-field="services"] [role="group"]');
    expect(w.get(`#${group.attributes("aria-labelledby")}`).text()).toContain("Services");
    expect(label(w, "services")).toBe("Services (optional)");
    expect(w.findAll('[data-field="services"] .form-check-label').map((l) => l.text())).toEqual([
      "Cleaning",
      "Whitening",
    ]);
    w.unmount();
  });

  it("keeps a choice the list no longer offers among them while the record holds it", () => {
    const w = inputs([manager, services], { account_manager: "Jo Lee", services: ["Implants", "Cleaning"] });
    expect(
      control<HTMLSelectElement>(w, "account_manager")
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["Not set", "Alex Rivera", "Sam Ortiz", "Priya Nair", "Jo Lee"]);
    expect(control<HTMLSelectElement>(w, "account_manager").element.value).toBe("Jo Lee");
    expect(w.findAll('[data-field="services"] .form-check-label').map((l) => l.text())).toEqual([
      "Cleaning",
      "Whitening",
      "Implants",
    ]);
    w.unmount();
  });

  it("marks a field required while the customer's yes says so, and never a yes or no", () => {
    const always = field({ var: "cost_centre", name: "Cost centre", kind: "text", required: true });
    const yesNo = field({ var: "signed", name: "Signed", kind: "yes_no", required: true });
    let w = inputs([poNumber, always, yesNo], {});
    expect(label(w, "po_number")).toBe("PO number (optional)");
    expect(control(w, "po_number").attributes("required")).toBeUndefined();
    expect(label(w, "cost_centre")).toBe("Cost centre *");
    expect(control(w, "cost_centre").attributes("required")).toBeDefined();
    expect(label(w, "signed")).toBe("Signed");
    w.unmount();
    w = inputs([poNumber], {}, { theirs: { po_required: "yes" } });
    expect(label(w, "po_number")).toBe("PO number *");
    w.unmount();
  });

  it("says what each is for, or under it what the server refused in it", () => {
    const help = { po_required: "When yes, an invoice cannot be sent without a PO number." };
    let w = inputs([poRequired, renews], {}, { help });
    const select = control<HTMLSelectElement>(w, "po_required");
    expect(w.get(`#${select.attributes("aria-describedby")}`).text()).toBe(help.po_required);
    expect(control(w, "contract_renews").attributes("aria-describedby")).toBeUndefined();
    w.unmount();
    const error = { field: "fields.contract_renews", message: "Contract renews takes a date, as YYYY-MM-DD." };
    w = inputs([poRequired, renews], {}, { help, error });
    expect(control(w, "contract_renews").classes()).toContain("is-invalid");
    expect(w.get('[data-field="contract_renews"] .invalid-feedback').text()).toBe(error.message);
    expect(control(w, "po_required").classes()).not.toContain("is-invalid");
    expect(w.findAll(".invalid-feedback")).toHaveLength(1);
    w.unmount();
    w = inputs([poRequired, services], {}, { help, error: { field: "fields.po_required", message: "No." } });
    expect(w.get('[data-field="po_required"] .invalid-feedback').text()).toBe("No.");
    expect(w.find('[data-field="po_required"] .form-text').exists()).toBe(false);
    w.unmount();
  });

  it("writes what each is for as the page writes it, given the field, until the server refuses it", () => {
    const Written = defineComponent({
      components: { CustomFieldInputs },
      props: { fields: { type: Array, required: true }, error: { type: Object, default: undefined } },
      template: `<div class="row g-3"><CustomFieldInputs :fields="fields" :model-value="{}" :error="error"
        ><template #help="{ field }"><a href="#">{{ field.name }}</a> is set elsewhere.</template></CustomFieldInputs
      ></div>`,
    });
    let w = mount(Written, { props: { fields: [renews, seats] } });
    const under = w.get('[data-field="seats"] .form-text');
    expect(under.text()).toBe("Seats is set elsewhere.");
    expect(under.get("a").text()).toBe("Seats");
    expect(w.get('[data-field="seats"] input').attributes("aria-describedby")).toBe(under.attributes("id"));
    w.unmount();
    const error = { field: "fields.seats", message: "Seats takes a number, such as 12 or 3.5." };
    w = mount(Written, { props: { fields: [seats], error } });
    expect(w.find('[data-field="seats"] .form-text').exists()).toBe(false);
    expect(w.get('[data-field="seats"] .invalid-feedback').text()).toBe(error.message);
    w.unmount();
  });

  it("describes every kind of field by what is under it, until the server refuses it", () => {
    const every = [poRequired, manager, services, renews];
    const help = Object.fromEntries(every.map((f) => [f.var, `What ${f.name} is for.`]));
    const described = (w: ReturnType<typeof inputs>, f: FieldShape): string | undefined => {
      const by = w.get(`[data-field="${f.var}"] [aria-describedby]`).attributes("aria-describedby");
      return w.find(`#${CSS.escape(by!)}`).text();
    };
    let w = inputs(every, {}, { help });
    expect(every.map((f) => described(w, f))).toEqual(every.map((f) => help[f.var]));
    w.unmount();
    for (const f of every) {
      w = inputs([f], {}, { help, error: { field: `fields.${f.var}`, message: "That will not do." } });
      expect(w.find("[aria-describedby]").exists(), f.name).toBe(false);
      expect(w.get(".invalid-feedback").text()).toBe("That will not do.");
      w.unmount();
    }
  });

  it("takes the column it is given", () => {
    const w = inputs([poNumber], {}, { col: "col-12" });
    expect(w.get('[data-field="po_number"]').classes()).toEqual(["col-12"]);
    w.unmount();
  });
});
