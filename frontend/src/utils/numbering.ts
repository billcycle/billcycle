// SPDX-License-Identifier: Apache-2.0
// Document numbers as the server writes them (services/counters, Format): a form with {year} and {number} in it, the
// number being a place in the count with zeros in front to the fewest digits. The page writes a number itself so that
// a form being typed shows what it will give before it is saved.

// padded is a place in a count with zeros in front to digits: 436 in four is "0436". A place with more digits than
// that keeps them all.
export function padded(seq: number, digits: number): string {
  return String(seq).padStart(digits, "0");
}

// formatNumber writes the number at place seq in year as form says: INV-{year}-{number} in four digits gives
// INV-2026-0436.
export function formatNumber(form: string, digits: number, year: number, seq: number): string {
  return writeYear(form, year).replaceAll("{number}", padded(seq, digits));
}

// around is what a number says either side of its place, with the year written in: "INV-2026-" and "" for
// INV-{year}-{number}, for a field that takes the place alone. A form without {number} is all before it.
export function around(form: string, year: number): { before: string; after: string } {
  const at = form.indexOf("{number}");
  if (at < 0) {
    return { before: writeYear(form, year), after: "" };
  }
  return { before: writeYear(form.slice(0, at), year), after: writeYear(form.slice(at + "{number}".length), year) };
}

const writeYear = (text: string, year: number): string => text.replaceAll("{year}", String(year));
