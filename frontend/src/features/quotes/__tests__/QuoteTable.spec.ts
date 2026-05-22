// SPDX-License-Identifier: Apache-2.0
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { Listed } from "@/features/quotes/api";
import QuoteTable from "@/features/quotes/components/QuoteTable.vue";

import { harbor, hilltop, maple, northwind } from "./quotes";

// The days are said as this year's, which leaves the year out, on the day the list's today is.
beforeEach(() => vi.setSystemTime(new Date(2026, 11, 8, 12, 0)));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  vi.useRealTimers();
});

function open(quotes: Listed[], withCustomer = true, today = "2026-12-08"): void {
  wrapper = mount(QuoteTable, { props: { quotes, empty: "Nothing here matches.", withCustomer, today } });
}
const head = () => wrapper!.findAll("thead th").map((th) => [th.text(), th.classes().join(" ")]);
const row = (i: number) => wrapper!.findAll("tbody tr")[i]!;
const cell = (i: number, j: number) => row(i).findAll("td")[j]!;

describe("QuoteTable", () => {
  it("has the drawing's columns, folding all but the quote, its one-time total and its status away on a phone", () => {
    open([northwind]);
    expect(head()).toEqual([
      ["Quote", ""],
      ["Customer", "d-none d-md-table-cell"],
      ["Sent", "d-none d-md-table-cell"],
      ["Valid until", "d-none d-lg-table-cell"],
      ["One-time", "bc-money"],
      ["Monthly", "bc-money d-none d-lg-table-cell"],
      ["Status", ""],
    ]);
    expect(wrapper!.get("table").classes()).toContain("bc-admin-tight");
  });

  it("shows a draft with no day sent, its title, or on a phone its customer, and the muted badge", () => {
    open([northwind]);
    expect(cell(0, 0).get(".fw-semibold").text()).toBe("QUO-2026-0093");
    expect(cell(0, 0).get(".d-md-inline").text()).toBe("Online store, wholesale portal");
    expect(cell(0, 0).get(".d-md-none").text()).toBe("Northwind Cycles");
    expect(cell(0, 1).text()).toBe("NCNorthwind Cycles");
    expect(cell(0, 2).get(".text-body-secondary").text()).toBe("—");
    expect(cell(0, 3).text()).toBe("Jan 4, 2027");
    expect(cell(0, 4).text()).toBe("$4,050.00");
    expect(cell(0, 5).text()).toBe("$150.00");
    expect(cell(0, 6).get(".bc-badge").text()).toBe("Draft");
    expect(cell(0, 6).get(".bc-badge").attributes("data-status")).toBeUndefined();
  });

  it("says how soon a quote waiting runs out: in days, amber, in its last three weeks", () => {
    open([harbor, { ...harbor, number: "QUO-2026-0089", valid_until: "2026-12-29" }]);
    expect(cell(0, 2).text()).toBe("Nov 30");
    expect(cell(0, 3).get(".bc-cell-sub").text()).toBe("in 3 weeks");
    expect(cell(0, 3).get(".bc-cell-sub").classes()).not.toContain("text-warning-emphasis");
    expect(cell(1, 3).get(".bc-cell-sub").text()).toBe("in 21 days");
    expect(cell(1, 3).get(".bc-cell-sub").classes()).toContain("text-warning-emphasis");
    expect(cell(0, 6).get(".bc-badge").attributes("data-status")).toBe("pending");
    // Without the business's today, nothing is said of it.
    wrapper!.unmount();
    open([harbor], true, "");
    expect(cell(0, 3).find(".bc-cell-sub").exists()).toBe(false);
  });

  it("badges quotes answered or run out, and dashes a monthly amount of nothing", () => {
    open([maple, hilltop, { ...harbor, status: "expired", valid_until: "2026-12-01" }]);
    expect(cell(0, 6).get(".bc-badge").attributes("data-status")).toBe("approved");
    expect(cell(1, 6).get(".bc-badge").attributes("data-status")).toBe("declined");
    expect(cell(1, 5).get(".text-body-secondary").text()).toBe("—");
    expect(cell(2, 6).get(".bc-badge").text()).toBe("Expired");
    expect(cell(2, 6).get(".bc-badge").attributes("data-status")).toBeUndefined();
    expect(cell(2, 3).find(".bc-cell-sub").exists()).toBe(false);
  });

  it("lists a customer's own without their name, folding its days and monthly amount away below a tablet", () => {
    open([harbor], false);
    expect(head()).toEqual([
      ["Quote", ""],
      ["Sent", "d-none d-md-table-cell"],
      ["Valid until", "d-none d-md-table-cell"],
      ["One-time", "bc-money"],
      ["Monthly", "bc-money d-none d-md-table-cell"],
      ["Status", ""],
    ]);
    expect(cell(0, 0).get(".bc-cell-sub").text()).toBe("Second office: network, phones and website");
    expect(cell(0, 2).text()).toBe("Dec 30");
  });

  it("says when there is nothing to list, across every column", () => {
    open([]);
    expect(cell(0, 0).text()).toBe("Nothing here matches.");
    expect(cell(0, 0).attributes("colspan")).toBe("7");
    wrapper!.unmount();
    open([], false);
    expect(cell(0, 0).attributes("colspan")).toBe("6");
  });
});
