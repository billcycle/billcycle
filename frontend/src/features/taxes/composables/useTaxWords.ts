// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import { usStates } from "@/content/places";
import type { Applied, Tax } from "@/features/taxes/api";
import { businessToday, calendarDay } from "@/utils/dates";

// useTaxWords says sales tax as the pages write it: a state by its name, a rate as a percentage in the interface's
// language ("6.5%"), each rate a customer pays by its name and rate ("Vermont sales tax 6%", "Burlington local tax 1%"),
// when they pay none, why ("None in New Hampshire"), and what is on file of an exempt customer's certificate.
export function useTaxWords() {
  const { t, te, locale } = useI18n();

  // state is a US state, district or territory by its name, or by its code when the words have none for it.
  const state = (code: string): string => (te(`usStates.${code}`) ? t(`usStates.${code}`) : code);

  // country is a country's name, from its code; a code the browser has no name for is said as it is.
  const country = (code: string): string => {
    try {
      return new Intl.DisplayNames([locale.value], { type: "region" }).of(code) ?? code;
    } catch {
      return code;
    }
  };

  // regionCode is a US state as an address may have it typed ("vermont", "Vt.", "VT") by its postal code, as the server
  // keeps it; anywhere else's region as it is typed.
  function regionCode(countryCode: string, typed: string): string {
    const r = typed.trim();
    if (countryCode !== "US") {
      return r;
    }
    const lower = r.replace(/\.$/, "").toLowerCase();
    return usStates.find((code) => code.toLowerCase() === lower || state(code).toLowerCase() === lower) ?? r;
  }

  // place is where an address is, as tax counts it: a US state by its name, anywhere else by its country's.
  const place = (countryCode: string, region: string): string =>
    countryCode === "US" ? state(region) : country(countryCode);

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

  // name is what a rate is called on documents: "Vermont sales tax", "Burlington local tax", or the one-rate way's own
  // name for it.
  const name = (a: Applied): string => {
    switch (a.kind) {
      case "state":
        return t("taxes.names.state", { state: state(a.region) });
      case "local":
        return t("taxes.names.local", { town: a.town });
      default:
        return a.name;
    }
  };

  // applied is a rate by its name and percentage: "Vermont sales tax 6%".
  const applied = (a: Applied): string => t("taxes.applied", { name: name(a), rate: percent(a.rate) });

  // words are what a customer pays, each rate joined by a plus, or why they pay none. where is the customer's address,
  // which a "none" that names their place needs.
  function words(tax: Tax, where: { country: string; region: string }): string {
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

  return { state, country, regionCode, place, few, percent, name, applied, words, certificate };
}
