// SPDX-License-Identifier: Apache-2.0
// Writes how each language BillCycle writes in puts down a number, an amount, a day and a time, in each country that
// does it a way of its own, for the server: ../utils/locale_table.go, from what this Node knows (Intl, which has it from
// the Unicode CLDR as a browser has). So a PDF or an email says an amount as the page does. Beside it go what Intl
// itself writes of some amounts and days, ../utils/testdata/locales.json, which the server's test holds the table to,
// and the countries by their names in each language, ../utils/countries. The table ends with the languages' own names in
// each of them, for reading one a spreadsheet names.
//
//   node scripts/locales.mjs
//
// Run it when a language is added to LANGUAGES below, which is every one but English: English is written by hand
// (utils/money.go, utils/days.go), as Settings › General chooses how it writes a day.

import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath, URL } from "node:url";

const LANGUAGES = ["es", "fr", "de", "pt-BR", "it", "nl", "pl", "ja", "zh-CN", "ko"];

const at = (path) => fileURLToPath(new URL(path, import.meta.url));
const countries = Object.keys(JSON.parse(readFileSync(at("../../services/documents/words/en.json"), "utf8")).countries);
const money = readFileSync(at("../../utils/money.go"), "utf8");
const currencies = [...money.matchAll(/"([A-Z]{3})":/g)].map((m) => m[1]);

const YEAR = 2026;
const day = (month, date) => new Date(Date.UTC(YEAR, month, date, 14, 5));
const utc = { timeZone: "UTC" };

// parts is a date written by options in locale, its month, day, year and weekday told apart from what stands between.
function pattern(locale, options) {
  const format = new Intl.DateTimeFormat(locale, { ...options, ...utc });
  const mark = { day: "{d}", month: "{m}", year: "{y}", weekday: "{w}" };
  return format
    .formatToParts(day(11, 9))
    .map((p) => mark[p.type] ?? p.value)
    .join("");
}

const named = (locale, options, type, dates) =>
  dates.map(
    (d) => new Intl.DateTimeFormat(locale, { ...options, ...utc }).formatToParts(d).find((p) => p.type === type).value,
  );
const months = (locale, options) =>
  named(
    locale,
    options,
    "month",
    [...Array(12).keys()].map((m) => day(m, 9)),
  );

const short = { month: "short", day: "numeric" };
const medium = { ...short, year: "numeric" };
const long = { month: "long", day: "numeric", year: "numeric" };
const weekday = { weekday: "long", month: "long", day: "numeric" };
const month = { month: "long", year: "numeric" };
const same = (what, a, b) => {
  if (JSON.stringify(a) !== JSON.stringify(b)) {
    throw new Error(`${what}: ${JSON.stringify(a)} is not ${JSON.stringify(b)}`);
  }
  return a;
};

