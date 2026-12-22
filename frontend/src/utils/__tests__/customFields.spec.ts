// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { readIn } from "@/__tests__/language";
import {
  heldAlike,
  kindWords,
  needsWords,
  numberKept,
  requiredFor,
  showsWords,
  shownValue,
  varName,
  type FieldOn,
  type FieldShape,
} from "@/utils/customFields";

describe("varName", () => {
  // The server's own cases (services/customfields.TestVarName): the window shows what the server will make.
  it.each([
    ["PO required", "po_required"],
    ["Preferred contact", "preferred_contact"],
    ["PO number", "po_number"],
    ["Wanted by", "wanted_by"],
    ["Deposit slip", "deposit_slip"],
    ["  Cost -- centre (UK)! ", "cost_centre_uk"],
    ["2nd contact", "2nd_contact"],
    ["Größe", "gr_e"],
    ["???", ""],
    ["ab ".repeat(30), "ab_".repeat(21) + "a"],
    ["a".repeat(63) + " b", "a".repeat(63)],
  ])("makes %j %j", (name, want) => {
    expect(varName(name)).toBe(want);
  });
});

describe("the list's words", () => {
  it("says a type, with a list's choices", () => {
    expect(kindWords({ kind: "yes_no", choices: [] })).toBe("Yes or no");
    expect(kindWords({ kind: "date", choices: [] })).toBe("Date");
    expect(kindWords({ kind: "one_of", choices: ["Alex Rivera", "Sam Ortiz", "Priya Nair"] })).toBe(
      "One of: Alex Rivera, Sam Ortiz, Priya Nair",
    );
    expect(kindWords({ kind: "several_of", choices: ["Email", "Phone"] })).toBe("Several of: Email, Phone");
  });

  it.each([
    [false, false, false, "Staff only"],
    [true, false, false, "PDF"],
    [false, true, false, "Portal"],
    [false, false, true, "Emails"],
    [true, true, false, "PDF and portal"],
    [false, true, true, "Portal and emails"],
    [true, true, true, "PDF, portal and emails"],
  ])("says where it shows: pdf %s, portal %s, emails %s", (on_pdf, in_portal, in_emails, want) => {
    expect(showsWords({ on_pdf, in_portal, in_emails })).toBe(want);
  });
});

describe("shownValue", () => {
  beforeEach(() => vi.useFakeTimers({ now: new Date(2026, 11, 8, 12), toFake: ["Date"] }));
  afterEach(() => vi.useRealTimers());

  it.each([
    ["yes_no", "yes", "Yes"],
    ["yes_no", undefined, "No"],
    ["one_of", undefined, "Not set"],
    ["one_of", "Priya Nair", "Priya Nair"],
    ["text", "", "Not set"],
    ["several_of", [], "Not set"],
    ["several_of", ["Email", "Text message"], "Email, Text message"],
    ["date", "2027-04-11", "Apr 11, 2027"],
    ["date", "soon", "soon"],
    ["number", "12.5", "12.5"],
  ])("shows %s %j as %j", (kind, value, want) => {
    expect(shownValue({ kind }, value as string | string[] | undefined)).toBe(want);
  });

  it("shows a number with the reader's decimal mark, and every digit of it", () => {
    readIn("de");
    expect(["12.5", "-3", "1250.00", "12.5 kg"].map((v) => shownValue({ kind: "number" }, v))).toEqual([
      "12,5",
      "-3",
      "1250,00",
      "12.5 kg",
    ]);
    expect(shownValue({ kind: "text" }, "12.5")).toBe("12.5");
  });
});

describe("a number typed in a field", () => {
  it.each([
    ["en", "12", "12"],
    ["en", " 12.5 ", "12.5"],
    ["en", "1,250.5", "1250.5"],
    ["de", "12,5", "12.5"],
    ["de", "12.5", "12.5"],
    ["de", "1.250,5", "1250.5"],
    ["fr", "-3,5", "-3.5"],
    ["fr", "\u2212 3,5", "-3.5"],
    ["ja", "－３．５", "-3.5"],
    ["en", "", ""],
    ["en", "a dozen", "a dozen"],
    ["en", "--3", "--3"],
    ["en", "1.123456789", "1.123456789"],
  ])("in %s as %j is kept as %j", (locale, typed, kept) => {
    expect(numberKept(typed, locale)).toBe(kept);
  });
});

describe("heldAlike", () => {
  it.each([
    ["text", " PO 4471 ", "PO  4471", true],
    ["text", "PO-4471", "PO-4472", false],
    ["text", undefined, "", true],
    ["yes_no", "", "no", true],
    ["yes_no", "yes", "no", false],
    ["several_of", ["Bangor", "Portland"], ["Portland", "Bangor"], true],
    ["several_of", ["Bangor"], ["Portland", "Bangor"], false],
    ["several_of", undefined, [], true],
  ])("a %s holding %j is held alike with %j: %s", (kind, a, b, same) => {
    expect(heldAlike(kind, a as string | string[] | undefined, b as string | string[] | undefined)).toBe(same);
  });
});

describe("requiredFor", () => {
  const field = (more: Partial<FieldShape>): FieldShape => ({
    var: "po_number",
    name: "PO number",
    kind: "text",
    choices: [],
    required: true,
    required_when: "",
    ...more,
  });

  it("wants a field required always, one required while the customer's field is yes, and never a yes or no", () => {
    expect(requiredFor(field({ required: false }), {})).toBe(false);
    expect(requiredFor(field({}), {})).toBe(true);
    expect(requiredFor(field({ required_when: "po_required" }), {})).toBe(false);
    expect(requiredFor(field({ required_when: "po_required" }), { po_required: "yes" })).toBe(true);
    expect(requiredFor(field({ kind: "yes_no" }), {})).toBe(false);
  });
});

describe("needsWords", () => {
  const needing = (on: FieldOn, name: string, more = {}) => ({
    on,
    name,
    required: true,
    required_when: "po_required",
    ...more,
  });

  it("says what a yes makes required, a sentence each, as drawn under PO required", () => {
    expect(needsWords({ var: "po_required" }, [needing("invoice", "PO number")])).toBe(
      "When yes, an invoice cannot be sent without a PO number.",
    );
    expect(
      needsWords({ var: "po_required" }, [
        needing("customer", "Approver"),
        needing("quote", "PO number"),
        needing("payment", "Deposit slip"),
        needing("project", "Purchase order"),
      ]),
    ).toBe(
      "When yes, the customer cannot be saved without an Approver. When yes, a quote cannot be sent without a PO " +
        "number. When yes, a payment cannot be recorded without a Deposit slip. When yes, a project cannot be saved " +
        "without a Purchase order.",
    );
  });

  it("says nothing for a field nothing is required by", () => {
    expect(
      needsWords({ var: "po_required" }, [
        needing("invoice", "PO number", { required: false }),
        needing("invoice", "Cost centre", { required_when: "" }),
        needing("invoice", "Batch", { required_when: "approved" }),
      ]),
    ).toBe("");
  });
});
