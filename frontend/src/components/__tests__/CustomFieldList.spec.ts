// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import CustomFieldList from "@/components/CustomFieldList.vue";

beforeEach(() => vi.useFakeTimers({ now: new Date(2026, 11, 8, 12), toFake: ["Date"] }));
afterEach(() => vi.useRealTimers());

const fields = [
  { var: "account_manager", name: "Account manager", kind: "one_of" as const },
  { var: "contract_renews", name: "Contract renews", kind: "date" as const },
  { var: "po_required", name: "PO required", kind: "yes_no" as const },
  { var: "services", name: "Services", kind: "several_of" as const },
];

const rows = (w: ReturnType<typeof mount>) => w.findAll("dt").map((dt, i) => [dt.text(), w.findAll("dd")[i]!.text()]);

describe("the custom field list", () => {
  it("says what a record holds in each, in their order, as drawn on a customer's Details", () => {
    const w = mount(CustomFieldList, {
      props: {
        fields,
        values: { account_manager: "Priya Nair", contract_renews: "2027-04-11", services: ["Cleaning", "Whitening"] },
      },
    });
    expect(w.get("dl").classes()).toContain("bc-dl");
    expect(rows(w)).toEqual([
      ["Account manager", "Priya Nair"],
      ["Contract renews", "Apr 11, 2027"],
      ["PO required", "No"],
      ["Services", "Cleaning, Whitening"],
    ]);
    expect(w.findAll("dd .text-body-secondary")).toHaveLength(0);
  });

  it("says Not set, quietly, for a field that holds nothing, and yes for a yes", () => {
    const w = mount(CustomFieldList, { props: { fields, values: { po_required: "yes", services: [] } } });
    expect(rows(w)).toEqual([
      ["Account manager", "Not set"],
      ["Contract renews", "Not set"],
      ["PO required", "Yes"],
      ["Services", "Not set"],
    ]);
    expect(w.findAll("dd .text-body-secondary").map((s) => s.text())).toEqual(["Not set", "Not set", "Not set"]);
  });
});
