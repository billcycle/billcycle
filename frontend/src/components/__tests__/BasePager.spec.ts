// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import BasePager, { type PagerWhat } from "@/components/BasePager.vue";

// The pager at offset, of total rows of what, a page holding limit.
const pager = (props: { total: number; offset: number; limit?: number; what?: PagerWhat }) =>
  mount(BasePager, { props: { limit: 50, what: "customers", ...props } });
// The places in the row of pages, as they read: a number, or the gap where pages are left out.
const places = (w: ReturnType<typeof pager>) => w.findAll(".pagination li .page-link").map((x) => x.text());

describe("the foot of a list", () => {
  it("says how many of the list's rows are shown, of how many and of what, agreeing with how many in all", () => {
    const cases = [
      { name: "one in all", total: 1, offset: 0, what: "customers" as const, want: "1 of 1 customer" },
      { name: "a list that fits", total: 12, offset: 0, what: "quotes" as const, want: "12 of 12 quotes" },
      { name: "the first page", total: 120, offset: 0, what: "invoices" as const, want: "50 of 120 invoices" },
      { name: "the last page", total: 120, offset: 100, what: "payments" as const, want: "20 of 120 payments" },
      {
        name: "thousands",
        total: 1234,
        offset: 0,
        what: "entries" as const,
        want: "50 of 1,234 entries",
      },
      { name: "of credit notes", total: 2, offset: 0, what: "creditNotes" as const, want: "2 of 2 credit notes" },
      { name: "of tries", total: 1, offset: 0, what: "declined" as const, want: "1 of 1 declined try" },
    ];
    for (const c of cases) {
      const w = pager(c);
      expect(w.get("span").text(), c.name).toBe(c.want);
    }
  });

  it("has the line alone under a list that fits one page, and nothing under an empty one", () => {
    const fits = pager({ total: 50, offset: 0 });
    expect(fits.get("span").text()).toBe("50 of 50 customers");
    expect(fits.find("nav").exists()).toBe(false);
    expect(pager({ total: 0, offset: 0 }).html()).not.toContain("of");
  });

  it("offers every page by number up to seven, and beyond that the first, the last and those around the one shown", () => {
    const cases = [
      { name: "two pages", total: 51, page: 1, want: ["", "1", "2", ""] },
      { name: "seven pages", total: 350, page: 4, want: ["", "1", "2", "3", "4", "5", "6", "7", ""] },
      { name: "near the start", total: 1000, page: 3, want: ["", "1", "2", "3", "4", "5", "…", "20", ""] },
      { name: "the fourth", total: 1000, page: 4, want: ["", "1", "2", "3", "4", "5", "…", "20", ""] },
      { name: "in the middle", total: 1000, page: 9, want: ["", "1", "…", "8", "9", "10", "…", "20", ""] },
      { name: "the fifth", total: 1000, page: 5, want: ["", "1", "…", "4", "5", "6", "…", "20", ""] },
      { name: "near the end", total: 1000, page: 17, want: ["", "1", "…", "16", "17", "18", "19", "20", ""] },
      { name: "the last", total: 1000, page: 20, want: ["", "1", "…", "16", "17", "18", "19", "20", ""] },
    ];
    for (const c of cases) {
      const w = pager({ total: c.total, offset: (c.page - 1) * 50 });
      expect(places(w), c.name).toEqual(c.want);
      expect(w.get('[aria-current="page"]').text(), c.name).toBe(String(c.page));
      expect(w.findAll("[aria-current]"), c.name).toHaveLength(1);
    }
  });

  it("moves to a page chosen by its number, or to the one before or after, and no further than either end", async () => {
    const w = pager({ total: 120, offset: 0 });
    const previous = () => w.get<HTMLButtonElement>('button[aria-label="Previous page"]');
    const next = () => w.get<HTMLButtonElement>('button[aria-label="Next page"]');
    expect([previous().element.disabled, next().element.disabled]).toEqual([true, false]);
    expect(w.get("nav").attributes("aria-label")).toBe("Pages");

    await w
      .findAll("button")
      .find((b) => b.text() === "3")!
      .trigger("click");
    expect(w.emitted("update:offset")!.at(-1)).toEqual([100]);
    await w.setProps({ offset: 100 });
    expect([previous().element.disabled, next().element.disabled]).toEqual([false, true]);

    await previous().trigger("click");
    expect(w.emitted("update:offset")!.at(-1)).toEqual([50]);
    await w.setProps({ offset: 50 });
    await next().trigger("click");
    expect(w.emitted("update:offset")!.at(-1)).toEqual([100]);
  });
});
