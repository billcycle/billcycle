// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import type { Speech } from "@/composables/useDocumentLanguage";
import { caProvinces, usStates } from "@/content/places";
import type { Applied, RegionTax, Tax } from "@/features/taxes/api";
import { businessToday, calendarDay } from "@/utils/dates";
import { plainTyped, readPercent } from "@/utils/numbers";

// useTaxWords says tax as the pages write it: a state, a province or a country by its name, a rate as a percentage in
// the interface's language ("6.5%"), each rate a customer pays by its name and rate ("Vermont sales tax 6%",
// "Burlington local tax 1%", "VAT 20%"), or that they account for it themselves ("VAT reverse charge"), when they pay
// none, why ("None in New Hampshire"), and what is on file of an exempt customer's certificate.
export function useTaxWords({ t, te, locale }: Speech = useI18n()) {
  // state is a US state, district or territory by its name, or by its code when the words have none for it.
  const state = (code: string): string => (te(`usStates.${code}`) ? t(`usStates.${code}`) : code);

  // province is a Canadian province or territory likewise.
  const province = (code: string): string => (te(`caProvinces.${code}`) ? t(`caProvinces.${code}`) : code);

  // country is a country's name, from its code; a code the browser has no name for is said as it is.
  const country = (code: string): string => {
    try {
      return new Intl.DisplayNames([locale.value], { type: "region" }).of(code) ?? code;
    } catch {
      return code;
    }
  };

  // regionCode is a US state or a Canadian province as an address may have it typed ("vermont", "Vt.", "Québec") by its
  // postal code, as the server keeps it; anywhere else's region as it is typed.
  function regionCode(countryCode: string, typed: string): string {
    const r = typed.trim();
    const [codes, name]: [readonly string[], (code: string) => string] =
      countryCode === "US" ? [usStates, state] : countryCode === "CA" ? [caProvinces, province] : [[], String];
    const plain = (s: string): string => s.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();
    const given = plain(r.replace(/\.$/, ""));
    return codes.find((code) => plain(code) === given || plain(name(code)) === given) ?? r;
  }

  // place is where an address is, as tax counts it: a US state or a Canadian province by its name, anywhere else by its
  // country's.
  function place(countryCode: string, region: string): string {
    if (countryCode === "US") {
      return state(region);
    }
    return countryCode === "CA" && te(`caProvinces.${region}`) ? province(region) : country(countryCode);
  }

  // listed is a listed place by its name, as a sentence says it: "Vermont", "Quebec", "Canary Islands", "Norway".
  function listed(countryCode: string, region: string): string {
    if (!region) {
      return country(countryCode);
    }
    return countryCode === "US" ? state(region) : countryCode === "CA" ? province(region) : region;
  }

  // taxOf is a tax of a listed place by where it is charged: "Vermont sales tax", "Quebec QST", "Norway VAT".
  const taxOf = (countryCode: string, region: string, tax: string): string =>
    tax
      ? t("taxes.names.place", { place: listed(countryCode, region), tax })
      : t("taxes.names.state", { state: listed(countryCode, region) });

  // charged are a listed place's taxes at their rates: "6%" for a state, "GST 5% and QST 9.975%" anywhere else.
  const charged = (taxes: Pick<RegionTax, "name" | "rate">[]): string =>
    few(taxes.map((x) => (x.name ? t("taxes.applied", { name: x.name, rate: percent(x.rate) }) : percent(x.rate))));

  // untaxed is whether a listed place charges nothing of its own today.
  const untaxed = (r: { taxes: Pick<RegionTax, "rate">[] }): boolean => r.taxes.every((x) => Number(x.rate) === 0);

  // label is what tax is called where no tax is named: "Sales tax", or outside the United States, "Tax".
  const label = (countryCode: string): string =>
    countryCode && countryCode !== "US" ? t("taxes.tax") : t("taxes.salesTax");

  // few names up to six places or towns, and how many more past that: "Burlington, Stowe, Woodstock, Middlebury,
  // Rutland, and 3 more". Six is as many as the drawing names in a line.
  function few(names: string[]): string {
    const shown = names.length > 6 ? [...names.slice(0, 5), t("taxes.more", names.length - 5)] : names;
    return new Intl.ListFormat(locale.value, { type: "conjunction" }).format(shown);
  }

  // percent is a rate as the API writes it ("6.5"), as a percentage: "6.5%". The rate is read as a number only to be
  // written, rounded to the three decimals it can have, which a fraction's last digit cannot move.
  const percent = (rate: string): string =>
    new Intl.NumberFormat(locale.value, { style: "percent", maximumFractionDigits: 3 }).format(Number(rate) / 100);

  // rateTyped is a rate as a field shows it to be changed, every digit as it is and the reader's decimal mark: "6,5" in
  // German. rateRead is one typed as the API takes it, in either way of writing it and with the % a person may add, or
  // as it was typed where it is none, for the server to refuse.
  const rateTyped = (rate: string): string => plainTyped(rate, locale.value);
  const rateRead = (typed: string): string => readPercent(typed) ?? typed.trim();

  // name is what a rate is called on documents: "Vermont sales tax", "Burlington local tax", or another country's tax
  // or a rate of the one-rate way by its own name.
  const name = (a: Applied): string => {
    switch (a.kind) {
      case "state":
        return t("taxes.names.state", { state: state(a.region) });
      case "local":
        return t("taxes.names.local", { town: a.town });
      case "reverse":
        return t("taxes.names.reverse", { tax: a.name });
      default:
        return a.name;
    }
  };

  // inPlace is a rate as a list of several places' names it: another country's tax with the place its code names, "Quebec
  // QST" for the QST of CA-QC.
  function inPlace(a: Pick<Applied, "kind" | "region" | "name">): string {
    const [, countryCode = "", region = ""] = /^([A-Z]{2})(?:-(.*))?$/.exec(a.region) ?? [];
    return a.kind === "place" || a.kind === "reverse" ? taxOf(countryCode, region, a.name) : a.name;
  }

  // applied is a rate by its name and percentage, "Vermont sales tax 6%"; a tax the customer accounts for has no rate to
  // say: "VAT reverse charge".
  const applied = (a: Applied): string =>
    a.kind === "reverse" ? name(a) : t("taxes.applied", { name: name(a), rate: percent(a.rate) });

  // reversed are the taxes given that the customer accounts for themselves, by their names: "VAT", or "" for none.
  const reversed = (taxes: Pick<Applied, "kind" | "name">[]): string =>
    few(taxes.filter((x) => x.kind === "reverse").map((x) => x.name));

  // words are what a customer pays, each rate joined by a plus, or why they pay none. where is the customer's address,
  // which a "none" that names their place needs.
  function words(tax: Pick<Tax, "rates" | "none">, where: { country: string; region: string }): string {
    if (tax.rates.length > 0) {
      return tax.rates.map(applied).join(" + ");
    }
    if (tax.none === "not_registered" || tax.none === "no_tax") {
      return t(`taxes.none.${tax.none}`, { place: place(where.country, where.region) });
    }
    return tax.none ? t(`taxes.none.${tax.none}`) : "";
  }

  // certificate is what is on file of an exemption certificate: its number and the last day it holds, that it has
  // expired, or that there is none. It holds through that day where the business is: today is the business's, as the
  // server said it where the page has that, or as its time zone makes it.
  function certificate(number: string, expires: string, today = businessToday()): string {
    if (!number) {
      return t("taxes.noCertificate");
    }
    if (!expires) {
      return t("taxes.certificate", { number });
    }
    const date = calendarDay(expires, today);
    return expires < today
      ? t("taxes.certificateExpired", { number, date })
      : t("taxes.certificateUntil", { number, date });
  }

  return {
    state,
    province,
    country,
    regionCode,
    place,
    listed,
    taxOf,
    charged,
    untaxed,
    label,
    few,
    percent,
    rateTyped,
    rateRead,
    name,
    inPlace,
    applied,
    reversed,
    words,
    certificate,
  };
}
