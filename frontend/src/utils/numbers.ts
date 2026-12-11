// SPDX-License-Identifier: Apache-2.0
// Numbers as people type them. English writes 1,234.50 where German writes 1.234,50, French 1 234,50 and Switzerland
// 1'234.50, and nobody always types as the page writes: a German may have an English keyboard, and somebody reading in
// English may write as they do at home. A point taken for the mark that parts thousands makes 25,000 of 250.00, so a
// typed number is read by what stands round its marks, and by the reader's own way only where it can be read two ways.
//
// It is read from its digits, and never worked out as a fraction, so that nothing typed is rounded on its way to the
// server.

// A whole number as typed: its digits alone, or parted in threes by one mark, the same throughout. Nobody parts a
// number that starts with a nought, so 0,500 is a half.
const WHOLE = /^(?:\d*|[1-9]\d{0,2}(?:([.,' ])\d{3})(?:\1\d{3})*)$/;

// typedPlain is text with the wide characters a keyboard for Chinese, Japanese or Korean types (１２．５, ￥) as every
// other types them, that keyboard's full stop and comma as a point and a comma, and every space and every apostrophe
// the same.
export const typedPlain = (typed: string): string =>
  typed
    .replace(/[\uff01-\uffee]/g, (c) => c.normalize("NFKC"))
    .replace(/\u3002/g, ".")
    .replace(/\u3001/g, ",")
    .replace(/\s+/g, " ")
    .replace(/[\u2018\u2019\u02bc]/g, "'");

// parting is which of the point and the comma each language parts thousands with, once it has been asked: "," in
// English, "." in German, and neither in French, which leaves a space. Austria parts an amount of money with another
// mark than any other number, and whoever types there may use either.
const parting = new Map<string, string>();
function partsWith(locale: string): string {
  let marks = parting.get(locale);
  if (marks === undefined) {
    // The number asked with is a large one, as Spanish, Italian and Polish do not part four digits.
    marks = [{}, { style: "currency", currency: "EUR" } as const]
      .flatMap((as) => new Intl.NumberFormat(locale, as).formatToParts(12_345_678))
      .filter((p) => p.type === "group" && (p.value === "." || p.value === ","))
      .map((p) => p.value)
      .join("");
    parting.set(locale, marks);
  }
  return marks;
}

// decimalAt is where text has its decimal mark, or its length when it has none. Where it has both a point and a comma,
// the last of them is it. The same one more than once can only part thousands. One alone parts them where it is one of
// parts, the marks the reader's language does so with, and three digits follow, as 1.234 is a thousand and more in
// German, and anywhere else is the decimal mark.
function decimalAt(text: string, parts: string): number {
  const marks = text.match(/[.,]/g) ?? [];
  const last = marks.at(-1);
  if (last === undefined || (marks.length > 1 && marks.every((m) => m === last))) {
    return text.length;
  }
  const thousands = /^[1-9]\d{0,2}[.,]\d{3}$/.test(text) && parts.includes(last);
  return thousands ? text.length : text.lastIndexOf(last);
}

// Digits are a typed number's, before its decimal mark and after it.
type Digits = [whole: string, fraction: string];

// digitsOf is a typed number's digits, or null when it is not one: with more than places after the mark, below zero, or
// with anything in it but digits, the mark, and what parts it in threes, which a space of any width and an apostrophe
// do in every language.
function digitsOf(typed: string, places: number, parts: string): Digits | null {
  // A space at an end or beside a mark parts nothing.
  const text = typedPlain(typed).replace(/(?<!\d) | (?!\d)/g, "");
  const at = decimalAt(text, parts);
  const [whole, fraction] = [text.slice(0, at), text.slice(at + 1)];
  if (!WHOLE.test(whole) || !/^\d*$/.test(fraction) || fraction.length > places || whole + fraction === "") {
    return null;
  }
  return [whole.replace(/\D/g, ""), fraction];
}

// percentOf is a typed percentage's digits, with its sign or without. A percentage is never in the thousands, so a mark
// that stands alone in one is its decimal mark in every language: Quebec's 9.975 is itself in German too.
const percentOf = (typed: string, places: number): Digits | null =>
  digitsOf(typedPlain(typed).replace(/% ?$/, ""), places, "");

// counted is a typed number in units of its last place, or null for one beyond counting.
function counted(digits: Digits | null, places: number): number | null {
  const n = digits ? Number(digits[0] + digits[1].padEnd(places, "0")) : Number.NaN;
  return Number.isSafeInteger(n) ? n : null;
}

// plain is a typed number as the API writes one, in digits with a point: "6.5".
const plain = (digits: Digits | null): string | null => digits && `${digits[0] || "0"}${digits[1] && `.${digits[1]}`}`;

// readUnits is a typed number counted in units of its last place, as money is in cents and a quantity in thousandths:
// "2.5" to three places is 2500, and a count of days, to none, is itself. It is null for what is not one, has more than
// places, or is beyond counting. percentUnits is a typed percentage likewise.
export const readUnits = (typed: string, places: number, locale: string): number | null =>
  counted(digitsOf(typed, places, partsWith(locale)), places);
export const percentUnits = (typed: string, places: number): number | null => counted(percentOf(typed, places), places);

// readPlain is a typed number as the API writes one: "6.5" for the 6,5 a German types. It is null for what is not one,
// or has more than places after its decimal mark. readPercent is a typed percentage likewise, whatever places it has,
// for the server to say what is wrong with one that has too many.
export const readPlain = (typed: string, places: number, locale: string): string | null =>
  plain(digitsOf(typed, places, partsWith(locale)));
export const readPercent = (typed: string): string | null => plain(percentOf(typed, Number.POSITIVE_INFINITY));

// readNumber is a typed number whatever places it has, as hours are typed, or null for what is not one.
export function readNumber(typed: string, locale: string): number | null {
  const n = readPlain(typed, Number.POSITIVE_INFINITY, locale);
  return n === null ? null : Number(n);
}

// readWhole is a whole number typed in one of a row of boxes that are kept as one setting, "3,7,14": its digits, or for
// what is not one what was typed, for the server to refuse, with no comma in it that would make two of it.
export function readWhole(typed: string, locale: string): string {
  return String(readUnits(typed, 0, locale) ?? typed.trim().replaceAll(",", "."));
}

// decimalMark is the reader's decimal mark: "." in English, and "," in German.
export function decimalMark(locale: string): string {
  return new Intl.NumberFormat(locale).formatToParts(1.5).find((p) => p.type === "decimal")?.value ?? ".";
}

// numberTyped is a number as a field shows it to be changed: with the places it needs, up to places, the reader's
// decimal mark, and the thousands not parted: "2,9".
export function numberTyped(n: number, places: number, locale: string): string {
  return new Intl.NumberFormat(locale, { maximumFractionDigits: places, useGrouping: false }).format(n);
}

// plainTyped is a number the API wrote ("6.5") as a field shows it to be changed, every digit as it is and the reader's
// decimal mark: "6,5". Anything else is shown as it is.
export function plainTyped(said: string, locale: string): string {
  return /^-?\d+\.\d+$/.test(said) ? said.replace(".", decimalMark(locale)) : said;
}