// style is how locale writes everything the server writes.
function style(locale) {
  const number = (n, options = {}) => new Intl.NumberFormat(locale, options).formatToParts(n);
  const value = (parts, type) => parts.find((p) => p.type === type)?.value ?? "";
  const big = number(12345.5);
  // An amount's sign is kept with the space that parts it from the number; the pattern says where each goes, N being the
  // number and S the sign.
  const amount = (n, currency) => {
    const parts = number(n, { style: "currency", currency, minimumFractionDigits: 2 });
    let out = "";
    let sign = "";
    parts.forEach((p, i) => {
      const beside = (j) => parts[j]?.type === "currency";
      if (p.type === "currency") {
        sign = `${parts[i - 1]?.type === "literal" ? parts[i - 1].value : ""}${p.value}${parts[i + 1]?.type === "literal" ? parts[i + 1].value : ""}`;
        out += "S";
      } else if (p.type === "minusSign") {
        out += "-";
      } else if (p.type === "literal") {
        if (!beside(i - 1) && !beside(i + 1)) throw new Error(`${locale}: ${JSON.stringify(parts)}`);
      } else if (!out.endsWith("N")) {
        out += "N";
      }
    });
    return { out, sign };
  };
  const signs = Object.fromEntries(currencies.map((c) => [c, amount(1, c).sign]));
  for (const c of currencies) {
    same(`${locale} ${c}`, amount(1, c).out, amount(1, "USD").out);
    same(`${locale} -${c}`, amount(-1, c).out, amount(-1, "USD").out);
  }
  // An amount's marks are not always a number's: Austria writes 1.234,50 € and 1 234,5 metres.
  const sum = number(12345.5, { style: "currency", currency: "USD" });
  const percent = number(0.5, { style: "percent" })
    .map((p) => (p.type === "integer" ? "N" : p.value))
    .join("");
  const clock = new Intl.DateTimeFormat(locale, { hour: "numeric", minute: "2-digit", ...utc });
  const morning = clock.formatToParts(new Date(Date.UTC(YEAR, 0, 1, 9, 5)));
  const half = value(morning, "dayPeriod") !== "";
  // A day and a time together, as a letter says when something happened: "14 novembre 2026 à 15:04".
  const both = new Intl.DateTimeFormat(locale, { dateStyle: "long", timeStyle: "short", ...utc }).format(day(11, 9));
  const at = both
    .replace(new Intl.DateTimeFormat(locale, { ...long, ...utc }).format(day(11, 9)), "{day}")
    .replace(clock.format(day(11, 9)), "{time}");
  if (!at.includes("{day}") || !at.includes("{time}")) {
    throw new Error(`${locale}: ${both} is not a day and a time as they are written alone`);
  }
  // A length of time, in each form the language's grammar has for a count: "{n} minuta | {n} minuty | {n} minut".
  const { pluralCategories } = new Intl.PluralRules(locale).resolvedOptions();
  const counts = [1, 2, 5].filter((n) => pluralCategories.length > 1 || n === 5);
  const units = Object.fromEntries(
    ["second", "minute", "hour", "day"].map((unit) => {
      const format = new Intl.NumberFormat(locale, { style: "unit", unit, unitDisplay: "long" });
      const forms = new Map();
      for (const n of counts) {
        const form = new Intl.PluralRules(locale).select(n);
        const said = format
          .formatToParts(n)
          .map((p) => (p.type === "integer" ? "{n}" : p.value))
          .join("");
        forms.set(form, said);
      }
      return [unit, [...forms.values()].join(" | ")];
    }),
  );
  return {
    units,
    decimal: value(big, "decimal"),
    group: value(big, "group"),
    least: value(number(1234), "group") === "" ? 2 : 1,
    moneyDecimal: value(sum, "decimal"),
    moneyGroup: value(sum, "group"),
    money: amount(1, "USD").out,
    below: amount(-1, "USD").out,
    signs,
    percent,
    short: pattern(locale, short),
    medium: pattern(locale, medium),
    long: pattern(locale, long),
    weekday: pattern(locale, weekday),
    month: pattern(locale, month),
    shortMonths: same(`${locale} short`, months(locale, short), months(locale, medium)),
    longMonths: same(`${locale} long`, months(locale, long), months(locale, weekday)),
    months: months(locale, month),
    weekdays: named(
      locale,
      weekday,
      "weekday",
      [6, 7, 8, 9, 10, 11, 12].map((d) => day(11, d)),
    ),
    time: morning
      .map(
        (p) =>
          ({ hour: value(morning, "hour").length === 2 ? "{hh}" : "{h}", minute: "{mm}", dayPeriod: "{p}" })[p.type] ??
          p.value,
      )
      .join(""),
    halves: half ? [value(morning, "dayPeriod"), value(clock.formatToParts(day(0, 1)), "dayPeriod")] : [],
    at,
  };
}

// The languages, and the countries that write one of them differently from the language alone. A language that says its
// country itself, as pt-BR does, is written that one way everywhere.
const table = new Map();
for (const language of LANGUAGES) {
  const own = style(language);
  table.set(language, own);
  if (!language.includes("-")) {
    for (const country of countries) {
      const there = style(`${language}-${country}`);
      if (JSON.stringify(there) !== JSON.stringify(own)) table.set(`${language}-${country}`, there);
    }
  }
}

// languageNames are the languages BillCycle writes in by what each of them calls them all, in lower case: "français",
// "french", "französisch". One written in a country of its own goes by its bare name too, as Portuguese does.
function languageNames() {
  const all = ["en", ...LANGUAGES];
  const names = new Map();
  for (const reader of all) {
    for (const language of all) {
      const [first] = language.split("-");
      for (const tag of new Set([first, language, first === "zh" ? "zh-Hans" : first])) {
        for (const languageDisplay of ["dialect", "standard"]) {
          const said = new Intl.DisplayNames(reader, { type: "language", languageDisplay }).of(tag).toLowerCase();
          names.set(said, same(said, names.get(said) ?? language, language));
        }
      }
    }
  }
  return Object.fromEntries([...names].sort(([a], [b]) => (a < b ? -1 : 1)));
}

// The names of months and the signs are the same in most countries of a language: each list is written once.
const lists = new Map();
const list = (kind, value, print) => {
  const key = kind + JSON.stringify(value);
  if (!lists.has(key))
    lists.set(key, {
      name: `${kind}${[...lists.values()].filter((l) => l.kind === kind).length + 1}`,
      kind,
      code: print(value),
    });
  return lists.get(key).name;
};
const go = (s) =>
  JSON.stringify(s).replace(/[\u00a0\u202f\u2019]/g, (c) => `\\u${c.charCodeAt(0).toString(16).padStart(4, "0")}`);
