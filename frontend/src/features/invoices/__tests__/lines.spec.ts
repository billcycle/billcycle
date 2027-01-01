// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import { asked, blankRow, discountRow, productRow, readRow, rowOf, type Row } from "@/features/invoices/lines";

import { draft, product } from "./invoices";

const EN = "en-US";
const row = (more: Partial<Row>): Row => ({ ...blankRow(EN), ...more });

describe("a draft's lines as the editor holds them", () => {
  it("start a new line with a quantity of one and nothing else, each line told apart by a key of its own", () => {
    const [a, b] = [blankRow(EN), blankRow(EN)];
    expect(a).toMatchObject({ kind: "item", product: "", description: "", quantity: "1", price: "", taxable: false });
    expect(a.key).not.toBe(b.key);
  });

  it("start a discount by its name, its amount still to be typed, as a percent", () => {
    expect(discountRow("Discount")).toMatchObject({
      kind: "discount",
      description: "Discount",
      by: "percent",
      off: "",
    });
  });

  it("fill a line in from a product: its name, its description under it, its price and whether it is taxed", () => {
    expect(productRow(product(), EN)).toMatchObject({
      kind: "item",
      product: "desktop-workstation",
      description: "Desktop workstation",
      details: "Tower, 32 GB",
      quantity: "1",
      price: "620.00",
      taxable: true,
      monthly: false,
    });
  });

  it("bill a quote's line from a product every month when it recurs by the month, and once when by the year", () => {
    expect(productRow(product({ kind: "recurring", unit: "month" }), EN).monthly).toBe(true);
    expect(productRow(product({ kind: "recurring", unit: "" }), EN).monthly).toBe(true);
    expect(productRow(product({ kind: "recurring", unit: "year" }), EN).monthly).toBe(false);
    expect(productRow(product({ kind: "recurring", unit: "2 Years" }), EN).monthly).toBe(false);
    expect(productRow(product({ kind: "service", unit: "month" }), EN).monthly).toBe(false);
    for (const unit of ["Jahr", "2 Jahre", "año", "1 an", "année", "anno", "jaar", "rok", "ano", "1년", "年"]) {
      expect(productRow(product({ kind: "recurring", unit }), EN).monthly, unit).toBe(false);
    }
    for (const unit of ["Monat", "mes", "mois", "licence", "canon", "월", "月"]) {
      expect(productRow(product({ kind: "recurring", unit }), EN).monthly, unit).toBe(true);
    }
  });

  it("put a kept line back as it would be typed: an item, a percent off, and an amount off", () => {
    const [item, percent] = [rowOf(draft.lines[0]!, "USD", EN), rowOf(draft.lines[2]!, "USD", EN)];
    expect(item).toMatchObject({ kind: "item", product: "web-care", quantity: "1", price: "500.00", off: "" });
    expect(percent).toMatchObject({ kind: "discount", quantity: "", price: "", by: "percent", off: "10" });
    const amount = rowOf({ ...draft.lines[2]!, discount_percent: 0, discount_amount: 2550 }, "USD", EN);
    expect(amount).toMatchObject({ by: "amount", off: "25.50" });
    expect(rowOf({ ...draft.lines[1]!, quantity: 2500, unit_price: 99 }, "JPY", EN)).toMatchObject({
      quantity: "2.5",
      price: "99",
    });
  });

  it("keep the reference of a line billing a project's work, and send it back, with the minutes it bills", () => {
    const ref = "a".repeat(32);
    const timed = rowOf({ ...draft.lines[0]!, time_ref: ref, minutes: 75 }, "USD", EN);
    expect(timed).toMatchObject({ timeRef: ref, minutes: 75 });
    expect(readRow(timed, "USD", EN).line.time_ref).toBe(ref);
    // A milestone's line bills no time.
    expect(rowOf({ ...draft.lines[0]!, time_ref: "milestone-3" }, "USD", EN)).toMatchObject({ minutes: 0 });
    const plain = rowOf(draft.lines[0]!, "USD", EN);
    expect(plain.timeRef).toBeUndefined();
    expect(readRow(plain, "USD", EN).line).not.toHaveProperty("time_ref");
  });

  it("put a quote's kept line back billed as it was, a discount always once", () => {
    expect(rowOf(draft.lines[0]!, "USD", EN).monthly).toBe(false);
    expect(rowOf({ ...draft.lines[0]!, monthly: true }, "USD", EN).monthly).toBe(true);
    expect(rowOf({ ...draft.lines[2]!, monthly: true }, "USD", EN).monthly).toBe(false);
  });
});

