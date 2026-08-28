// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import type { Found } from "@/features/data/api";
import FoundTable from "@/features/data/components/FoundTable.vue";

import { found } from "./imports";

function table(rows: Found[] = found, left: string[] = [], disabled = false) {
  const w = mount(FoundTable, {
    props: { found: rows, left, disabled, "onUpdate:left": (now: string[]) => w.setProps({ left: now }) },
  });
  return w;
}
// waiting are the kinds whose boxes wait for a kind left out, each with its line.
const waiting = (w: ReturnType<typeof table>): string[][] =>
  w
    .findAll("tbody tr")
    .filter((tr) => (tr.get("input").element as HTMLInputElement).disabled)
    .map((tr) => [tr.attributes("data-kind")!, tr.get("td:nth-child(2) .small").text()]);
const ticked = (w: ReturnType<typeof table>): string[] =>
  w
    .findAll("tbody tr")
    .filter((tr) => (tr.get("input").element as HTMLInputElement).checked)
    .map((tr) => tr.attributes("data-kind")!);

describe("what was found", () => {
  it("lists each kind, how many, what it becomes and how it comes across", () => {
    const w = table();
    expect(w.findAll("thead th").map((th) => th.text())).toEqual(["Bring", "In the file", "Found", "Becomes", "How"]);
    expect(w.findAll("tbody tr").map((tr) => tr.findAll("td").map((td) => td.text()))).toEqual([
      ["", "Customers", "8", "Customers", "With their people, notes, terms and tax exemptions"],
      ["", "Invoices", "18", "Invoices", "Numbers kept, INV-2025-0418 to INV-2026-0015"],
      ["", "Payments", "12", "Payments", "With what each paid, and account credit"],
      ["", "Products", "6", "Products", "SKU, name, price, unit and tax"],
      ["", "Tax rates", "3", "Taxes", "Kept on the invoices, quotes and credit notes that used them"],
    ]);
    expect(w.findAll("input").map((i) => i.attributes("aria-label"))).toEqual([
      "Bring customers",
      "Bring invoices",
      "Bring payments",
      "Bring products",
      "Bring tax rates",
    ]);
    expect(ticked(w)).toEqual(["customers", "invoices", "payments", "products", "tax_rates"]);
  });

  it("words every kind an import file holds", () => {
    const w = table([
      { kind: "quotes", count: 5, needs: ["customers", "tax_rates"], first: "", last: "", linked: 0, logins: 0 },
    ]);
    expect(w.findAll("tbody td").map((td) => td.text())).toEqual([
      "",
      "Quotes",
      "5",
      "Quotes",
      "With their answers, and what an approval started",
    ]);
    expect(w.get("input").attributes("aria-label")).toBe("Bring quotes");
    const notes = table([
      {
        kind: "credit_notes",
        count: 3,
        needs: ["customers", "tax_rates", "invoices"],
        first: "",
        last: "",
        linked: 0,
        logins: 0,
      },
    ]);
    expect(notes.findAll("tbody td").map((td) => td.text())).toEqual([
      "",
      "Credit notes",
      "3",
      "Credit notes",
      "With their taxes, and where they were applied",
    ]);
    expect(notes.get("input").attributes("aria-label")).toBe("Bring credit notes");
    const refunds = table([
      { kind: "refunds", count: 2, needs: ["invoices", "payments"], first: "", last: "", linked: 0, logins: 0 },
    ]);
    expect(refunds.findAll("tbody td").map((td) => td.text())).toEqual([
      "",
      "Refunds",
      "2",
      "Refunds",
      "Against the payments they gave back",
    ]);
    expect(refunds.get("input").attributes("aria-label")).toBe("Bring refunds");
    const subscriptions = table([
      { kind: "subscriptions", count: 9, needs: ["customers"], first: "", last: "", linked: 0, logins: 0 },
    ]);
    expect(subscriptions.findAll("tbody td").map((td) => td.text())).toEqual([
      "",
      "Subscriptions",
      "9",
      "Subscriptions",
      "Each on its own schedule, from its next run",
    ]);
    expect(subscriptions.get("input").attributes("aria-label")).toBe("Bring subscriptions");
    const fields = table([{ kind: "custom_fields", count: 8, needs: [], first: "", last: "", linked: 0, logins: 0 }]);
    expect(fields.findAll("tbody td").map((td) => td.text())).toEqual([
      "",
      "Custom fields",
      "8",
      "Custom fields",
      "With their values",
    ]);
    expect(fields.get("input").attributes("aria-label")).toBe("Bring custom fields");
  });

  it("says the invoices' numbers as there are", () => {
    const one = table([
      { kind: "invoices", count: 1, needs: [], first: "INV-2026-0001", last: "INV-2026-0001", linked: 0, logins: 0 },
    ]);
    expect(one.get("tbody tr td:last-child").text()).toBe("Number kept, INV-2026-0001");
    const drafts = table([{ kind: "invoices", count: 2, needs: [], first: "", last: "", linked: 0, logins: 0 }]);
    expect(drafts.get("tbody tr td:last-child").text()).toBe("Drafts, which have no number yet");
    const later = table([{ kind: "later", count: 1_234, needs: [], first: "", last: "", linked: 0, logins: 0 }]);
    expect(later.findAll("tbody td").map((td) => td.text())).toEqual(["", "later", "1,234", "later", ""]);
    expect(later.get("input").attributes("aria-label")).toBe("Bring later");
  });

  it("leaves out what needs a kind left out, whose boxes wait for it with a line saying why", async () => {
    const w = table();
    await w.get("tr[data-kind=customers] input").setValue(false);
    expect(w.emitted("update:left")!.at(-1)).toEqual([["customers", "invoices", "payments"]]);
    expect(ticked(w)).toEqual(["products", "tax_rates"]);
    expect(waiting(w)).toEqual([
      ["invoices", "Invoices need their customers."],
      ["payments", "Payments need their customers and invoices."],
    ]);
    // Each box that waits is described by its line.
    for (const tr of w.findAll("tbody tr").filter((row) => row.find("td:nth-child(2) .small").exists())) {
      expect(w.get(`[id="${tr.get("input").attributes("aria-describedby")}"]`).text()).toBe(
        tr.get("td:nth-child(2) .small").text(),
      );
    }

    // Brought back, the customers free the invoices, which the payments still wait for; neither comes back by itself.
    await w.get("tr[data-kind=customers] input").setValue(true);
    expect(ticked(w)).toEqual(["customers", "products", "tax_rates"]);
    expect(waiting(w)).toEqual([["payments", "Payments need their invoices."]]);
    expect(w.get("tr[data-kind=invoices] input").attributes("aria-describedby")).toBeUndefined();
    await w.get("tr[data-kind=invoices] input").setValue(true);
    await w.get("tr[data-kind=payments] input").setValue(true);
    expect(ticked(w)).toEqual(["customers", "invoices", "payments", "products", "tax_rates"]);
    expect(waiting(w)).toEqual([]);

    await w.get("tr[data-kind=tax_rates] input").setValue(false);
    expect(ticked(w)).toEqual(["customers", "products"]);
    expect(waiting(w)).toEqual([
      ["invoices", "Invoices need their tax rates."],
      ["payments", "Payments need their invoices."],
    ]);
  });

  it("is not changed while a run is asked for", () => {
    const w = table(found, [], true);
    expect(w.findAll("input").every((i) => (i.element as HTMLInputElement).disabled)).toBe(true);
  });
});
