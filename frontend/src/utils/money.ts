// SPDX-License-Identifier: Apache-2.0
// Money as the pages write it. An amount travels as a whole number of its currency's minor units (cents for the
// dollar, whole yen for the yen, which has none) with the currency's ISO code, never as a fraction that could round.

// currencyPlaces is how many places a currency's minor units take after the decimal mark: none for the yen, which has
// none, and two for every other currency BillCycle bills in. It is the server's rule (utils.CurrencyPlaces), by which
// every amount was made, and not the browser's, as browsers do not agree: some write the Hungarian forint with two
// places and some with none, and the second would show 1,000 forints as 100,000, and read what is typed a hundred times
// too small.
export function currencyPlaces(currency: string): number {
  return currency === "JPY" || currency === "KRW" ? 0 : 2;
}

// inCurrency is what writes amounts of currency for the reader's language, to the places the currency has.
function inCurrency(currency: string, locale: string, more: Intl.NumberFormatOptions = {}): Intl.NumberFormat {
  const places = currencyPlaces(currency);
  return new Intl.NumberFormat(locale, {
    style: "currency",
    currency,
    minimumFractionDigits: places,
    maximumFractionDigits: places,
    ...more,
  });
}

// units is an amount in minor units as a number of its currency: 123450 cents are 1234.5 dollars.
const units = (minor: number, currency: string): number => minor / 10 ** currencyPlaces(currency);

// minusSign is an amount's parts written out, with the minus sign (U+2212) where the format put its sign for an amount
// below zero: "−$221.00", as the drawings write an amount taken off, where most languages' formats put a hyphen. It is
// for what people read; a typed amount (moneyTyped) is never below zero, and what is kept or exported is the number.
const minusSign = (parts: Intl.NumberFormatPart[]): string =>
  parts.map((p) => (p.type === "minusSign" ? "\u2212" : p.value)).join("");

// money is an amount in minor units, written in its currency for the reader's language: $1,234.50, €0.00, ¥500, and
// −$221.00 for one taken off.
export function money(minor: number, currency: string, locale: string): string {
  return minusSign(inCurrency(currency, locale).formatToParts(units(minor, currency)));
}

// moneyChange is an amount in minor units as a change to a figure, signed either way as the drawings write what a month
// gained and lost: +$950.00 for a gain, −$500.00 for a loss, and $0.00, with no sign, for no change.
export function moneyChange(minor: number, currency: string, locale: string): string {
  return minusSign(inCurrency(currency, locale, { signDisplay: "exceptZero" }).formatToParts(units(minor, currency)));
}

// moneyWhole is an amount in minor units to the whole of its currency, as a sentence rounds a large one: $19,658.
export function moneyWhole(minor: number, currency: string, locale: string): string {
  const whole = inCurrency(currency, locale, { minimumFractionDigits: 0, maximumFractionDigits: 0 });
  return minusSign(whole.formatToParts(units(minor, currency)));
}

// moneyShort is an amount in minor units written short, as a chart's axis writes it: $950, $1.3k, $20k, $1.2M. A
// thousand is a small k, as the drawings write it, where the reader's language writes a capital K. Written short, an
// amount is rounded to two figures or to the whole, whatever places its currency has.
export function moneyShort(minor: number, currency: string, locale: string): string {
  return minusSign(
    new Intl.NumberFormat(locale, { style: "currency", currency, notation: "compact" }).formatToParts(
      units(minor, currency),
    ),
  ).replace(/(\d)K/, "$1k");
}

// currencySymbol is the sign an amount in the currency is written with for the reader's language, as a price field
// shows it before the amount: $ for the dollar to an American reader, CA$ for the Canadian dollar.
export function currencySymbol(currency: string, locale: string): string {
  const parts = inCurrency(currency, locale).formatToParts(0);
  return parts.find((p) => p.type === "currency")?.value ?? currency;
}

// moneyNumber is an amount in minor units as a spreadsheet reads it from an export: its currency's places written out,
// without the currency's sign or the thousands marked, "1234.50", and a minus before one below zero, "-40.63".
export function moneyNumber(minor: number, currency: string): string {
  return units(minor, currency).toFixed(currencyPlaces(currency));
}

// moneyTyped is an amount in minor units as a price field shows it to be changed: its places written out, without the
// currency's sign or the thousands marked, "1250.00", and with the reader's decimal mark.
export function moneyTyped(minor: number, currency: string, locale: string): string {
  const places = currencyPlaces(currency);
  return new Intl.NumberFormat(locale, {
    minimumFractionDigits: places,
    maximumFractionDigits: places,
    useGrouping: false,
  }).format(units(minor, currency));
}

// parseMoney is a typed amount in minor units of the currency, or null when it is not one: no more places than the
// currency has, nothing below zero, and nothing but digits, the reader's decimal mark and thousands marks, and the
// currency's sign. It is worked out from the digits rather than as a fraction, so that 0.29 is 29 cents, not 28.999….
export function parseMoney(typed: string, currency: string, locale: string): number | null {
  const places = currencyPlaces(currency);
  const parts = new Intl.NumberFormat(locale).formatToParts(1234.5);
  const decimal = parts.find((p) => p.type === "decimal")?.value ?? ".";
  const group = parts.find((p) => p.type === "group")?.value ?? ",";
  let text = typed.replace(currencySymbol(currency, locale), "").replace(/\s/g, "");
  // A group mark that is a space in the reader's language was taken away with the spaces.
  text = text.split(group).join("");
  const [whole = "", fraction = "", ...more] = text.split(decimal);
  if (more.length > 0 || !/^\d*$/.test(whole) || !/^\d*$/.test(fraction) || whole + fraction === "") {
    return null;
  }
  if (fraction.length > places) {
    return null;
  }
  const minor = Number(whole + fraction.padEnd(places, "0"));
  return Number.isSafeInteger(minor) ? minor : null;
}
