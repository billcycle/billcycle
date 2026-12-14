// SPDX-License-Identifier: Apache-2.0
// The lines of a draft as the editor holds them, a row each: what was typed, as it was typed, until it is sent. Each
// row is read into the whole numbers the API takes when it is sent (Line), and the editor asks the server what the
// rows come to as they are typed (workOut), sending only the rows complete enough to be worked out.

import type { Line, LineKind } from "@/features/invoices/api";
import type { Product } from "@/features/products/api";
import { moneyTyped, parseMoney } from "@/utils/money";
import { parsePercent, parseThousandths, thousandthsTyped } from "@/utils/thousandths";

// Row is a line as typed. key tells the rows apart while they are moved, and never changes. A discount takes off a
// percent (by "percent") or an amount (by "amount"), typed in off. monthly is whether a quote's line is billed every
// month rather than once, which only a quote asks; an invoice's lines are billed once.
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
  monthly: boolean;
  // The ID of the subscription's line the row was opened from, sent back with it; none for any other row.
  id?: number;
  // The reference a line billing a project's work carries, sent back with it, and the minutes of time it bills, which
  // its chip says; none for any other row.
  timeRef?: string;
  minutes?: number;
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
    monthly: false,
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
    monthly: false,
  };
}

// A unit that names a year, as a business writes it in any of the interface's languages: "year", "1 year", "Jahr", "1 an",
// "年".
const YEARLY =
  /(?<!\p{L})(years?|jahre?|años?|années?|ann[oi]|jaar|jaren|roku?|lata?|anos?)(?!\p{L})|^\d*\s*ans?$|년|年/iu;

// productRow is a line filled in from a product: its name, the description it prints under the line, one of it, its
// price, and whether it is taxed. On a quote, a recurring product is billed every month, unless it is priced by the
// year, which is billed once, as is any other kind.
export function productRow(p: Product, locale: string): Row {
  return {
    ...blankRow(locale),
    product: p.slug,
    description: p.name,
    details: p.description,
    price: moneyTyped(p.price, p.currency, locale),
    taxable: p.taxable,
    monthly: p.kind === "recurring" && !YEARLY.test(p.unit),
  };
}

// rowOf is a line of a draft as kept, in the editor, its numbers written as they would be typed in currency; a quote's
// says whether it is billed every month.
export function rowOf(l: Line & { monthly?: boolean; minutes?: number }, currency: string, locale: string): Row {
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
    monthly: !discount && (l.monthly ?? false),
    ...(l.id ? { id: l.id } : {}),
    ...(l.time_ref ? { timeRef: l.time_ref, minutes: l.minutes ?? 0 } : {}),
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
    ...(r.id ? { id: r.id } : {}),
    ...(r.timeRef ? { time_ref: r.timeRef } : {}),
  };
  if (r.kind === "discount") {
    if (r.by === "percent") {
      line.discount_percent = typedOr0(r.off, parsePercent, "discount");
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