describe("reading a line to send it", () => {
  it("reads an item typed in full, ready to be worked out", () => {
    const read = readRow(row({ description: "Cabling", quantity: "2.5", price: "1,200.50", taxable: true }), "USD", EN);
    expect(read).toEqual({
      line: {
        kind: "item",
        product: "",
        description: "Cabling",
        details: "",
        quantity: 2500,
        unit_price: 120_050,
        taxable: true,
        discount_percent: 0,
        discount_amount: 0,
      },
      blank: false,
      ready: true,
      unread: [],
    });
  });

  it("takes a line with nothing typed on it as blank, which the server leaves out, and not ready", () => {
    expect(readRow(blankRow(EN), "USD", EN)).toMatchObject({ blank: true, ready: false, unread: [] });
    expect(readRow(row({ price: "$0.00" }), "USD", EN)).toMatchObject({ blank: true, ready: false });
    expect(readRow(row({ quantity: "" }), "USD", EN).line.quantity).toBe(0);
  });

  it("takes anything typed as a line, ready once it says what it is for and how many", () => {
    expect(readRow(row({ details: "On site" }), "USD", EN)).toMatchObject({ blank: false, ready: false });
    expect(readRow(row({ product: "web-care" }), "USD", EN)).toMatchObject({ blank: false, ready: false });
    expect(readRow(row({ price: "40" }), "USD", EN)).toMatchObject({ blank: false, ready: false });
    expect(readRow(row({ description: "Call", quantity: "0" }), "USD", EN)).toMatchObject({ ready: false });
    // A price left empty is nothing, which a line may be: a free item.
    expect(readRow(row({ description: "Call" }), "USD", EN)).toMatchObject({ ready: true, unread: [] });
  });

  it("sends what cannot be read as nothing, and names it", () => {
    const read = readRow(row({ description: "Call", quantity: "two", price: "40.123" }), "USD", EN);
    expect(read.line).toMatchObject({ quantity: 0, unit_price: 0 });
    expect(read.unread).toEqual(["quantity", "unit_price"]);
    expect(read.ready).toBe(false);
    // A price that cannot be read is something typed, so the line is not blank.
    expect(readRow(row({ price: "lots" }), "USD", EN)).toMatchObject({ blank: false, unread: ["unit_price"] });
  });

  it("reads each number as the reader's language writes it, and a percent the same in all of them", () => {
    const typed = row({ description: "Cabling", quantity: "2,5", price: "1.200,50" });
    expect(readRow(typed, "EUR", "de").line).toMatchObject({ quantity: 2500, unit_price: 120_050 });
    const kept = rowOf({ ...draft.lines[2]!, discount_percent: 9975 }, "EUR", "de");
    expect(kept.off).toBe("9,975");
    expect(readRow(kept, "EUR", "de").line.discount_percent).toBe(9975);
    expect(readRow({ ...kept, off: "9.975" }, "EUR", "de").line.discount_percent).toBe(9975);
  });

  it("reads a discount as a percent or an amount, ready once it takes something off, and never blank", () => {
    const percent = readRow({ ...discountRow("Loyalty"), off: "12.5" }, "USD", EN);
    expect(percent.line).toMatchObject({ kind: "discount", description: "Loyalty", discount_percent: 12_500 });
    expect(percent).toMatchObject({ blank: false, ready: true, unread: [] });
    const amount = readRow({ ...discountRow("Loyalty"), by: "amount", off: "25" }, "USD", EN);
    expect(amount.line).toMatchObject({ discount_percent: 0, discount_amount: 2500, quantity: 0, unit_price: 0 });
    expect(readRow(discountRow("Loyalty"), "USD", EN)).toMatchObject({ blank: false, ready: false, unread: [] });
    expect(readRow({ ...discountRow(""), off: "a lot" }, "USD", EN)).toMatchObject({
      ready: false,
      unread: ["discount"],
    });
    expect(readRow({ ...discountRow(""), by: "amount", off: "1.234" }, "USD", EN).unread).toEqual(["discount"]);
  });

  it("asks the server about the lines ready to be worked out, in their order, and says which rows they are", () => {
    const rows = [
      row({ description: "Cabling", price: "100" }),
      blankRow(EN),
      { ...discountRow("Discount"), off: "10" },
      row({ description: "Survey", quantity: "x" }),
      row({ description: "Plan", price: "50" }),
    ];
    const out = asked(rows, "USD", EN);
    expect(out.rows).toEqual([0, 2, 4]);
    expect(out.lines.map((l) => l.description)).toEqual(["Cabling", "Discount", "Plan"]);
  });
});
