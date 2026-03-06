// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import type { Customer, PortalUse } from "@/features/customers/api";
import { shortDay } from "@/utils/dates";

// useCustomerWords says a customer's facts as the pages write them: where they are, their address as invoices print it,
// their terms, the names of their currency, language and country, and how far their contact has come into the portal,
// in the interface's language.
export function useCustomerWords() {
  const { t, te, locale } = useI18n();

  // place is the town and state, as a list says where a customer is: "Portland, ME".
  const place = (c: Pick<Customer, "city" | "region">): string => [c.city, c.region].filter(Boolean).join(", ");

  // country is a country's name, from its code; a code the browser has no name for is said as it is.
  const country = (code: string): string => {
    if (!code) {
      return "";
    }
    try {
      return new Intl.DisplayNames([locale.value], { type: "region" }).of(code) ?? code;
    } catch {
      return code;
    }
  };

  // addressLines are the address as it prints, a line at a time: the street, its second line, the town with its state
  // and code, then the country.
  const addressLines = (
    c: Pick<Customer, "address_line1" | "address_line2" | "city" | "region" | "postcode" | "country">,
  ): string[] =>
    [c.address_line1, c.address_line2, [place(c), c.postcode].filter(Boolean).join(" "), country(c.country)].filter(
      Boolean,
    );

  // terms are a customer's terms in a word: "Due on receipt", or "Net 30".
  const terms = (days: number): string => (days === 0 ? t("customers.dueOnReceipt") : t("customers.net", { n: days }));

  // currency is a currency by its name and code, "US dollar (USD)", or its code alone when the words have no name for
  // it.
  const currency = (code: string): string =>
    te(`currencies.${code}`) ? t("customers.currencyNamed", { name: t(`currencies.${code}`, 1), code }) : code;

  // language is a language by its name in the interface's words, or its code when they have none.
  const language = (code: string): string => (te(`languages.${code}`) ? t(`languages.${code}`) : code);

  // portal is how far a customer's contact has come into the portal, as their page says it: "Last visit Dec 4",
  // "Invited Dec 1, not signed in yet" or "Never signed in".
  const portal = (p: PortalUse): string =>
    p.at ? t(`customers.portal.${p.standing}`, { day: shortDay(p.at) }) : t("customers.portal.never");

  return { place, country, addressLines, terms, currency, language, portal };
}
