// SPDX-License-Identifier: Apache-2.0
// Numbers an invoice line takes to three places: a quantity in thousandths (1.5 is 1500) and a percent in thousandths
// of a percent (12.5% is 12500). Like money (utils/money.ts), each travels as a whole number, worked out from the
// digits typed rather than as a fraction, so that nothing typed is rounded on its way to the server.

// marks are the reader's decimal mark and thousands mark: "." and "," in English.
function marks(locale: string): { decimal: string; group: string } {
  const parts = new Intl.NumberFormat(locale).formatToParts(1234.5);
  return {
    decimal: parts.find((p) => p.type === "decimal")?.value ?? ".",
    group: parts.find((p) => p.type === "group")?.value ?? ",",
  };
}

// parseThousandths is a typed number in thousandths, or null when it is not one: no more than three places after the
// reader's decimal mark, nothing below zero, and nothing but digits, that mark and thousands marks.
export function parseThousandths(typed: string, locale: string): number | null {
  const { decimal, group } = marks(locale);
  // A thousands mark that is a space in the reader's language goes with the spaces.
  const text = typed.replace(/\s/g, "").split(group).join("");
  const [whole = "", fraction = "", ...more] = text.split(decimal);
  if (more.length > 0 || !/^\d*$/.test(whole) || !/^\d*$/.test(fraction) || whole + fraction === "") {
    return null;
  }
  if (fraction.length > 3) {
    return null;
  }
  const n = Number(whole + fraction.padEnd(3, "0"));
  return Number.isSafeInteger(n) ? n : null;
}

// thousandthsTyped is a number in thousandths as a field shows it to be changed: with the places it needs and no more
// ("1", "2.5", "9.25"), the reader's decimal mark, and the thousands not marked.
export function thousandthsTyped(n: number, locale: string): string {
  return new Intl.NumberFormat(locale, { maximumFractionDigits: 3, useGrouping: false }).format(n / 1000);
}

// thousandthsShown is a number in thousandths as a document prints it, the thousands marked: "1", "2.5", "1,250".
export function thousandthsShown(n: number, locale: string): string {
  return new Intl.NumberFormat(locale, { maximumFractionDigits: 3 }).format(n / 1000);
}
