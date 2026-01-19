// SPDX-License-Identifier: Apache-2.0
// Money as the pages write it. An amount travels as a whole number of its currency's minor units (cents for the
// dollar, whole yen for the yen, which has none) with the currency's ISO code, never as a fraction that could round.

// money is an amount in minor units, written in its currency for the reader's language: $1,234.50, €0.00, ¥500.
export function money(minor: number, currency: string, locale: string): string {
  const format = new Intl.NumberFormat(locale, { style: "currency", currency });
  const digits = format.resolvedOptions().maximumFractionDigits ?? 2;
  return format.format(minor / 10 ** digits);
}
