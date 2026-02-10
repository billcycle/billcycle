// SPDX-License-Identifier: Apache-2.0
// The lines of a draft as the editor holds them, a row each: what was typed, as it was typed, until it is sent. Each
// row is read into the whole numbers the API takes when it is sent (Line), and the editor asks the server what the
// rows come to as they are typed (workOut), sending only the rows complete enough to be worked out.

import type { Line, LineKind } from "@/features/invoices/api";
import type { Product } from "@/features/products/api";
import { moneyTyped, parseMoney } from "@/utils/money";
import { parseThousandths, thousandthsTyped } from "@/utils/thousandths";

// Row is a line as typed. key tells the rows apart while they are moved, and never changes. A discount takes off a
// percent (by "percent") or an amount (by "amount"), typed in off.
export interface Row {
  key: number;
  kind: LineKind;
  product: string;
  description: string;
  details: string;
  quantity: string;
  price: string;
  taxable: boolean;
  by: "percent" | "amount";
  off: string;
}

// The parts of a line that can be typed so that they cannot be read, by the names a refusal gives them
// (lines.2.quantity).
export type Part = "quantity" | "unit_price" | "discount";

// Read is a row as it is sent, with what can be said of it before it is: that nothing was typed on it, so that the
// server leaves it out (blank); that it is complete enough to be worked out (ready); and which parts were typed so
// that they cannot be read (unread), which are sent as 0.
export interface Read {
  line: Line;
  blank: boolean;
  ready: boolean;
  unread: Part[];
}

let lastKey = 0;
const nextKey = (): number => ++lastKey;

// blankRow is a new line with nothing on it but a quantity of one, as a new invoice starts with.
export function blankRow(locale: string): Row {
  return {
    key: nextKey(),
    kind: "item",
    product: "",
    description: "",
    details: "",
    quantity: thousandthsTyped(1000, locale),
    price: "",
    taxable: false,
    by: "percent",
    off: "",
  };
}

// discountRow is a new discount, called a discount until it is called something else, its amount still to be typed.
export function discountRow(description: string): Row {
  return {
    key: nextKey(),
    kind: "discount",
    product: "",
    description,
    details: "",
    quantity: "",
    price: "",
    taxable: false,
    by: "percent",
    off: "",
  };
}

// productRow is a line filled in from a product: its name, the description it prints under the line, one of it, its
// price, and whether it is taxed.
export function productRow(p: Product, locale: string): Row {
  return {
    ...blankRow(locale),
    product: p.slug,
    description: p.name,
    details: p.description,
    price: moneyTyped(p.price, p.currency, locale),
    taxable: p.taxable,
  };
}

// rowOf is a line of a draft as kept, in the editor, its numbers written as they would be typed in currency.
export function rowOf(l: Line, currency: string, locale: string): Row {
  const discount = l.kind === "discount";
  return {
    key: nextKey(),
    kind: l.kind,
    product: l.product,
    description: l.description,
    details: l.details,
    quantity: discount ? "" : thousandthsTyped(l.quantity, locale),
    price: discount ? "" : moneyTyped(l.unit_price, currency, locale),
    taxable: l.taxable,
    by: discount && l.discount_amount > 0 ? "amount" : "percent",
    off: !discount
      ? ""
      : l.discount_amount > 0
        ? moneyTyped(l.discount_amount, currency, locale)
        : thousandthsTyped(l.discount_percent, locale),
  };
}

// readRow reads a row typed in currency. A number that cannot be read is sent as 0 and named in unread; one left empty
// is 0 too, which the server refuses where it must not be, saying why.
export function readRow(r: Row, currency: string, locale: string): Read {
  const unread: Part[] = [];
  const typedOr0 = (typed: string, read: (t: string) => number | null, part: Part): number => {
    if (typed.trim() === "") {
      return 0;
    }
    const n = read(typed);
    if (n === null) {
      unread.push(part);
      return 0;
    }
    return n;
  };
  const money = (t: string): number | null => parseMoney(t, currency, locale);
  const thousandths = (t: string): number | null => parseThousandths(t, locale);
  const line: Line = {
    kind: r.kind,
    product: r.product,
    description: r.description,
    details: r.details,
    quantity: 0,
    unit_price: 0,
    taxable: false,
    discount_percent: 0,
    discount_amount: 0,
  };
  if (r.kind === "discount") {
    if (r.by === "percent") {
      line.discount_percent = typedOr0(r.off, thousandths, "discount");
    } else {
      line.discount_amount = typedOr0(r.off, money, "discount");
    }
    const ready = unread.length === 0 && line.discount_percent + line.discount_amount > 0;
    return { line, blank: false, ready, unread };
  }
  line.quantity = typedOr0(r.quantity, thousandths, "quantity");
  line.unit_price = typedOr0(r.price, money, "unit_price");
  line.taxable = r.taxable;
  // Nothing typed is what the server leaves out: no description, details, price or product, as a new invoice's first
  // line is until something is typed on it.
  const blank =
    r.description.trim() === "" &&
    r.details.trim() === "" &&
    r.product === "" &&
    line.unit_price === 0 &&
    !unread.includes("unit_price");
  const ready = !blank && unread.length === 0 && r.description.trim() !== "" && line.quantity > 0;
  return { line, blank, ready, unread };
}

// Asked is what the editor asks the server to work out: the lines of the rows ready to be, and which row each is.
export interface Asked {
  lines: Line[];
  rows: number[];
}

// asked is the rows ready to be worked out, in their order.
export function asked(rows: Row[], currency: string, locale: string): Asked {
  const out: Asked = { lines: [], rows: [] };
  rows.forEach((r, i) => {
    const read = readRow(r, currency, locale);
    if (read.ready) {
      out.lines.push(read.line);
      out.rows.push(i);
    }
  });
  return out;
}
