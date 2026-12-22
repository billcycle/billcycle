// SPDX-License-Identifier: Apache-2.0
// Custom fields as every page that has them says them: a field's type and where it shows, as Settings › Custom fields
// lists them, and what a record holds in one, as a form takes it and a card shows it. It is here, below the features,
// so that the inputs and the list the admin forms and the portal's Company details share (components/
// CustomFieldInputs.vue, components/CustomFieldList.vue) say a field as Settings does. A field itself, as the API
// answers it, is written beside its call (features/custom-fields/api.ts); what is here takes the parts of it it needs.

import { i18n, t } from "@/i18n";
import { dayAndYear } from "@/utils/dates";
import { inRow, sentences } from "@/utils/lists";
import { plainTyped, readPlain, typedPlain } from "@/utils/numbers";

// The records a field can be on, in the order the list groups them and the window offers them; and the types, in the
// window's order (services/customfields.Records and Kinds).
export const RECORDS = ["customer", "invoice", "quote", "payment", "project"] as const;
export type FieldOn = (typeof RECORDS)[number];
export const KINDS = ["text", "number", "date", "yes_no", "one_of", "several_of"] as const;
export type FieldKind = (typeof KINDS)[number];

// FieldShape is what a form needs of a field to ask for it: its variable, which its value travels by, its name and
// type, the choices of a list, and whether it is required, always or while the customer's yes-or-no field with the
// variable required_when is yes.
export interface FieldShape {
  var: string;
  name: string;
  kind: FieldKind;
  choices: string[];
  required: boolean;
  required_when: string;
}

// FieldValue is what a record holds in a field as the API sends it both ways: text, or for several of a list the list of
// its choices. A field holding nothing is left out of a record's values; a form sends "" or [] to empty one.
export type FieldValue = string | string[];
export type FieldValues = Record<string, FieldValue>;

// SentField is one of the business's own fields as a page is given it with what a record held in it (sheet.Field): as a
// sent document kept it, or as a payment holds it. Its name and type, what it held, and where a customer is shown it,
// on the PDF and in the portal; one shown in neither is staff's alone.
export interface SentField {
  name: string;
  kind: FieldKind;
  value: FieldValue;
  on_pdf: boolean;
  in_portal: boolean;
}

// varName is the second half of a field's variable, made from its name as the window shows it while it is typed, as the
// server makes it (services/customfields.VarName): lower-cased, each run of anything but a letter or a digit from a to
// z one underscore, none at either end, and 64 characters at most.
export function varName(name: string): string {
  const v = name
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "_")
    .replace(/^_+|_+$/g, "");
  return v.length > 64 ? v.slice(0, 64).replace(/_+$/, "") : v;
}

// listed says whether a type offers choices: one of a list, and several of a list.
export const listed = (kind: string): boolean => kind === "one_of" || kind === "several_of";

// kindWords is a field's type as the list says it under its name: "Yes or no", "Date", and a list with its choices,
// "One of: Alex Rivera, Sam Ortiz, Priya Nair".
export function kindWords(f: { kind: string; choices: string[] }): string {
  const choices = inRow(f.choices);
  switch (f.kind) {
    case "one_of":
      return t("customFields.oneOf", { choices });
    case "several_of":
      return t("customFields.severalOf", { choices });
    default:
      return t(`customFields.kinds.${f.kind}`);
  }
}

// showsWords is where a field shows beyond admin, as the list's Shows column says it: "Staff only", "PDF and portal",
// "PDF, portal and emails".
export function showsWords(f: { on_pdf: boolean; in_portal: boolean; in_emails: boolean }): string {
  const places = [
    ...(f.on_pdf ? [t("customFields.places.pdf")] : []),
    ...(f.in_portal ? [t("customFields.places.portal")] : []),
    ...(f.in_emails ? [t("customFields.places.emails")] : []),
  ];
  let said: string;
  switch (places.length) {
    case 0:
      return t("customFields.staffOnly");
    case 1:
      said = places[0]!;
      break;
    case 2:
      said = t("customFields.two", { a: places[0], b: places[1] });
      break;
    default:
      said = t("customFields.three", { a: places[0], b: places[1], c: places[2] });
  }
  return said.charAt(0).toUpperCase() + said.slice(1);
}

// numberKept is a number typed in a field as the server keeps one, in digits with a point and a minus before one below
// zero: "-3.5" for the −3,5 a German types. What is no number is sent as it was typed, for the server to refuse.
export function numberKept(typed: string, locale: string): string {
  const [, minus, rest] = /^ ?([-\u2212]?)(.*)$/.exec(typedPlain(typed))!;
  const plain = readPlain(rest!, 8, locale);
  return plain === null ? typed : `${minus && "-"}${plain}`;
}

// shownValue is what a record holds in a field as a page shows it: yes or no in words, no until it is yes; a date as the
// pages write one with its year, "Apr 11, 2027"; a number as it was typed, every digit of it, with the reader's decimal
// mark; several choices joined by commas; and a field that holds nothing, "Not set". It is said in the page's language,
// or in a document's.
export function shownValue(
  f: { kind: string },
  value: FieldValue | undefined,
  locale = i18n.global.locale.value,
): string {
  if (f.kind === "yes_no") {
    return t(value === "yes" ? "customFields.yes" : "customFields.no", {}, { locale });
  }
  if (value === undefined || value === "" || (Array.isArray(value) && value.length === 0)) {
    return t("customFields.notSet", {}, { locale });
  }
  if (Array.isArray(value)) {
    return inRow(value, locale);
  }
  if (f.kind === "number") {
    return plainTyped(value, locale);
  }
  return f.kind === "date" && /^\d{4}-\d{2}-\d{2}$/.test(value) ? dayAndYear(value, locale) : value;
}

// needsWords is what a customer's yes-or-no field f makes required while it is yes, as their form says under it: a
// sentence for each field, of all, required by it, "When yes, an invoice cannot be sent without a PO number.", and ""
// when none is.
export function needsWords(
  f: { var: string },
  all: { on: FieldOn; name: string; required: boolean; required_when: string }[],
): string {
  const article = (name: string): string => (/^[aeiou]/i.test(name) ? t("customFields.an") : t("customFields.a"));
  return sentences(
    all
      .filter((d) => d.required && d.required_when === f.var)
      .map((d) => t(`customFields.needs.${d.on}`, { a: article(d.name), name: d.name })),
  );
}

// heldAlike says whether a and b are the same value of a field of kind, as the server keeps a value: text with its runs
// of spaces made one and trimmed, no and nothing alike for yes or no, and several choices whatever order they were
// ticked in. A form counts what it has not saved by it.
export function heldAlike(kind: string, a: FieldValue | undefined, b: FieldValue | undefined): boolean {
  const text = (v: FieldValue | undefined): string => (typeof v === "string" ? v.trim().replace(/\s+/g, " ") : "");
  if (kind === "several_of") {
    const set = (v: FieldValue | undefined): string => (Array.isArray(v) ? [...v].sort().join("\n") : "");
    return set(a) === set(b);
  }
  if (kind === "yes_no") {
    return (text(a) === "yes") === (text(b) === "yes");
  }
  return text(a) === text(b);
}

// requiredFor says whether a form must have f filled in for a record whose customer holds theirs: f is required always,
// or while the customer's yes-or-no field it names holds yes. A yes-or-no field is always answered, so never wants one.
export function requiredFor(f: FieldShape, theirs: FieldValues): boolean {
  if (!f.required || f.kind === "yes_no") {
    return false;
  }
  return f.required_when === "" || theirs[f.required_when] === "yes";
}
