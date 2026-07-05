// SPDX-License-Identifier: Apache-2.0
// The calls Settings › Custom fields makes, and every form that has the fields makes to know what to ask, with what they
// answer (api/v1/admin/customfields). What a record holds in its fields travels in the record's own body.

import { call } from "@/api/http";
import type { FieldKind, FieldOn } from "@/utils/customFields";

// CustomField is a field (fieldResponse): the record it is on, its type, its variable ({{on.var}} in a template), the
// choices of a list, where it shows beyond admin, whether the customer may change it in the portal, and whether it is
// required, always or while the customer's yes-or-no field with the variable required_when is yes. values is how many
// records hold something in it, which removing it takes away.
export interface CustomField {
  id: number;
  on: FieldOn;
  kind: FieldKind;
  name: string;
  var: string;
  choices: string[];
  on_pdf: boolean;
  in_portal: boolean;
  in_emails: boolean;
  customer_edits: boolean;
  required: boolean;
  required_when: string;
  added_by: string;
  added_at: string;
  values: number;
}

// FieldForm is the Add a field window (fieldRequest). A field changed keeps the record, the type and the variable it was
// added with, whatever is sent.
export interface FieldForm {
  on: FieldOn;
  kind: FieldKind;
  name: string;
  choices: string[];
  on_pdf: boolean;
  in_portal: boolean;
  in_emails: boolean;
  customer_edits: boolean;
  required: boolean;
  required_when: string;
}

// The list, and every change, which answers with the whole list as it left it: by record, customers first, then in the
// order each record's were added.
export async function getCustomFields(signal?: AbortSignal): Promise<CustomField[]> {
  return (await call<{ items: CustomField[] }>("GET", "/admin/custom-fields", undefined, signal)).items;
}

export async function addCustomField(form: FieldForm): Promise<CustomField[]> {
  return (await call<{ items: CustomField[] }>("POST", "/admin/custom-fields", form)).items;
}

export async function editCustomField(id: number, form: FieldForm): Promise<CustomField[]> {
  return (await call<{ items: CustomField[] }>("PUT", `/admin/custom-fields/${id}`, form)).items;
}

export async function removeCustomField(id: number): Promise<CustomField[]> {
  return (await call<{ items: CustomField[] }>("DELETE", `/admin/custom-fields/${id}`)).items;
}
