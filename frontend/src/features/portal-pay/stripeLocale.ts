// SPDX-License-Identifier: Apache-2.0

// The countries that speak the Spanish of Latin America, which Stripe has beside Spain's.
const LATIN_AMERICA = /^es-(AR|BO|CL|CO|CR|CU|DO|EC|GT|HN|MX|NI|PA|PE|PR|PY|SV|US|UY|VE)$/;

// stripeLocale is the page's locale by the name Stripe has for it, as Stripe has a language with a few of its countries
// and not every one a page can be in: "es-419" for Spanish in Mexico, "zh" for Chinese in China, "de" for German in
// Austria, and Canada's French and Brazil's Portuguese by their own.
export function stripeLocale(locale: string): string {
  if (locale === "fr-CA" || locale === "pt-BR") {
    return locale;
  }
  return LATIN_AMERICA.test(locale) ? "es-419" : locale.split("-")[0]!;
}
