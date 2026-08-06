// SPDX-License-Identifier: Apache-2.0
// Custom fields for the tests of Settings › Custom fields and the forms that have them, as the API sends them: the
// drawing's six, the invoice's PO number required while the customer's PO required is yes.

import { DOMWrapper, flushPromises } from "@vue/test-utils";

import type { CustomField } from "@/features/custom-fields/api";

const field = (more: Partial<CustomField> & Pick<CustomField, "id" | "on" | "kind" | "name" | "var">): CustomField => ({
  choices: [],
  on_pdf: false,
  in_portal: false,
  in_emails: false,
  customer_edits: false,
  required: false,
  required_when: "",
  added_by: "Sam Ortiz",
  added_at: "2026-11-19T15:00:00Z",
  values: 0,
  ...more,
});

export const poRequired = field({ id: 1, on: "customer", kind: "yes_no", name: "PO required", var: "po_required" });
export const accountManager = field({
  id: 2,
  on: "customer",
  kind: "one_of",
  name: "Account manager",
  var: "account_manager",
  choices: ["Alex Rivera", "Sam Ortiz", "Priya Nair"],
  added_by: "Alex Rivera",
  added_at: "2026-11-02T14:00:00Z",
  values: 3,
});
export const contractRenews = field({
  id: 3,
  on: "customer",
  kind: "date",
  name: "Contract renews",
  var: "contract_renews",
  added_by: "Alex Rivera",
  added_at: "2026-11-02T14:00:00Z",
});
export const poNumber = field({
  id: 4,
  on: "invoice",
  kind: "text",
  name: "PO number",
  var: "po_number",
  on_pdf: true,
  in_portal: true,
  in_emails: true,
  required: true,
  required_when: "po_required",
  values: 1,
});
export const wantedBy = field({
  id: 5,
  on: "quote",
  kind: "date",
  name: "Wanted by",
  var: "wanted_by",
  on_pdf: true,
  in_portal: true,
  added_by: "Alex Rivera",
  added_at: "2026-11-02T14:00:00Z",
});
export const depositSlip = field({ id: 6, on: "payment", kind: "text", name: "Deposit slip", var: "deposit_slip" });
// A field on projects, which the drawing has none of: staff's alone, as every one on projects is.
export const costCentre = field({ id: 7, on: "project", kind: "text", name: "Cost centre", var: "cost_centre" });

export const drawn = (): CustomField[] => [poRequired, accountManager, contractRenews, poNumber, wantedBy, depositSlip];

// once is when a window next says it has opened (shown.bs.modal) or closed (hidden.bs.modal). Ask for it before what
// opens or closes the window.
export async function once(el: Element, event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}

// win is the window open over the page.
export const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);

// control is the window's control a label names.
export function control<T extends Element = HTMLInputElement>(label: string): DOMWrapper<T> {
  const found = win()
    .findAll("label")
    .find((l) => l.text() === label);
  if (!found) {
    throw new Error(`no control ${label}`);
  }
  return win().find<T>(`#${CSS.escape(found.attributes("for")!)}`);
}

// button is a button of the window by what a screen reader calls it.
export function button(label: string) {
  const found = win()
    .findAll("button")
    .find((b) => (b.attributes("aria-label") ?? b.text()) === label);
  if (!found) {
    throw new Error(`no button ${label}`);
  }
  return found;
}

// footer is what the window's buttons say, in order.
export const footer = () =>
  win()
    .findAll(".modal-footer button")
    .map((b) => b.text());

// submit sends the window's form, and waits for it to close when it should.
export async function submit(closes = true): Promise<void> {
  const hidden = closes ? once(win().element, "hidden.bs.modal") : null;
  await win().get("form").trigger("submit");
  await flushPromises();
  await hidden;
}
