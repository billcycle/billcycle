// SPDX-License-Identifier: Apache-2.0
// Numbers an invoice line takes to three places: a quantity in thousandths (1.5 is 1500) and a percent in thousandths
// of a percent (12.5% is 12500). Like money (utils/money.ts), each travels as a whole number, worked out from the
// digits typed rather than as a fraction, so that nothing typed is rounded on its way to the server.

import { numberTyped, percentUnits, readUnits } from "@/utils/numbers";

// parseThousandths is a typed number in thousandths, or null when it is not one (utils/numbers.ts) or has more than
// three places. parsePercent is a typed percent likewise.
export function parseThousandths(typed: string, locale: string): number | null {
  return readUnits(typed, 3, locale);
}
export function parsePercent(typed: string): number | null {
  return percentUnits(typed, 3);
}

// thousandthsTyped is a number in thousandths as a field shows it to be changed: with the places it needs and no more
// ("1", "2.5", "9.25"), the reader's decimal mark, and the thousands not marked.
export function thousandthsTyped(n: number, locale: string): string {
  return numberTyped(n / 1000, 3, locale);
}

// thousandthsShown is a number in thousandths as a document prints it, the thousands marked: "1", "2.5", "1,250".
export function thousandthsShown(n: number, locale: string): string {
  return new Intl.NumberFormat(locale, { maximumFractionDigits: 3 }).format(n / 1000);
}
