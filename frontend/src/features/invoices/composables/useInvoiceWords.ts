// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import { useCustomerWords } from "@/features/customers/composables/useCustomerWords";
import type { NoTax, Tax } from "@/features/invoices/api";
import { useTaxWords } from "@/features/taxes/composables/useTaxWords";
import { writeDate } from "@/utils/dateFormats";
import { money } from "@/utils/money";
import { thousandthsShown } from "@/utils/thousandths";

// Where a customer is, as the words for why they pay no tax may name it.
export interface Place {
  country: string;
  region: string;
}

// useInvoiceWords says an invoice's facts as the pages write them: where it stands, its terms as a word and as the
// sentence it prints, each tax by its name and rate, why there is none, a day as the business writes dates on what
// it sends, and amounts in the invoice's currency.
export function useInvoiceWords() {
  const { t, te, locale } = useI18n();
  const customer = useCustomerWords();
  const tax = useTaxWords();

  // status is where an invoice stands, in a word; a status these words do not know yet is said by its name.
  const status = (s: string): string => (te(`invoices.statuses.${s}`) ? t(`invoices.statuses.${s}`) : s);

  // terms are the terms in a word: "Net 15", or "Due on receipt".
  const terms = (days: number): string => customer.terms(days);

  // termsWords are the terms as an invoice prints them unless they were changed: "Payment is due within 15 days."
  const termsWords = (days: number): string =>
    days === 0 ? t("invoices.termsNow") : t("invoices.termsWords", { n: days }, days);

  // taxName is a tax by its name and rate: "Vermont sales tax 6%".
  const taxName = (x: Tax): string => tax.applied(x);

  // taxNumbers are the business's tax numbers as a document says them under its address, a line each, as the PDF does:
  // its Tax ID, then the number it collects each tax the document charges under, by the tax's name. A number that is
  // both is said once, by the tax's name.
  function taxNumbers(own: string, taxes: Tax[]): string[] {
    const plain = (s: string): string => s.replace(/\s+/g, "").toUpperCase();
    const numbered = taxes.filter((x) => x.registration && x.base !== 0);
    const said = numbered.map((x) => t("invoices.sheet.taxNumber", { name: tax.name(x), number: x.registration }));
    return own && !numbered.some((x) => plain(x.registration) === plain(own))
      ? [t("invoices.sheet.taxId", { id: own }), ...said]
      : said;
  }

  // taxLabel is what the row saying there is no tax is called: "Sales tax", or "Tax" outside the United States.
  const taxLabel = (country: string): string => tax.label(country);

  // noTax is why there is no tax: before a customer is chosen, that it comes from their address; after, why they pay
  // none, naming their place where the reason does.
  const noTax = (none: NoTax, where: Place): string => {
    if (none === "no_customer") {
      return t("invoices.fromAddress");
    }
    return none ? tax.words({ by: "location", rates: [], none }, where) : "";
  };

  // rate is the rates a taxable line pays, together, as the sheet prints them beside it: "7%".
  const rate = (taxes: Tax[]): string => {
    const thousandths = taxes.reduce((sum, x) => sum + Math.round(Number(x.rate) * 1000), 0);
    return tax.percent(String(thousandths / 1000));
  };

  // day is a day the server sends as 2026-12-31, as documents in English write it, the way Settings › General has
  // chosen: "Dec 31, 2026".
  const day = (d: string, format: string): string => (/^\d{4}-\d{2}-\d{2}$/.test(d) ? writeDate(format, d) : d);

  // amount is an amount in minor units of the invoice's currency: "$1,156.25".
  const amount = (minor: number, currency: string): string => money(minor, currency, locale.value);

  // quantity is a quantity in thousandths as a document prints it: "9.25".
  const quantity = (n: number): string => thousandthsShown(n, locale.value);

  return { status, terms, termsWords, taxName, taxNumbers, taxLabel, noTax, rate, day, amount, quantity };
}