const strings = (v) => `[]string{${v.map(go).join(", ")}}`;
// In columns, as gofmt lines a map up.
const signMap = (v) => {
  const wide = Math.max(...Object.keys(v).map((c) => c.length));
  const lines = Object.entries(v).map(([c, s]) => `\t"${c}":${" ".repeat(wide - c.length + 1)}${go(s)},`);
  return `map[string]string{\n${lines.join("\n")}\n}`;
};
const entries = [...table].map(
  ([locale, s]) => `\t"${locale}": {
\t\tdecimal: ${go(s.decimal)}, group: ${go(s.group)}, least: ${s.least},
\t\tmoneyDecimal: ${go(s.moneyDecimal)}, moneyGroup: ${go(s.moneyGroup)},
\t\tmoney: ${go(s.money)}, below: ${go(s.below)}, signs: ${list("signs", s.signs, signMap)}, percent: ${go(s.percent)},
\t\tshort: ${go(s.short)}, medium: ${go(s.medium)}, long: ${go(s.long)},
\t\tweekday: ${go(s.weekday)}, month: ${go(s.month)},
\t\tshortMonths: ${list("names", s.shortMonths, strings)}, longMonths: ${list("names", s.longMonths, strings)}, months: ${list("names", s.months, strings)}, weekdays: ${list("names", s.weekdays, strings)},
\t\ttime: ${go(s.time)}, halves: ${strings(s.halves)}, at: ${go(s.at)}, units: ${list("units", s.units, signMap)},
\t},`,
);
const header = readFileSync(at("../../utils/money.go"), "utf8").split("\npackage ")[0].trimEnd();
writeFileSync(
  at("../../utils/locale_table.go"),
  `${header}

// Code generated by frontend/scripts/locales.mjs from the Unicode CLDR, as Node has it; DO NOT EDIT.

package utils

${[...lists.values()].map((l) => `var ${l.name} = ${l.code}`).join("\n\n")}

// styles are how each language is written, and each country that writes it a way of its own.
var styles = map[Locale]*style{
${entries.join("\n")}
}

// languageNames are the languages by their names in each of them, in lower case.
var languageNames = ${signMap(languageNames())}
`,
);

// What Intl writes itself, for each of the table's and a few that are written as their language is.
const samples = {};
for (const locale of [...table.keys(), "de-US", "fr-FR", "ja-JP", "pl-DE"]) {
  const amounts = [
    [123450, "USD", 2],
    [1234550, "EUR", 2],
    [-4063, "USD", 2],
    [123400, "JPY", 0],
    [5, "GBP", 2],
    [123456789012, "CHF", 2],
    [100000, "HUF", 2],
    [-1234550, "USD", 2],
  ];
  const write = (options, date) => new Intl.DateTimeFormat(locale, { ...options, ...utc }).format(date);
  const dates = ["2026-01-02", "2026-03-15", "2026-09-30", "2026-12-09"];
  samples[locale] = {
    money: amounts.map(([minor, currency, places]) => ({
      minor,
      currency,
      // The places are BillCycle's (utils.CurrencyPlaces): not every browser gives the forint two.
      says: new Intl.NumberFormat(locale, {
        style: "currency",
        currency,
        minimumFractionDigits: places,
        maximumFractionDigits: places,
      })
        .formatToParts(minor / 10 ** places)
        .map((p) => (p.type === "minusSign" ? "\u2212" : p.value))
        .join(""),
    })),
    numbers: [1000, 2500, 1250000, 12345678, 125].map((n) => ({
      n,
      says: new Intl.NumberFormat(locale, { maximumFractionDigits: 3 }).format(n / 1000),
    })),
    percents: [6000, 9975, 20000, 500].map((n) => ({
      n,
      says: new Intl.NumberFormat(locale, { style: "percent", maximumFractionDigits: 3 }).format(n / 100000),
    })),
    days: dates.map((d) => {
      const on = new Date(`${d}T00:00:00Z`);
      return {
        day: d,
        short: write(short, on),
        medium: write(medium, on),
        long: write(long, on),
        weekday: write(weekday, on),
        month: write(month, on),
      };
    }),
    times: ["00:05", "09:07", "12:30", "23:59"].map((t) => ({
      at: t,
      says: write({ hour: "numeric", minute: "2-digit" }, new Date(`2026-12-09T${t}:00Z`)),
      // Asked for by their style, a day and a time may write nine o'clock as 09, where the pages write 9.
      with:
        Number(t.slice(0, 2)) < 10
          ? ""
          : write({ dateStyle: "long", timeStyle: "short" }, new Date(`2026-12-09T${t}:00Z`)),
    })),
  };
}
writeFileSync(at("../../utils/testdata/locales.json"), JSON.stringify(samples) + "\n");
mkdirSync(at("../../utils/countries"), { recursive: true });
for (const language of LANGUAGES) {
  const names = new Intl.DisplayNames(language, { type: "region" });
  const all = Object.fromEntries(countries.map((c) => [c, names.of(c)]));
  writeFileSync(at(`../../utils/countries/${language}.json`), JSON.stringify(all, null, 2) + "\n");
}
console.log(`${table.size} ways of writing, for ${LANGUAGES.length} languages`);
